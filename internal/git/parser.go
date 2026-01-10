package git

import (
	"bufio"
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/git-smart-commit/backend/internal/models"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/google/uuid"
)

// Parser handles parsing of git diffs
type Parser struct {
	repo     *git.Repository
	repoPath string
}

// NewParser creates a new git parser for the specified repository
func NewParser(repoPath string) (*Parser, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err)
	}

	return &Parser{
		repo:     repo,
		repoPath: repoPath,
	}, nil
}

// GetUnstagedChanges returns all unstaged changes in the repository
func (p *Parser) GetUnstagedChanges(ctx context.Context) ([]models.FileChange, error) {
	worktree, err := p.repo.Worktree()
	if err != nil {
		return nil, fmt.Errorf("failed to get worktree: %w", err)
	}

	status, err := worktree.Status()
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	var changes []models.FileChange

	for path, fileStatus := range status {
		// Skip staged-only changes
		if fileStatus.Worktree == git.Unmodified {
			continue
		}

		change, err := p.parseFileChange(ctx, path, fileStatus, false)
		if err != nil {
			continue // Skip files we can't parse
		}

		changes = append(changes, change)
	}

	return changes, nil
}

// GetStagedChanges returns all staged changes in the repository
func (p *Parser) GetStagedChanges(ctx context.Context) ([]models.FileChange, error) {
	worktree, err := p.repo.Worktree()
	if err != nil {
		return nil, fmt.Errorf("failed to get worktree: %w", err)
	}

	status, err := worktree.Status()
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	var changes []models.FileChange

	for path, fileStatus := range status {
		// Only get staged changes
		if fileStatus.Staging == git.Unmodified {
			continue
		}

		change, err := p.parseFileChange(ctx, path, fileStatus, true)
		if err != nil {
			continue
		}

		changes = append(changes, change)
	}

	return changes, nil
}

// GetAllChanges returns both staged and unstaged changes
func (p *Parser) GetAllChanges(ctx context.Context, includeStaged bool) ([]models.FileChange, error) {
	unstaged, err := p.GetUnstagedChanges(ctx)
	if err != nil {
		return nil, err
	}

	if !includeStaged {
		return unstaged, nil
	}

	staged, err := p.GetStagedChanges(ctx)
	if err != nil {
		return nil, err
	}

	// Merge staged and unstaged, avoiding duplicates
	changeMap := make(map[string]models.FileChange)

	for _, c := range unstaged {
		changeMap[c.Path] = c
	}

	for _, c := range staged {
		if existing, ok := changeMap[c.Path]; ok {
			// Merge hunks from staged
			existing.Hunks = append(existing.Hunks, c.Hunks...)
			existing.IsStaged = true
			changeMap[c.Path] = existing
		} else {
			c.IsStaged = true
			changeMap[c.Path] = c
		}
	}

	var changes []models.FileChange
	for _, c := range changeMap {
		changes = append(changes, c)
	}

	return changes, nil
}

func (p *Parser) parseFileChange(ctx context.Context, path string, status *git.FileStatus, staged bool) (models.FileChange, error) {
	change := models.FileChange{
		Path:     path,
		Language: detectLanguage(path),
		IsStaged: staged,
	}

	// Determine file status
	var statusCode git.StatusCode
	if staged {
		statusCode = status.Staging
	} else {
		statusCode = status.Worktree
	}

	switch statusCode {
	case git.Added, git.Copied:
		change.Status = models.FileStatusAdded
	case git.Deleted:
		change.Status = models.FileStatusDeleted
	case git.Modified, git.UpdatedButUnmerged:
		change.Status = models.FileStatusModified
	case git.Renamed:
		change.Status = models.FileStatusRenamed
	default:
		change.Status = models.FileStatusModified
	}

	// Check if binary
	change.IsBinary = isBinaryFile(path)

	if !change.IsBinary {
		hunks, additions, deletions, err := p.extractHunks(ctx, path, staged)
		if err == nil {
			change.Hunks = hunks
			change.Additions = additions
			change.Deletions = deletions
		}
	}

	return change, nil
}

func (p *Parser) extractHunks(ctx context.Context, path string, staged bool) ([]models.Hunk, int, int, error) {
	head, err := p.repo.Head()
	if err != nil {
		return nil, 0, 0, err
	}

	headCommit, err := p.repo.CommitObject(head.Hash())
	if err != nil {
		return nil, 0, 0, err
	}

	headTree, err := headCommit.Tree()
	if err != nil {
		return nil, 0, 0, err
	}

	worktree, err := p.repo.Worktree()
	if err != nil {
		return nil, 0, 0, err
	}

	_ = worktree // We'll use this for working tree content

	// Get file from HEAD
	headFile, err := headTree.File(path)
	if err != nil && err.Error() != "file not found" {
		return nil, 0, 0, err
	}

	var oldContent string
	if headFile != nil {
		oldContent, _ = headFile.Contents()
	}

	// Get working tree content
	newContent, err := p.readWorkingFile(path)
	if err != nil {
		return nil, 0, 0, err
	}

	return parseUnifiedDiff(path, oldContent, newContent)
}

func (p *Parser) readWorkingFile(path string) (string, error) {
	fullPath := filepath.Join(p.repoPath, path)
	content, err := readFileContent(fullPath)
	if err != nil {
		return "", err
	}
	return content, nil
}

// ParseUnifiedDiffText parses a unified diff text into hunks
func parseUnifiedDiff(path, oldContent, newContent string) ([]models.Hunk, int, int, error) {
	oldLines := strings.Split(oldContent, "\n")
	newLines := strings.Split(newContent, "\n")

	hunks, additions, deletions := computeDiff(path, oldLines, newLines)
	return hunks, additions, deletions, nil
}

func computeDiff(path string, oldLines, newLines []string) ([]models.Hunk, int, int) {
	// Simple diff computation using longest common subsequence
	lcs := longestCommonSubsequence(oldLines, newLines)

	var hunks []models.Hunk
	var additions, deletions int

	var currentHunk *models.Hunk
	oldIdx, newIdx := 0, 0
	lcsIdx := 0

	flushHunk := func() {
		if currentHunk != nil && currentHunk.Content != "" {
			currentHunk.ID = uuid.New().String()
			hunks = append(hunks, *currentHunk)
			currentHunk = nil
		}
	}

	for oldIdx < len(oldLines) || newIdx < len(newLines) {
		if lcsIdx < len(lcs) && oldIdx < len(oldLines) && newIdx < len(newLines) &&
			oldLines[oldIdx] == lcs[lcsIdx] && newLines[newIdx] == lcs[lcsIdx] {
			// Common line
			flushHunk()
			oldIdx++
			newIdx++
			lcsIdx++
		} else if oldIdx < len(oldLines) && (lcsIdx >= len(lcs) || oldLines[oldIdx] != lcs[lcsIdx]) {
			// Deleted line
			if currentHunk == nil {
				currentHunk = &models.Hunk{
					FilePath: path,
					OldStart: oldIdx + 1,
					NewStart: newIdx + 1,
				}
			}
			currentHunk.Content += "-" + oldLines[oldIdx] + "\n"
			currentHunk.OldLines++
			deletions++
			oldIdx++
		} else if newIdx < len(newLines) && (lcsIdx >= len(lcs) || newLines[newIdx] != lcs[lcsIdx]) {
			// Added line
			if currentHunk == nil {
				currentHunk = &models.Hunk{
					FilePath: path,
					OldStart: oldIdx + 1,
					NewStart: newIdx + 1,
				}
			}
			currentHunk.Content += "+" + newLines[newIdx] + "\n"
			currentHunk.NewLines++
			additions++
			newIdx++
		}
	}

	flushHunk()
	return hunks, additions, deletions
}

func longestCommonSubsequence(a, b []string) []string {
	m, n := len(a), len(b)
	if m == 0 || n == 0 {
		return nil
	}

	// Build LCS table
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}

	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				dp[i][j] = max(dp[i-1][j], dp[i][j-1])
			}
		}
	}

	// Backtrack to find LCS
	lcs := make([]string, 0, dp[m][n])
	i, j := m, n
	for i > 0 && j > 0 {
		if a[i-1] == b[j-1] {
			lcs = append([]string{a[i-1]}, lcs...)
			i--
			j--
		} else if dp[i-1][j] > dp[i][j-1] {
			i--
		} else {
			j--
		}
	}

	return lcs
}

// GetDiffStats returns statistics about the current diff
func (p *Parser) GetDiffStats(ctx context.Context, changes []models.FileChange) models.DiffStats {
	stats := models.DiffStats{
		FilesChanged: len(changes),
	}

	for _, change := range changes {
		stats.Additions += change.Additions
		stats.Deletions += change.Deletions
		stats.TotalHunks += len(change.Hunks)
	}

	return stats
}

// Utility functions

func detectLanguage(path string) string {
	ext := strings.ToLower(filepath.Ext(path))

	langMap := map[string]string{
		".go":    "go",
		".py":    "python",
		".js":    "javascript",
		".ts":    "typescript",
		".tsx":   "typescript",
		".jsx":   "javascript",
		".java":  "java",
		".rb":    "ruby",
		".rs":    "rust",
		".cpp":   "cpp",
		".c":     "c",
		".h":     "c",
		".hpp":   "cpp",
		".cs":    "csharp",
		".php":   "php",
		".swift": "swift",
		".kt":    "kotlin",
		".scala": "scala",
		".html":  "html",
		".css":   "css",
		".scss":  "scss",
		".sql":   "sql",
		".md":    "markdown",
		".json":  "json",
		".yaml":  "yaml",
		".yml":   "yaml",
		".xml":   "xml",
		".sh":    "shell",
		".bash":  "shell",
	}

	if lang, ok := langMap[ext]; ok {
		return lang
	}

	// Check for special files
	base := filepath.Base(path)
	switch base {
	case "Makefile", "makefile":
		return "make"
	case "Dockerfile":
		return "dockerfile"
	case ".gitignore", ".dockerignore":
		return "ignore"
	}

	return "text"
}

var binaryExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".ico": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".zip": true, ".tar": true, ".gz": true, ".rar": true, ".7z": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".mp3": true, ".mp4": true, ".wav": true, ".avi": true, ".mov": true,
}

func isBinaryFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return binaryExtensions[ext]
}

// ParseHunkHeader parses a unified diff hunk header
func ParseHunkHeader(header string) (oldStart, oldLines, newStart, newLines int, err error) {
	// Format: @@ -l,s +l,s @@
	re := regexp.MustCompile(`@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
	matches := re.FindStringSubmatch(header)
	if matches == nil {
		return 0, 0, 0, 0, fmt.Errorf("invalid hunk header: %s", header)
	}

	oldStart, _ = strconv.Atoi(matches[1])
	if matches[2] != "" {
		oldLines, _ = strconv.Atoi(matches[2])
	} else {
		oldLines = 1
	}

	newStart, _ = strconv.Atoi(matches[3])
	if matches[4] != "" {
		newLines, _ = strconv.Atoi(matches[4])
	} else {
		newLines = 1
	}

	return
}

// FilePatch interface for go-git compatibility
type filePatchAdapter struct {
	patch diff.FilePatch
}

func readFileContent(path string) (string, error) {
	file, err := openFile(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var content strings.Builder
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		content.WriteString(scanner.Text())
		content.WriteString("\n")
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	return strings.TrimSuffix(content.String(), "\n"), nil
}

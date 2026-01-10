package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/git-smart-commit/backend/internal/models"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Executor handles git commit operations
type Executor struct {
	repo     *git.Repository
	repoPath string
}

// NewExecutor creates a new git executor for the specified repository
func NewExecutor(repoPath string) (*Executor, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err)
	}

	return &Executor{
		repo:     repo,
		repoPath: repoPath,
	}, nil
}

// CreateCommits creates commits for each change group
func (e *Executor) CreateCommits(ctx context.Context, groups []models.ChangeGroup, dryRun bool) ([]models.CommitResult, error) {
	results := make([]models.CommitResult, 0, len(groups))

	for _, group := range groups {
		result := models.CommitResult{
			GroupID:   group.ID,
			Message:   group.CommitMessage(),
			Files:     group.Files,
			CreatedAt: time.Now(),
		}

		if dryRun {
			result.Success = true
			result.SHA = "dry-run-" + group.ID[:8]
			results = append(results, result)
			continue
		}

		sha, err := e.createCommit(ctx, group)
		if err != nil {
			result.Success = false
			result.Error = err.Error()
		} else {
			result.Success = true
			result.SHA = sha
		}

		results = append(results, result)
	}

	return results, nil
}

func (e *Executor) createCommit(ctx context.Context, group models.ChangeGroup) (string, error) {
	worktree, err := e.repo.Worktree()
	if err != nil {
		return "", fmt.Errorf("failed to get worktree: %w", err)
	}

	// Reset staging area first
	if err := e.resetStaging(ctx); err != nil {
		return "", fmt.Errorf("failed to reset staging: %w", err)
	}

	// Stage files for this group
	for _, file := range group.Files {
		_, err := worktree.Add(file)
		if err != nil {
			return "", fmt.Errorf("failed to stage file %s: %w", file, err)
		}
	}

	// Create commit
	commitMsg := group.CommitMessage()
	commit, err := worktree.Commit(commitMsg, &git.CommitOptions{
		Author: &object.Signature{
			Name:  e.getAuthorName(),
			Email: e.getAuthorEmail(),
			When:  time.Now(),
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to create commit: %w", err)
	}

	return commit.String(), nil
}

func (e *Executor) resetStaging(ctx context.Context) error {
	// Use git command to reset staging area
	cmd := exec.CommandContext(ctx, "git", "reset", "HEAD")
	cmd.Dir = e.repoPath
	// Ignore error - reset may fail if there's no HEAD yet
	_ = cmd.Run()
	return nil
}

// StageHunks stages specific hunks for commit
func (e *Executor) StageHunks(ctx context.Context, hunks []models.Hunk) error {
	// Group hunks by file
	fileHunks := make(map[string][]models.Hunk)
	for _, hunk := range hunks {
		fileHunks[hunk.FilePath] = append(fileHunks[hunk.FilePath], hunk)
	}

	for file, fHunks := range fileHunks {
		// Generate patch for this file's hunks
		patch, err := e.generatePatch(file, fHunks)
		if err != nil {
			return fmt.Errorf("failed to generate patch for %s: %w", file, err)
		}

		// Apply patch to staging area
		if err := e.applyPatch(ctx, patch); err != nil {
			return fmt.Errorf("failed to apply patch for %s: %w", file, err)
		}
	}

	return nil
}

func (e *Executor) generatePatch(file string, hunks []models.Hunk) (string, error) {
	var patch strings.Builder

	patch.WriteString(fmt.Sprintf("--- a/%s\n", file))
	patch.WriteString(fmt.Sprintf("+++ b/%s\n", file))

	for _, hunk := range hunks {
		// Write hunk header
		patch.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n",
			hunk.OldStart, hunk.OldLines,
			hunk.NewStart, hunk.NewLines))

		// Write hunk content
		patch.WriteString(hunk.Content)
	}

	return patch.String(), nil
}

func (e *Executor) applyPatch(ctx context.Context, patch string) error {
	cmd := exec.CommandContext(ctx, "git", "apply", "--cached", "-")
	cmd.Dir = e.repoPath
	cmd.Stdin = strings.NewReader(patch)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git apply failed: %s: %w", string(output), err)
	}

	return nil
}

// StageFiles stages complete files (not partial hunks)
func (e *Executor) StageFiles(ctx context.Context, files []string) error {
	worktree, err := e.repo.Worktree()
	if err != nil {
		return fmt.Errorf("failed to get worktree: %w", err)
	}

	for _, file := range files {
		_, err := worktree.Add(file)
		if err != nil {
			return fmt.Errorf("failed to stage %s: %w", file, err)
		}
	}

	return nil
}

// UnstageAll unstages all changes
func (e *Executor) UnstageAll(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "git", "reset", "HEAD")
	cmd.Dir = e.repoPath
	return cmd.Run()
}

// GetCurrentBranch returns the current branch name
func (e *Executor) GetCurrentBranch() (string, error) {
	head, err := e.repo.Head()
	if err != nil {
		return "", fmt.Errorf("failed to get HEAD: %w", err)
	}

	return head.Name().Short(), nil
}

// HasUncommittedChanges checks if there are uncommitted changes
func (e *Executor) HasUncommittedChanges() (bool, error) {
	worktree, err := e.repo.Worktree()
	if err != nil {
		return false, fmt.Errorf("failed to get worktree: %w", err)
	}

	status, err := worktree.Status()
	if err != nil {
		return false, fmt.Errorf("failed to get status: %w", err)
	}

	return !status.IsClean(), nil
}

func (e *Executor) getAuthorName() string {
	// Try to get from git config
	cmd := exec.Command("git", "config", "user.name")
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err == nil && len(output) > 0 {
		return strings.TrimSpace(string(output))
	}

	// Fallback to environment
	if name := os.Getenv("GIT_AUTHOR_NAME"); name != "" {
		return name
	}

	return "Git Smart Commit"
}

func (e *Executor) getAuthorEmail() string {
	// Try to get from git config
	cmd := exec.Command("git", "config", "user.email")
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err == nil && len(output) > 0 {
		return strings.TrimSpace(string(output))
	}

	// Fallback to environment
	if email := os.Getenv("GIT_AUTHOR_EMAIL"); email != "" {
		return email
	}

	return "smart-commit@local"
}

// RepoInfo holds repository information
type RepoInfo struct {
	Path          string `json:"path"`
	CurrentBranch string `json:"current_branch"`
	RemoteURL     string `json:"remote_url,omitempty"`
	IsClean       bool   `json:"is_clean"`
}

// GetRepoInfo returns information about the repository
func (e *Executor) GetRepoInfo() (*RepoInfo, error) {
	info := &RepoInfo{
		Path: e.repoPath,
	}

	// Get current branch
	branch, err := e.GetCurrentBranch()
	if err == nil {
		info.CurrentBranch = branch
	}

	// Get remote URL
	remotes, err := e.repo.Remotes()
	if err == nil && len(remotes) > 0 {
		if cfg := remotes[0].Config(); len(cfg.URLs) > 0 {
			info.RemoteURL = cfg.URLs[0]
		}
	}

	// Check if clean
	clean, err := e.HasUncommittedChanges()
	if err == nil {
		info.IsClean = !clean
	}

	return info, nil
}

// ValidateRepository checks if the path is a valid git repository
func ValidateRepository(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}

	// Check if .git exists
	gitDir := filepath.Join(absPath, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		return fmt.Errorf("not a git repository: %s", path)
	}

	// Try to open the repository
	_, err = git.PlainOpen(absPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	return nil
}

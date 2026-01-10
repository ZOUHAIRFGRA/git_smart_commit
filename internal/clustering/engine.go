package clustering

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/git-smart-commit/backend/internal/ai"
	"github.com/git-smart-commit/backend/internal/config"
	"github.com/git-smart-commit/backend/internal/models"
	"github.com/google/uuid"
)

// Engine handles the clustering of code changes
type Engine struct {
	aiClient ai.Client
	config   config.ClusteringConfig
	cache    *Cache
}

// NewEngine creates a new clustering engine
func NewEngine(aiClient ai.Client, cfg config.ClusteringConfig, cacheEnabled bool) *Engine {
	var cache *Cache
	if cacheEnabled {
		cache = NewCache(time.Hour, 1000)
	}

	return &Engine{
		aiClient: aiClient,
		config:   cfg,
		cache:    cache,
	}
}

// ClusterChanges clusters the given file changes into logical commit groups
func (e *Engine) ClusterChanges(ctx context.Context, changes []models.FileChange) (*models.ClusteringResult, error) {
	if len(changes) == 0 {
		return &models.ClusteringResult{
			Groups:      []models.ChangeGroup{},
			ProcessedAt: time.Now(),
		}, nil
	}

	// Step 1: Apply heuristic pre-grouping
	preGroups := e.applyHeuristics(changes)

	// Step 2: Analyze hunks with AI to get intents
	var allIntents []models.HunkIntent
	for _, change := range changes {
		for _, hunk := range change.Hunks {
			// Check cache first
			if e.cache != nil {
				if cached, ok := e.cache.GetIntent(hunk.ID); ok {
					allIntents = append(allIntents, cached)
					continue
				}
			}
		}
	}

	// Get intents for non-cached hunks via AI
	aiIntents, err := e.aiClient.AnalyzeChanges(ctx, changes)
	if err != nil {
		// Fall back to heuristic-only grouping
		return e.fallbackClustering(changes, preGroups)
	}

	allIntents = append(allIntents, aiIntents...)

	// Cache the intents
	if e.cache != nil {
		for _, intent := range aiIntents {
			e.cache.SetIntent(intent.HunkID, intent)
		}
	}

	// Step 3: Cluster intents using AI
	groups, err := e.aiClient.ClusterChanges(ctx, allIntents)
	if err != nil {
		return e.fallbackClustering(changes, preGroups)
	}

	// Step 4: Merge with heuristic groups and validate
	finalGroups := e.mergeAndValidate(groups, preGroups, changes, allIntents)

	// Step 5: Generate commit messages for groups without them
	for i := range finalGroups {
		if finalGroups[i].Message == "" {
			msg, err := e.aiClient.GenerateCommitMessage(ctx, finalGroups[i])
			if err == nil {
				finalGroups[i].Message = msg
			}
		}
	}

	// Step 6: Order groups by dependencies
	finalGroups = e.orderByDependencies(finalGroups)

	// Enforce limits
	if len(finalGroups) > e.config.MaxCommits {
		finalGroups = e.consolidateGroups(finalGroups, e.config.MaxCommits)
	}

	return &models.ClusteringResult{
		Groups:      finalGroups,
		TotalHunks:  countHunks(changes),
		TotalFiles:  len(changes),
		ProcessedAt: time.Now(),
		AIModel:     e.aiClient.Model(),
		Cached:      false,
	}, nil
}

// applyHeuristics applies rule-based pre-grouping
func (e *Engine) applyHeuristics(changes []models.FileChange) map[string][]models.FileChange {
	groups := make(map[string][]models.FileChange)

	for _, change := range changes {
		groupKey := e.determineHeuristicGroup(change)
		groups[groupKey] = append(groups[groupKey], change)
	}

	return groups
}

func (e *Engine) determineHeuristicGroup(change models.FileChange) string {
	// Test files group together
	if e.config.GroupTestsSeparately && isTestFile(change.Path) {
		return "test"
	}

	// Config files group together
	if e.config.GroupConfigSeparately && isConfigFile(change.Path) {
		return "config"
	}

	// Documentation files group together
	if isDocFile(change.Path) {
		return "docs"
	}

	// Default: group by directory
	return "main"
}

func (e *Engine) fallbackClustering(changes []models.FileChange, preGroups map[string][]models.FileChange) (*models.ClusteringResult, error) {
	var groups []models.ChangeGroup

	for groupType, files := range preGroups {
		group := models.ChangeGroup{
			ID:        uuid.New().String(),
			Intent:    determineIntent(groupType),
			Files:     make([]string, 0, len(files)),
			CreatedAt: time.Now(),
		}

		for _, file := range files {
			group.Files = append(group.Files, file.Path)
			group.Hunks = append(group.Hunks, file.Hunks...)
		}

		group.Message = generateFallbackMessage(groupType, group.Files)
		groups = append(groups, group)
	}

	return &models.ClusteringResult{
		Groups:      groups,
		TotalHunks:  countHunks(changes),
		TotalFiles:  len(changes),
		ProcessedAt: time.Now(),
		AIModel:     "heuristic",
		Cached:      false,
	}, nil
}

func (e *Engine) mergeAndValidate(aiGroups []models.ChangeGroup, heuristicGroups map[string][]models.FileChange, changes []models.FileChange, intents []models.HunkIntent) []models.ChangeGroup {
	// Create a map of hunk IDs to hunks
	hunkMap := make(map[string]models.Hunk)
	for _, change := range changes {
		for _, hunk := range change.Hunks {
			hunkMap[hunk.ID] = hunk
		}
	}

	// Create a map of hunk IDs to intents
	intentMap := make(map[string]models.HunkIntent)
	for _, intent := range intents {
		intentMap[intent.HunkID] = intent
	}

	// Populate hunks in AI groups
	for i := range aiGroups {
		if aiGroups[i].ID == "" {
			aiGroups[i].ID = uuid.New().String()
		}

		// Ensure we have hunks for each file
		fileHunks := make(map[string][]models.Hunk)
		for _, change := range changes {
			for _, file := range aiGroups[i].Files {
				if change.Path == file {
					fileHunks[file] = change.Hunks
				}
			}
		}

		for _, hunks := range fileHunks {
			aiGroups[i].Hunks = append(aiGroups[i].Hunks, hunks...)
		}
	}

	return aiGroups
}

func (e *Engine) orderByDependencies(groups []models.ChangeGroup) []models.ChangeGroup {
	// Simple ordering: sort by the order field, then by intent priority
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].Order != groups[j].Order {
			return groups[i].Order < groups[j].Order
		}
		return intentPriority(groups[i].Intent) < intentPriority(groups[j].Intent)
	})

	// Reassign order numbers
	for i := range groups {
		groups[i].Order = i + 1
	}

	return groups
}

func (e *Engine) consolidateGroups(groups []models.ChangeGroup, maxGroups int) []models.ChangeGroup {
	if len(groups) <= maxGroups {
		return groups
	}

	// Sort by confidence (lowest first, to merge those)
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].Confidence < groups[j].Confidence
	})

	// Merge lowest confidence groups until we're under the limit
	for len(groups) > maxGroups {
		// Merge last two groups
		merged := mergeGroups(groups[len(groups)-2], groups[len(groups)-1])
		groups = append(groups[:len(groups)-2], merged)
	}

	return groups
}

func mergeGroups(a, b models.ChangeGroup) models.ChangeGroup {
	return models.ChangeGroup{
		ID:         uuid.New().String(),
		Intent:     a.Intent, // Keep first group's intent
		Scope:      a.Scope,
		Message:    a.Message + " & " + b.Message,
		Hunks:      append(a.Hunks, b.Hunks...),
		Files:      append(a.Files, b.Files...),
		Confidence: (a.Confidence + b.Confidence) / 2,
		Order:      a.Order,
		CreatedAt:  time.Now(),
	}
}

// SplitGroup splits a group into two based on hunk IDs
func (e *Engine) SplitGroup(group models.ChangeGroup, hunkIDs []string) (models.ChangeGroup, models.ChangeGroup, error) {
	hunkSet := make(map[string]bool)
	for _, id := range hunkIDs {
		hunkSet[id] = true
	}

	newGroup := models.ChangeGroup{
		ID:        uuid.New().String(),
		Intent:    group.Intent,
		Scope:     group.Scope,
		CreatedAt: time.Now(),
	}

	remainingGroup := models.ChangeGroup{
		ID:        group.ID,
		Intent:    group.Intent,
		Scope:     group.Scope,
		Message:   group.Message,
		CreatedAt: group.CreatedAt,
	}

	fileSet := make(map[string]bool)
	remainingFileSet := make(map[string]bool)

	for _, hunk := range group.Hunks {
		if hunkSet[hunk.ID] {
			newGroup.Hunks = append(newGroup.Hunks, hunk)
			fileSet[hunk.FilePath] = true
		} else {
			remainingGroup.Hunks = append(remainingGroup.Hunks, hunk)
			remainingFileSet[hunk.FilePath] = true
		}
	}

	for file := range fileSet {
		newGroup.Files = append(newGroup.Files, file)
	}
	for file := range remainingFileSet {
		remainingGroup.Files = append(remainingGroup.Files, file)
	}

	if len(newGroup.Hunks) == 0 || len(remainingGroup.Hunks) == 0 {
		return models.ChangeGroup{}, models.ChangeGroup{}, fmt.Errorf("cannot split group: one result would be empty")
	}

	return newGroup, remainingGroup, nil
}

// MergeGroups merges multiple groups into one
func (e *Engine) MergeGroups(groups []models.ChangeGroup) models.ChangeGroup {
	if len(groups) == 0 {
		return models.ChangeGroup{}
	}

	if len(groups) == 1 {
		return groups[0]
	}

	merged := groups[0]
	for i := 1; i < len(groups); i++ {
		merged = mergeGroups(merged, groups[i])
	}

	return merged
}

// Helper functions

func isTestFile(path string) bool {
	patterns := []string{"_test.go", ".test.js", ".test.ts", ".spec.js", ".spec.ts", "test_", "_test.py"}
	for _, pattern := range patterns {
		if contains(path, pattern) {
			return true
		}
	}
	return false
}

func isConfigFile(path string) bool {
	patterns := []string{".json", ".yaml", ".yml", ".toml", ".ini", ".env", "Makefile", "Dockerfile", ".gitignore"}
	for _, pattern := range patterns {
		if hasSuffix(path, pattern) || path == pattern {
			return true
		}
	}
	return false
}

func isDocFile(path string) bool {
	patterns := []string{".md", ".rst", ".txt", "README", "LICENSE", "CHANGELOG"}
	for _, pattern := range patterns {
		if hasSuffix(path, pattern) || contains(path, pattern) {
			return true
		}
	}
	return false
}

func determineIntent(groupType string) models.Intent {
	switch groupType {
	case "test":
		return models.IntentTest
	case "config":
		return models.IntentChore
	case "docs":
		return models.IntentDocs
	default:
		return models.IntentFeature
	}
}

func generateFallbackMessage(groupType string, files []string) string {
	switch groupType {
	case "test":
		return "test: update tests"
	case "config":
		return "chore: update configuration"
	case "docs":
		return "docs: update documentation"
	default:
		if len(files) == 1 {
			return fmt.Sprintf("chore: update %s", files[0])
		}
		return fmt.Sprintf("chore: update %d files", len(files))
	}
}

func intentPriority(intent models.Intent) int {
	priorities := map[models.Intent]int{
		models.IntentBuild:    1,
		models.IntentCI:       2,
		models.IntentChore:    3,
		models.IntentRefactor: 4,
		models.IntentStyle:    5,
		models.IntentDocs:     6,
		models.IntentTest:     7,
		models.IntentPerf:     8,
		models.IntentBugfix:   9,
		models.IntentFeature:  10,
	}
	if p, ok := priorities[intent]; ok {
		return p
	}
	return 100
}

func countHunks(changes []models.FileChange) int {
	count := 0
	for _, change := range changes {
		count += len(change.Hunks)
	}
	return count
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || s[len(s)-len(substr):] == substr || containsMiddle(s, substr)))
}

func containsMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

package models

import "time"

// AnalyzeRequest represents a request to analyze git changes
type AnalyzeRequest struct {
	RepoPath    string   `json:"repo_path" validate:"required"`
	IncludeStaged bool   `json:"include_staged"`
	IgnorePaths []string `json:"ignore_paths,omitempty"`
	MaxFiles    int      `json:"max_files,omitempty"`
}

// AnalyzeResponse represents the response from change analysis
type AnalyzeResponse struct {
	Changes []FileChange `json:"changes"`
	Stats   DiffStats    `json:"stats"`
}

// ClusterRequest represents a request to cluster changes
type ClusterRequest struct {
	RepoPath     string       `json:"repo_path" validate:"required"`
	Changes      []FileChange `json:"changes,omitempty"`
	MaxCommits   int          `json:"max_commits,omitempty"`
	MinCommits   int          `json:"min_commits,omitempty"`
	AIProvider   string       `json:"ai_provider,omitempty"`
	UseCache     bool         `json:"use_cache"`
}

// ClusterResponse represents the response from clustering
type ClusterResponse struct {
	Result ClusteringResult `json:"result"`
}

// CommitRequest represents a request to create commits
type CommitRequest struct {
	RepoPath string        `json:"repo_path" validate:"required"`
	Groups   []ChangeGroup `json:"groups" validate:"required,min=1"`
	DryRun   bool          `json:"dry_run"`
}

// CommitResult represents the result of a single commit
type CommitResult struct {
	GroupID   string    `json:"group_id"`
	SHA       string    `json:"sha"`
	Message   string    `json:"message"`
	Files     []string  `json:"files"`
	Success   bool      `json:"success"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// CommitResponse represents the response from commit creation
type CommitResponse struct {
	Commits []CommitResult `json:"commits"`
	Success bool           `json:"success"`
	Error   string         `json:"error,omitempty"`
}

// UpdateGroupRequest represents a request to update a change group
type UpdateGroupRequest struct {
	Message string `json:"message,omitempty"`
	Body    string `json:"body,omitempty"`
	Scope   string `json:"scope,omitempty"`
	Intent  Intent `json:"intent,omitempty"`
}

// SplitGroupRequest represents a request to split a change group
type SplitGroupRequest struct {
	GroupID  string   `json:"group_id" validate:"required"`
	HunkIDs  []string `json:"hunk_ids" validate:"required,min=1"`
	NewMessage string `json:"new_message"`
}

// MergeGroupsRequest represents a request to merge change groups
type MergeGroupsRequest struct {
	GroupIDs   []string `json:"group_ids" validate:"required,min=2"`
	NewMessage string   `json:"new_message"`
}

// APIError represents an API error response
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// HealthResponse represents the health check response
type HealthResponse struct {
	Status    string    `json:"status"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	Checks    map[string]HealthCheck `json:"checks,omitempty"`
}

// HealthCheck represents an individual health check
type HealthCheck struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

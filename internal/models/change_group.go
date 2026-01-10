package models

import "time"

// ChangeGroup represents a group of changes that should be committed together
type ChangeGroup struct {
	ID          string       `json:"id"`
	Intent      Intent       `json:"intent"`
	Scope       string       `json:"scope"`
	Message     string       `json:"message"`
	Body        string       `json:"body,omitempty"`
	Hunks       []Hunk       `json:"hunks"`
	Files       []string     `json:"files"`
	Confidence  float64      `json:"confidence"`
	Order       int          `json:"order"` // Commit order (for dependencies)
	CreatedAt   time.Time    `json:"created_at"`
}

// CommitMessage returns the formatted conventional commit message
func (cg *ChangeGroup) CommitMessage() string {
	var msg string
	if cg.Scope != "" {
		msg = string(cg.Intent) + "(" + cg.Scope + "): " + cg.Message
	} else {
		msg = string(cg.Intent) + ": " + cg.Message
	}

	if cg.Body != "" {
		msg += "\n\n" + cg.Body
	}

	return msg
}

// FileCount returns the number of unique files in the group
func (cg *ChangeGroup) FileCount() int {
	return len(cg.Files)
}

// HunkCount returns the number of hunks in the group
func (cg *ChangeGroup) HunkCount() int {
	return len(cg.Hunks)
}

// ClusteringResult represents the result of the clustering operation
type ClusteringResult struct {
	Groups      []ChangeGroup `json:"groups"`
	TotalHunks  int           `json:"total_hunks"`
	TotalFiles  int           `json:"total_files"`
	ProcessedAt time.Time     `json:"processed_at"`
	AIModel     string        `json:"ai_model"`
	Cached      bool          `json:"cached"`
}

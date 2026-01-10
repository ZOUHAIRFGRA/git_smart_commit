package models

// Hunk represents a single change hunk in a git diff
type Hunk struct {
	ID            string `json:"id"`
	FilePath      string `json:"file_path"`
	OldStart      int    `json:"old_start"`
	OldLines      int    `json:"old_lines"`
	NewStart      int    `json:"new_start"`
	NewLines      int    `json:"new_lines"`
	Content       string `json:"content"`
	ContextBefore string `json:"context_before"`
	ContextAfter  string `json:"context_after"`
	Header        string `json:"header"`
}

// HunkIntent represents the analyzed intent of a hunk
type HunkIntent struct {
	HunkID       string   `json:"hunk_id"`
	FilePath     string   `json:"file_path"`
	Intent       Intent   `json:"intent"`
	Scope        string   `json:"scope"`
	Summary      string   `json:"summary"`
	Dependencies []string `json:"dependencies"`
	Confidence   float64  `json:"confidence"`
}

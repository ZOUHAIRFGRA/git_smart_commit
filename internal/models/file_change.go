package models

// FileStatus represents the status of a file change
type FileStatus string

const (
	FileStatusModified FileStatus = "modified"
	FileStatusAdded    FileStatus = "added"
	FileStatusDeleted  FileStatus = "deleted"
	FileStatusRenamed  FileStatus = "renamed"
	FileStatusCopied   FileStatus = "copied"
)

// FileChange represents all changes in a single file
type FileChange struct {
	Path       string     `json:"path"`
	OldPath    string     `json:"old_path,omitempty"` // For renamed files
	Status     FileStatus `json:"status"`
	Hunks      []Hunk     `json:"hunks"`
	Language   string     `json:"language"`
	IsBinary   bool       `json:"is_binary"`
	Additions  int        `json:"additions"`
	Deletions  int        `json:"deletions"`
	IsStaged   bool       `json:"is_staged"`
}

// TotalChanges returns the total number of line changes
func (fc *FileChange) TotalChanges() int {
	return fc.Additions + fc.Deletions
}

// DiffStats holds statistics about a diff
type DiffStats struct {
	FilesChanged int `json:"files_changed"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
	TotalHunks   int `json:"total_hunks"`
}

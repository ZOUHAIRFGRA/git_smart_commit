package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/git-smart-commit/backend/internal/git"
	"github.com/git-smart-commit/backend/internal/models"
	"github.com/git-smart-commit/backend/pkg/logger"
)

// CommitHandler handles commit endpoints
type CommitHandler struct {
	logger *logger.Logger
}

// NewCommitHandler creates a new commit handler
func NewCommitHandler(log *logger.Logger) *CommitHandler {
	return &CommitHandler{
		logger: log,
	}
}

// Commit handles POST /api/v1/commit
func (h *CommitHandler) Commit(w http.ResponseWriter, r *http.Request) {
	var req models.CommitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	if req.RepoPath == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_REPO_PATH", "Repository path is required")
		return
	}

	if len(req.Groups) == 0 {
		h.sendError(w, http.StatusBadRequest, "MISSING_GROUPS", "At least one change group is required")
		return
	}

	// Validate repository
	if err := git.ValidateRepository(req.RepoPath); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REPO", err.Error())
		return
	}

	// Create executor
	executor, err := git.NewExecutor(req.RepoPath)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "EXECUTOR_ERROR", err.Error())
		return
	}

	// Create commits
	results, err := executor.CreateCommits(r.Context(), req.Groups, req.DryRun)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "COMMIT_ERROR", err.Error())
		return
	}

	// Check if all commits succeeded
	allSuccess := true
	for _, result := range results {
		if !result.Success {
			allSuccess = false
			break
		}
	}

	response := models.CommitResponse{
		Commits: results,
		Success: allSuccess,
	}

	if !allSuccess {
		response.Error = "Some commits failed"
	}

	h.sendJSON(w, http.StatusOK, response)
}

// Preview handles POST /api/v1/commit/preview
func (h *CommitHandler) Preview(w http.ResponseWriter, r *http.Request) {
	var req models.CommitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	// Force dry-run for preview
	req.DryRun = true

	// Validate repository if provided
	if req.RepoPath != "" {
		if err := git.ValidateRepository(req.RepoPath); err != nil {
			h.sendError(w, http.StatusBadRequest, "INVALID_REPO", err.Error())
			return
		}
	}

	// Generate preview
	preview := make([]CommitPreview, 0, len(req.Groups))
	for i, group := range req.Groups {
		preview = append(preview, CommitPreview{
			Order:       i + 1,
			Message:     group.CommitMessage(),
			Files:       group.Files,
			HunkCount:   len(group.Hunks),
			Intent:      string(group.Intent),
			Scope:       group.Scope,
			Confidence:  group.Confidence,
		})
	}

	response := PreviewResponse{
		Commits:     preview,
		TotalGroups: len(req.Groups),
		DryRun:      true,
	}

	h.sendJSON(w, http.StatusOK, response)
}

// CommitPreview represents a preview of a commit
type CommitPreview struct {
	Order      int      `json:"order"`
	Message    string   `json:"message"`
	Files      []string `json:"files"`
	HunkCount  int      `json:"hunk_count"`
	Intent     string   `json:"intent"`
	Scope      string   `json:"scope"`
	Confidence float64  `json:"confidence"`
}

// PreviewResponse represents the response from commit preview
type PreviewResponse struct {
	Commits     []CommitPreview `json:"commits"`
	TotalGroups int             `json:"total_groups"`
	DryRun      bool            `json:"dry_run"`
}

func (h *CommitHandler) sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *CommitHandler) sendError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(models.APIError{
		Code:    code,
		Message: message,
	})
}

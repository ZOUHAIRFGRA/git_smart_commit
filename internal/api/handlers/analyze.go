package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/git-smart-commit/backend/internal/git"
	"github.com/git-smart-commit/backend/internal/models"
	"github.com/git-smart-commit/backend/pkg/logger"
)

// AnalyzeHandler handles git analysis endpoints
type AnalyzeHandler struct {
	logger *logger.Logger
}

// NewAnalyzeHandler creates a new analyze handler
func NewAnalyzeHandler(log *logger.Logger) *AnalyzeHandler {
	return &AnalyzeHandler{
		logger: log,
	}
}

// Analyze handles POST /api/v1/analyze
func (h *AnalyzeHandler) Analyze(w http.ResponseWriter, r *http.Request) {
	var req models.AnalyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	if req.RepoPath == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_REPO_PATH", "Repository path is required")
		return
	}

	// Validate repository
	if err := git.ValidateRepository(req.RepoPath); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REPO", err.Error())
		return
	}

	// Create parser
	parser, err := git.NewParser(req.RepoPath)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "PARSER_ERROR", err.Error())
		return
	}

	// Get changes
	changes, err := parser.GetAllChanges(r.Context(), req.IncludeStaged)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "PARSE_ERROR", err.Error())
		return
	}

	// Apply ignore patterns
	if len(req.IgnorePaths) > 0 {
		changes = filterChanges(changes, req.IgnorePaths)
	}

	// Apply max files limit
	if req.MaxFiles > 0 && len(changes) > req.MaxFiles {
		changes = changes[:req.MaxFiles]
	}

	// Get stats
	stats := parser.GetDiffStats(r.Context(), changes)

	response := models.AnalyzeResponse{
		Changes: changes,
		Stats:   stats,
	}

	h.sendJSON(w, http.StatusOK, response)
}

// RepoInfo handles GET /api/v1/repo/info
func (h *AnalyzeHandler) RepoInfo(w http.ResponseWriter, r *http.Request) {
	repoPath := r.URL.Query().Get("path")
	if repoPath == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_REPO_PATH", "Repository path is required")
		return
	}

	// Validate repository
	if err := git.ValidateRepository(repoPath); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REPO", err.Error())
		return
	}

	// Create executor to get repo info
	executor, err := git.NewExecutor(repoPath)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "EXECUTOR_ERROR", err.Error())
		return
	}

	info, err := executor.GetRepoInfo()
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "INFO_ERROR", err.Error())
		return
	}

	h.sendJSON(w, http.StatusOK, info)
}

func (h *AnalyzeHandler) sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *AnalyzeHandler) sendError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(models.APIError{
		Code:    code,
		Message: message,
	})
}

func filterChanges(changes []models.FileChange, ignorePaths []string) []models.FileChange {
	filtered := make([]models.FileChange, 0, len(changes))

	for _, change := range changes {
		if !git.ShouldIgnore(change.Path, ignorePaths) {
			filtered = append(filtered, change)
		}
	}

	return filtered
}

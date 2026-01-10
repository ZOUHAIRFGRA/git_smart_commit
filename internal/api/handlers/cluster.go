package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/git-smart-commit/backend/internal/clustering"
	"github.com/git-smart-commit/backend/internal/git"
	"github.com/git-smart-commit/backend/internal/models"
	"github.com/git-smart-commit/backend/pkg/logger"
)

// ClusterHandler handles clustering endpoints
type ClusterHandler struct {
	logger *logger.Logger
	engine *clustering.Engine
}

// NewClusterHandler creates a new cluster handler
func NewClusterHandler(log *logger.Logger, engine *clustering.Engine) *ClusterHandler {
	return &ClusterHandler{
		logger: log,
		engine: engine,
	}
}

// Cluster handles POST /api/v1/cluster
func (h *ClusterHandler) Cluster(w http.ResponseWriter, r *http.Request) {
	var req models.ClusterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	var changes []models.FileChange

	// If changes are provided, use them
	if len(req.Changes) > 0 {
		changes = req.Changes
	} else if req.RepoPath != "" {
		// Otherwise, analyze the repository
		if err := git.ValidateRepository(req.RepoPath); err != nil {
			h.sendError(w, http.StatusBadRequest, "INVALID_REPO", err.Error())
			return
		}

		parser, err := git.NewParser(req.RepoPath)
		if err != nil {
			h.sendError(w, http.StatusInternalServerError, "PARSER_ERROR", err.Error())
			return
		}

		changes, err = parser.GetAllChanges(r.Context(), true)
		if err != nil {
			h.sendError(w, http.StatusInternalServerError, "PARSE_ERROR", err.Error())
			return
		}
	} else {
		h.sendError(w, http.StatusBadRequest, "MISSING_INPUT", "Either repo_path or changes must be provided")
		return
	}

	if len(changes) == 0 {
		h.sendError(w, http.StatusBadRequest, "NO_CHANGES", "No changes to cluster")
		return
	}

	// Cluster the changes
	result, err := h.engine.ClusterChanges(r.Context(), changes)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "CLUSTERING_ERROR", err.Error())
		return
	}

	response := models.ClusterResponse{
		Result: *result,
	}

	h.sendJSON(w, http.StatusOK, response)
}

// Split handles POST /api/v1/groups/split
func (h *ClusterHandler) Split(w http.ResponseWriter, r *http.Request) {
	var req models.SplitGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	// For now, return an error as this requires session state
	// In a full implementation, we'd store the current clustering result in a session
	h.sendError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Split requires session state")
}

// Merge handles POST /api/v1/groups/merge
func (h *ClusterHandler) Merge(w http.ResponseWriter, r *http.Request) {
	var req models.MergeGroupsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	// For now, return an error as this requires session state
	h.sendError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Merge requires session state")
}

// Update handles PUT /api/v1/groups/{id}
func (h *ClusterHandler) Update(w http.ResponseWriter, r *http.Request) {
	// Extract group ID from path
	path := r.URL.Path
	parts := strings.Split(path, "/")
	if len(parts) < 4 {
		h.sendError(w, http.StatusBadRequest, "INVALID_PATH", "Group ID is required")
		return
	}
	groupID := parts[len(parts)-1]

	var req models.UpdateGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	// For now, return success with the updated data
	// In a full implementation, we'd update the stored group
	response := map[string]any{
		"id":      groupID,
		"message": req.Message,
		"body":    req.Body,
		"scope":   req.Scope,
		"intent":  req.Intent,
		"updated": true,
	}

	h.sendJSON(w, http.StatusOK, response)
}

func (h *ClusterHandler) sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *ClusterHandler) sendError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(models.APIError{
		Code:    code,
		Message: message,
	})
}

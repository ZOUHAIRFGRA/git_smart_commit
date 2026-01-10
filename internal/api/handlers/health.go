package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/git-smart-commit/backend/internal/models"
	"github.com/git-smart-commit/backend/pkg/logger"
)

// HealthHandler handles health check endpoints
type HealthHandler struct {
	logger  *logger.Logger
	version string
}

// NewHealthHandler creates a new health handler
func NewHealthHandler(log *logger.Logger, version string) *HealthHandler {
	return &HealthHandler{
		logger:  log,
		version: version,
	}
}

// Health handles GET /health
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	response := models.HealthResponse{
		Status:    "healthy",
		Version:   h.version,
		Timestamp: time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// Ready handles GET /ready
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	checks := make(map[string]models.HealthCheck)

	// Add health checks
	checks["server"] = models.HealthCheck{
		Status:  "up",
		Message: "Server is running",
	}

	allHealthy := true
	for _, check := range checks {
		if check.Status != "up" {
			allHealthy = false
			break
		}
	}

	response := models.HealthResponse{
		Version:   h.version,
		Timestamp: time.Now(),
		Checks:    checks,
	}

	if allHealthy {
		response.Status = "ready"
	} else {
		response.Status = "not ready"
		w.WriteHeader(http.StatusServiceUnavailable)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

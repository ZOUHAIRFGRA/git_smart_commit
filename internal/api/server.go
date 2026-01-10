package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/git-smart-commit/backend/internal/ai"
	"github.com/git-smart-commit/backend/internal/api/handlers"
	"github.com/git-smart-commit/backend/internal/api/middleware"
	"github.com/git-smart-commit/backend/internal/clustering"
	"github.com/git-smart-commit/backend/internal/config"
	"github.com/git-smart-commit/backend/pkg/logger"
)

// Server represents the HTTP server
type Server struct {
	config     *config.Config
	httpServer *http.Server
	logger     *logger.Logger
	aiClient   ai.Client
	engine     *clustering.Engine
}

// NewServer creates a new API server
func NewServer(cfg *config.Config, log *logger.Logger) (*Server, error) {
	// Initialize AI client
	aiClient, err := ai.NewClient(cfg.AI)
	if err != nil {
		return nil, fmt.Errorf("failed to create AI client: %w", err)
	}

	// Initialize clustering engine
	engine := clustering.NewEngine(aiClient, cfg.Clustering, cfg.Cache.Enabled)

	return &Server{
		config:   cfg,
		logger:   log,
		aiClient: aiClient,
		engine:   engine,
	}, nil
}

// Start starts the HTTP server
func (s *Server) Start() error {
	// Create router
	mux := http.NewServeMux()

	// Create handlers
	healthHandler := handlers.NewHealthHandler(s.logger, Version)
	analyzeHandler := handlers.NewAnalyzeHandler(s.logger)
	clusterHandler := handlers.NewClusterHandler(s.logger, s.engine)
	commitHandler := handlers.NewCommitHandler(s.logger)

	// Register routes
	mux.HandleFunc("GET /health", healthHandler.Health)
	mux.HandleFunc("GET /ready", healthHandler.Ready)

	mux.HandleFunc("POST /api/v1/analyze", analyzeHandler.Analyze)
	mux.HandleFunc("POST /api/v1/cluster", clusterHandler.Cluster)
	mux.HandleFunc("POST /api/v1/commit", commitHandler.Commit)
	mux.HandleFunc("POST /api/v1/commit/preview", commitHandler.Preview)

	mux.HandleFunc("GET /api/v1/repo/info", analyzeHandler.RepoInfo)
	mux.HandleFunc("POST /api/v1/groups/split", clusterHandler.Split)
	mux.HandleFunc("POST /api/v1/groups/merge", clusterHandler.Merge)
	mux.HandleFunc("PUT /api/v1/groups/{id}", clusterHandler.Update)

	// Apply middleware
	handler := middleware.Chain(
		mux,
		middleware.RequestID,
		middleware.Logger(s.logger),
		middleware.CORS(s.config.Server.CORSOrigins),
		middleware.Recover(s.logger),
	)

	s.httpServer = &http.Server{
		Addr:         s.config.Server.Address(),
		Handler:      handler,
		ReadTimeout:  s.config.Server.ReadTimeout,
		WriteTimeout: s.config.Server.WriteTimeout,
	}

	s.logger.Info("Starting server",
		"address", s.config.Server.Address(),
		"ai_provider", s.config.AI.Provider,
		"ai_model", s.config.AI.Model,
	)

	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down server")

	if s.aiClient != nil {
		if err := s.aiClient.Close(); err != nil {
			s.logger.Error("Failed to close AI client", "error", err)
		}
	}

	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}

	return nil
}

// Version is set at build time
var Version = "dev"

// BuildInfo holds build information
type BuildInfo struct {
	Version   string    `json:"version"`
	BuildTime time.Time `json:"build_time"`
	GoVersion string    `json:"go_version"`
}

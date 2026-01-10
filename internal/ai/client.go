package ai

import (
	"context"
	"fmt"

	"github.com/git-smart-commit/backend/internal/config"
	"github.com/git-smart-commit/backend/internal/models"
)

// Client defines the interface for AI providers
type Client interface {
	// AnalyzeChanges analyzes code changes and returns their intents
	AnalyzeChanges(ctx context.Context, changes []models.FileChange) ([]models.HunkIntent, error)

	// GenerateCommitMessage generates a commit message for a group of changes
	GenerateCommitMessage(ctx context.Context, group models.ChangeGroup) (string, error)

	// ClusterChanges clusters changes by semantic intent
	ClusterChanges(ctx context.Context, intents []models.HunkIntent) ([]models.ChangeGroup, error)

	// Provider returns the AI provider name
	Provider() string

	// Model returns the model being used
	Model() string

	// Close closes any resources held by the client
	Close() error
}

// NewClient creates a new AI client based on configuration
func NewClient(cfg config.AIConfig) (Client, error) {
	switch cfg.Provider {
	case "claude", "anthropic":
		return NewClaudeClient(cfg)
	case "openai":
		return NewOpenAIClient(cfg)
	case "local", "ollama":
		return NewLocalClient(cfg)
	default:
		return nil, fmt.Errorf("unsupported AI provider: %s", cfg.Provider)
	}
}

// AnalysisRequest represents a request to analyze changes
type AnalysisRequest struct {
	Changes      []models.FileChange `json:"changes"`
	MaxTokens    int                 `json:"max_tokens,omitempty"`
	Temperature  float64             `json:"temperature,omitempty"`
}

// AnalysisResponse represents the response from change analysis
type AnalysisResponse struct {
	Intents []models.HunkIntent `json:"intents"`
	Model   string              `json:"model"`
	Usage   TokenUsage          `json:"usage"`
}

// TokenUsage tracks token usage for billing/monitoring
type TokenUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// CommitMessageRequest represents a request to generate a commit message
type CommitMessageRequest struct {
	Group       models.ChangeGroup `json:"group"`
	Style       string             `json:"style,omitempty"` // conventional, angular, etc.
	MaxLength   int                `json:"max_length,omitempty"`
}

// CommitMessageResponse represents the response from commit message generation
type CommitMessageResponse struct {
	Message string     `json:"message"`
	Body    string     `json:"body,omitempty"`
	Model   string     `json:"model"`
	Usage   TokenUsage `json:"usage"`
}

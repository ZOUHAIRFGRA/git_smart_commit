package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/git-smart-commit/backend/internal/config"
	"github.com/git-smart-commit/backend/internal/models"
	"github.com/google/uuid"
)

const claudeAPIURL = "https://api.anthropic.com/v1/messages"

// ClaudeClient implements the AI client interface for Claude/Anthropic
type ClaudeClient struct {
	apiKey      string
	model       string
	maxTokens   int
	temperature float64
	timeout     time.Duration
	httpClient  *http.Client
}

// NewClaudeClient creates a new Claude AI client
func NewClaudeClient(cfg config.AIConfig) (*ClaudeClient, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("Anthropic API key is required")
	}

	return &ClaudeClient{
		apiKey:      cfg.APIKey,
		model:       cfg.Model,
		maxTokens:   cfg.MaxTokens,
		temperature: cfg.Temperature,
		timeout:     cfg.Timeout,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}, nil
}

// Provider returns the AI provider name
func (c *ClaudeClient) Provider() string {
	return "claude"
}

// Model returns the model being used
func (c *ClaudeClient) Model() string {
	return c.model
}

// Close closes any resources held by the client
func (c *ClaudeClient) Close() error {
	return nil
}

// AnalyzeChanges analyzes code changes and returns their intents
func (c *ClaudeClient) AnalyzeChanges(ctx context.Context, changes []models.FileChange) ([]models.HunkIntent, error) {
	// Format changes for the prompt
	changesText := formatChangesForPrompt(changes)
	userPrompt := fmt.Sprintf(analysisUserPrompt, changesText)

	response, err := c.sendMessage(ctx, analysisSystemPrompt, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("failed to analyze changes: %w", err)
	}

	// Parse response
	var intents []models.HunkIntent
	if err := json.Unmarshal([]byte(response), &intents); err != nil {
		return nil, fmt.Errorf("failed to parse analysis response: %w", err)
	}

	return intents, nil
}

// GenerateCommitMessage generates a commit message for a group of changes
func (c *ClaudeClient) GenerateCommitMessage(ctx context.Context, group models.ChangeGroup) (string, error) {
	// Format group for the prompt
	changesText := formatGroupForPrompt(group)
	userPrompt := fmt.Sprintf(commitMessageUserPrompt,
		group.Intent,
		group.Scope,
		strings.Join(group.Files, ", "),
		changesText,
	)

	response, err := c.sendMessage(ctx, commitMessageSystemPrompt, userPrompt)
	if err != nil {
		return "", fmt.Errorf("failed to generate commit message: %w", err)
	}

	// Parse response
	var result struct {
		Message string `json:"message"`
		Body    string `json:"body"`
	}
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		// If parsing fails, use the raw response as the message
		return strings.TrimSpace(response), nil
	}

	if result.Body != "" {
		return result.Message + "\n\n" + result.Body, nil
	}
	return result.Message, nil
}

// ClusterChanges clusters changes by semantic intent
func (c *ClaudeClient) ClusterChanges(ctx context.Context, intents []models.HunkIntent) ([]models.ChangeGroup, error) {
	// Format intents for the prompt
	intentsJSON, err := json.MarshalIndent(intents, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to format intents: %w", err)
	}

	userPrompt := fmt.Sprintf(clusteringUserPrompt, string(intentsJSON))

	response, err := c.sendMessage(ctx, clusteringSystemPrompt, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("failed to cluster changes: %w", err)
	}

	// Parse response
	var rawGroups []struct {
		ID         string   `json:"id"`
		Intent     string   `json:"intent"`
		Scope      string   `json:"scope"`
		Message    string   `json:"message"`
		Body       string   `json:"body"`
		HunkIDs    []string `json:"hunk_ids"`
		Files      []string `json:"files"`
		Confidence float64  `json:"confidence"`
		Order      int      `json:"order"`
	}

	if err := json.Unmarshal([]byte(response), &rawGroups); err != nil {
		return nil, fmt.Errorf("failed to parse clustering response: %w", err)
	}

	// Convert to models.ChangeGroup
	groups := make([]models.ChangeGroup, 0, len(rawGroups))
	for _, rg := range rawGroups {
		group := models.ChangeGroup{
			ID:         rg.ID,
			Intent:     models.Intent(rg.Intent),
			Scope:      rg.Scope,
			Message:    rg.Message,
			Body:       rg.Body,
			Files:      rg.Files,
			Confidence: rg.Confidence,
			Order:      rg.Order,
			CreatedAt:  time.Now(),
		}

		// Map hunk IDs to actual hunks (would need to be populated by caller)
		if group.ID == "" {
			group.ID = uuid.New().String()
		}

		groups = append(groups, group)
	}

	return groups, nil
}

func (c *ClaudeClient) sendMessage(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	reqBody := claudeRequest{
		Model:     c.model,
		MaxTokens: c.maxTokens,
		System:    systemPrompt,
		Messages: []claudeMessage{
			{
				Role:    "user",
				Content: userPrompt,
			},
		},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", claudeAPIURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var claudeResp claudeResponse
	if err := json.Unmarshal(body, &claudeResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if len(claudeResp.Content) == 0 {
		return "", fmt.Errorf("empty response from Claude")
	}

	return claudeResp.Content[0].Text, nil
}

// Claude API types
type claudeRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	System    string          `json:"system,omitempty"`
	Messages  []claudeMessage `json:"messages"`
}

type claudeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Role    string `json:"role"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model        string `json:"model"`
	StopReason   string `json:"stop_reason"`
	StopSequence string `json:"stop_sequence"`
	Usage        struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// Helper functions

func formatChangesForPrompt(changes []models.FileChange) string {
	var sb strings.Builder

	for _, change := range changes {
		sb.WriteString(fmt.Sprintf("\n--- File: %s (%s) ---\n", change.Path, change.Status))
		sb.WriteString(fmt.Sprintf("Language: %s\n", change.Language))

		for i, hunk := range change.Hunks {
			sb.WriteString(fmt.Sprintf("\nHunk %d (ID: %s):\n", i+1, hunk.ID))
			sb.WriteString(hunk.Content)
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

func formatGroupForPrompt(group models.ChangeGroup) string {
	var sb strings.Builder

	for _, hunk := range group.Hunks {
		sb.WriteString(fmt.Sprintf("File: %s\n", hunk.FilePath))
		sb.WriteString(hunk.Content)
		sb.WriteString("\n")
	}

	return sb.String()
}

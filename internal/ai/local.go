package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/git-smart-commit/backend/internal/config"
	"github.com/git-smart-commit/backend/internal/models"
	"github.com/google/uuid"
)

// LocalClient implements the AI client interface for local models (Ollama, LM Studio)
type LocalClient struct {
	baseURL     string
	model       string
	maxTokens   int
	temperature float64
	timeout     time.Duration
	httpClient  *http.Client
}

// NewLocalClient creates a new local AI client
func NewLocalClient(cfg config.AIConfig) (*LocalClient, error) {
	baseURL := os.Getenv("LOCAL_AI_URL")
	if baseURL == "" {
		baseURL = "http://localhost:11434" // Default Ollama URL
	}

	model := cfg.Model
	if model == "" || strings.HasPrefix(model, "claude") || strings.HasPrefix(model, "gpt") {
		model = "codellama" // Default local model
	}

	return &LocalClient{
		baseURL:     baseURL,
		model:       model,
		maxTokens:   cfg.MaxTokens,
		temperature: cfg.Temperature,
		timeout:     cfg.Timeout,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}, nil
}

// Provider returns the AI provider name
func (c *LocalClient) Provider() string {
	return "local"
}

// Model returns the model being used
func (c *LocalClient) Model() string {
	return c.model
}

// Close closes any resources held by the client
func (c *LocalClient) Close() error {
	return nil
}

// AnalyzeChanges analyzes code changes and returns their intents
func (c *LocalClient) AnalyzeChanges(ctx context.Context, changes []models.FileChange) ([]models.HunkIntent, error) {
	changesText := formatChangesForPrompt(changes)
	prompt := analysisSystemPrompt + "\n\n" + fmt.Sprintf(analysisUserPrompt, changesText)

	response, err := c.sendMessage(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to analyze changes: %w", err)
	}

	// Extract JSON from response
	jsonStr := extractJSON(response)

	var intents []models.HunkIntent
	if err := json.Unmarshal([]byte(jsonStr), &intents); err != nil {
		return nil, fmt.Errorf("failed to parse analysis response: %w", err)
	}

	return intents, nil
}

// GenerateCommitMessage generates a commit message for a group of changes
func (c *LocalClient) GenerateCommitMessage(ctx context.Context, group models.ChangeGroup) (string, error) {
	changesText := formatGroupForPrompt(group)
	prompt := commitMessageSystemPrompt + "\n\n" + fmt.Sprintf(commitMessageUserPrompt,
		group.Intent,
		group.Scope,
		strings.Join(group.Files, ", "),
		changesText,
	)

	response, err := c.sendMessage(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("failed to generate commit message: %w", err)
	}

	// Try to extract JSON
	jsonStr := extractJSON(response)

	var result struct {
		Message string `json:"message"`
		Body    string `json:"body"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return strings.TrimSpace(response), nil
	}

	if result.Body != "" {
		return result.Message + "\n\n" + result.Body, nil
	}
	return result.Message, nil
}

// ClusterChanges clusters changes by semantic intent
func (c *LocalClient) ClusterChanges(ctx context.Context, intents []models.HunkIntent) ([]models.ChangeGroup, error) {
	intentsJSON, err := json.MarshalIndent(intents, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to format intents: %w", err)
	}

	prompt := clusteringSystemPrompt + "\n\n" + fmt.Sprintf(clusteringUserPrompt, string(intentsJSON))

	response, err := c.sendMessage(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to cluster changes: %w", err)
	}

	jsonStr := extractJSON(response)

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

	if err := json.Unmarshal([]byte(jsonStr), &rawGroups); err != nil {
		return nil, fmt.Errorf("failed to parse clustering response: %w", err)
	}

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

		if group.ID == "" {
			group.ID = uuid.New().String()
		}

		groups = append(groups, group)
	}

	return groups, nil
}

func (c *LocalClient) sendMessage(ctx context.Context, prompt string) (string, error) {
	// Try Ollama API format first
	reqBody := ollamaRequest{
		Model:  c.model,
		Prompt: prompt,
		Stream: false,
		Options: ollamaOptions{
			Temperature: c.temperature,
			NumPredict:  c.maxTokens,
		},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/generate", bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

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

	var ollamaResp ollamaResponse
	if err := json.Unmarshal(body, &ollamaResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	return ollamaResp.Response, nil
}

// Ollama API types
type ollamaRequest struct {
	Model   string        `json:"model"`
	Prompt  string        `json:"prompt"`
	Stream  bool          `json:"stream"`
	Options ollamaOptions `json:"options,omitempty"`
}

type ollamaOptions struct {
	Temperature float64 `json:"temperature,omitempty"`
	NumPredict  int     `json:"num_predict,omitempty"`
}

type ollamaResponse struct {
	Model     string `json:"model"`
	Response  string `json:"response"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"created_at"`
}

// extractJSON extracts JSON from a response that may contain other text
func extractJSON(response string) string {
	// Find the start of JSON array or object
	start := -1
	end := -1

	for i, c := range response {
		if c == '[' || c == '{' {
			start = i
			break
		}
	}

	if start == -1 {
		return response
	}

	// Find matching end bracket
	depth := 0
	isArray := response[start] == '['
	for i := start; i < len(response); i++ {
		c := response[i]
		if isArray {
			if c == '[' {
				depth++
			} else if c == ']' {
				depth--
				if depth == 0 {
					end = i + 1
					break
				}
			}
		} else {
			if c == '{' {
				depth++
			} else if c == '}' {
				depth--
				if depth == 0 {
					end = i + 1
					break
				}
			}
		}
	}

	if end == -1 {
		return response[start:]
	}

	return response[start:end]
}

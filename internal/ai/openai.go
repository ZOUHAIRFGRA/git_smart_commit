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

const openaiAPIURL = "https://api.openai.com/v1/chat/completions"

// OpenAIClient implements the AI client interface for OpenAI
type OpenAIClient struct {
	apiKey      string
	model       string
	maxTokens   int
	temperature float64
	timeout     time.Duration
	httpClient  *http.Client
}

// NewOpenAIClient creates a new OpenAI client
func NewOpenAIClient(cfg config.AIConfig) (*OpenAIClient, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("OpenAI API key is required")
	}

	model := cfg.Model
	if model == "" || strings.HasPrefix(model, "claude") {
		model = "gpt-4-turbo-preview" // Default OpenAI model
	}

	return &OpenAIClient{
		apiKey:      cfg.APIKey,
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
func (c *OpenAIClient) Provider() string {
	return "openai"
}

// Model returns the model being used
func (c *OpenAIClient) Model() string {
	return c.model
}

// Close closes any resources held by the client
func (c *OpenAIClient) Close() error {
	return nil
}

// AnalyzeChanges analyzes code changes and returns their intents
func (c *OpenAIClient) AnalyzeChanges(ctx context.Context, changes []models.FileChange) ([]models.HunkIntent, error) {
	changesText := formatChangesForPrompt(changes)
	userPrompt := fmt.Sprintf(analysisUserPrompt, changesText)

	response, err := c.sendMessage(ctx, analysisSystemPrompt, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("failed to analyze changes: %w", err)
	}

	var intents []models.HunkIntent
	if err := json.Unmarshal([]byte(response), &intents); err != nil {
		return nil, fmt.Errorf("failed to parse analysis response: %w", err)
	}

	return intents, nil
}

// GenerateCommitMessage generates a commit message for a group of changes
func (c *OpenAIClient) GenerateCommitMessage(ctx context.Context, group models.ChangeGroup) (string, error) {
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

	var result struct {
		Message string `json:"message"`
		Body    string `json:"body"`
	}
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		return strings.TrimSpace(response), nil
	}

	if result.Body != "" {
		return result.Message + "\n\n" + result.Body, nil
	}
	return result.Message, nil
}

// ClusterChanges clusters changes by semantic intent
func (c *OpenAIClient) ClusterChanges(ctx context.Context, intents []models.HunkIntent) ([]models.ChangeGroup, error) {
	intentsJSON, err := json.MarshalIndent(intents, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to format intents: %w", err)
	}

	userPrompt := fmt.Sprintf(clusteringUserPrompt, string(intentsJSON))

	response, err := c.sendMessage(ctx, clusteringSystemPrompt, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("failed to cluster changes: %w", err)
	}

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

func (c *OpenAIClient) sendMessage(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	reqBody := openaiRequest{
		Model: c.model,
		Messages: []openaiMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens:   c.maxTokens,
		Temperature: c.temperature,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", openaiAPIURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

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

	var openaiResp openaiResponse
	if err := json.Unmarshal(body, &openaiResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if len(openaiResp.Choices) == 0 {
		return "", fmt.Errorf("empty response from OpenAI")
	}

	return openaiResp.Choices[0].Message.Content, nil
}

// OpenAI API types
type openaiRequest struct {
	Model       string          `json:"model"`
	Messages    []openaiMessage `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature,omitempty"`
}

type openaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openaiResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

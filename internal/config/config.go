package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all configuration for the application
type Config struct {
	Server    ServerConfig    `json:"server"`
	AI        AIConfig        `json:"ai"`
	Git       GitConfig       `json:"git"`
	Clustering ClusteringConfig `json:"clustering"`
	Cache     CacheConfig     `json:"cache"`
	Logging   LoggingConfig   `json:"logging"`
}

// ServerConfig holds HTTP server configuration
type ServerConfig struct {
	Host            string        `json:"host"`
	Port            int           `json:"port"`
	ReadTimeout     time.Duration `json:"read_timeout"`
	WriteTimeout    time.Duration `json:"write_timeout"`
	ShutdownTimeout time.Duration `json:"shutdown_timeout"`
	CORSOrigins     []string      `json:"cors_origins"`
}

// AIConfig holds AI provider configuration
type AIConfig struct {
	Provider       string  `json:"provider"` // claude, openai, local
	Model          string  `json:"model"`
	APIKey         string  `json:"-"` // Don't serialize
	MaxTokens      int     `json:"max_tokens"`
	Temperature    float64 `json:"temperature"`
	Timeout        time.Duration `json:"timeout"`
	RetryAttempts  int     `json:"retry_attempts"`
	RetryDelay     time.Duration `json:"retry_delay"`
}

// GitConfig holds git-related configuration
type GitConfig struct {
	DefaultBranch string `json:"default_branch"`
	MaxFileSize   int64  `json:"max_file_size"`
	MaxFiles      int    `json:"max_files"`
	IgnorePatterns []string `json:"ignore_patterns"`
}

// ClusteringConfig holds clustering behavior configuration
type ClusteringConfig struct {
	MaxCommits           int  `json:"max_commits"`
	MinCommits           int  `json:"min_commits"`
	GroupTestsSeparately bool `json:"group_tests_separately"`
	GroupConfigSeparately bool `json:"group_config_separately"`
	MaxSubjectLength     int  `json:"max_subject_length"`
}

// CacheConfig holds cache configuration
type CacheConfig struct {
	Enabled bool          `json:"enabled"`
	TTL     time.Duration `json:"ttl"`
	MaxSize int           `json:"max_size"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level  string `json:"level"` // debug, info, warn, error
	Format string `json:"format"` // json, text
}

// Address returns the server address
func (s ServerConfig) Address() string {
	return fmt.Sprintf("%s:%d", s.Host, s.Port)
}

// Load loads configuration from environment variables with defaults
func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Host:            getEnv("SERVER_HOST", "0.0.0.0"),
			Port:            getEnvInt("SERVER_PORT", 8080),
			ReadTimeout:     getEnvDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:    getEnvDuration("SERVER_WRITE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: getEnvDuration("SERVER_SHUTDOWN_TIMEOUT", 10*time.Second),
			CORSOrigins:     getEnvSlice("CORS_ORIGINS", []string{"*"}),
		},
		AI: AIConfig{
			Provider:      getEnv("AI_PROVIDER", "local"),
			Model:         getEnv("AI_MODEL", "qwen2.5-coder:7b"),
			APIKey:        getEnv("AI_API_KEY", ""),
			MaxTokens:     getEnvInt("AI_MAX_TOKENS", 4096),
			Temperature:   getEnvFloat("AI_TEMPERATURE", 0.3),
			Timeout:       getEnvDuration("AI_TIMEOUT", 60*time.Second),
			RetryAttempts: getEnvInt("AI_RETRY_ATTEMPTS", 3),
			RetryDelay:    getEnvDuration("AI_RETRY_DELAY", 1*time.Second),
		},
		Git: GitConfig{
			DefaultBranch:  getEnv("GIT_DEFAULT_BRANCH", "main"),
			MaxFileSize:    getEnvInt64("GIT_MAX_FILE_SIZE", 1024*1024), // 1MB
			MaxFiles:       getEnvInt("GIT_MAX_FILES", 100),
			IgnorePatterns: getEnvSlice("GIT_IGNORE_PATTERNS", defaultIgnorePatterns()),
		},
		Clustering: ClusteringConfig{
			MaxCommits:           getEnvInt("CLUSTERING_MAX_COMMITS", 10),
			MinCommits:           getEnvInt("CLUSTERING_MIN_COMMITS", 1),
			GroupTestsSeparately: getEnvBool("CLUSTERING_GROUP_TESTS", true),
			GroupConfigSeparately: getEnvBool("CLUSTERING_GROUP_CONFIG", true),
			MaxSubjectLength:     getEnvInt("CLUSTERING_MAX_SUBJECT_LENGTH", 72),
		},
		Cache: CacheConfig{
			Enabled: getEnvBool("CACHE_ENABLED", true),
			TTL:     getEnvDuration("CACHE_TTL", time.Hour),
			MaxSize: getEnvInt("CACHE_MAX_SIZE", 1000),
		},
		Logging: LoggingConfig{
			Level:  getEnv("LOG_LEVEL", "info"),
			Format: getEnv("LOG_FORMAT", "json"),
		},
	}

	// Validate required configuration
	// Only require API key for cloud providers (not local)
	if cfg.AI.Provider == "claude" || cfg.AI.Provider == "anthropic" || cfg.AI.Provider == "openai" {
		if cfg.AI.APIKey == "" {
			// Check provider-specific env vars
			switch cfg.AI.Provider {
			case "claude", "anthropic":
				cfg.AI.APIKey = getEnv("ANTHROPIC_API_KEY", "")
			case "openai":
				cfg.AI.APIKey = getEnv("OPENAI_API_KEY", "")
			}
			if cfg.AI.APIKey == "" {
				return nil, fmt.Errorf("API key required for provider %s. Set %s environment variable or use AI_PROVIDER=local for Ollama", cfg.AI.Provider, getAPIKeyEnvName(cfg.AI.Provider))
			}
		}
	}

	return cfg, nil
}

func defaultIgnorePatterns() []string {
	return []string{
		"*.lock",
		"package-lock.json",
		"yarn.lock",
		"go.sum",
		"dist/",
		"build/",
		"node_modules/",
		".next/",
		"vendor/",
		"*.min.js",
		"*.min.css",
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.ParseInt(value, 10, 64); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvFloat(key string, defaultValue float64) float64 {
	if value := os.Getenv(key); value != "" {
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			return f
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if b, err := strconv.ParseBool(value); err == nil {
			return b
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if d, err := time.ParseDuration(value); err == nil {
			return d
		}
	}
	return defaultValue
}

func getEnvSlice(key string, defaultValue []string) []string {
	if value := os.Getenv(key); value != "" {
		return strings.Split(value, ",")
	}
	return defaultValue
}

func getAPIKeyEnvName(provider string) string {
	switch provider {
	case "claude", "anthropic":
		return "ANTHROPIC_API_KEY"
	case "openai":
		return "OPENAI_API_KEY"
	default:
		return "AI_API_KEY"
	}
}

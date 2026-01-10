# Git Smart Commit - Backend

A high-performance Go backend for the Git Smart Commit CLI tool. This service analyzes git changes, uses AI to cluster them by semantic intent, and helps create well-structured commits.

## Features

- **Git Analysis**: Parse and analyze git diffs, both staged and unstaged changes
- **AI-Powered Clustering**: Use Claude, OpenAI, or local models to intelligently group changes
- **Multiple AI Providers**: Support for Anthropic Claude, OpenAI GPT, and local models (Ollama)
- **Heuristic Pre-grouping**: Smart rules for common patterns (tests, configs, docs)
- **REST API**: Clean HTTP API for integration with CLI and other tools
- **Caching**: Built-in caching to reduce API costs
- **Cross-platform**: Single binary distribution for Linux, macOS, and Windows

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     REST API Server                          │
│                  (Handlers + Middleware)                     │
└─────────────────────────────────────────────────────────────┘
                          │
        ┌─────────────────┼─────────────────┐
        │                 │                 │
        ▼                 ▼                 ▼
┌───────────────┐ ┌───────────────┐ ┌───────────────┐
│ Git Analysis  │ │  Clustering   │ │ AI Providers  │
│    Layer      │ │    Engine     │ │   (Claude,    │
│  (go-git)     │ │               │ │  OpenAI, etc) │
└───────────────┘ └───────────────┘ └───────────────┘
```

## Quick Start

### Prerequisites

- Go 1.21 or later
- Git
- An API key for Claude (Anthropic) or OpenAI

### Installation

```bash
# Clone the repository
git clone https://github.com/git-smart-commit/backend.git
cd backend

# Install dependencies
go mod download

# Build
make build

# Or build for all platforms
make build-all
```

### Configuration

Copy the example environment file and configure your settings:

```bash
cp .env.example .env
```

Edit `.env` with your settings:

```env
# Required: Set your AI provider and API key
AI_PROVIDER=claude
ANTHROPIC_API_KEY=your-api-key-here

# Server configuration
SERVER_PORT=8080
```

### Running

```bash
# Run the server
make run

# Or run in development mode with hot reload
make dev

# Or use Docker
make docker-build
make docker-run
```

## API Endpoints

### Health Check

```
GET /health
GET /ready
```

### Analysis

```
POST /api/v1/analyze
Content-Type: application/json

{
  "repo_path": "/path/to/repo",
  "include_staged": true,
  "ignore_paths": ["*.lock"],
  "max_files": 50
}
```

### Clustering

```
POST /api/v1/cluster
Content-Type: application/json

{
  "repo_path": "/path/to/repo",
  "max_commits": 10,
  "use_cache": true
}
```

### Commit

```
POST /api/v1/commit
Content-Type: application/json

{
  "repo_path": "/path/to/repo",
  "groups": [...],
  "dry_run": false
}
```

### Preview

```
POST /api/v1/commit/preview
Content-Type: application/json

{
  "groups": [...]
}
```

## Project Structure

```
git-smart-commit-backend/
├── cmd/
│   └── server/
│       └── main.go           # Application entry point
├── internal/
│   ├── api/
│   │   ├── handlers/         # HTTP handlers
│   │   ├── middleware/       # HTTP middleware
│   │   └── server.go         # Server setup
│   ├── ai/
│   │   ├── client.go         # AI client interface
│   │   ├── claude.go         # Claude implementation
│   │   ├── openai.go         # OpenAI implementation
│   │   ├── local.go          # Local model support
│   │   └── prompts.go        # AI prompts
│   ├── clustering/
│   │   ├── engine.go         # Clustering logic
│   │   └── cache.go          # Result caching
│   ├── config/
│   │   └── config.go         # Configuration management
│   ├── git/
│   │   ├── parser.go         # Git diff parsing
│   │   ├── executor.go       # Git command execution
│   │   └── utils.go          # Git utilities
│   └── models/
│       ├── api.go            # API models
│       ├── change_group.go   # Change group model
│       ├── file_change.go    # File change model
│       ├── hunk.go           # Hunk model
│       └── intent.go         # Intent types
├── pkg/
│   └── logger/
│       └── logger.go         # Structured logging
├── Dockerfile
├── Makefile
├── go.mod
├── go.sum
└── README.md
```

## Development

### Running Tests

```bash
make test

# With coverage
make test-coverage
```

### Linting

```bash
make lint
```

### Formatting

```bash
make fmt
```

### Building

```bash
# Build for current platform
make build

# Build for all platforms
make build-all
```

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SERVER_HOST` | `0.0.0.0` | Server host |
| `SERVER_PORT` | `8080` | Server port |
| `AI_PROVIDER` | `claude` | AI provider (claude, openai, local) |
| `AI_MODEL` | `claude-sonnet-4-20250514` | AI model to use |
| `ANTHROPIC_API_KEY` | - | Anthropic API key |
| `OPENAI_API_KEY` | - | OpenAI API key |
| `CACHE_ENABLED` | `true` | Enable response caching |
| `CACHE_TTL` | `1h` | Cache time-to-live |
| `LOG_LEVEL` | `info` | Log level (debug, info, warn, error) |

## Docker

Build and run with Docker:

```bash
# Build image
docker build -t git-smart-commit-backend .

# Run container
docker run -p 8080:8080 \
  -e ANTHROPIC_API_KEY=your-key \
  git-smart-commit-backend
```

## License

MIT License - see LICENSE file for details.

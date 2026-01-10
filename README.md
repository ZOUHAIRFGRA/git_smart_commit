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
- **[Ollama](https://ollama.com)** (recommended for local AI - no API key needed)
  
  OR
  
- An API key for [Claude (Anthropic)](https://console.anthropic.com/) or [OpenAI](https://platform.openai.com/) (optional)

### Installation

#### Option 1: Local AI (Recommended - Zero Configuration)

```bash
# 1. Install Ollama
curl -fsSL https://ollama.com/install.sh | sh
# Or on macOS: brew install ollama
# Or on Windows: Download from https://ollama.com/download

# 2. Pull the model
ollama pull qwen2.5-coder:7b

# 3. Clone and run
git clone https://github.com/git-smart-commit/backend.git
cd backend
go mod download
make run
```

✅ **That's it!** No API keys, no cloud calls, 100% private.

#### Option 2: Cloud AI (Higher Quality, Requires API Key)

```bash
# Clone the repository
git clone https://github.com/git-smart-commit/backend.git
cd backend

# Install dependencies
go mod download

# Configure your API key (see Configuration section below)

# Build
make build

# Or build for all platforms
make build-all
```

### Configuration

The server works out-of-the-box with local AI. To customize or use cloud providers:

```bash
cp .env.example .env
```

Edit `.env` based on your preferred mode:

#### 🥇 Mode 1: Local AI (Default)

```env
# Zero configuration needed - just install Ollama
AI_PROVIDER=local
AI_MODEL=qwen2.5-coder:7b
LOCAL_AI_URL=http://localhost:11434
```

#### 🥈 Mode 2: Bring Your Own API Key

```env
# For Claude
AI_PROVIDER=claude
AI_MODEL=claude-sonnet-4-20250514
ANTHROPIC_API_KEY=your-api-key-here

# Or for OpenAI
AI_PROVIDER=openai
AI_MODEL=gpt-4
OPENAI_API_KEY=your-api-key-here
```

**Important:** When using your own API key, requests go **directly from this server to the AI provider**. We never proxy or see your key.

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
| `AI_PROVIDER` | `local` | AI provider: `local` (Ollama), `claude`, `openai` |
| `AI_MODEL` | `qwen2.5-coder:7b` | Model name (depends on provider) |
| `LOCAL_AI_URL` | `http://localhost:11434` | Ollama API URL (local mode only) |
| `ANTHROPIC_API_KEY` | - | Anthropic API key (required for `claude` provider) |
| `OPENAI_API_KEY` | - | OpenAI API key (required for `openai` provider) |
| `CACHE_ENABLED` | `true` | Enable response caching |
| `CACHE_TTL` | `1h` | Cache time-to-live |
| `LOG_LEVEL` | `info` | Log level (debug, info, warn, error) |

## Privacy & Trust

### Local Mode (Default)
- ✅ **100% private** - All processing happens on your machine
- ✅ **No network calls** - Code never leaves your computer
- ✅ **Zero cost** - No API fees
- ✅ **Offline capable** - Works without internet

### BYOK Mode (Bring Your Own Key)
- ✅ **Direct communication** - Requests go from this server → AI provider
- ✅ **We never see your key** - Stored locally in your environment
- ✅ **You control costs** - Your API account, your budget
- ⚠️ **Code sent to AI provider** - Understand their terms of service

### What Data Gets Processed?

When analyzing commits, we send:
- ✅ Git diffs (code changes only)
- ✅ File paths
- ❌ **Never:** Full repo, commit history, `.git` folder, untracked files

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

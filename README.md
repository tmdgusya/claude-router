# Claude Router

[![Go Version](https://img.shields.io/badge/go-1.25-blue)](https://golang.org)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

> Intelligent LLM request router with weighted provider selection, tier-based routing, and concurrency limiting.

Claude Router is an HTTP proxy that sits between Claude Code and multiple AI providers (Anthropic, GLM, Kimi). It routes `/v1/messages` requests based on task type and model tier (haiku/sonnet/opus), with intelligent fallback support and token usage tracking.

## ✨ Features

- **Multi-Provider Support**: Route requests to Anthropic, GLM (Z.ai), or Kimi based on configuration
- **Tier-Based Routing**: Automatically categorize models into haiku/sonnet/opus tiers
- **Weighted Selection**: Distribute traffic across providers with configurable weights
- **Task Types**: Different routing strategies for different workflows (planning, execution, research)
- **Concurrency Limiting**: Prevent overwhelming providers with per-provider limits
- **Hot Config Reload**: Change configuration without restarting the server
- **Token Tracking**: Monitor usage and costs per provider/tier
- **Token Usage Dashboard**: Built-in web dashboard with real-time charts (React + shadcn/ui)
- **Fallback Support**: Automatic retry on failures
- **CLI Tool**: `cr` command for easy task switching and stats

## 📦 Installation

### Prerequisites

- Go 1.25.0 or later
- API keys for providers you want to use

### Build from Source

```bash
git clone https://github.com/roach/claude-router
cd claude-router
make build
```

This creates two binaries:
- `bin/claude-router` - The proxy server
- `bin/cr` - CLI tool for controlling the router

### Configuration

Copy the example config and edit it:

```bash
cp config.example.yaml config.yaml
```

Set your API keys via environment variables:

```bash
export ANTHROPIC_API_KEY="your-anthropic-key"
export GT_GLM_AUTH_TOKEN="your-glm-token"
export GT_KIMI_AUTH_TOKEN="your-kimi-token"
```

## 🚀 Usage

### Method 1: Using the CLI (Recommended)

The `cr` command automatically manages the router lifecycle:

```bash
# Start router and launch Claude Code
cr

# Check status
cr status

# Switch task types
cr set planning
cr set execution-medium
cr set research

# Reload config without restart
cr reload

# View token usage stats
cr stats
cr stats reset
```

### Method 2: Manual Control

```bash
# Terminal 1: Start the router
make run

# Terminal 2: Launch Claude Code with router
ANTHROPIC_BASE_URL=http://127.0.0.1:8080 claude
```

### Task Type Switching

Use the Control API or CLI to switch task types:

```bash
# Via CLI
cr set planning

# Via API
curl -X PUT http://localhost:8080/api/task-type \
  -H "Content-Type: application/json" \
  -d '{"task_type": "execution-hard"}'
```

## ⚙️ Configuration

The config file uses YAML format with the following structure:

```yaml
server:
  port: 8080
  host: "127.0.0.1"

current_task: default

providers:
  claude:
    base_url: ""
    auth_token_env: "ANTHROPIC_API_KEY"
    timeout_ms: 180000
    max_concurrent: 10
  glm:
    base_url: "https://api.z.ai/api/anthropic"
    auth_token_env: "GT_GLM_AUTH_TOKEN"
    timeout_ms: 300000
    max_concurrent: 20
  kimi:
    base_url: "https://api.kimi.com/coding/"
    auth_token_env: "GT_KIMI_AUTH_TOKEN"
    timeout_ms: 120000
    max_concurrent: 10

# Model name patterns for tier detection
tier_patterns:
  haiku: ["haiku", "glm-4.7-flash"]
  sonnet: ["sonnet", "glm-5", "kimi-k2.5"]
  opus: ["opus"]

# Routing rules per task type
task_types:
  planning:
    opus:
      - provider: claude
        weight: 100
  
  execution-medium:
    sonnet:
      - provider: kimi
        weight: 50
        model: "kimi-k2.5"
      - provider: glm
        weight: 50
        model: "glm-5"

fallback:
  enabled: true
  max_retries: 2

logging:
  level: "info"
  file: "logs/router.log"
  token_stats_db: "logs/stats.db"
```

### Task Types Explained

The configuration includes optimized task types for different workflows:

| Task Type | Use Case | Routing Strategy |
|-----------|----------|------------------|
| `planning` | High-quality architecture/design | Opus only (best quality) |
| `execution-hard` | Complex implementation | Opus only |
| `execution-medium` | Moderate difficulty | Kimi + GLM parallel |
| `execution-easy` | Simple tasks | Kimi only (fast, cheap) |
| `research` | Information gathering | Mixed distribution |
| `coding` | General coding | Claude + GLM mix |
| `default` | Fallback | Claude preferred |

### Provider Selection by Model Tier

When you request a specific tier, the router intelligently selects providers:

- **haiku** → GLM-4.7-flash (fast, cheap)
- **sonnet** → Kimi K2.5 or GLM-5 (balanced)
- **opus** → Claude Opus (highest quality)

## 🔧 Advanced Features

### Hot Config Reload

The router watches `config.yaml` for changes and reloads automatically:

```bash
# Edit config.yaml, then either:
cr reload           # Via CLI
# or just wait - auto-reload is active
```

### Concurrency Limiting

Each provider has its own concurrency limit:

```yaml
providers:
  glm:
    max_concurrent: 20    # GLM-4.7-flash: generous
  glm-premium:
    max_concurrent: 3     # GLM-5: limited (expensive)
```

### Token Usage Tracking

View usage statistics:

```bash
cr stats
```

Output format:
```json
{
  "claude": {
    "opus": { "input": 15000, "output": 5000, "requests": 10 },
    "sonnet": { "input": 8000, "output": 3000, "requests": 15 }
  },
  "kimi": {
    "sonnet": { "input": 12000, "output": 4000, "requests": 20 }
  }
}
```

### Control API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/health` | GET | Health check |
| `/api/status` | GET | Current task type and provider status |
| `/api/task-type` | PUT | Change task type |
| `/api/stats` | GET | Token usage statistics |
| `/api/stats/reset` | POST | Reset statistics |
| `/api/reload` | POST | Force config reload |

## 📊 Token Usage Dashboard

The router includes a built-in web dashboard for visualizing token usage in real-time. The dashboard is embedded into the Go binary — no separate frontend server needed.

### Accessing the Dashboard

Once the router is running, open your browser:

```
http://127.0.0.1:8080/dashboard
```

### What You'll See

| Component | Description |
|-----------|-------------|
| **Summary Cards** | Total input/output tokens, request count, active providers |
| **Usage Over Time** | Line chart of token consumption (1h / 24h / 7d) |
| **Provider Distribution** | Pie chart showing traffic split across providers |
| **Tier Distribution** | Pie chart of haiku / sonnet / opus usage |
| **Model Bar Chart** | Token usage breakdown per requested model |
| **Request Table** | Recent requests with provider, model, tier, and token counts |

The dashboard auto-refreshes every 30 seconds and shows a connection status indicator.

### Dashboard API Endpoints

These endpoints power the dashboard and can be used independently:

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/dashboard/summary` | GET | Aggregated stats by provider, model, and tier |
| `/api/dashboard/timeseries?range=1h` | GET | Time-bucketed token usage (`1h`, `24h`, `7d`) |
| `/api/dashboard/requests?limit=50` | GET | Recent request records |

### Frontend Development

For frontend development with hot-reload:

```bash
# Terminal 1: Start the Go router
make run

# Terminal 2: Start Vite dev server (proxies API to :8080)
cd web && bun run dev
```

The Vite dev server runs on `http://localhost:5173` and proxies `/api` requests to the Go server.

### Build

The frontend is built with React, TypeScript, Tailwind CSS, shadcn/ui, and Recharts. During `make build`, the frontend is compiled and embedded into the Go binary:

```bash
make build    # Builds web/dist → embeds into bin/claude-router
```

### Tech Stack

| Layer | Technology |
|-------|-----------|
| UI Framework | React 19 + TypeScript |
| Styling | Tailwind CSS + shadcn/ui |
| Charts | Recharts |
| Data Storage | SQLite (WAL mode, async writes) |
| Embedding | Go `embed` package |

## 🏗️ Architecture

```
┌─────────────┐      ┌──────────────┐      ┌─────────────────┐
│ Claude Code │──────▶ Claude Router│──────▶ Anthropic (Opus)│
└─────────────┘      └──────────────┘      └─────────────────┘
                            │
                            ├──────────────────▶ GLM (Flash/5)
                            │
                            └──────────────────▶ Kimi (K2.5)
```

### Key Components

| Component | Purpose |
|-----------|---------|
| `internal/proxy` | HTTP proxy handlers with routing logic |
| `internal/router` | Tier detection, weighted selection, limiting |
| `internal/config` | YAML config loading with hot-reload |
| `internal/control` | Control API + Dashboard API endpoints |
| `internal/storage` | SQLite-backed token usage storage |
| `internal/logging` | Token usage tracking |
| `web/` | React + shadcn/ui dashboard frontend |
| `cmd/cr` | CLI tool for task switching |

## 🧪 Testing

```bash
# Run unit tests
make test

# Run end-to-end tests
./scripts/e2e-test.sh
```

## 🤝 Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## 📝 License

This project is licensed under the MIT License.

## 🙏 Acknowledgments

- Inspired by the need to intelligently route LLM requests across providers
- Built for the Claude Code ecosystem
- Thanks to the Go community for excellent standard library tools

---

**Note**: This is not an official Anthropic product. Use at your own risk.

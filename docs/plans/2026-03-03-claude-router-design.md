# Claude Router Design

> Approved: 2026-03-03

## Problem

Claude Code supports alternative LLM backends via `ANTHROPIC_BASE_URL`, but switching is all-or-nothing per session. There is no way to distribute requests across multiple providers with weighted routing, per-task-type configuration, or automatic fallback.

## Solution

A local Go HTTP proxy (`claude-router`) that sits between Claude Code and LLM providers. It routes each `/v1/messages` request to a provider selected by **weighted random distribution**, configured per **task type** and **model tier**.

## Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Routing strategy | Weighted distribution | Flexible token budget management across providers |
| Routing granularity | Task type x Model tier | Two-axis control: task context + model capability level |
| Task type detection | Config file (manual switch) | Predictable, no inference errors |
| Tech stack | Go | High-performance HTTP proxy, single binary, minimal memory |
| Fallback | Auto-failover before SSE starts | Resilience without stream corruption |
| Monitoring | File-based logging + token counters | Sufficient for local use without infrastructure |
| Deployment | localhost | Same machine as Claude Code, minimal latency |

## Architecture

```
Claude Code → Router (localhost:8080) → [Claude | GLM | Kimi]
                 ↑
          config.yaml (task type x model tier x weights)
          cr CLI (task type switch, stats)
```

### Components

| Component | Responsibility |
|-----------|---------------|
| Config Manager | YAML load, validation, hot-reload (fsnotify) |
| Tier Detector | Extract haiku/sonnet/opus tier from request model field |
| Weighted Selector | Pick provider from (task_type, tier) weight table |
| Concurrency Limiter | Per-provider semaphore enforcing max concurrent requests |
| Fallback Handler | Retry next provider on 5xx/timeout/connection-refused/concurrency-full |
| Proxy Handler | Forward request to provider, stream SSE response back |
| Logger | Structured logging, per-provider token usage counters |
| Control API | REST endpoints for task-type switch, stats, reload |

## Configuration

```yaml
server:
  port: 8080
  host: "127.0.0.1"

current_task: research

providers:
  claude:
    base_url: ""
    auth_token: ""              # Direct token value (priority 1)
    auth_token_env: ""          # Env var name fallback (priority 2)
    timeout_ms: 120000
  glm:
    base_url: "https://api.z.ai/api/anthropic"
    auth_token: ""              # Set here or use env var below
    auth_token_env: "GT_GLM_AUTH_TOKEN"
    timeout_ms: 300000
    max_concurrent: 5           # Max simultaneous requests (0 = unlimited)
    headers:
      anthropic-version: "2023-06-01"
  kimi:
    base_url: "https://api.kimi.com/coding/"
    auth_token: ""              # Set here or use env var below
    auth_token_env: "GT_KIMI_AUTH_TOKEN"
    timeout_ms: 120000
    max_concurrent: 10          # Max simultaneous requests (0 = unlimited)

tier_patterns:
  haiku:  ["haiku", "glm-4.7-flash"]
  sonnet: ["sonnet", "glm-5", "kimi-k2.5"]
  opus:   ["opus"]

task_types:
  research:
    haiku:
      - provider: glm
        weight: 80
        model: "glm-4.7-flash"
      - provider: kimi
        weight: 20
        model: "kimi-k2.5"
    sonnet:
      - provider: kimi
        weight: 60
        model: "kimi-k2.5"
      - provider: glm
        weight: 30
        model: "glm-5"
      - provider: claude
        weight: 10
    opus:
      - provider: claude
        weight: 80
      - provider: glm
        weight: 20
        model: "glm-5"
  coding:
    haiku:
      - provider: glm
        weight: 100
        model: "glm-4.7-flash"
    sonnet:
      - provider: claude
        weight: 60
      - provider: glm
        weight: 40
        model: "glm-5"
    opus:
      - provider: claude
        weight: 100
  default:
    haiku:
      - provider: glm
        weight: 100
        model: "glm-4.7-flash"
    sonnet:
      - provider: claude
        weight: 100
    opus:
      - provider: claude
        weight: 100

fallback:
  enabled: true
  max_retries: 2

logging:
  level: "info"
  file: "logs/router.log"
  token_stats_file: "logs/tokens.json"
```

## Request Flow

### Happy Path

1. Claude Code sends `POST /v1/messages` to `localhost:8080`
2. Router parses request body, extracts `model` field
3. Tier Detector maps model name to tier (haiku/sonnet/opus)
4. Weighted Selector picks provider from `task_types[current_task][tier]`
5. Router rewrites: model field (if config specifies), auth header, base URL
6. Router forwards request to selected provider
7. SSE stream is passed through byte-level to Claude Code
8. On `message_delta` event, token usage is extracted and logged

### Concurrency Check

Before forwarding, router checks if the selected provider has capacity:
1. Each provider has a semaphore (buffered channel) sized to `max_concurrent`
2. `TryAcquire()` — non-blocking check. If full, provider is excluded and next one is selected
3. On response completion (or error), semaphore slot is released
4. `max_concurrent: 0` means unlimited (no semaphore)

### Fallback Path

Fallback triggers when:
- Provider returns 5xx, times out, or connection refused
- Provider's concurrency limit is full (treated same as unavailable)

1. Fallback Handler selects next provider by weight (excluding failed/full ones)
2. Retry up to `max_retries` times
3. If SSE streaming already started, fallback is not possible — error propagates

### Request Transformation

- `model` field: replaced with provider-specific model name (if configured)
- `x-api-key` / `Authorization`: replaced with provider's auth token
- `anthropic-version`: added/removed per provider config
- All other fields (messages, tools, system, max_tokens): passed through unchanged

## CLI (`cr`)

```bash
cr set <task-type>    # Switch current task type
cr status             # Show current task type + provider stats
cr list               # List configured task types
cr reload             # Force config reload
cr stats reset        # Reset token counters
```

## Control API

```
GET  /api/status        # Current state + stats
PUT  /api/task-type     # {"task_type": "research"}
POST /api/reload        # Force config reload
GET  /api/stats         # Per-provider token usage
POST /api/stats/reset   # Reset counters
GET  /api/health        # Health check
```

## Integration

- Set `ANTHROPIC_BASE_URL=http://127.0.0.1:8080` in shell
- Provider API keys via environment variables (`GT_GLM_AUTH_TOKEN`, `GT_KIMI_AUTH_TOKEN`)
- For Claude provider: router calls Anthropic API directly (requires `ANTHROPIC_API_KEY`)
- Replaces `gt-switcher` for provider switching

## Project Structure

```
claude-router/
├── cmd/
│   ├── router/main.go         # Server entrypoint
│   └── cr/main.go             # CLI entrypoint
├── internal/
│   ├── config/config.go       # YAML config, hot-reload
│   ├── proxy/handler.go       # /v1/messages handler
│   ├── proxy/stream.go        # SSE stream passthrough
│   ├── router/tier.go         # Model → tier detection
│   ├── router/selector.go     # Weighted provider selection
│   ├── router/limiter.go      # Per-provider concurrency limiter
│   ├── router/fallback.go     # Fallback retry logic
│   ├── provider/provider.go   # Provider interface + impl
│   ├── control/api.go         # Control API handlers
│   └── logging/logger.go      # Structured logging + token counters
├── config.yaml
├── config.example.yaml
├── go.mod
├── Makefile
└── README.md
```

### Dependencies

- `github.com/fsnotify/fsnotify` — config file hot-reload
- `gopkg.in/yaml.v3` — YAML parsing
- Standard library for HTTP server, SSE proxy, CLI

## Test Strategy

| Type | Target | Method |
|------|--------|--------|
| Unit | Tier detection | Model name → tier mapping verification |
| Unit | Weighted selector | Statistical distribution over 1000 iterations |
| Unit | Concurrency limiter | TryAcquire/Release, full semaphore returns false |
| Unit | Config parsing | Valid/invalid YAML, defaults |
| Integration | Proxy handler | httptest with mock provider |
| Integration | SSE passthrough | Mock SSE server → router → client stream integrity |
| Integration | Fallback | Primary mock 500 → secondary mock 200 |
| E2E | Full flow | config.yaml + mock providers, cr CLI commands |

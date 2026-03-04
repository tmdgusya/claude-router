# claude-router

LLM request router with weighted provider selection, tier-based routing, and concurrency limiting.

## What This Is

HTTP proxy between Claude Code and AI providers (Anthropic, GLM, Kimi). Routes `/v1/messages` requests based on task type and model tier (haiku/sonnet/opus), with fallback support.

## Project Structure

```
cmd/
  cr/           CLI tool (task switching, stats, launch wrapper)
  router/       HTTP server entry point
internal/
  config/       YAML config loading with hot-reload
  control/      Control API (/api/health, /api/status, /api/stats)
  logging/      Token usage tracking
  provider/     Provider HTTP clients
  proxy/        Main proxy handler + passthrough
  router/       Tier detection, weighted selection, concurrency limits
```

## Key Components

| Component | Purpose | Key Files |
|-----------|---------|-----------|
| Proxy Handler | Routes requests to providers | `internal/proxy/handler.go` |
| Tier Detector | Maps model names to tiers | `internal/router/tier.go` |
| Weighted Selector | Weighted random provider selection | `internal/router/selector.go` |
| Limiter | Per-provider concurrency limits | `internal/router/limiter.go` |
| Control API | Runtime config/stats endpoints | `internal/control/api.go` |

## Commands

```bash
make build      # Build bin/claude-router and bin/cr
make test       # Run all tests (go test ./...)
make run        # Build and run router
make clean      # Remove bin/ and logs/
./scripts/e2e-test.sh  # End-to-end test
```

## Configuration

Copy `config.example.yaml` to `config.yaml`. Supports hot-reload via fsnotify.

Key sections:
- `providers`: API endpoints, auth tokens (env var references), timeouts
- `tier_patterns`: Model name → tier mapping (haiku/sonnet/opus)
- `task_types`: Tier → provider routing with weights
- `fallback`: Retry configuration

## Conventions

**Go Version**: 1.25.0

**Testing**: Standard `testing` package. Use `httptest` for HTTP mocking. Tests co-located as `*_test.go`.

**Logging**: Use standard `log` package with prefixes: `[PROXY]`, `[AUTH]`, `[REQUEST]`, `[RESPONSE]`.

**Error Handling**: Return `error`, never `panic`. HTTP errors return appropriate status codes.

**Performance**: For high-frequency paths (model extraction), use manual string scanning instead of `json.Unmarshal`.

## Anti-Patterns

- **No external logging libraries** (zap, logrus) - use standard `log`
- **No panic for flow control** - always return errors
- **No uncontrolled goroutines** - use limiter for concurrency
- **No fallbacks after streaming starts** - retry only before first byte written
- **Never hardcode API keys** - use `auth_token_env` in config

## Dependencies

Minimal external deps:
- `github.com/fsnotify/fsnotify` - Config hot-reload
- `gopkg.in/yaml.v3` - Config parsing

Standard library for HTTP, JSON, sync primitives.

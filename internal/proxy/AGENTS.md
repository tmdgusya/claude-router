# internal/proxy

HTTP proxy handlers for routing LLM requests.

## Files

| File | Purpose |
|------|---------|
| `handler.go` | Main proxy handler with tier detection, weighted routing, fallback logic |
| `passthrough.go` | Pass-through handler for non-messages endpoints (/v1/*) |
| `stream.go` | SSE streaming response handling with token counting |
| `logger.go` | HTTP request/response logging middleware |

## Handler Flow

1. Read request body
2. Extract model name (manual string scan for performance)
3. Detect tier (haiku/sonnet/opus) via `TierDetector`
4. Get weighted routes for current task + tier
5. Try providers in order:
   - Check concurrency limit (via `Limiter`)
   - Build request with provider-specific headers
   - Send request
   - Handle 401/403/5xx with fallback
   - Stream response with token counting
6. Record token stats

## Key Types

```go
type Handler struct {
    cfg      *config.Config
    detector *router.TierDetector
    selector *router.WeightedSelector  
    limiter  *router.LimiterMap
    stats    *logging.TokenStats
}
```

## Provider Request Building

- Map model names to provider-specific models
- Inject auth headers (some providers need `anthropic-version`)
- Forward original request headers (except Host, Content-Length)

## Streaming

`StreamResponse()` handles SSE streams:
- Copy chunks to client
- Parse usage from `message_stop` event
- Return `Usage{InputTokens, OutputTokens}`

## Passthrough

`PassThroughHandler` routes non-messages endpoints directly to a default provider without tier logic. Used for:
- `/v1/organizations`
- `/v1/account`
- Other Anthropic API endpoints

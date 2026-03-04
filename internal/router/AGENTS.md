# internal/router

Request routing logic: tier detection, weighted selection, concurrency limiting.

## Files

| File | Purpose |
|------|---------|
| `tier.go` | Model name → tier mapping (haiku/sonnet/opus) |
| `selector.go` | Weighted random provider selection |
| `limiter.go` | Per-provider concurrency semaphore |

## Tier Detection

`TierDetector` maps model names to tiers via configurable patterns:

```go
detector := NewTierDetector(map[string][]string{
    "haiku":  ["haiku", "glm-4.7-flash"],
    "sonnet": ["sonnet", "glm-5", "kimi-k2.5"],
    "opus":   ["opus"],
})
```

Substring matching: model name is checked against each pattern in tier order.

## Weighted Selection

`WeightedSelector.SelectExcluding(routes, excluded)`:
- Filters out excluded providers
- Calculates total weight of remaining
- Random selection weighted by route weight
- Returns nil if no routes available

Used for primary selection and fallbacks.

## Concurrency Limiting

`LimiterMap` manages per-provider semaphores:

```go
limiter := NewLimiterMap(map[string]int{
    "claude": 10,
    "glm":    20,
    "kimi":   5,
})

if limiter.TryAcquire("claude") {
    defer limiter.Release("claude")
    // ... make request
}
```

- `TryAcquire(provider)` - non-blocking, returns bool
- `Release(provider)` - decrements active count
- `ActiveCount(provider)` - current in-flight requests

## Routing Entry

```go
type RouteEntry struct {
    Provider string
    Model    string
    Weight   int
}
```

Routes come from config: `task_types.<task>.<tier>[]`

package proxy

import (
	"io"
	"log"
	"net/http"
	"time"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/provider"
	"github.com/roach/claude-router/internal/router"
	"github.com/roach/claude-router/internal/storage"
)

type Handler struct {
	cfg      *config.Config
	detector *router.TierDetector
	selector *router.WeightedSelector
	limiter  *router.LimiterMap
	store    storage.Store
}

func NewHandler(cfg *config.Config, store storage.Store) *Handler {
	// Build concurrency limits from provider configs
	limits := make(map[string]int)
	for name, p := range cfg.Providers {
		limits[name] = p.MaxConcurrent
	}
	return &Handler{
		cfg:      cfg,
		detector: router.NewTierDetector(cfg.TierPatterns),
		selector: router.NewWeightedSelector(),
		limiter:  router.NewLimiterMap(limits),
		store:    store,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("[PROXY] Error reading request body: %v", err)
		http.Error(w, `{"error":"failed to read request body"}`, http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	model := extractModel(body)
	tier := h.detector.Detect(model)
	routes := h.cfg.GetRoutes(tier)

	log.Printf("[PROXY] model=%s tier=%s routes=%d", model, tier, len(routes))

	if len(routes) == 0 {
		log.Printf("[PROXY] No routes configured for tier: %s (current task: %s)", tier, h.cfg.GetCurrentTask())
		http.Error(w, `{"error":"no routes configured for tier"}`, http.StatusBadGateway)
		return
	}

	excluded := map[string]bool{}
	maxAttempts := 1
	if h.cfg.Fallback.Enabled {
		maxAttempts = h.cfg.Fallback.MaxRetries + 1
	}

	for attempt := 0; attempt < maxAttempts; attempt++ {
		entry := h.selector.SelectExcluding(routes, excluded)
		if entry == nil {
			break
		}

		provCfg, ok := h.cfg.GetProvider(entry.Provider)
		if !ok {
			excluded[entry.Provider] = true
			continue
		}

		token := provCfg.ResolveAuthToken()
		log.Printf("[AUTH] attempt=%d provider=%s token=%s url=%s",
			attempt+1, entry.Provider, maskToken(token), provCfg.BaseURL)

		// Check concurrency limit
		if !h.limiter.TryAcquire(entry.Provider) {
			log.Printf("provider %s at concurrency limit (%d active), trying next",
				entry.Provider, h.limiter.ActiveCount(entry.Provider))
			excluded[entry.Provider] = true
			continue
		}

		client := provider.NewClient(provCfg)
		req, err := client.BuildRequest(body, entry.Model, r.Header)
		if err != nil {
			h.limiter.Release(entry.Provider)
			log.Printf("build request failed for %s: %v", entry.Provider, err)
			excluded[entry.Provider] = true
			continue
		}

		resp, err := client.Do(req)
		if err != nil {
			h.limiter.Release(entry.Provider)
			log.Printf("request to %s failed: %v", entry.Provider, err)
			excluded[entry.Provider] = true
			continue
		}

		log.Printf("[AUTH] provider=%s status=%d", entry.Provider, resp.StatusCode)

		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			h.limiter.Release(entry.Provider)
			log.Printf("[AUTH] FAILED provider=%s status=%d body=%s", entry.Provider, resp.StatusCode, string(respBody))
			excluded[entry.Provider] = true
			continue
		}

		if resp.StatusCode >= 500 {
			resp.Body.Close()
			h.limiter.Release(entry.Provider)
			log.Printf("provider %s returned %d, trying fallback", entry.Provider, resp.StatusCode)
			excluded[entry.Provider] = true
			continue
		}

		defer resp.Body.Close()
		usage, err := StreamResponse(w, resp)
		h.limiter.Release(entry.Provider) // release after stream completes
		if err != nil {
			log.Printf("stream error from %s: %v", entry.Provider, err)
		}

		// Record token stats
		routedModel := entry.Model
		if routedModel == "" {
			routedModel = model
		}
		if h.store != nil {
			h.store.Record(storage.RequestRecord{
				Timestamp:      time.Now(),
				Provider:       entry.Provider,
				RequestedModel: model,
				RoutedModel:    routedModel,
				Tier:           tier,
				InputTokens:    usage.InputTokens,
				OutputTokens:   usage.OutputTokens,
			})
		}

		log.Printf("routed %s/%s → %s (in:%d out:%d)",
			h.cfg.GetCurrentTask(), tier, entry.Provider,
			usage.InputTokens, usage.OutputTokens)
		return
	}

	log.Printf("[PROXY] All providers failed for %s/%s after %d attempts", h.cfg.GetCurrentTask(), tier, maxAttempts)
	http.Error(w, `{"error":"all providers failed"}`, http.StatusBadGateway)
}

func maskToken(token string) string {
	if len(token) <= 4 {
		return "***"
	}
	return token[:4] + "..."
}

func extractModel(body []byte) string {
	// Simple extraction without full JSON parse
	// Look for "model":"<value>"
	needle := `"model":"`
	s := string(body)
	idx := 0
	for {
		i := indexOf(s[idx:], needle)
		if i == -1 {
			return ""
		}
		start := idx + i + len(needle)
		end := indexOf(s[start:], `"`)
		if end == -1 {
			return ""
		}
		return s[start : start+end]
	}
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

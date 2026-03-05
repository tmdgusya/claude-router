package proxy

import (
	"io"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/provider"
	"github.com/roach/claude-router/internal/router"
	"github.com/roach/claude-router/internal/storage"
)

type Handler struct {
	cfg      *config.Config
	detector *router.TierDetector
	selector *router.DynamicSelector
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
		selector: router.NewDynamicSelector(store),
		limiter:  router.NewLimiterMap(limits),
		store:    store,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	requestUUID := uuid.New().String()
	startTime := time.Now()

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
	taskType := h.cfg.GetCurrentTask()

	log.Printf("[PROXY] id=%s model=%s tier=%s routes=%d task=%s", requestUUID, model, tier, len(routes), taskType)

	if len(routes) == 0 {
		log.Printf("[PROXY] No routes configured for tier: %s (current task: %s)", tier, taskType)
		http.Error(w, `{"error":"no routes configured for tier"}`, http.StatusBadGateway)
		return
	}

	excluded := map[string]bool{}
	maxAttempts := 1
	if h.cfg.Fallback.Enabled {
		maxAttempts = h.cfg.Fallback.MaxRetries + 1
	}

	var lastErr string
	for attempt := 0; attempt < maxAttempts; attempt++ {
		entry := h.selector.Select(routes, taskType, excluded)
		if entry == nil {
			break
		}

		provCfg, ok := h.cfg.GetProvider(entry.Provider)
		if !ok {
			excluded[entry.Provider] = true
			continue
		}

		token := provCfg.ResolveAuthToken()
		log.Printf("[AUTH] attempt=%d provider=%s token=%s",
			attempt+1, entry.Provider, maskToken(token))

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
			h.updateNetworkMetrics(entry.Provider, false)
			lastErr = err.Error()
			continue
		}

		log.Printf("[AUTH] provider=%s status=%d", entry.Provider, resp.StatusCode)

		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			h.limiter.Release(entry.Provider)
			log.Printf("[AUTH] FAILED provider=%s status=%d body=%s", entry.Provider, resp.StatusCode, string(respBody))
			excluded[entry.Provider] = true
			h.updateNetworkMetrics(entry.Provider, false)
			lastErr = "auth failed"
			continue
		}

		if resp.StatusCode >= 500 {
			resp.Body.Close()
			h.limiter.Release(entry.Provider)
			log.Printf("provider %s returned %d, trying fallback", entry.Provider, resp.StatusCode)
			excluded[entry.Provider] = true
			h.updateNetworkMetrics(entry.Provider, false)
			lastErr = "server error"
			continue
		}

		defer resp.Body.Close()
		
		// Success! Update success rate
		h.updateNetworkMetrics(entry.Provider, true)

		usage, err := StreamResponse(w, resp)
		h.limiter.Release(entry.Provider) // release after stream completes
		if err != nil {
			log.Printf("stream error from %s: %v", entry.Provider, err)
			lastErr = err.Error()
		}

		// Record record with UUID and Latency
		routedModel := entry.Model
		if routedModel == "" {
			routedModel = model
		}
		if h.store != nil {
			h.store.Record(storage.RequestRecord{
				UUID:           requestUUID,
				Timestamp:      time.Now(),
				Provider:       entry.Provider,
				RequestedModel: model,
				RoutedModel:    routedModel,
				Tier:           tier,
				InputTokens:    usage.InputTokens,
				OutputTokens:   usage.OutputTokens,
				LatencyMs:      int(time.Since(startTime).Milliseconds()),
				Error:          lastErr,
			})
		}

		return
	}

	log.Printf("[PROXY] All providers failed for %s/%s after %d attempts", taskType, tier, maxAttempts)
	http.Error(w, `{"error":"all providers failed"}`, http.StatusBadGateway)
}

func (h *Handler) updateNetworkMetrics(providerID string, success bool) {
	if h.store == nil {
		return
	}

	metrics, err := h.store.GetMetrics()
	if err != nil {
		return
	}

	m, ok := metrics[providerID]
	if !ok {
		// Default values if first time
		m = &storage.ProviderMetrics{
			Intelligence: 0.5,
			Stability:    0.9,
			SuccessRate:  1.0,
		}
		// Special cases based on calibration
		if providerID == "claude" {
			m.Intelligence = 0.95
			m.Stability = 0.95
		} else if providerID == "kimi" {
			m.Intelligence = 0.85
			m.Stability = 0.98
		} else if providerID == "z.ai" {
			m.Intelligence = 0.80
			m.Stability = 0.60
		}
	}

	alpha := 0.1
	successVal := 0.0
	if success {
		successVal = 1.0
	}
	newSR := alpha*successVal + (1.0-alpha)*m.SuccessRate

	_ = h.store.UpdateMetrics(providerID, m.Intelligence, m.Stability, newSR)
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

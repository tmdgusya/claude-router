package proxy

import (
	"bytes"
	"io"
	"log"
	"net/http"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/provider"
)

// PassThroughHandler handles non-messages API endpoints (organizations, account, etc.)
// by passing them directly to the default provider (claude/anthropic)
type PassThroughHandler struct {
	cfg *config.Config
}

func NewPassThroughHandler(cfg *config.Config) *PassThroughHandler {
	return &PassThroughHandler{cfg: cfg}
}

func (h *PassThroughHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	log.Printf("[PASSTHROUGH] %s %s", r.Method, r.URL.Path)

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("[PASSTHROUGH] Error reading body: %v", err)
		http.Error(w, `{"error":"failed to read request body"}`, http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	if len(body) > 0 {
		log.Printf("[PASSTHROUGH] Request body: %s", string(body))
	}

	// Get default provider (claude) or first configured provider
	provCfg, ok := h.cfg.GetProvider("claude")
	providerName := "claude"
	if !ok {
		// Try to find any provider
		for name, p := range h.cfg.Providers {
			if name != "" {
				provCfg = p
				providerName = name
				ok = true
				break
			}
		}
	}
	if !ok {
		log.Printf("[PASSTHROUGH] No provider configured")
		http.Error(w, `{"error":"no provider configured"}`, http.StatusInternalServerError)
		return
	}

	// Build request to provider
	client := provider.NewClient(provCfg)

	// Determine target URL
	targetURL := provCfg.BaseURL + r.URL.Path
	if provCfg.BaseURL == "" {
		targetURL = "https://api.anthropic.com" + r.URL.Path
	}
	if r.URL.RawQuery != "" {
		targetURL += "?" + r.URL.RawQuery
	}

	log.Printf("[PASSTHROUGH] Forwarding to %s: %s", providerName, targetURL)

	req, err := http.NewRequest(r.Method, targetURL, bytes.NewReader(body))
	if err != nil {
		log.Printf("[PASSTHROUGH] Error creating request: %v", err)
		http.Error(w, `{"error":"failed to create request"}`, http.StatusInternalServerError)
		return
	}

	// Copy headers
	for k, vals := range r.Header {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}

	// Set auth token
	token := provCfg.ResolveAuthToken()
	if token != "" {
		req.Header.Set("x-api-key", token)
		log.Printf("[PASSTHROUGH] Using auth token from provider config")
	} else {
		log.Printf("[PASSTHROUGH] WARNING: No auth token available for provider %s", providerName)
	}

	// Add provider-specific headers
	for k, v := range provCfg.Headers {
		req.Header.Set(k, v)
	}

	// Execute request
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[PASSTHROUGH] Request failed: %v", err)
		http.Error(w, `{"error":"request failed"}`, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy response headers
	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)

	// Copy response body
	respBody, _ := io.ReadAll(resp.Body)
	w.Write(respBody)

	if len(respBody) > 0 && len(respBody) < 1000 {
		log.Printf("[PASSTHROUGH] Response status: %d, body: %s", resp.StatusCode, string(respBody))
	} else {
		log.Printf("[PASSTHROUGH] Response status: %d, body length: %d", resp.StatusCode, len(respBody))
	}
}

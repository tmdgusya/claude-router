package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roach/claude-router/internal/config"
)

func TestProxyHandler_RoutesToProvider(t *testing.T) {
	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"glm-5"`) {
			t.Errorf("expected model rewrite to glm-5, got: %s", string(body))
		}
		if r.Header.Get("x-api-key") != "test-glm-token" {
			t.Errorf("expected x-api-key test-glm-token, got: %s", r.Header.Get("x-api-key"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"msg_1","type":"message","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":5,"output_tokens":2}}`))
	}))
	defer mockProvider.Close()

	cfg := &config.Config{
		CurrentTask: "coding",
		Providers: map[string]config.ProviderConfig{
			"glm": {
				BaseURL:   mockProvider.URL,
				AuthToken: "test-glm-token",
				TimeoutMs: 5000,
			},
		},
		TierPatterns: map[string][]string{
			"sonnet": {"sonnet"},
			"haiku":  {"haiku"},
			"opus":   {"opus"},
		},
		TaskTypes: map[string]map[string][]config.RouteEntry{
			"coding": {
				"sonnet": {{Provider: "glm", Weight: 100, Model: "glm-5"}},
			},
		},
		Fallback: config.FallbackConfig{Enabled: false},
	}

	handler := NewHandler(cfg, nil)
	body := `{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"hi"}],"max_tokens":100}`
	req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "msg_1") {
		t.Errorf("expected response body, got: %s", w.Body.String())
	}
}

func TestProxyHandler_Fallback(t *testing.T) {
	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(`{"error":"internal"}`))
	}))
	defer failServer.Close()

	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"msg_2","type":"message","content":[{"type":"text","text":"fallback ok"}],"usage":{"input_tokens":3,"output_tokens":1}}`))
	}))
	defer okServer.Close()

	cfg := &config.Config{
		CurrentTask: "coding",
		Providers: map[string]config.ProviderConfig{
			"glm":    {BaseURL: failServer.URL, AuthToken: "a", TimeoutMs: 2000},
			"claude": {BaseURL: okServer.URL, AuthToken: "b", TimeoutMs: 2000},
		},
		TierPatterns: map[string][]string{
			"sonnet": {"sonnet"},
		},
		TaskTypes: map[string]map[string][]config.RouteEntry{
			"coding": {
				"sonnet": {
					{Provider: "glm", Weight: 90, Model: "glm-5"},
					{Provider: "claude", Weight: 10},
				},
			},
		},
		Fallback: config.FallbackConfig{Enabled: true, MaxRetries: 2},
	}

	handler := NewHandler(cfg, nil)
	body := `{"model":"claude-sonnet-4-6","messages":[],"max_tokens":100}`

	// Run multiple times to ensure fallback works when glm is picked first
	found := false
	for i := 0; i < 50; i++ {
		req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code == 200 && strings.Contains(w.Body.String(), "fallback ok") {
			found = true
			break
		}
	}
	if !found {
		t.Error("fallback to claude never triggered after glm failures")
	}
}

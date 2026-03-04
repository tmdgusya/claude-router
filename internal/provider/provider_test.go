package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roach/claude-router/internal/config"
)

func TestBuildRequest(t *testing.T) {
	cfg := config.ProviderConfig{
		BaseURL:   "https://api.example.com/v1",
		AuthToken: "test-token",
		TimeoutMs: 5000,
		Headers: map[string]string{
			"anthropic-version": "2023-06-01",
		},
	}

	body := `{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"hi"}],"max_tokens":100,"stream":true}`
	client := NewClient(cfg)
	req, err := client.BuildRequest([]byte(body), "glm-5", nil)
	if err != nil {
		t.Fatalf("BuildRequest failed: %v", err)
	}

	if req.URL.String() != "https://api.example.com/v1/v1/messages" {
		t.Errorf("unexpected URL: %s", req.URL.String())
	}
	if req.Header.Get("x-api-key") != "test-token" {
		t.Errorf("expected x-api-key test-token, got %s", req.Header.Get("x-api-key"))
	}
	if req.Header.Get("anthropic-version") != "2023-06-01" {
		t.Errorf("expected anthropic-version header")
	}

	// Verify model was rewritten in body
	bodyBytes, _ := io.ReadAll(req.Body)
	if !strings.Contains(string(bodyBytes), `"model":"glm-5"`) {
		t.Errorf("expected model rewrite to glm-5 in body: %s", string(bodyBytes))
	}
}

func TestDoRequest_Stream(t *testing.T) {
	mockSSE := "event: message_start\ndata: {\"type\":\"message_start\"}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.Write([]byte(mockSSE))
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		BaseURL:   server.URL,
		AuthToken: "test",
		TimeoutMs: 5000,
	}
	client := NewClient(cfg)
	body := `{"model":"test","messages":[],"max_tokens":100,"stream":true}`
	req, _ := client.BuildRequest([]byte(body), "", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}

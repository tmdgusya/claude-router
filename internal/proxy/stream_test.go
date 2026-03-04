package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamPassthrough(t *testing.T) {
	sseData := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello\"}}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":5}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"

	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(200)
		flusher, _ := w.(http.Flusher)
		w.Write([]byte(sseData))
		flusher.Flush()
	}))
	defer mockProvider.Close()

	resp, err := http.Get(mockProvider.URL)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	recorder := httptest.NewRecorder()
	usage, err := StreamResponse(recorder, resp)
	if err != nil {
		t.Fatalf("StreamResponse failed: %v", err)
	}

	result := recorder.Body.String()
	if !strings.Contains(result, "message_start") {
		t.Error("missing message_start in output")
	}
	if !strings.Contains(result, "Hello") {
		t.Error("missing content delta in output")
	}
	if usage.InputTokens != 10 {
		t.Errorf("expected input_tokens 10, got %d", usage.InputTokens)
	}
	if usage.OutputTokens != 5 {
		t.Errorf("expected output_tokens 5, got %d", usage.OutputTokens)
	}
}

func TestStreamNonSSE(t *testing.T) {
	// Non-streaming JSON response
	jsonBody := `{"id":"msg_123","type":"message","content":[{"type":"text","text":"Hi"}],"usage":{"input_tokens":8,"output_tokens":3}}`

	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(jsonBody))
	}))
	defer mockProvider.Close()

	resp, err := http.Get(mockProvider.URL)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	recorder := httptest.NewRecorder()
	usage, err := StreamResponse(recorder, resp)
	if err != nil {
		t.Fatalf("StreamResponse failed: %v", err)
	}

	if !strings.Contains(recorder.Body.String(), "msg_123") {
		t.Error("expected JSON response passed through")
	}
	if usage.InputTokens != 8 {
		t.Errorf("expected input_tokens 8, got %d", usage.InputTokens)
	}
}

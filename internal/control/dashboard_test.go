package control

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/roach/claude-router/internal/storage"
)

func newTestDashboardAPI(t *testing.T) *DashboardAPI {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test-dashboard.db")
	store, err := storage.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return NewDashboardAPI(store)
}

func seedTestData(t *testing.T, api *DashboardAPI) {
	t.Helper()
	store := api.store.(*storage.SQLiteStore)

	records := []storage.RequestRecord{
		{Timestamp: time.Now().UTC().Add(-10 * time.Minute), Provider: "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6", Tier: "sonnet", InputTokens: 100, OutputTokens: 50},
		{Timestamp: time.Now().UTC().Add(-5 * time.Minute), Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5", Tier: "sonnet", InputTokens: 200, OutputTokens: 100},
		{Timestamp: time.Now().UTC().Add(-1 * time.Minute), Provider: "claude", RequestedModel: "claude-opus-4", RoutedModel: "claude-opus-4", Tier: "opus", InputTokens: 500, OutputTokens: 300},
	}

	for _, rec := range records {
		if err := store.Record(rec); err != nil {
			t.Fatalf("Record: %v", err)
		}
	}

	for i := 0; i < 100; i++ {
		store.Record(storage.RequestRecord{Provider: "pad", Tier: "sonnet"})
	}
	time.Sleep(6 * time.Second)
}

func TestHandleSummary_Empty(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/summary", nil)
	w := httptest.NewRecorder()
	api.HandleSummary(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json, got %s", ct)
	}

	var result storage.DashboardSummary
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.TotalRequests != 0 {
		t.Errorf("expected 0 requests, got %d", result.TotalRequests)
	}
}

func TestHandleSummary_WithData(t *testing.T) {
	api := newTestDashboardAPI(t)
	seedTestData(t, api)

	req := httptest.NewRequest("GET", "/api/dashboard/summary", nil)
	w := httptest.NewRecorder()
	api.HandleSummary(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result storage.DashboardSummary
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if result.TotalRequests < 3 {
		t.Errorf("expected at least 3 requests, got %d", result.TotalRequests)
	}
	if result.TotalInput < 800 {
		t.Errorf("expected TotalInput >= 800, got %d", result.TotalInput)
	}
}

func TestHandleSummary_JSONFields(t *testing.T) {
	api := newTestDashboardAPI(t)
	seedTestData(t, api)

	req := httptest.NewRequest("GET", "/api/dashboard/summary", nil)
	w := httptest.NewRecorder()
	api.HandleSummary(w, req)

	var raw map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	requiredFields := []string{"total_input", "total_output", "total_requests", "by_provider", "by_model", "by_tier"}
	for _, field := range requiredFields {
		if _, ok := raw[field]; !ok {
			t.Errorf("missing required field %q in summary response", field)
		}
	}
}

func TestHandleTimeSeries_ValidRanges(t *testing.T) {
	api := newTestDashboardAPI(t)

	for _, rangeStr := range []string{"1h", "24h", "7d"} {
		req := httptest.NewRequest("GET", "/api/dashboard/timeseries?range="+rangeStr, nil)
		w := httptest.NewRecorder()
		api.HandleTimeSeries(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("range=%s: expected 200, got %d", rangeStr, w.Code)
		}

		var result map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("range=%s: unmarshal: %v", rangeStr, err)
		}
		if result["range"] != rangeStr {
			t.Errorf("range=%s: expected range field to match, got %v", rangeStr, result["range"])
		}
		if _, ok := result["points"]; !ok {
			t.Errorf("range=%s: missing points field", rangeStr)
		}
	}
}

func TestHandleTimeSeries_DefaultRange(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/timeseries", nil)
	w := httptest.NewRecorder()
	api.HandleTimeSeries(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result["range"] != "1h" {
		t.Errorf("expected default range '1h', got %v", result["range"])
	}
}

func TestHandleTimeSeries_InvalidRange(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/timeseries?range=invalid", nil)
	w := httptest.NewRecorder()
	api.HandleTimeSeries(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}

	var result map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result["error"] == "" {
		t.Error("expected error message in response")
	}
}

func TestHandleTimeSeries_WithData(t *testing.T) {
	api := newTestDashboardAPI(t)
	seedTestData(t, api)

	req := httptest.NewRequest("GET", "/api/dashboard/timeseries?range=1h", nil)
	w := httptest.NewRecorder()
	api.HandleTimeSeries(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, exists := result["points"]; !exists {
		t.Fatal("expected points field in response")
	}
}

func TestHandleRequests_Default(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/requests", nil)
	w := httptest.NewRecorder()
	api.HandleRequests(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, ok := result["requests"]; !ok {
		t.Error("missing requests field")
	}

	limit, ok := result["limit"].(float64)
	if !ok {
		t.Fatal("expected limit field as number")
	}
	if int(limit) != 50 {
		t.Errorf("expected default limit=50, got %d", int(limit))
	}
}

func TestHandleRequests_WithLimit(t *testing.T) {
	api := newTestDashboardAPI(t)
	seedTestData(t, api)

	req := httptest.NewRequest("GET", "/api/dashboard/requests?limit=2", nil)
	w := httptest.NewRecorder()
	api.HandleRequests(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	limit, ok := result["limit"].(float64)
	if !ok {
		t.Fatal("expected limit field as number")
	}
	if int(limit) != 2 {
		t.Errorf("expected limit=2, got %d", int(limit))
	}
}

func TestHandleRequests_InvalidLimit(t *testing.T) {
	api := newTestDashboardAPI(t)

	tests := []struct {
		name  string
		query string
	}{
		{"non-numeric", "?limit=abc"},
		{"zero", "?limit=0"},
		{"negative", "?limit=-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/dashboard/requests"+tt.query, nil)
			w := httptest.NewRecorder()
			api.HandleRequests(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("expected 400, got %d", w.Code)
			}

			var result map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if result["error"] == "" {
				t.Error("expected error message")
			}
		})
	}
}

func TestHandleRequests_LimitCapped(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/requests?limit=9999", nil)
	w := httptest.NewRecorder()
	api.HandleRequests(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	limit, ok := result["limit"].(float64)
	if !ok {
		t.Fatal("expected limit field as number")
	}
	if int(limit) != 500 {
		t.Errorf("expected capped limit=500, got %d", int(limit))
	}
}

func TestHandleRequests_ResponseShape(t *testing.T) {
	api := newTestDashboardAPI(t)
	seedTestData(t, api)

	req := httptest.NewRequest("GET", "/api/dashboard/requests?limit=1", nil)
	w := httptest.NewRecorder()
	api.HandleRequests(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result struct {
		Requests []struct {
			Timestamp      string `json:"timestamp"`
			Provider       string `json:"provider"`
			RequestedModel string `json:"requested_model"`
			RoutedModel    string `json:"routed_model"`
			Tier           string `json:"tier"`
			InputTokens    int    `json:"input_tokens"`
			OutputTokens   int    `json:"output_tokens"`
		} `json:"requests"`
		Limit int `json:"limit"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(result.Requests) == 0 {
		t.Fatal("expected at least 1 request")
	}

	r := result.Requests[0]
	if r.Provider == "" {
		t.Error("provider should not be empty")
	}
	if r.Tier == "" {
		t.Error("tier should not be empty")
	}
}

func TestRegisterDashboardRoutes(t *testing.T) {
	api := newTestDashboardAPI(t)
	mux := http.NewServeMux()
	api.RegisterDashboardRoutes(mux)

	tests := []struct {
		method string
		path   string
		status int
	}{
		{"GET", "/api/dashboard/summary", http.StatusOK},
		{"GET", "/api/dashboard/timeseries", http.StatusOK},
		{"GET", "/api/dashboard/requests", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)

			if w.Code != tt.status {
				t.Errorf("expected %d, got %d", tt.status, w.Code)
			}
		})
	}
}

func TestHandleSummary_ContentType(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/summary", nil)
	w := httptest.NewRecorder()
	api.HandleSummary(w, req)

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type: expected application/json, got %s", ct)
	}
}

func TestHandleTimeSeries_ContentType(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/timeseries?range=1h", nil)
	w := httptest.NewRecorder()
	api.HandleTimeSeries(w, req)

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type: expected application/json, got %s", ct)
	}
}

func TestHandleRequests_ContentType(t *testing.T) {
	api := newTestDashboardAPI(t)

	req := httptest.NewRequest("GET", "/api/dashboard/requests", nil)
	w := httptest.NewRecorder()
	api.HandleRequests(w, req)

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type: expected application/json, got %s", ct)
	}
}

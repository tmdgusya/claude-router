package control

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/storage"
)

func testConfig() *config.Config {
	return &config.Config{
		CurrentTask: "research",
		TaskTypes: map[string]map[string][]config.RouteEntry{
			"research": {"sonnet": {{Provider: "glm", Weight: 100}}},
			"coding":   {"sonnet": {{Provider: "claude", Weight: 100}}},
		},
	}
}

func testStore(t *testing.T) storage.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := storage.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create test store: %v", err)
	}
	t.Cleanup(func() {
		store.Close()
		os.Remove(dbPath)
	})
	return store
}

func TestGetStatus(t *testing.T) {
	cfg := testConfig()
	store := testStore(t)
	api := NewAPI(cfg, store, "")

	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()
	api.HandleStatus(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "research") {
		t.Error("expected current task in response")
	}
}

func TestSetTaskType(t *testing.T) {
	cfg := testConfig()
	store := testStore(t)
	api := NewAPI(cfg, store, "")

	req := httptest.NewRequest("PUT", "/api/task-type", strings.NewReader(`{"task_type":"coding"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.HandleSetTaskType(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if cfg.GetCurrentTask() != "coding" {
		t.Errorf("expected coding, got %s", cfg.GetCurrentTask())
	}
}

func TestSetTaskType_Invalid(t *testing.T) {
	cfg := testConfig()
	store := testStore(t)
	api := NewAPI(cfg, store, "")

	req := httptest.NewRequest("PUT", "/api/task-type", strings.NewReader(`{"task_type":"nonexistent"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.HandleSetTaskType(w, req)

	if w.Code != 400 {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHealthCheck(t *testing.T) {
	cfg := testConfig()
	store := testStore(t)
	api := NewAPI(cfg, store, "")

	req := httptest.NewRequest("GET", "/api/health", nil)
	w := httptest.NewRecorder()
	api.HandleHealth(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

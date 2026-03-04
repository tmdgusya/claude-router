package logging

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecordUsage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")

	stats := NewTokenStats(path)
	stats.Record("glm", "sonnet", 100, 50)
	stats.Record("glm", "sonnet", 200, 100)
	stats.Record("claude", "opus", 500, 300)

	summary := stats.Summary()
	if summary["glm"].TotalInput != 300 {
		t.Errorf("expected glm input 300, got %d", summary["glm"].TotalInput)
	}
	if summary["glm"].TotalOutput != 150 {
		t.Errorf("expected glm output 150, got %d", summary["glm"].TotalOutput)
	}
	if summary["glm"].RequestCount != 2 {
		t.Errorf("expected glm count 2, got %d", summary["glm"].RequestCount)
	}
	if summary["claude"].RequestCount != 1 {
		t.Errorf("expected claude count 1, got %d", summary["claude"].RequestCount)
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")

	stats := NewTokenStats(path)
	stats.Record("glm", "haiku", 100, 50)
	err := stats.Save()
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("stats file not created")
	}

	stats2 := NewTokenStats(path)
	err = stats2.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	summary := stats2.Summary()
	if summary["glm"].TotalInput != 100 {
		t.Errorf("expected loaded glm input 100, got %d", summary["glm"].TotalInput)
	}
}

func TestReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")

	stats := NewTokenStats(path)
	stats.Record("glm", "haiku", 100, 50)
	stats.Reset()

	summary := stats.Summary()
	if len(summary) != 0 {
		t.Errorf("expected empty summary after reset, got %+v", summary)
	}
}

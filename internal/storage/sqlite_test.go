package storage

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test-stats.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func insertDirect(t *testing.T, store *SQLiteStore, rec RequestRecord) {
	t.Helper()
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now().UTC()
	}
	ts := rec.Timestamp.UTC().Format("2006-01-02 15:04:05")
	_, err := store.db.Exec(
		`INSERT INTO requests (timestamp, provider, requested_model, routed_model, tier, input_tokens, output_tokens)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ts, rec.Provider, rec.RequestedModel, rec.RoutedModel, rec.Tier, rec.InputTokens, rec.OutputTokens,
	)
	if err != nil {
		t.Fatalf("insertDirect: %v", err)
	}
}

func TestNewSQLiteStore_CreatesDB(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "stats.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer store.Close()

	var count int
	err = store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='requests'`).Scan(&count)
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	if count != 1 {
		t.Errorf("expected requests table to exist, got count=%d", count)
	}

	err = store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_requests_timestamp'`).Scan(&count)
	if err != nil {
		t.Fatalf("query index: %v", err)
	}
	if count != 1 {
		t.Errorf("expected idx_requests_timestamp index, got count=%d", count)
	}

	err = store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_requests_provider'`).Scan(&count)
	if err != nil {
		t.Fatalf("query index: %v", err)
	}
	if count != 1 {
		t.Errorf("expected idx_requests_provider index, got count=%d", count)
	}
}

func TestNewSQLiteStore_WALMode(t *testing.T) {
	store := newTestStore(t)

	var mode string
	err := store.db.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Errorf("expected WAL mode, got %q", mode)
	}
}

func TestSummary_EmptyDB(t *testing.T) {
	store := newTestStore(t)

	summary, err := store.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if summary.TotalInput != 0 {
		t.Errorf("expected TotalInput=0, got %d", summary.TotalInput)
	}
	if summary.TotalOutput != 0 {
		t.Errorf("expected TotalOutput=0, got %d", summary.TotalOutput)
	}
	if summary.TotalRequests != 0 {
		t.Errorf("expected TotalRequests=0, got %d", summary.TotalRequests)
	}
	if len(summary.ByProvider) != 0 {
		t.Errorf("expected empty ByProvider, got %d entries", len(summary.ByProvider))
	}
	if len(summary.ByModel) != 0 {
		t.Errorf("expected empty ByModel, got %d entries", len(summary.ByModel))
	}
	if len(summary.ByTier) != 0 {
		t.Errorf("expected empty ByTier, got %d entries", len(summary.ByTier))
	}
}

func TestRecordAndSummary(t *testing.T) {
	store := newTestStore(t)

	insertDirect(t, store, RequestRecord{
		Provider: "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 100, OutputTokens: 50,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 200, OutputTokens: 100,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
		Tier: "sonnet", InputTokens: 300, OutputTokens: 150,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-opus-4", RoutedModel: "glm-5",
		Tier: "opus", InputTokens: 500, OutputTokens: 300,
	})

	summary, err := store.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}

	if summary.TotalInput != 1100 {
		t.Errorf("TotalInput: expected 1100, got %d", summary.TotalInput)
	}
	if summary.TotalOutput != 600 {
		t.Errorf("TotalOutput: expected 600, got %d", summary.TotalOutput)
	}
	if summary.TotalRequests != 4 {
		t.Errorf("TotalRequests: expected 4, got %d", summary.TotalRequests)
	}

	if len(summary.ByProvider) != 2 {
		t.Fatalf("ByProvider: expected 2 providers, got %d", len(summary.ByProvider))
	}
	claude := summary.ByProvider["claude"]
	if claude.InputTokens != 300 || claude.OutputTokens != 150 || claude.RequestCount != 2 {
		t.Errorf("claude stats: input=%d, output=%d, count=%d", claude.InputTokens, claude.OutputTokens, claude.RequestCount)
	}
	glm := summary.ByProvider["glm"]
	if glm.InputTokens != 800 || glm.OutputTokens != 450 || glm.RequestCount != 2 {
		t.Errorf("glm stats: input=%d, output=%d, count=%d", glm.InputTokens, glm.OutputTokens, glm.RequestCount)
	}

	if len(summary.ByModel) != 2 {
		t.Fatalf("ByModel: expected 2 models, got %d", len(summary.ByModel))
	}
	sonnetModel := summary.ByModel["claude-sonnet-4-6"]
	if sonnetModel.RequestCount != 3 {
		t.Errorf("claude-sonnet-4-6 requests: expected 3, got %d", sonnetModel.RequestCount)
	}
	opusModel := summary.ByModel["claude-opus-4"]
	if opusModel.RequestCount != 1 {
		t.Errorf("claude-opus-4 requests: expected 1, got %d", opusModel.RequestCount)
	}

	if len(summary.ByTier) != 2 {
		t.Fatalf("ByTier: expected 2 tiers, got %d", len(summary.ByTier))
	}
	sonnetTier := summary.ByTier["sonnet"]
	if sonnetTier.RequestCount != 3 {
		t.Errorf("sonnet tier requests: expected 3, got %d", sonnetTier.RequestCount)
	}
	opusTier := summary.ByTier["opus"]
	if opusTier.RequestCount != 1 {
		t.Errorf("opus tier requests: expected 1, got %d", opusTier.RequestCount)
	}
}

func TestSummary_EmptyModelExcluded(t *testing.T) {
	store := newTestStore(t)

	insertDirect(t, store, RequestRecord{
		Provider: "claude", RequestedModel: "", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 100, OutputTokens: 50,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
		Tier: "sonnet", InputTokens: 200, OutputTokens: 100,
	})

	summary, err := store.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}

	if len(summary.ByModel) != 1 {
		t.Errorf("ByModel: expected 1 model (empty excluded), got %d", len(summary.ByModel))
	}
	if summary.TotalRequests != 2 {
		t.Errorf("TotalRequests: expected 2, got %d", summary.TotalRequests)
	}
}

func TestTimeSeries_EmptyDB(t *testing.T) {
	store := newTestStore(t)

	for _, rangeStr := range []string{"1h", "24h", "7d"} {
		points, err := store.TimeSeries(rangeStr)
		if err != nil {
			t.Fatalf("TimeSeries(%s): %v", rangeStr, err)
		}
		if len(points) != 0 {
			t.Errorf("TimeSeries(%s): expected 0 points, got %d", rangeStr, len(points))
		}
	}
}

func TestTimeSeries_WithData(t *testing.T) {
	store := newTestStore(t)

	now := time.Now().UTC()

	insertDirect(t, store, RequestRecord{
		Timestamp: now.Add(-30 * time.Minute),
		Provider:  "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 100, OutputTokens: 50,
	})
	insertDirect(t, store, RequestRecord{
		Timestamp: now.Add(-29 * time.Minute),
		Provider:  "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 200, OutputTokens: 100,
	})
	insertDirect(t, store, RequestRecord{
		Timestamp: now.Add(-5 * time.Minute),
		Provider:  "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
		Tier: "sonnet", InputTokens: 300, OutputTokens: 150,
	})

	points, err := store.TimeSeries("1h")
	if err != nil {
		t.Fatalf("TimeSeries(1h): %v", err)
	}

	if len(points) == 0 {
		t.Fatal("TimeSeries(1h): expected at least 1 point")
	}

	for i := 1; i < len(points); i++ {
		if points[i].Timestamp.Before(points[i-1].Timestamp) {
			t.Errorf("points not in chronological order: %v before %v", points[i].Timestamp, points[i-1].Timestamp)
		}
	}

	totalInput := 0
	totalOutput := 0
	for _, p := range points {
		totalInput += p.InputTokens
		totalOutput += p.OutputTokens
	}
	if totalInput != 600 {
		t.Errorf("total input across points: expected 600, got %d", totalInput)
	}
	if totalOutput != 300 {
		t.Errorf("total output across points: expected 300, got %d", totalOutput)
	}
}

func TestTimeSeries_DefaultRange(t *testing.T) {
	store := newTestStore(t)

	points, err := store.TimeSeries("invalid")
	if err != nil {
		t.Fatalf("TimeSeries(invalid): %v", err)
	}
	_ = points
}

func TestRecentRequests_EmptyDB(t *testing.T) {
	store := newTestStore(t)

	requests, err := store.RecentRequests(10)
	if err != nil {
		t.Fatalf("RecentRequests: %v", err)
	}
	if len(requests) != 0 {
		t.Errorf("expected 0 requests, got %d", len(requests))
	}
}

func TestRecentRequests_Ordering(t *testing.T) {
	store := newTestStore(t)

	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		insertDirect(t, store, RequestRecord{
			Timestamp: now.Add(time.Duration(i) * time.Minute),
			Provider:  "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
			Tier: "sonnet", InputTokens: (i + 1) * 100, OutputTokens: (i + 1) * 50,
		})
	}

	requests, err := store.RecentRequests(3)
	if err != nil {
		t.Fatalf("RecentRequests: %v", err)
	}
	if len(requests) != 3 {
		t.Fatalf("expected 3 requests, got %d", len(requests))
	}

	if requests[0].InputTokens != 500 {
		t.Errorf("first request should be most recent: expected input=500, got %d", requests[0].InputTokens)
	}
	if requests[2].InputTokens != 300 {
		t.Errorf("third request: expected input=300, got %d", requests[2].InputTokens)
	}
}

func TestRecentRequests_LimitBounds(t *testing.T) {
	store := newTestStore(t)

	insertDirect(t, store, RequestRecord{
		Provider: "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 100, OutputTokens: 50,
	})

	requests, err := store.RecentRequests(0)
	if err != nil {
		t.Fatalf("RecentRequests(0): %v", err)
	}
	if len(requests) != 1 {
		t.Errorf("limit=0 should default to 50, got %d results", len(requests))
	}

	requests, err = store.RecentRequests(-1)
	if err != nil {
		t.Fatalf("RecentRequests(-1): %v", err)
	}
	if len(requests) != 1 {
		t.Errorf("limit=-1 should default to 50, got %d results", len(requests))
	}

	requests, err = store.RecentRequests(1000)
	if err != nil {
		t.Fatalf("RecentRequests(1000): %v", err)
	}
	if len(requests) != 1 {
		t.Errorf("limit=1000 capped at 500, got %d results", len(requests))
	}
}

func TestRecentRequests_FieldValues(t *testing.T) {
	store := newTestStore(t)

	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
		Tier: "sonnet", InputTokens: 1000, OutputTokens: 500,
	})

	requests, err := store.RecentRequests(1)
	if err != nil {
		t.Fatalf("RecentRequests: %v", err)
	}
	if len(requests) != 1 {
		t.Fatalf("expected 1, got %d", len(requests))
	}

	req := requests[0]
	if req.Provider != "glm" {
		t.Errorf("Provider: expected glm, got %s", req.Provider)
	}
	if req.RequestedModel != "claude-sonnet-4-6" {
		t.Errorf("RequestedModel: expected claude-sonnet-4-6, got %s", req.RequestedModel)
	}
	if req.RoutedModel != "glm-5" {
		t.Errorf("RoutedModel: expected glm-5, got %s", req.RoutedModel)
	}
	if req.Tier != "sonnet" {
		t.Errorf("Tier: expected sonnet, got %s", req.Tier)
	}
	if req.InputTokens != 1000 {
		t.Errorf("InputTokens: expected 1000, got %d", req.InputTokens)
	}
	if req.OutputTokens != 500 {
		t.Errorf("OutputTokens: expected 500, got %d", req.OutputTokens)
	}
}

func TestLegacySummary_EmptyDB(t *testing.T) {
	store := newTestStore(t)

	legacy, err := store.LegacySummary()
	if err != nil {
		t.Fatalf("LegacySummary: %v", err)
	}
	if len(legacy) != 0 {
		t.Errorf("expected empty map, got %d entries", len(legacy))
	}
}

func TestLegacySummary_BackwardCompat(t *testing.T) {
	store := newTestStore(t)

	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
		Tier: "sonnet", InputTokens: 100, OutputTokens: 50,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
		Tier: "sonnet", InputTokens: 200, OutputTokens: 100,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "glm", RequestedModel: "claude-opus-4", RoutedModel: "glm-5",
		Tier: "opus", InputTokens: 500, OutputTokens: 300,
	})
	insertDirect(t, store, RequestRecord{
		Provider: "claude", RequestedModel: "claude-opus-4", RoutedModel: "claude-opus-4",
		Tier: "opus", InputTokens: 1000, OutputTokens: 600,
	})

	legacy, err := store.LegacySummary()
	if err != nil {
		t.Fatalf("LegacySummary: %v", err)
	}

	glm, ok := legacy["glm"]
	if !ok {
		t.Fatal("expected glm in legacy summary")
	}
	if glm.TotalInput != 800 {
		t.Errorf("glm TotalInput: expected 800, got %d", glm.TotalInput)
	}
	if glm.TotalOutput != 450 {
		t.Errorf("glm TotalOutput: expected 450, got %d", glm.TotalOutput)
	}
	if glm.RequestCount != 3 {
		t.Errorf("glm RequestCount: expected 3, got %d", glm.RequestCount)
	}

	if glm.ByTier == nil {
		t.Fatal("glm ByTier should not be nil")
	}
	// ByTier = SUM(input) + SUM(output) per tier: sonnet=(100+50)+(200+100)=450, opus=(500+300)=800
	if glm.ByTier["sonnet"] != 450 {
		t.Errorf("glm sonnet tier: expected 450, got %d", glm.ByTier["sonnet"])
	}
	if glm.ByTier["opus"] != 800 {
		t.Errorf("glm opus tier: expected 800, got %d", glm.ByTier["opus"])
	}

	claude, ok := legacy["claude"]
	if !ok {
		t.Fatal("expected claude in legacy summary")
	}
	if claude.TotalInput != 1000 {
		t.Errorf("claude TotalInput: expected 1000, got %d", claude.TotalInput)
	}
	if claude.RequestCount != 1 {
		t.Errorf("claude RequestCount: expected 1, got %d", claude.RequestCount)
	}
}

func TestRecord_AsyncWrite(t *testing.T) {
	store := newTestStore(t)

	for i := 0; i < 200; i++ {
		err := store.Record(RequestRecord{
			Provider: "glm", RequestedModel: "claude-sonnet-4-6", RoutedModel: "glm-5",
			Tier: "sonnet", InputTokens: 10, OutputTokens: 5,
		})
		if err != nil {
			t.Fatalf("Record: %v", err)
		}
	}

	time.Sleep(6 * time.Second)

	summary, err := store.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if summary.TotalRequests != 200 {
		t.Errorf("TotalRequests after async: expected 200, got %d", summary.TotalRequests)
	}
}

func TestRecord_SetsTimestampWhenZero(t *testing.T) {
	store := newTestStore(t)

	rec := RequestRecord{
		Provider: "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
		Tier: "sonnet", InputTokens: 999, OutputTokens: 999,
	}
	if !rec.Timestamp.IsZero() {
		t.Fatal("precondition: timestamp should be zero before Record")
	}

	store.Record(rec)

	for i := 0; i < 100; i++ {
		store.Record(RequestRecord{Provider: "claude", Tier: "sonnet"})
	}
	time.Sleep(6 * time.Second)

	var tsStr string
	err := store.db.QueryRow(
		`SELECT timestamp FROM requests WHERE input_tokens = 999 LIMIT 1`,
	).Scan(&tsStr)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if tsStr == "" {
		t.Error("timestamp column should not be empty for auto-set record")
	}
}

func TestConcurrentWrites(t *testing.T) {
	store := newTestStore(t)

	var wg sync.WaitGroup
	n := 10
	perGoroutine := 50

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				store.Record(RequestRecord{
					Provider: "claude", RequestedModel: "claude-sonnet-4-6", RoutedModel: "claude-sonnet-4-6",
					Tier: "sonnet", InputTokens: 10, OutputTokens: 5,
				})
			}
		}(i)
	}
	wg.Wait()

	time.Sleep(6 * time.Second)

	summary, err := store.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}

	expected := n * perGoroutine
	if summary.TotalRequests != expected {
		t.Errorf("TotalRequests after concurrent writes: expected %d, got %d", expected, summary.TotalRequests)
	}
}

func TestTimeSeries_RangeValues(t *testing.T) {
	store := newTestStore(t)

	now := time.Now().UTC()

	insertDirect(t, store, RequestRecord{
		Timestamp: now.Add(-30 * time.Minute),
		Provider:  "claude", Tier: "sonnet", InputTokens: 100, OutputTokens: 50,
	})
	insertDirect(t, store, RequestRecord{
		Timestamp: now.Add(-3 * time.Hour),
		Provider:  "claude", Tier: "sonnet", InputTokens: 200, OutputTokens: 100,
	})
	insertDirect(t, store, RequestRecord{
		Timestamp: now.Add(-48 * time.Hour),
		Provider:  "claude", Tier: "sonnet", InputTokens: 300, OutputTokens: 150,
	})

	points1h, err := store.TimeSeries("1h")
	if err != nil {
		t.Fatalf("TimeSeries(1h): %v", err)
	}
	total1h := 0
	for _, p := range points1h {
		total1h += p.InputTokens
	}
	if total1h != 100 {
		t.Errorf("1h total input: expected 100, got %d", total1h)
	}

	points24h, err := store.TimeSeries("24h")
	if err != nil {
		t.Fatalf("TimeSeries(24h): %v", err)
	}
	total24h := 0
	for _, p := range points24h {
		total24h += p.InputTokens
	}
	if total24h != 300 {
		t.Errorf("24h total input: expected 300, got %d", total24h)
	}

	points7d, err := store.TimeSeries("7d")
	if err != nil {
		t.Fatalf("TimeSeries(7d): %v", err)
	}
	total7d := 0
	for _, p := range points7d {
		total7d += p.InputTokens
	}
	if total7d != 600 {
		t.Errorf("7d total input: expected 600, got %d", total7d)
	}
}

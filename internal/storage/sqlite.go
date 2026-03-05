package storage

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore implements the Store interface using SQLite.
type SQLiteStore struct {
	db         *sql.DB
	path       string
	recordChan chan RequestRecord
	done       chan struct{}
}

// NewSQLiteStore creates a new SQLite-backed store.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Enable WAL mode for better concurrent performance
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable WAL: %w", err)
	}

	// Set busy timeout to 5 seconds
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set busy timeout: %w", err)
	}

	// Create schema
	schema := `
	CREATE TABLE IF NOT EXISTS requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		uuid TEXT,
		timestamp DATETIME DEFAULT (datetime('now')),
		provider TEXT NOT NULL,
		requested_model TEXT NOT NULL DEFAULT '',
		routed_model TEXT NOT NULL DEFAULT '',
		tier TEXT NOT NULL,
		input_tokens INTEGER NOT NULL DEFAULT 0,
		output_tokens INTEGER NOT NULL DEFAULT 0,
		latency_ms INTEGER DEFAULT 0,
		error TEXT DEFAULT '',
		feedback_rating INTEGER
	);
	CREATE INDEX IF NOT EXISTS idx_requests_uuid ON requests(uuid);
	CREATE INDEX IF NOT EXISTS idx_requests_timestamp ON requests(timestamp);
	CREATE INDEX IF NOT EXISTS idx_requests_provider ON requests(provider);

	CREATE TABLE IF NOT EXISTS provider_metrics (
		provider_id TEXT PRIMARY KEY,
		intelligence REAL DEFAULT 0.5,
		stability REAL DEFAULT 0.9,
		success_rate REAL DEFAULT 1.0,
		total_requests INTEGER DEFAULT 0,
		total_errors INTEGER DEFAULT 0,
		last_updated DATETIME DEFAULT (datetime('now'))
	);
	`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}

	// Migrate old schema if needed (adding columns)
	columns := map[string]string{
		"uuid":            "TEXT",
		"latency_ms":      "INTEGER DEFAULT 0",
		"error":           "TEXT DEFAULT ''",
		"feedback_rating": "INTEGER",
	}
	for col, typ := range columns {
		query := fmt.Sprintf("ALTER TABLE requests ADD COLUMN %s %s", col, typ)
		if _, err := db.Exec(query); err != nil {
			if !strings.Contains(err.Error(), "duplicate column") {
				log.Printf("[storage] migration error for %s: %v", col, err)
			}
		}
	}

	store := &SQLiteStore{
		db:         db,
		path:       dbPath,
		recordChan: make(chan RequestRecord, 1000),
		done:       make(chan struct{}),
	}

	// Start async writer goroutine
	go store.writer()

	return store, nil
}

// writer processes records from the channel asynchronously.
func (s *SQLiteStore) writer() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	batch := make([]RequestRecord, 0, 100)

	for {
		select {
		case rec, ok := <-s.recordChan:
			if !ok {
				// Channel closed, flush remaining batch
				if len(batch) > 0 {
					s.flush(batch)
				}
				return
			}
			batch = append(batch, rec)
			if len(batch) >= 100 {
				s.flush(batch)
				batch = make([]RequestRecord, 0, 100)
			}

		case <-ticker.C:
			if len(batch) > 0 {
				s.flush(batch)
				batch = make([]RequestRecord, 0, 100)
			}

		case <-s.done:
			if len(batch) > 0 {
				s.flush(batch)
			}
			return
		}
	}
}

// flush writes a batch of records to the database.
func (s *SQLiteStore) flush(records []RequestRecord) {
	tx, err := s.db.Begin()
	if err != nil {
		log.Printf("[storage] failed to begin transaction: %v", err)
		return
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO requests (uuid, timestamp, provider, requested_model, routed_model, tier, input_tokens, output_tokens, latency_ms, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		log.Printf("[storage] failed to prepare statement: %v", err)
		return
	}
	defer stmt.Close()

	for _, rec := range records {
		_, err := stmt.Exec(
			rec.UUID,
			rec.Timestamp.UTC().Format("2006-01-02 15:04:05"),
			rec.Provider,
			rec.RequestedModel,
			rec.RoutedModel,
			rec.Tier,
			rec.InputTokens,
			rec.OutputTokens,
			rec.LatencyMs,
			rec.Error,
		)
		if err != nil {
			log.Printf("[storage] failed to insert record: %v", err)
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("[storage] failed to commit transaction: %v", err)
	}
}

// UpdateMetrics updates the dynamic metrics for a provider.
// incrementRequests/incrementError control whether counters are bumped (only on actual new requests, not feedback updates).
func (s *SQLiteStore) UpdateMetrics(providerID string, intelligence, stability, successRate float64, incrementRequests, incrementError bool) error {
	reqInc := 0
	if incrementRequests {
		reqInc = 1
	}
	errInc := 0
	if incrementError {
		errInc = 1
	}

	query := `
		INSERT INTO provider_metrics (provider_id, intelligence, stability, success_rate, total_requests, total_errors, last_updated)
		VALUES (?, ?, ?, ?, ?, ?, datetime('now'))
		ON CONFLICT(provider_id) DO UPDATE SET
			intelligence = ?,
			stability = ?,
			success_rate = ?,
			total_requests = total_requests + ?,
			total_errors = total_errors + ?,
			last_updated = datetime('now')
	`
	_, err := s.db.Exec(query,
		providerID, intelligence, stability, successRate, reqInc, errInc,
		intelligence, stability, successRate, reqInc, errInc,
	)
	return err
}

// GetProviderForRequest looks up the provider that handled a specific request by UUID.
func (s *SQLiteStore) GetProviderForRequest(requestID string) (string, error) {
	var provider string
	err := s.db.QueryRow(`SELECT provider FROM requests WHERE uuid = ? LIMIT 1`, requestID).Scan(&provider)
	if err != nil {
		return "", err
	}
	return provider, nil
}

// GetMetrics retrieves current metrics for all providers.
func (s *SQLiteStore) GetMetrics() (map[string]*ProviderMetrics, error) {
	rows, err := s.db.Query(`
		SELECT provider_id, intelligence, stability, success_rate, total_requests, total_errors, last_updated
		FROM provider_metrics
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	metrics := make(map[string]*ProviderMetrics)
	for rows.Next() {
		m := &ProviderMetrics{}
		var lastUpdated string
		if err := rows.Scan(&m.ProviderID, &m.Intelligence, &m.Stability, &m.SuccessRate, &m.TotalRequests, &m.TotalErrors, &lastUpdated); err != nil {
			continue
		}
		m.LastUpdated, _ = time.Parse("2006-01-02 15:04:05", lastUpdated)
		metrics[m.ProviderID] = m
	}
	return metrics, nil
}

// GetMetricsForProvider retrieves metrics for a single provider.
func (s *SQLiteStore) GetMetricsForProvider(providerID string) (*ProviderMetrics, error) {
	m := &ProviderMetrics{}
	var lastUpdated string
	err := s.db.QueryRow(`
		SELECT provider_id, intelligence, stability, success_rate, total_requests, total_errors, last_updated
		FROM provider_metrics WHERE provider_id = ?
	`, providerID).Scan(&m.ProviderID, &m.Intelligence, &m.Stability, &m.SuccessRate, &m.TotalRequests, &m.TotalErrors, &lastUpdated)
	if err != nil {
		return nil, err
	}
	m.LastUpdated, _ = time.Parse("2006-01-02 15:04:05", lastUpdated)
	return m, nil
}

// RecordFeedback stores user feedback for a specific request.
func (s *SQLiteStore) RecordFeedback(requestID string, rating int) error {
	_, err := s.db.Exec(`UPDATE requests SET feedback_rating = ? WHERE uuid = ?`, rating, requestID)
	return err
}

// Record stores a request record asynchronously.
func (s *SQLiteStore) Record(req RequestRecord) error {
	if req.Timestamp.IsZero() {
		req.Timestamp = time.Now()
	}

	select {
	case s.recordChan <- req:
		return nil
	default:
		// Channel full, drop record but log warning
		log.Printf("[storage] record channel full, dropping record")
		return nil
	}
}

// Summary returns aggregated dashboard statistics.
func (s *SQLiteStore) Summary() (*DashboardSummary, error) {
	summary := &DashboardSummary{
		ByProvider: make(map[string]*ProviderStat),
		ByModel:    make(map[string]*ModelStat),
		ByTier:     make(map[string]*TierStat),
	}

	// Total aggregates
	row := s.db.QueryRow(`
		SELECT COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0), COUNT(*)
		FROM requests
	`)
	if err := row.Scan(&summary.TotalInput, &summary.TotalOutput, &summary.TotalRequests); err != nil {
		return nil, fmt.Errorf("query totals: %w", err)
	}

	// By provider
	rows, err := s.db.Query(`
		SELECT provider, SUM(input_tokens), SUM(output_tokens), COUNT(*)
		FROM requests
		GROUP BY provider
	`)
	if err != nil {
		return nil, fmt.Errorf("query by provider: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var provider string
		stats := &ProviderStat{}
		if err := rows.Scan(&provider, &stats.InputTokens, &stats.OutputTokens, &stats.RequestCount); err != nil {
			continue
		}
		summary.ByProvider[provider] = stats
	}

	// By requested model
	rows, err = s.db.Query(`
		SELECT requested_model, SUM(input_tokens), SUM(output_tokens), COUNT(*)
		FROM requests
		WHERE requested_model != ''
		GROUP BY requested_model
	`)
	if err != nil {
		return nil, fmt.Errorf("query by model: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var model string
		stats := &ModelStat{}
		if err := rows.Scan(&model, &stats.InputTokens, &stats.OutputTokens, &stats.RequestCount); err != nil {
			continue
		}
		summary.ByModel[model] = stats
	}

	// By tier
	rows, err = s.db.Query(`
		SELECT tier, SUM(input_tokens), SUM(output_tokens), COUNT(*)
		FROM requests
		GROUP BY tier
	`)
	if err != nil {
		return nil, fmt.Errorf("query by tier: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tier string
		stats := &TierStat{}
		if err := rows.Scan(&tier, &stats.InputTokens, &stats.OutputTokens, &stats.RequestCount); err != nil {
			continue
		}
		summary.ByTier[tier] = stats
	}

	return summary, nil
}

// TimeSeries returns time-bucketed token usage data.
func (s *SQLiteStore) TimeSeries(rangeStr string) ([]TimePoint, error) {
	var interval string
	switch rangeStr {
	case "1h":
		interval = "1 minute"
	case "24h":
		interval = "15 minutes"
	case "7d":
		interval = "1 hour"
	default:
		interval = "15 minutes"
	}

	query := fmt.Sprintf(`
		SELECT 
			datetime((strftime('%%s', timestamp) / %d) * %d, 'unixepoch') as bucket,
			SUM(input_tokens),
			SUM(output_tokens)
		FROM requests
		WHERE timestamp > datetime('now', '-%s')
		GROUP BY bucket
		ORDER BY bucket
	`, getIntervalSeconds(interval), getIntervalSeconds(interval), getRangeDuration(rangeStr))

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("query timeseries: %w", err)
	}
	defer rows.Close()

	var points []TimePoint
	for rows.Next() {
		var point TimePoint
		var timestampStr string
		if err := rows.Scan(&timestampStr, &point.InputTokens, &point.OutputTokens); err != nil {
			continue
		}
		timestamp, _ := time.Parse("2006-01-02 15:04:05", timestampStr)
		point.Timestamp = timestamp
		points = append(points, point)
	}

	return points, nil
}

func getIntervalSeconds(interval string) int {
	switch interval {
	case "1 minute":
		return 60
	case "15 minutes":
		return 900
	case "1 hour":
		return 3600
	default:
		return 900
	}
}

func getRangeDuration(rangeStr string) string {
	switch rangeStr {
	case "1h":
		return "1 hour"
	case "24h":
		return "24 hours"
	case "7d":
		return "7 days"
	default:
		return "24 hours"
	}
}

// RecentRequests returns the most recent request records.
func (s *SQLiteStore) RecentRequests(limit int) ([]RequestRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := s.db.Query(`
		SELECT uuid, timestamp, provider, requested_model, routed_model, tier, input_tokens, output_tokens
		FROM requests
		ORDER BY timestamp DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent: %w", err)
	}
	defer rows.Close()

	var requests []RequestRecord
	for rows.Next() {
		var req RequestRecord
		var timestampStr string
		var uuid sql.NullString
		if err := rows.Scan(&uuid, &timestampStr, &req.Provider, &req.RequestedModel, &req.RoutedModel, &req.Tier, &req.InputTokens, &req.OutputTokens); err != nil {
			continue
		}
		if uuid.Valid {
			req.UUID = uuid.String
		}
		req.Timestamp, _ = time.Parse("2006-01-02 15:04:05", timestampStr)
		requests = append(requests, req)
	}

	return requests, nil
}

// LegacySummary returns aggregated data in backward-compatible format.
func (s *SQLiteStore) LegacySummary() (map[string]*LegacyProviderStats, error) {
	result := make(map[string]*LegacyProviderStats)

	rows, err := s.db.Query(`
		SELECT provider, SUM(input_tokens), SUM(output_tokens), COUNT(*)
		FROM requests
		GROUP BY provider
	`)
	if err != nil {
		return nil, fmt.Errorf("query legacy: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var provider string
		stats := &LegacyProviderStats{ByTier: make(map[string]int)}
		if err := rows.Scan(&provider, &stats.TotalInput, &stats.TotalOutput, &stats.RequestCount); err != nil {
			continue
		}
		result[provider] = stats
	}

	// Get tier breakdown per provider
	for provider := range result {
		tierRows, err := s.db.Query(`
			SELECT tier, SUM(input_tokens) + SUM(output_tokens)
			FROM requests
			WHERE provider = ?
			GROUP BY tier
		`, provider)
		if err != nil {
			continue
		}

		for tierRows.Next() {
			var tier string
			var total int
			if err := tierRows.Scan(&tier, &total); err != nil {
				continue
			}
			result[provider].ByTier[tier] = total
		}
		tierRows.Close()
	}

	return result, nil
}

// Close shuts down the store and flushes pending writes.
func (s *SQLiteStore) Close() error {
	close(s.done)
	close(s.recordChan)
	return s.db.Close()
}

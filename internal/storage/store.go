package storage

import "time"

// Store defines the interface for token usage storage and retrieval.
type Store interface {
	// Record stores a single request record with token usage.
	Record(req RequestRecord) error

	// Summary returns aggregated dashboard data across all requests.
	Summary() (*DashboardSummary, error)

	// TimeSeries returns time-bucketed token usage data for the specified range.
	// rangeStr can be "1h", "24h", or "7d".
	TimeSeries(rangeStr string) ([]TimePoint, error)

	// RecentRequests returns the most recent requests up to the specified limit.
	RecentRequests(limit int) ([]RequestRecord, error)

	// LegacySummary returns aggregated data in the legacy ProviderStats format
	// for backward compatibility with existing /api/stats endpoint.
	LegacySummary() (map[string]*LegacyProviderStats, error)

	// GetProviderForRequest looks up the provider that handled a specific request UUID.
	GetProviderForRequest(requestID string) (string, error)

	// UpdateMetrics updates the dynamic metrics for a provider.
	UpdateMetrics(providerID string, intelligence, stability, successRate float64, incrementRequests, incrementError bool) error

	// GetMetrics retrieves current metrics for all providers.
	GetMetrics() (map[string]*ProviderMetrics, error)

	// GetMetricsForProvider retrieves metrics for a single provider.
	GetMetricsForProvider(providerID string) (*ProviderMetrics, error)

	// RecordFeedback stores user feedback for a specific request.
	RecordFeedback(requestID string, rating int) error

	// Close closes the storage connection and flushes any pending writes.
	Close() error
}

// RequestRecord represents a single API request with token usage.
type RequestRecord struct {
	UUID           string    `json:"uuid"`
	Timestamp      time.Time `json:"timestamp"`
	Provider       string    `json:"provider"`
	RequestedModel string    `json:"requested_model"`
	RoutedModel    string    `json:"routed_model"`
	Tier           string    `json:"tier"`
	InputTokens    int       `json:"input_tokens"`
	OutputTokens   int       `json:"output_tokens"`
	LatencyMs      int       `json:"latency_ms"`
	Error          string    `json:"error,omitempty"`
}

// DefaultProviderMetrics returns initial metrics for a new/unknown provider.
func DefaultProviderMetrics() *ProviderMetrics {
	return &ProviderMetrics{Intelligence: 0.5, Stability: 0.9, SuccessRate: 1.0}
}

// ProviderMetrics contains dynamic routing metrics for a provider.
type ProviderMetrics struct {
	ProviderID    string    `json:"provider_id"`
	Intelligence  float64   `json:"intelligence"`
	Stability     float64   `json:"stability"`
	SuccessRate   float64   `json:"success_rate"`
	TotalRequests int       `json:"total_requests"`
	TotalErrors   int       `json:"total_errors"`
	LastUpdated   time.Time `json:"last_updated"`
}

// DashboardSummary contains aggregated statistics for the dashboard.
type DashboardSummary struct {
	TotalInput    int                      `json:"total_input"`
	TotalOutput   int                      `json:"total_output"`
	TotalRequests int                      `json:"total_requests"`
	ByProvider    map[string]*ProviderStat `json:"by_provider"`
	ByModel       map[string]*ModelStat    `json:"by_model"`
	ByTier        map[string]*TierStat     `json:"by_tier"`
}

// ProviderStat contains aggregated stats for a single provider.
type ProviderStat struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	RequestCount int `json:"request_count"`
}

// ModelStat contains aggregated stats for a single model.
type ModelStat struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	RequestCount int `json:"request_count"`
}

// TierStat contains aggregated stats for a single tier.
type TierStat struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	RequestCount int `json:"request_count"`
}

// TimePoint represents a single data point in a time-series.
type TimePoint struct {
	Timestamp    time.Time `json:"timestamp"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
}

// LegacyProviderStats matches the existing ProviderStats shape from logging.TokenStats
// for backward compatibility with the /api/stats endpoint.
type LegacyProviderStats struct {
	TotalInput   int            `json:"total_input"`
	TotalOutput  int            `json:"total_output"`
	RequestCount int            `json:"request_count"`
	ByTier       map[string]int `json:"by_tier"`
}

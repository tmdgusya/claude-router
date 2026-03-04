/**
 * Dashboard API TypeScript types
 * Mirrors the Go backend types from internal/storage/store.go
 */

/** ProviderStat contains aggregated stats for a single provider. */
export interface ProviderStat {
  input_tokens: number;
  output_tokens: number;
  request_count: number;
}

/** ModelStat contains aggregated stats for a single model. */
export interface ModelStat {
  input_tokens: number;
  output_tokens: number;
  request_count: number;
}

/** TierStat contains aggregated stats for a single tier. */
export interface TierStat {
  input_tokens: number;
  output_tokens: number;
  request_count: number;
}

/** DashboardSummary contains aggregated statistics for the dashboard. */
export interface DashboardSummary {
  total_input: number;
  total_output: number;
  total_requests: number;
  by_provider: Record<string, ProviderStat>;
  by_model: Record<string, ModelStat>;
  by_tier: Record<string, TierStat>;
}

/** RequestRecord represents a single API request with token usage. */
export interface RequestRecord {
  timestamp: string;
  provider: string;
  requested_model: string;
  routed_model: string;
  tier: string;
  input_tokens: number;
  output_tokens: number;
}

/** TimePoint represents a single data point in a time-series. */
export interface TimePoint {
  timestamp: string;
  input_tokens: number;
  output_tokens: number;
  provider: string;
  model: string;
}

/** TimeSeriesResponse contains time-series data. */
export interface TimeSeriesResponse {
  range: string;
  points: TimePoint[];
}

/** RequestsResponse contains recent request records. */
export interface RequestsResponse {
  requests: RequestRecord[];
  limit: number;
}

/** API error response. */
export interface APIError {
  error: string;
}

/** Time range options for time-series data. */
export type TimeRange = '1h' | '24h' | '7d';

/** Status response from /api/health */
export interface HealthStatus {
  status: 'ok';
}

/** Status response from /api/status */
export interface StatusResponse {
  current_task: string;
  stats: Record<string, unknown>;
}

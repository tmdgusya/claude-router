import type {
  DashboardSummary,
  TimeSeriesResponse,
  RequestsResponse,
  TimeRange,
  HealthStatus,
  StatusResponse,
  APIError,
} from '@/types/dashboard';

const API_BASE_URL = import.meta.env.VITE_API_URL || '';

/**
 * Generic API error class
 */
export class APIErrorClass extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'APIError';
    this.status = status;
  }
}

/**
 * Generic fetch wrapper with error handling
 */
async function fetchJSON<T>(url: string, options?: RequestInit): Promise<T> {
  const response = await fetch(url, {
    headers: {
      'Content-Type': 'application/json',
      ...options?.headers,
    },
    ...options,
  });

  if (!response.ok) {
    const errorData = await response.json().catch(() => ({ error: 'Unknown error' })) as APIError;
    throw new APIErrorClass(
      errorData.error || `HTTP ${response.status}`,
      response.status
    );
  }

  return response.json() as Promise<T>;
}

/**
 * Dashboard API client
 */
export const dashboardAPI = {
  /**
   * Fetch dashboard summary statistics
   * GET /api/dashboard/summary
   */
  getSummary: (): Promise<DashboardSummary> =>
    fetchJSON<DashboardSummary>(`${API_BASE_URL}/api/dashboard/summary`),

  /**
   * Fetch time-series data
   * GET /api/dashboard/timeseries?range=1h|24h|7d
   */
  getTimeSeries: (range: TimeRange = '1h'): Promise<TimeSeriesResponse> =>
    fetchJSON<TimeSeriesResponse>(
      `${API_BASE_URL}/api/dashboard/timeseries?range=${encodeURIComponent(range)}`
    ),

  /**
   * Fetch recent requests
   * GET /api/dashboard/requests?limit=50
   */
  getRequests: (limit: number = 50): Promise<RequestsResponse> =>
    fetchJSON<RequestsResponse>(
      `${API_BASE_URL}/api/dashboard/requests?limit=${limit}`
    ),
};

/**
 * Status/Health API client
 */
export const statusAPI = {
  /**
   * Health check
   * GET /api/health
   */
  health: (): Promise<HealthStatus> =>
    fetchJSON<HealthStatus>(`${API_BASE_URL}/api/health`),

  /**
   * Get system status
   * GET /api/status
   */
  getStatus: (): Promise<StatusResponse> =>
    fetchJSON<StatusResponse>(`${API_BASE_URL}/api/status`),
};

/**
 * Combined API export
 */
export const api = {
  dashboard: dashboardAPI,
  status: statusAPI,
};

export default api;

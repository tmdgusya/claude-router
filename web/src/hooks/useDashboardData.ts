import { useState, useEffect, useCallback, useRef } from 'react';
import { dashboardAPI, statusAPI, APIErrorClass } from '@/lib/api';
import type {
  DashboardSummary,
  TimeSeriesResponse,
  RequestsResponse,
  TimeRange,
} from '@/types/dashboard';

/**
 * Loading state type
 */
type LoadingState = 'idle' | 'loading' | 'success' | 'error';

/**
 * Dashboard data hook state
 */
interface DashboardState {
  summary: DashboardSummary | null;
  timeSeries: TimeSeriesResponse | null;
  requests: RequestsResponse | null;
  loading: LoadingState;
  error: string | null;
  isHealthy: boolean;
}

/**
 * Options for useDashboardData hook
 */
interface UseDashboardDataOptions {
  /** Auto-refresh interval in milliseconds (default: 30000 = 30s) */
  refreshInterval?: number;
  /** Whether to enable auto-refresh (default: true) */
  autoRefresh?: boolean;
  /** Time range for time-series data (default: '1h') */
  timeRange?: TimeRange;
  /** Number of recent requests to fetch (default: 50) */
  requestLimit?: number;
  /** Whether to fetch health status on mount (default: true) */
  checkHealth?: boolean;
}

/**
 * Custom hook for fetching and managing dashboard data
 *
 * @example
 * const { summary, loading, error, refresh } = useDashboardData({
 *   refreshInterval: 60000,
 *   timeRange: '24h',
 * });
 */
export function useDashboardData(options: UseDashboardDataOptions = {}) {
  const {
    refreshInterval = 30000,
    autoRefresh = true,
    timeRange = '1h',
    requestLimit = 50,
    checkHealth: shouldCheckHealth = true,
  } = options;

  const [state, setState] = useState<DashboardState>({
    summary: null,
    timeSeries: null,
    requests: null,
    loading: 'idle',
    error: null,
    isHealthy: true,
  });

  const abortControllerRef = useRef<AbortController | null>(null);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  /**
   * Fetch all dashboard data
   */
  const fetchDashboardData = useCallback(async () => {
    // Cancel any in-flight requests
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }
    abortControllerRef.current = new AbortController();

    setState((prev) => ({ ...prev, loading: 'loading', error: null }));

    try {
      const [summaryData, timeSeriesData, requestsData] = await Promise.all([
        dashboardAPI.getSummary(),
        dashboardAPI.getTimeSeries(timeRange),
        dashboardAPI.getRequests(requestLimit),
      ]);

      setState({
        summary: summaryData,
        timeSeries: timeSeriesData,
        requests: requestsData,
        loading: 'success',
        error: null,
        isHealthy: true,
      });
    } catch (err) {
      const errorMessage =
        err instanceof APIErrorClass
          ? err.message
          : err instanceof Error
            ? err.message
            : 'Failed to fetch dashboard data';

      setState((prev) => ({
        ...prev,
        loading: 'error',
        error: errorMessage,
      }));
    }
  }, [timeRange, requestLimit]);

  /**
   * Check API health status
   */
  const performHealthCheck = useCallback(async () => {
    try {
      await statusAPI.health();
      setState((prev) => ({ ...prev, isHealthy: true }));
    } catch {
      setState((prev) => ({ ...prev, isHealthy: false }));
    }
  }, []);

  /**
   * Manual refresh function
   */
  const refresh = useCallback(async () => {
    await performHealthCheck();
    await fetchDashboardData();
  }, [performHealthCheck, fetchDashboardData]);

  /**
   * Initial data fetch and health check
   */
  useEffect(() => {
    if (shouldCheckHealth) {
      performHealthCheck();
    }
    fetchDashboardData();

    return () => {
      if (abortControllerRef.current) {
        abortControllerRef.current.abort();
      }
    };
  }, [shouldCheckHealth, performHealthCheck, fetchDashboardData]);

  /**
   * Auto-refresh interval
   */
  useEffect(() => {
    if (!autoRefresh || refreshInterval <= 0) return;

    intervalRef.current = setInterval(() => {
      fetchDashboardData();
    }, refreshInterval);

    return () => {
      if (intervalRef.current) {
        clearInterval(intervalRef.current);
      }
    };
  }, [autoRefresh, refreshInterval, fetchDashboardData]);

  /**
   * Refresh when timeRange or requestLimit changes
   */
  useEffect(() => {
    fetchDashboardData();
  }, [timeRange, requestLimit, fetchDashboardData]);

  return {
    // Data
    summary: state.summary,
    timeSeries: state.timeSeries,
    requests: state.requests,

    // State
    loading: state.loading,
    error: state.error,
    isHealthy: state.isHealthy,
    isLoading: state.loading === 'loading',
    isSuccess: state.loading === 'success',
    isError: state.loading === 'error',

    // Actions
    refresh,
    checkHealth: performHealthCheck,
  };
}

/**
 * Hook for fetching only summary data
 *
 * @example
 * const { data, loading, error } = useSummary();
 */
export function useSummary() {
  const [data, setData] = useState<DashboardSummary | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const fetch = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const summary = await dashboardAPI.getSummary();
      setData(summary);
    } catch (err) {
      setError(
        err instanceof APIErrorClass
          ? err.message
          : err instanceof Error
            ? err.message
            : 'Failed to fetch summary'
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetch();
  }, [fetch]);

  return { data, loading, error, refresh: fetch };
}

/**
 * Hook for fetching only time-series data
 *
 * @example
 * const { data, loading, error } = useTimeSeries('24h');
 */
export function useTimeSeries(range: TimeRange = '1h') {
  const [data, setData] = useState<TimeSeriesResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const fetch = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const timeSeries = await dashboardAPI.getTimeSeries(range);
      setData(timeSeries);
    } catch (err) {
      setError(
        err instanceof APIErrorClass
          ? err.message
          : err instanceof Error
            ? err.message
            : 'Failed to fetch time series'
      );
    } finally {
      setLoading(false);
    }
  }, [range]);

  useEffect(() => {
    fetch();
  }, [fetch]);

  return { data, loading, error, refresh: fetch };
}

/**
 * Hook for fetching only recent requests
 *
 * @example
 * const { data, loading, error } = useRequests(100);
 */
export function useRequests(limit: number = 50) {
  const [data, setData] = useState<RequestsResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const fetch = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const requests = await dashboardAPI.getRequests(limit);
      setData(requests);
    } catch (err) {
      setError(
        err instanceof APIErrorClass
          ? err.message
          : err instanceof Error
            ? err.message
            : 'Failed to fetch requests'
      );
    } finally {
      setLoading(false);
    }
  }, [limit]);

  useEffect(() => {
    fetch();
  }, [fetch]);

  return { data, loading, error, refresh: fetch };
}

/**
 * Hook for API health status
 *
 * @example
 * const { isHealthy, check } = useHealthCheck(5000); // Check every 5s
 */
export function useHealthCheck(checkInterval: number = 0) {
  const [isHealthy, setIsHealthy] = useState<boolean>(true);
  const [lastChecked, setLastChecked] = useState<Date | null>(null);

  const check = useCallback(async () => {
    try {
      await statusAPI.health();
      setIsHealthy(true);
    } catch {
      setIsHealthy(false);
    }
    setLastChecked(new Date());
  }, []);

  useEffect(() => {
    check(); // Initial check

    if (checkInterval <= 0) return;

    const interval = setInterval(check, checkInterval);
    return () => clearInterval(interval);
  }, [check, checkInterval]);

  return { isHealthy, lastChecked, check };
}

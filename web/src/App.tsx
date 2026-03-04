import { SummaryCards } from "@/components/SummaryCards";
import { useDashboardData } from "@/hooks/useDashboardData";
import { Card, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { RefreshCw, AlertCircle, Wifi, WifiOff } from "lucide-react";
import type { DashboardSummary as ApiDashboardSummary } from "@/types/dashboard";
import type { DashboardSummary as UiDashboardSummary } from "@/lib/mock-data";

/**
 * Transform API data format (snake_case) to UI component format (camelCase)
 */
function transformSummaryData(apiData: ApiDashboardSummary | null): UiDashboardSummary | null {
  if (!apiData) return null;

  const totalTokens = apiData.total_input + apiData.total_output;
  const activeProviders = Object.values(apiData.by_provider).filter(
    (p) => p.request_count > 0
  ).length;
  const totalProviders = Object.keys(apiData.by_provider).length || 1;

  return {
    totalTokens,
    totalRequests: apiData.total_requests,
    inputTokens: apiData.total_input,
    outputTokens: apiData.total_output,
    activeProviders,
    totalProviders,
    periodChange: {
      tokens: 0,
      requests: 0,
      ratio: 0,
      providers: 0,
    },
  };
}

export default function App() {
  const { summary, error, isHealthy, refresh, isLoading } = useDashboardData({
    refreshInterval: 30000,
    autoRefresh: true,
  });

  const transformedData = transformSummaryData(summary);

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b bg-card">
        <div className="container mx-auto px-4 py-6">
          <div className="flex items-start justify-between">
            <div>
              <h1 className="text-3xl font-bold tracking-tight">
                Token Usage Dashboard
              </h1>
              <p className="text-muted-foreground mt-1">
                Monitor your LLM token consumption across all providers
              </p>
            </div>
            <div className="flex items-center gap-3">
              <div className="flex items-center gap-2 text-sm text-muted-foreground">
                {isHealthy ? (
                  <>
                    <Wifi className="h-4 w-4 text-green-500" />
                    <span>Connected</span>
                  </>
                ) : (
                  <>
                    <WifiOff className="h-4 w-4 text-red-500" />
                    <span>Disconnected</span>
                  </>
                )}
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={refresh}
                disabled={isLoading}
              >
                <RefreshCw className={`h-4 w-4 mr-2 ${isLoading ? "animate-spin" : ""}`} />
                Refresh
              </Button>
            </div>
          </div>
        </div>
      </header>

      <main className="container mx-auto px-4 py-8">
        {error && (
          <Card className="mb-6 border-destructive">
            <CardContent className="flex items-center gap-3 py-4">
              <AlertCircle className="h-5 w-5 text-destructive" />
              <div className="flex-1">
                <p className="text-sm font-medium text-destructive">
                  Failed to load dashboard data
                </p>
                <p className="text-xs text-muted-foreground">{error}</p>
              </div>
              <Button variant="outline" size="sm" onClick={refresh}>
                Retry
              </Button>
            </CardContent>
          </Card>
        )}

        {isLoading && !transformedData && (
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4 mb-8">
            {[1, 2, 3, 4].map((i) => (
              <Card key={i} className="animate-pulse">
                <CardContent className="p-6">
                  <div className="h-4 w-24 bg-muted rounded mb-4" />
                  <div className="h-8 w-32 bg-muted rounded" />
                </CardContent>
              </Card>
            ))}
          </div>
        )}

        {transformedData && (
          <section className="mb-8">
            <SummaryCards data={transformedData} />
          </section>
        )}

        {!isLoading && !error && !transformedData && (
          <Card className="mb-8 border-dashed">
            <CardContent className="py-12 text-center">
              <p className="text-muted-foreground">
                No data available. Start making API requests to see your dashboard.
              </p>
            </CardContent>
          </Card>
        )}

        <section className="grid gap-4 lg:grid-cols-7">
          <div className="lg:col-span-4">
            <div className="rounded-lg border bg-card p-6">
              <h2 className="text-lg font-semibold mb-4">Usage Over Time</h2>
              <div className="h-[300px] flex items-center justify-center text-muted-foreground border border-dashed rounded-lg">
                Chart placeholder
              </div>
            </div>
          </div>

          <div className="lg:col-span-3">
            <div className="rounded-lg border bg-card p-6">
              <h2 className="text-lg font-semibold mb-4">Provider Distribution</h2>
              <div className="h-[300px] flex items-center justify-center text-muted-foreground border border-dashed rounded-lg">
                Provider list placeholder
              </div>
            </div>
          </div>
        </section>
      </main>
    </div>
  );
}

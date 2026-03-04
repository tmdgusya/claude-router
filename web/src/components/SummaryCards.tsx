import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import type { DashboardSummary } from "@/lib/mock-data";
import {
  formatNumber,
  formatRatio,
} from "@/lib/mock-data";
import {
  Activity,
  Database,
  Layers,
  Server,
  TrendingDown,
  TrendingUp,
} from "lucide-react";

interface SummaryCardsProps {
  data: DashboardSummary;
}

export function SummaryCards({ data }: SummaryCardsProps) {
  const isEmpty = data.totalTokens === 0;

  const cards = [
    {
      title: "Total Tokens",
      value: formatNumber(data.totalTokens),
      icon: Database,
      change: data.periodChange.tokens,
      description: "All time usage",
    },
    {
      title: "Total Requests",
      value: formatNumber(data.totalRequests),
      icon: Activity,
      change: data.periodChange.requests,
      description: "API calls made",
    },
    {
      title: "Input/Output Ratio",
      value: formatRatio(data.inputTokens, data.outputTokens),
      icon: Layers,
      change: data.periodChange.ratio,
      description: "Token distribution",
    },
    {
      title: "Active Providers",
      value: `${data.activeProviders}/${data.totalProviders}`,
      icon: Server,
      change: data.periodChange.providers,
      description: "Connected services",
    },
  ];

  if (isEmpty) {
    return (
      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <Card key={i} className="border-dashed">
            <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
              <CardTitle className="text-sm font-medium text-muted-foreground">
                No data yet
              </CardTitle>
              <div className="h-4 w-4 rounded-full bg-muted" />
            </CardHeader>
            <CardContent>
              <div className="text-2xl font-bold text-muted-foreground">—</div>
              <p className="text-xs text-muted-foreground mt-1">
                Waiting for data...
              </p>
            </CardContent>
          </Card>
        ))}
      </div>
    );
  }

  return (
    <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
      {cards.map((card) => (
        <Card key={card.title}>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">{card.title}</CardTitle>
            <card.icon className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{card.value}</div>
            <div className="flex items-center gap-2 mt-1">
              {card.change !== 0 && (
                <Badge
                  variant={card.change > 0 ? "default" : "destructive"}
                  className="text-xs"
                >
                  {card.change > 0 ? (
                    <TrendingUp className="h-3 w-3 mr-1" />
                  ) : (
                    <TrendingDown className="h-3 w-3 mr-1" />
                  )}
                  {Math.abs(card.change)}%
                </Badge>
              )}
              <p className="text-xs text-muted-foreground">{card.description}</p>
            </div>
          </CardContent>
        </Card>
      ))}
    </div>
  );
}

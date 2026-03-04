import {
  Area,
  AreaChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

export type TimeRange = "1h" | "24h" | "7d";

export interface TimeSeriesDataPoint {
  timestamp: number;
  inputTokens: number;
  outputTokens: number;
}

interface TimeSeriesChartProps {
  data: TimeSeriesDataPoint[];
  timeRange: TimeRange;
  onTimeRangeChange: (range: TimeRange) => void;
  title?: string;
  description?: string;
  inputColor?: string;
  outputColor?: string;
}

const defaultColors = {
  input: "#3B82F6",
  output: "#22C55E",
};

function formatTimestamp(timestamp: number, timeRange: TimeRange): string {
  const date = new Date(timestamp);

  switch (timeRange) {
    case "1h":
      return date.toLocaleTimeString("en-US", {
        hour: "numeric",
        minute: "2-digit",
        hour12: false,
      });

    case "24h": {
      const hours = date.getHours();
      const period = hours >= 12 ? "PM" : "AM";
      const displayHours = hours % 12 || 12;
      return `${displayHours}${period}`;
    }

    case "7d": {
      const dayNames = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
      const dayName = dayNames[date.getDay()];
      const hours = date.getHours();
      const period = hours >= 12 ? "PM" : "AM";
      const displayHours = hours % 12 || 12;
      return `${dayName} ${displayHours}${period}`;
    }

    default:
      return date.toLocaleString();
  }
}

function formatTokenCount(value: number): string {
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(1)}M`;
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(1)}K`;
  }
  return value.toString();
}

export function TimeSeriesChart({
  data,
  timeRange,
  onTimeRangeChange,
  title = "Token Usage Over Time",
  description = "Input and output tokens over selected time period",
  inputColor = defaultColors.input,
  outputColor = defaultColors.output,
}: TimeSeriesChartProps) {
  const sortedData = [...data].sort((a, b) => a.timestamp - b.timestamp);

  const timeRangeButtons: { label: string; value: TimeRange }[] = [
    { label: "1h", value: "1h" },
    { label: "24h", value: "24h" },
    { label: "7d", value: "7d" },
  ];

  return (
    <Card className="w-full">
      <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
        <div>
          <CardTitle className="text-base font-semibold">{title}</CardTitle>
          <CardDescription className="mt-1">{description}</CardDescription>
        </div>
        <div className="flex items-center gap-1 rounded-md border bg-muted p-1">
          {timeRangeButtons.map((btn) => (
            <button
              key={btn.value}
              onClick={() => onTimeRangeChange(btn.value)}
              className={`rounded px-2 py-1 text-xs font-medium transition-colors ${
                timeRange === btn.value
                  ? "bg-background text-foreground shadow-sm"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {btn.label}
            </button>
          ))}
        </div>
      </CardHeader>
      <CardContent>
        <div className="h-[300px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart
              data={sortedData}
              margin={{
                top: 16,
                right: 16,
                bottom: 24,
                left: 16,
              }}
            >
              <defs>
                <linearGradient id="inputGradient" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor={inputColor} stopOpacity={0.3} />
                  <stop offset="95%" stopColor={inputColor} stopOpacity={0} />
                </linearGradient>
                <linearGradient id="outputGradient" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor={outputColor} stopOpacity={0.3} />
                  <stop offset="95%" stopColor={outputColor} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 3" className="stroke-muted" />
              <XAxis
                dataKey="timestamp"
                tickFormatter={(value) => formatTimestamp(value, timeRange)}
                tick={{ fontSize: 12 }}
                interval="preserveStartEnd"
                minTickGap={30}
                tickLine={false}
                axisLine={{ className: "stroke-border" }}
              />
              <YAxis
                tickFormatter={formatTokenCount}
                tick={{ fontSize: 12 }}
                tickLine={false}
                axisLine={{ className: "stroke-border" }}
              />
              <Tooltip
                content={({ active, payload, label }) => {
                  if (active && payload && payload.length) {
                    const date = new Date(label as number);
                    return (
                      <div className="rounded-lg border bg-background p-2 shadow-sm">
                        <p className="text-xs text-muted-foreground">
                          {date.toLocaleString("en-US", {
                            month: "short",
                            day: "numeric",
                            hour: "numeric",
                            minute: "2-digit",
                          })}
                        </p>
                        <div className="mt-1 space-y-1">
                          <p className="text-sm text-blue-500">
                            Input: {Number(payload[0]?.value).toLocaleString()} tokens
                          </p>
                          <p className="text-sm text-green-500">
                            Output: {Number(payload[1]?.value).toLocaleString()} tokens
                          </p>
                        </div>
                      </div>
                    );
                  }
                  return null;
                }}
              />
              <Legend
                verticalAlign="top"
                height={24}
                iconType="circle"
                wrapperStyle={{ fontSize: 12, paddingBottom: 8 }}
              />
              <Area
                type="monotone"
                dataKey="inputTokens"
                name="Input Tokens"
                stroke={inputColor}
                strokeWidth={2}
                fillOpacity={1}
                fill="url(#inputGradient)"
                stackId="1"
              />
              <Area
                type="monotone"
                dataKey="outputTokens"
                name="Output Tokens"
                stroke={outputColor}
                strokeWidth={2}
                fillOpacity={1}
                fill="url(#outputGradient)"
                stackId="1"
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </CardContent>
    </Card>
  );
}

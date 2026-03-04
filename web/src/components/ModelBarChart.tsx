import {
  Bar,
  BarChart,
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

export interface ModelBarData {
  model: string;
  inputTokens: number;
  outputTokens: number;
}

interface ModelBarChartProps {
  data: ModelBarData[];
  title?: string;
  description?: string;
  inputColor?: string;
  outputColor?: string;
}

const defaultColors = {
  input: "#3B82F6",  // Blue-500
  output: "#22C55E", // Green-500
};

function formatTokenCount(value: number): string {
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(1)}M`;
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(1)}K`;
  }
  return value.toString();
}

function truncateModelName(name: string, maxLength: number = 20): string {
  if (name.length <= maxLength) return name;
  return `${name.slice(0, maxLength - 3)}...`;
}

export function ModelBarChart({
  data,
  title = "Token Usage by Model",
  description = "Input vs Output tokens per model",
  inputColor = defaultColors.input,
  outputColor = defaultColors.output,
}: ModelBarChartProps) {
  const chartData = data.map((item) => ({
    ...item,
    displayModel: truncateModelName(item.model),
  }));

  return (
    <Card className="w-full">
      <CardHeader>
        <CardTitle className="text-base font-semibold">{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>
        <div className="h-[300px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart
              data={chartData}
              margin={{
                top: 16,
                right: 16,
                bottom: 24,
                left: 16,
              }}
            >
              <CartesianGrid strokeDasharray="3 3" className="stroke-muted" />
              <XAxis
                dataKey="displayModel"
                tick={{ fontSize: 12 }}
                interval={0}
                angle={-30}
                textAnchor="end"
                height={60}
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
                    const originalItem = data.find((d) =>
                      d.model.startsWith(String(label ?? "").replace("...", ""))
                    );
                    const displayLabel = originalItem?.model ?? label;
                    return (
                      <div className="rounded-lg border bg-background p-2 shadow-sm">
                        <p className="font-medium text-foreground">
                          {displayLabel}
                        </p>
                        <div className="mt-1 space-y-1">
                          <p className="text-sm text-blue-500">
                            Input: {payload[0]?.value?.toLocaleString()} tokens
                          </p>
                          <p className="text-sm text-green-500">
                            Output: {payload[1]?.value?.toLocaleString()} tokens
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
              <Bar
                dataKey="inputTokens"
                name="Input Tokens"
                fill={inputColor}
                radius={[4, 4, 0, 0]}
                maxBarSize={40}
              />
              <Bar
                dataKey="outputTokens"
                name="Output Tokens"
                fill={outputColor}
                radius={[4, 4, 0, 0]}
                maxBarSize={40}
              />
            </BarChart>
          </ResponsiveContainer>
        </div>
      </CardContent>
    </Card>
  );
}

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Badge } from "@/components/ui/badge";
import { providerColors, tierColors } from "@/lib/colors";

export interface RequestRecord {
  timestamp: string;
  provider: string;
  requested_model: string;
  routed_model: string;
  tier: string;
  input_tokens: number;
  output_tokens: number;
}

interface RequestTableProps {
  requests: RequestRecord[];
  maxRows?: number;
}

function formatNumber(num: number): string {
  return num.toLocaleString("en-US");
}

function formatTimestamp(timestamp: string): string {
  const date = new Date(timestamp);
  return date.toLocaleString("en-US", {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function getProviderBadgeColor(provider: string): string {
  const color = providerColors[provider as keyof typeof providerColors];
  if (!color) return "#94A3B8";
  return color;
}

function getTierBadgeColor(tier: string): string {
  const color = tierColors[tier as keyof typeof tierColors];
  if (!color) return "#94A3B8";
  return color;
}

function ProviderBadge({ provider }: { provider: string }) {
  const color = getProviderBadgeColor(provider);
  return (
    <Badge
      variant="outline"
      className="text-xs font-medium capitalize"
      style={{
        borderColor: `${color}40`,
        backgroundColor: `${color}15`,
        color: color,
      }}
    >
      {provider}
    </Badge>
  );
}

function TierBadge({ tier }: { tier: string }) {
  const color = getTierBadgeColor(tier);
  return (
    <Badge
      variant="outline"
      className="text-xs font-medium capitalize"
      style={{
        borderColor: `${color}40`,
        backgroundColor: `${color}15`,
        color: color,
      }}
    >
      {tier}
    </Badge>
  );
}

export function RequestTable({ requests, maxRows = 50 }: RequestTableProps) {
  const sortedRequests = [...requests]
    .sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime())
    .slice(0, maxRows);

  return (
    <Card>
      <CardHeader className="pb-3">
        <CardTitle className="text-lg font-semibold">Recent Requests</CardTitle>
      </CardHeader>
      <CardContent className="pt-0">
        {sortedRequests.length === 0 ? (
          <div className="flex items-center justify-center py-12 text-muted-foreground">
            No requests yet
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-[140px]">Timestamp</TableHead>
                <TableHead>Provider</TableHead>
                <TableHead>Requested Model</TableHead>
                <TableHead>Routed Model</TableHead>
                <TableHead>Tier</TableHead>
                <TableHead className="text-right">Input</TableHead>
                <TableHead className="text-right">Output</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {sortedRequests.map((request, index) => (
                <TableRow key={index}>
                  <TableCell className="text-muted-foreground">
                    {formatTimestamp(request.timestamp)}
                  </TableCell>
                  <TableCell>
                    <ProviderBadge provider={request.provider} />
                  </TableCell>
                  <TableCell className="font-medium">
                    {request.requested_model}
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    {request.routed_model}
                  </TableCell>
                  <TableCell>
                    <TierBadge tier={request.tier} />
                  </TableCell>
                  <TableCell className="text-right font-mono text-muted-foreground">
                    {formatNumber(request.input_tokens)}
                  </TableCell>
                  <TableCell className="text-right font-mono text-muted-foreground">
                    {formatNumber(request.output_tokens)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}

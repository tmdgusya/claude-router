export interface DashboardSummary {
  totalTokens: number;
  totalRequests: number;
  inputTokens: number;
  outputTokens: number;
  activeProviders: number;
  totalProviders: number;
  periodChange: {
    tokens: number;
    requests: number;
    ratio: number;
    providers: number;
  };
}

export interface ProviderData {
  id: string;
  name: string;
  tokensUsed: number;
  requests: number;
  status: "active" | "inactive" | "error";
}

export const mockDashboardData: DashboardSummary = {
  totalTokens: 2456789,
  totalRequests: 45231,
  inputTokens: 982345,
  outputTokens: 1474444,
  activeProviders: 4,
  totalProviders: 5,
  periodChange: {
    tokens: 12.5,
    requests: 8.3,
    ratio: -2.1,
    providers: 0,
  },
};

export const mockProviders: ProviderData[] = [
  { id: "1", name: "OpenAI", tokensUsed: 1250000, requests: 23100, status: "active" },
  { id: "2", name: "Anthropic", tokensUsed: 856000, requests: 15200, status: "active" },
  { id: "3", name: "Google", tokensUsed: 320789, requests: 6800, status: "active" },
  { id: "4", name: "Cohere", tokensUsed: 30000, requests: 131, status: "active" },
  { id: "5", name: "Local LLM", tokensUsed: 0, requests: 0, status: "inactive" },
];

export function formatNumber(num: number): string {
  if (num >= 1000000) {
    return `${(num / 1000000).toFixed(1)}M`;
  }
  if (num >= 1000) {
    return `${(num / 1000).toFixed(1)}K`;
  }
  return num.toString();
}

export function formatRatio(input: number, output: number): string {
  if (output === 0) return "N/A";
  return `1:${(output / input).toFixed(1)}`;
}

export const emptyDashboardData: DashboardSummary = {
  totalTokens: 0,
  totalRequests: 0,
  inputTokens: 0,
  outputTokens: 0,
  activeProviders: 0,
  totalProviders: 0,
  periodChange: {
    tokens: 0,
    requests: 0,
    ratio: 0,
    providers: 0,
  },
};

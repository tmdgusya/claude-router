export const providerColors = {
  claude: '#E57035',
  glm: '#1E88E5',
  kimi: '#7B61FF',
  other: '#94A3B8',
} as const;

export const tierColors = {
  haiku: '#22C55E',
  sonnet: '#3B82F6',
  opus: '#A855F7',
} as const;

export const chartColors = [
  providerColors.claude,
  providerColors.glm,
  providerColors.kimi,
  providerColors.other,
] as const;

export type Provider = keyof typeof providerColors;
export type Tier = keyof typeof tierColors;

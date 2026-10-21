import type {
  AccountInfo,
  AccountQuotaSnapshot,
  QuotaGroup,
  ModelQuotaInfo,
  ActivityLog,
  ActivityLogPage,
  ActivityPayload,
  AppConfig,
  HostDetailedStatus,
  ModelPreset,
  TopologyEvent,
  Provider,
  ProviderModelBinding,
  UsageStats,
  DailyUsageBucket,
  SessionItem,
} from '../mygo';

export type {
  AccountInfo,
  AccountQuotaSnapshot,
  QuotaGroup,
  ModelQuotaInfo,
  ActivityLog,
  ActivityLogPage,
  ActivityPayload,
  AppConfig,
  HostDetailedStatus,
  ModelPreset,
  TopologyEvent,
  Provider,
  Provider as ProviderConfig,
  ProviderModelBinding,
  UsageStats,
  DailyUsageBucket,
  SessionItem,
};

export type NavTab = 'overview' | 'accounts' | 'models' | 'sessions' | 'hosts' | 'usage' | 'activity' | 'settings';

export interface SystemSummary {
  total_requests: number;
  total_tokens: number;
  proxy_port: number;
  is_running: boolean;
  account_count: number;
  active_reqs?: number;
}

export interface ActiveSessionTrack {
  id: string;
  sourceHost: 'ide' | 'cursor' | 'vscode' | 'cli' | 'app';
  modelId: string;
  accountEmail: string;
  startTime: number;
  tokens: number;
  speedTps: number;
  isRelayed: boolean;
  phase: 'forward' | 'thinking' | 'streaming' | 'completed';
  isSubagent?: boolean;
  is_subagent?: boolean;
}

export interface UsageMetricsSummary {
  totalTokens: number;
  inputTokens: number;
  outputTokens: number;
  cachedTokens: number;
  estimatedCostUsd: number;
  totalCalls: number;
}

export interface UsageDailyPoint {
  date: string;
  totalTokens: number;
  inputTokens: number;
  outputTokens: number;
  cachedTokens: number;
  costUsd: number;
}

export interface UsageTopModelItem {
  modelId: string;
  tokens: number;
  percentage: number;
  calls: number;
}

export interface ActivityKpis {
  totalRequests: number;
  failedRequests: number;
  avgTtftMs: number;
  avgTps: number;
  avgDurationMs: number;
  cacheHitRate: number;
}

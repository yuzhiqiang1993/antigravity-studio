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
  HostCDPStatus,
  ComposerHUDConfig,
  PromptOptimizeRequest,
  PromptOptimizeResult,
  ModelPreset,
  TopologyEvent,
  Provider,
  ProviderModelBinding,
  UsageStats,
  DailyUsageBucket,
  SessionItem,
  SystemSummaryDTO,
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
  HostCDPStatus,
  ComposerHUDConfig,
  PromptOptimizeRequest,
  PromptOptimizeResult,
  ModelPreset,
  TopologyEvent,
  Provider,
  Provider as ProviderConfig,
  ProviderModelBinding,
  UsageStats,
  DailyUsageBucket,
  SessionItem,
  SystemSummaryDTO,
  SystemSummaryDTO as SystemSummary,
};

export type NavTab = 'overview' | 'accounts' | 'models' | 'sessions' | 'hosts' | 'usage' | 'activity' | 'settings';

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



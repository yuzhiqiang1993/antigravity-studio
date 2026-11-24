import type { ContextBreakdown } from './ipc';
export type * from './ipc';
export type {
  Provider as ProviderConfig,
  SystemSummaryDTO as SystemSummary,
} from './ipc';

export type NavTab = 'overview' | 'accounts' | 'models' | 'sessions' | 'usage' | 'activity' | 'settings';

export type HostKey = 'app' | 'extension' | 'cli' | 'ide';

export interface SessionContextBreakdownSnapshot extends Partial<ContextBreakdown> {
  context_tokens?: number;
  working_limit?: number;
  physical_limit?: number;
  compression_threshold?: number;
  limit_kind?: string;
}

export interface ActiveSessionTrack {
  id: string;
  sourceHost: HostKey | null;
  modelId: string;
  accountEmail: string;
  startTime: number;
  tokens: number;
  speedTps: number;
  isRelayed: boolean;
  phase: 'forward' | 'thinking' | 'streaming' | 'completed';
  isSubagent?: boolean;
  is_subagent?: boolean;
  request_id?: string;
  session_id?: string;
  session_title?: string;
  parent_session_id?: string;
  subagent_task?: string;
  account_id?: string;
  is_official?: boolean;
  requested_model_id?: string;
  runtime_model_id?: string;
  upstream_model_id?: string;
  response_model_id?: string;
  routing_strategy?: string;
  decision_reason?: string;
  host_account_email?: string;
  provider_name?: string;
  status_code?: number;
  scheduling_group?: string;
  flow_phase?: string;
  action_kind?: string;
  action_label?: string;
  tool_call_name?: string;
  action_target?: string;
  elapsed_seconds?: number;
  time_to_first_token_ms?: number;
  context_tokens?: number;
  context_breakdown?: SessionContextBreakdownSnapshot | null;
  exit_alpha?: number;
  is_retiring?: boolean;
  quota_badge_text?: string;
}

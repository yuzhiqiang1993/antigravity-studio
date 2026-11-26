import type { ActiveSessionNodeState, ContextBreakdown, SessionFlowPhase } from './ipc';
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
}

export interface ActiveSessionTrack
  extends Partial<Omit<ActiveSessionNodeState, 'context_breakdown' | 'flow_phase'>> {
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
  scheduling_group?: string;
  flow_phase?: SessionFlowPhase | string;
  background_task_count?: number;
  context_breakdown?: SessionContextBreakdownSnapshot | null;
}

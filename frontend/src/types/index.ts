export type * from './ipc';
export type {
  Provider as ProviderConfig,
  SystemSummaryDTO as SystemSummary,
} from './ipc';

export type NavTab = 'overview' | 'accounts' | 'models' | 'sessions' | 'usage' | 'activity' | 'settings';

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

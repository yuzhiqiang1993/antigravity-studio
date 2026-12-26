import type { ActiveSessionNodeState, ContextBreakdown, SessionItem, TopologyEvent } from './ipc';
export type * from './ipc';
export type {
  Provider as ProviderConfig,
  SystemSummaryDTO as SystemSummary,
} from './ipc';

export type NavTab = 'overview' | 'accounts' | 'models' | 'customize' | 'sessions' | 'usage' | 'activity' | 'backup' | 'announcements' | 'settings';

export type HostKey = 'app' | 'extension' | 'cli' | 'ide';

export interface SessionContextBreakdownSnapshot extends Partial<ContextBreakdown> {
  context_tokens?: number;
  working_limit?: number;
  physical_limit?: number;
}

/** 当前拓扑节点、旧 Overview 会话快照与历史事件别名共用的 mapper 输入。 */
export type ActiveSessionInput =
  (Pick<SessionItem, 'id'> | Pick<ActiveSessionNodeState, 'session_id'> | Pick<ActiveSessionNodeState, 'request_id'>) &
  Partial<Omit<ActiveSessionNodeState, 'context_breakdown' | 'flow_phase'>> &
  Partial<Pick<SessionItem, 'id' | 'source_type' | 'title' | 'host_detail' | 'total_tokens' | 'step_count'>> & {
    flow_phase?: string;
    phase?: string;
    client?: string;
    sourceHost?: string | null;
    model_id?: string;
    account_name?: string;
    tokens?: number;
    speed_tps?: number;
    isSubagent?: boolean;
    backgroundTaskCount?: number;
    scheduling_group?: string;
    context_breakdown?: SessionContextBreakdownSnapshot | null;
  };

export type SessionSnapshotEvent = Partial<TopologyEvent> & { sessions: ActiveSessionInput[] };
export type TopologyEventPayload = TopologyEvent | SessionSnapshotEvent | ActiveSessionInput[];

export type ActiveSessionTrack = ActiveSessionInput & {
  id: string;
  sourceHost: HostKey | null;
  modelId: string;
  accountEmail: string;
  tokens: number;
  speedTps: number;
  isRelayed: boolean;
  phase: 'forward' | 'thinking' | 'streaming' | 'completed';
};

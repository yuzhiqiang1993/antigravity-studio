import { create, type StoreApi } from 'zustand';
import type { ActiveSessionInput, ActiveSessionTrack, SessionSnapshotEvent, TopologyEvent, TopologyEventPayload } from '../types';
import { sameContextBreakdown } from '../domain/model/contextBreakdown';
import { firstNonEmpty, normalizeHostKey, topologyRequestId } from '../domain/topology/types';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

function mapSessionToTrack(s: ActiveSessionInput): ActiveSessionTrack {
  let phase: 'forward' | 'thinking' | 'streaming' | 'completed' = 'forward';
  const fp = String(s.flow_phase || s.phase || '').toUpperCase();
  if (fp === 'THINKING') phase = 'thinking';
  else if (fp === 'STREAMING_BACK' || fp === 'STREAMING') phase = 'streaming';
  else if (fp === 'COMPLETED' || fp === 'FINISHED') phase = 'completed';

  // `source_type` 是后端权威字段（source_host 在部分载荷里不存在或为空串）
  const host = normalizeHostKey(firstNonEmpty(s.source_host, s.source_type, s.client, s.sourceHost));

  return {
    ...s,
    id: s.id || s.session_id || s.request_id || '',
    sourceHost: host,
    modelId: s.model_name || s.model_id || '',
    accountEmail: s.account_email || s.account_name || '',
    tokens: s.tokens ?? s.token_count ?? 0,
    speedTps: s.tokens_per_second || s.speed_tps || 0,
    isRelayed: Boolean(s.is_relayed),
    phase,
    isSubagent: Boolean(s.is_subagent ?? s.isSubagent),
    is_subagent: Boolean(s.is_subagent ?? s.isSubagent),
    background_task_count:
      typeof s.background_task_count === 'number'
        ? s.background_task_count
        : typeof s.backgroundTaskCount === 'number'
          ? s.backgroundTaskCount
          : undefined,
  };
}

function sameTrack(x: ActiveSessionTrack, y: ActiveSessionTrack): boolean {
  return (
    x.id === y.id &&
    x.request_id === y.request_id &&
    x.session_id === y.session_id &&
    x.session_title === y.session_title &&
    x.parent_session_id === y.parent_session_id &&
    x.subagent_task === y.subagent_task &&
    x.subagent_type_name === y.subagent_type_name &&
    x.subagent_role === y.subagent_role &&
    x.subagent_role_bucket === y.subagent_role_bucket &&
    x.subagent_policy_match === y.subagent_policy_match &&
    x.client_source_name === y.client_source_name &&
    x.sourceHost === y.sourceHost &&
    x.modelId === y.modelId &&
    x.accountEmail === y.accountEmail &&
    x.account_id === y.account_id &&
    x.is_official === y.is_official &&
    x.isRelayed === y.isRelayed &&
    x.requested_model_id === y.requested_model_id &&
    x.runtime_model_id === y.runtime_model_id &&
    x.upstream_model_id === y.upstream_model_id &&
    x.response_model_id === y.response_model_id &&
    x.routing_strategy === y.routing_strategy &&
    x.decision_reason_code === y.decision_reason_code &&
    x.decision_reason === y.decision_reason &&
    x.host_account_email === y.host_account_email &&
    x.provider_name === y.provider_name &&
    x.status_code === y.status_code &&
    x.scheduling_group === y.scheduling_group &&
    x.phase === y.phase &&
    x.flow_phase === y.flow_phase &&
    x.action_kind === y.action_kind &&
    x.action_label === y.action_label &&
    x.action_started_at_ms === y.action_started_at_ms &&
    x.tool_call_name === y.tool_call_name &&
    x.action_target === y.action_target &&
    x.background_task_count === y.background_task_count &&
    x.elapsed_seconds === y.elapsed_seconds &&
    x.tokens === y.tokens &&
    x.speedTps === y.speedTps &&
    x.time_to_first_token_ms === y.time_to_first_token_ms &&
    x.context_tokens === y.context_tokens &&
    sameContextBreakdown(x.context_breakdown, y.context_breakdown) &&
    x.exit_alpha === y.exit_alpha &&
    x.is_retiring === y.is_retiring &&
    x.quota_badge_text === y.quota_badge_text &&
    x.isSubagent === y.isSubagent
  );
}

// 同一请求的快照未变化时保留其引用。只在增删或换序时需要额外的键索引。
function reuseSessionTracks(previous: ActiveSessionTrack[], next: ActiveSessionTrack[]) {
  if (previous.length === 0) return next.length === 0 ? previous : next;
  let byRequest: Map<string, ActiveSessionTrack> | undefined;
  let changed = previous.length !== next.length;
  for (let index = 0; index < next.length; index++) {
    const track = next[index];
    let prior: ActiveSessionTrack | undefined = previous[index];
    if (!prior || prior.id !== track.id || prior.request_id !== track.request_id) {
      byRequest ??= new Map(previous.map((item) => [topologyRequestId(item), item]));
      prior = byRequest.get(topologyRequestId(track));
    }
    if (prior && sameTrack(prior, track)) next[index] = prior;
    if (next[index] !== previous[index]) changed = true;
  }
  return changed ? next : previous;
}

export interface InFlightSessionState {
  activeSessions: ActiveSessionTrack[];
  latestEvent: TopologyEvent | SessionSnapshotEvent | null;
  setLatestEvent: (event: TopologyEventPayload) => void;
  setActiveSessions: (sessions: ActiveSessionInput[]) => void;
  beginOverviewRead: () => { request: number; version: number };
  commitOverviewRead: (request: number, version: number, sessions: ActiveSessionInput[]) => ActiveSessionTrack[] | null;
}

function commitSessionTracks(
  set: StoreApi<InFlightSessionState>['setState'],
  sessions: ActiveSessionInput[],
  latestEvent?: SessionSnapshotEvent,
): ActiveSessionTrack[] {
  const nextSessions = sessions.map(mapSessionToTrack);
  set((state) => {
    const activeSessions = reuseSessionTracks(state.activeSessions, nextSessions);
    if (latestEvent) return { latestEvent, activeSessions };
    return activeSessions === state.activeSessions ? state : { activeSessions };
  });
  return nextSessions;
}

/**
 * 高频流式在途会话独立 Store：
 * 将实时拓扑节点流与高频 token/TPS 刷新从 OverviewStore 剥离，
 * 确保流式推流期间仅有拓扑大盘子组件按需重绘，不触发 OverviewScreen 顶层重渲染。
 */
export const useInFlightSessionStore = create<InFlightSessionState>()((set, get) => {
  const sessionsRequestGuard = createLatestRequestGuard();
  const sessionsVersionGuard = createLatestRequestGuard();

  return {
    activeSessions: [],
    latestEvent: null,

    setLatestEvent: (event) => {
      if (!event) return;
      if (Array.isArray(event)) {
        get().setActiveSessions(event);
      } else if ('sessions' in event && Array.isArray(event.sessions)) {
        sessionsVersionGuard.invalidate();
        commitSessionTracks(set, event.sessions, event);
      } else {
        set({ latestEvent: event });
      }
    },

    setActiveSessions: (activeSessions) => {
      // Even a deduplicated/empty event must invalidate older RPC snapshots.
      sessionsVersionGuard.invalidate();
      commitSessionTracks(set, activeSessions ?? []);
    },

    beginOverviewRead: () => ({
      request: sessionsRequestGuard.next(),
      version: sessionsVersionGuard.current(),
    }),

    commitOverviewRead: (request, version, sessions) => {
      if (
        !sessionsRequestGuard.isCurrent(request) ||
        !sessionsVersionGuard.isCurrent(version) ||
        !Array.isArray(sessions)
      ) {
        return null;
      }
      return commitSessionTracks(set, sessions);
    },
  };
});

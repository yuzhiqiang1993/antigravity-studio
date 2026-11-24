import { create } from 'zustand';
import type { ActiveSessionTrack, SessionContextBreakdownSnapshot, TopologyEvent } from '../types';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

export function mapSessionToTrack(s: any): ActiveSessionTrack {
  let phase: 'forward' | 'thinking' | 'streaming' | 'completed' = 'forward';
  const fp = String(s.flow_phase || s.phase || '').toUpperCase();
  if (fp === 'THINKING') phase = 'thinking';
  else if (fp === 'STREAMING_BACK' || fp === 'STREAMING') phase = 'streaming';
  else if (fp === 'COMPLETED' || fp === 'FINISHED') phase = 'completed';

  let host: 'ide' | 'cursor' | 'vscode' | 'cli' | 'app' = 'app';
  // `source_type` 是后端权威字段（source_host 在部分载荷里不存在）
  const sh = String(s.source_host || s.source_type || s.client || '').toLowerCase();
  // 展示名 "Antigravity App" 与历史值 "Antigravity 2.0" 都要归到 app
  if (sh.includes('antigravity app') || sh.includes('antigravity 2.0') || sh === 'app' || sh === 'standalone_app') host = 'app';
  else if (sh.includes('ide')) host = 'ide';
  else if (sh.includes('cursor')) host = 'cursor';
  else if (sh.includes('vscode') || sh.includes('vs code') || sh.includes('extension') || sh.includes('cockpit')) host = 'vscode';
  else if (sh.includes('cli') || sh.includes('agy')) host = 'cli';

  return {
    ...s,
    id: s.id || s.session_id || s.request_id || '',
    sourceHost: host,
    modelId: s.model_name || s.model_id || '',
    accountEmail: s.account_email || s.account_name || '',
    startTime: Date.now() - (s.elapsed_seconds || 0) * 1000,
    tokens: s.tokens ?? s.token_count ?? 0,
    speedTps: s.tokens_per_second || s.speed_tps || 0,
    isRelayed: Boolean(s.is_relayed),
    phase,
    isSubagent: Boolean(s.is_subagent ?? s.isSubagent),
    is_subagent: Boolean(s.is_subagent ?? s.isSubagent),
  };
}

function contextBreakdownsEqual(
  a?: SessionContextBreakdownSnapshot | null,
  b?: SessionContextBreakdownSnapshot | null,
): boolean {
  if (a === b) return true;
  if (!a || !b) return !a && !b;
  return (
    a.context_tokens === b.context_tokens &&
    a.working_limit === b.working_limit &&
    a.physical_limit === b.physical_limit &&
    a.compression_threshold === b.compression_threshold &&
    a.limit_kind === b.limit_kind
  );
}

export function activeSessionTracksEqual(a: ActiveSessionTrack[], b: ActiveSessionTrack[]): boolean {
  if (a === b) return true;
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    const x = a[i];
    const y = b[i];
    if (
      x.id !== y.id ||
      x.request_id !== y.request_id ||
      x.session_id !== y.session_id ||
      x.session_title !== y.session_title ||
      x.parent_session_id !== y.parent_session_id ||
      x.subagent_task !== y.subagent_task ||
      x.sourceHost !== y.sourceHost ||
      x.modelId !== y.modelId ||
      x.accountEmail !== y.accountEmail ||
      x.account_id !== y.account_id ||
      x.is_official !== y.is_official ||
      x.isRelayed !== y.isRelayed ||
      x.requested_model_id !== y.requested_model_id ||
      x.runtime_model_id !== y.runtime_model_id ||
      x.upstream_model_id !== y.upstream_model_id ||
      x.response_model_id !== y.response_model_id ||
      x.routing_strategy !== y.routing_strategy ||
      x.decision_reason !== y.decision_reason ||
      x.host_account_email !== y.host_account_email ||
      x.provider_name !== y.provider_name ||
      x.status_code !== y.status_code ||
      x.scheduling_group !== y.scheduling_group ||
      x.phase !== y.phase ||
      x.flow_phase !== y.flow_phase ||
      x.action_kind !== y.action_kind ||
      x.action_label !== y.action_label ||
      x.tool_call_name !== y.tool_call_name ||
      x.action_target !== y.action_target ||
      x.elapsed_seconds !== y.elapsed_seconds ||
      x.tokens !== y.tokens ||
      x.speedTps !== y.speedTps ||
      x.time_to_first_token_ms !== y.time_to_first_token_ms ||
      x.context_tokens !== y.context_tokens ||
      !contextBreakdownsEqual(x.context_breakdown, y.context_breakdown) ||
      x.exit_alpha !== y.exit_alpha ||
      x.is_retiring !== y.is_retiring ||
      x.quota_badge_text !== y.quota_badge_text ||
      x.isSubagent !== y.isSubagent
    ) {
      return false;
    }
  }
  return true;
}

const sessionsRequestGuard = createLatestRequestGuard();
const sessionsVersionGuard = createLatestRequestGuard();

export interface InFlightSessionState {
  activeSessions: ActiveSessionTrack[];
  latestEvent: TopologyEvent | null;
  setLatestEvent: (event: any) => void;
  setActiveSessions: (sessions: ActiveSessionTrack[]) => void;
  beginOverviewRead: () => { request: number; version: number };
  commitOverviewRead: (request: number, version: number, sessions: any[]) => ActiveSessionTrack[] | null;
}

/**
 * 高频流式在途会话独立 Store：
 * 将实时拓扑节点流与高频 token/TPS 刷新从 OverviewStore 剥离，
 * 确保流式推流期间仅有拓扑大盘子组件按需重绘，不触发 OverviewScreen 顶层重渲染。
 */
export const useInFlightSessionStore = create<InFlightSessionState>()((set) => ({
  activeSessions: [],
  latestEvent: null,

  setLatestEvent: (event: any) => {
    if (!event) return;
    if (Array.isArray(event)) {
      sessionsVersionGuard.invalidate();
      const nextSessions = event.map(mapSessionToTrack);
      set((state) =>
        activeSessionTracksEqual(state.activeSessions, nextSessions)
          ? state
          : { activeSessions: nextSessions }
      );
    } else if (event.sessions && Array.isArray(event.sessions)) {
      sessionsVersionGuard.invalidate();
      const nextSessions = event.sessions.map(mapSessionToTrack);
      set((state) => ({
        latestEvent: event,
        activeSessions: activeSessionTracksEqual(state.activeSessions, nextSessions)
          ? state.activeSessions
          : nextSessions,
      }));
    } else {
      set({ latestEvent: event });
    }
  },

  setActiveSessions: (activeSessions) => {
    // Even a deduplicated/empty event must invalidate older RPC snapshots.
    sessionsVersionGuard.invalidate();
    const nextSessions = (activeSessions ?? []).map(mapSessionToTrack);
    set((state) =>
      activeSessionTracksEqual(state.activeSessions, nextSessions)
        ? state
        : { activeSessions: nextSessions }
    );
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
    const nextSessions = sessions.map(mapSessionToTrack);
    set((state) =>
      activeSessionTracksEqual(state.activeSessions, nextSessions)
        ? state
        : { activeSessions: nextSessions }
    );
    return nextSessions;
  },
}));

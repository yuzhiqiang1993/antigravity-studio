import type { ActivityLog, ActivityLogPage, SessionItem } from '../../types';
import { workspaceFileName } from '../../utils/path';

export interface ActivityStatsSnapshot {
  total_count: number;
  failed_count: number;
  average_first_token_ms: number;
  first_token_samples: number;
  average_tps: number;
  tps_samples: number;
  average_e2e_tps: number;
  e2e_tps_samples: number;
  average_duration: number;
  duration_samples: number;
  cache_hit_rate: number;
  cache_samples: number;
}

export function createDefaultActivityStats(total: number): ActivityStatsSnapshot {
  return {
    total_count: total,
    failed_count: 0,
    average_first_token_ms: 0,
    first_token_samples: 0,
    average_tps: 0,
    tps_samples: 0,
    average_e2e_tps: 0,
    e2e_tps_samples: 0,
    average_duration: 0,
    duration_samples: 0,
    cache_hit_rate: 0,
    cache_samples: 0,
  };
}

// 仅用于无筛选首页；筛选结果始终由后端判定。
export function upsertActivityLogs(
  page: ActivityLogPage,
  updates: Iterable<ActivityLog>,
  pageSize: number,
): ActivityLogPage {
  const items = [...(page.items || [])];
  let total = page.total;
  for (const incoming of updates) {
    const index = items.findIndex((item) => item.id === incoming.id);
    if (index >= 0) {
      // 查询也可能已读到终态，较早的 pending 增量不能将它覆盖回去。
      if (items[index].status_code !== 0 && incoming.status_code === 0) continue;
      items[index] = { ...items[index], ...incoming };
    } else {
      items.unshift(incoming);
      total++;
    }
  }
  return { ...page, items: items.slice(0, pageSize), total };
}

// 时长拆分；无有效样本时返回 null，由卡片显示“--”，不能用 0 冒充真实测量值。秒级耗时保留 2 位小数。
export function splitDuration(ms?: number | null): { value: string; unit: string } | null {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return null;
  if (ms < 1000) return { value: `${Math.round(ms)}`, unit: 'ms' };
  return { value: (ms / 1000).toFixed(2), unit: 's' };
}

export function resolveActivitySummaryMetrics(stats: ActivityStatsSnapshot) {
  const ttftSplit = stats.first_token_samples > 0 ? splitDuration(stats.average_first_token_ms) : null;
  const durationSplit = stats.duration_samples > 0 ? splitDuration(stats.average_duration) : null;
  const generationTps = stats.tps_samples > 0 && stats.average_tps > 0 ? stats.average_tps : null;
  const e2eTps =
    generationTps == null && stats.e2e_tps_samples > 0 && stats.average_e2e_tps > 0
      ? stats.average_e2e_tps
      : null;
  const tpsValue = generationTps ?? e2eTps;
  const cacheAvailable = stats.cache_samples > 0;
  return { ttftSplit, durationSplit, generationTps, e2eTps, tpsValue, cacheAvailable };
}

export function buildActivityStreamLabels(s: any) {
  return {
    statusFailed: s.activityStatusFailed,
    pending: (s as any).activityPending,
    cancelled: (s as any).activityRequestCancelled,
    relay: s.accountsPoolStrategyRelay || (s as any).activityStrategyRelay,
    sticky: s.accountsPoolStrategySticky || (s as any).activityStrategySticky,
    roundRobin: s.accountsPoolStrategyRoundRobin || (s as any).activityStrategyRoundRobin,
    resetFirst: s.accountsPoolStrategyResetFirst || (s as any).activityStrategyResetFirst,
    modelDispatch: s.accountsPoolStrategyModelDispatch || (s as any).activityStrategyModelDispatch,
    subagent: (s as any).activityBadgeSubagent,
    subagentTitle: (s as any).activityBadgeSubagentTitle,
    upstreamModelTooltip: (s as any).topologyTickerUpstreamModelTooltip,
    officialAccount: (s as any).activityDefaultAccount,
    colTime: s.activityColTime,
    colAction: s.activityColAction,
    colSession: s.activityColSession,
    colModel: s.activityColModel,
    colAccount: s.activityColAccount,
    colTtft: s.activityColTtft,
    colDuration: s.activityColDuration,
    colRate: s.activityColRate,
    colContext: s.activityColContext,
  };
}

export function buildSessionTitleMap(storeSessions: SessionItem[], logs: ActivityLog[]): Map<string, string> {
  const map = new Map<string, string>();
  for (const sess of storeSessions) {
    if (sess.id && sess.title?.trim()) {
      map.set(sess.id, sess.title.trim());
    }
  }
  for (const item of logs) {
    const sid = item.session_id?.trim();
    const title = item.session_title?.trim();
    if (sid && title) {
      map.set(sid, title);
    }
  }
  return map;
}

export function buildSessionWorkspaceMap(
  storeSessions: SessionItem[],
): Map<string, { name: string; path?: string }> {
  const map = new Map<string, { name: string; path?: string }>();
  for (const sess of storeSessions) {
    if (sess.id) {
      const name = sess.workspace_name || workspaceFileName(sess.workspace_path) || '';
      if (name) {
        map.set(sess.id, { name, path: sess.workspace_path });
      }
    }
  }
  return map;
}

export type ActiveSessionLiveInfo = {
  phase?: string;
  actionKind?: string;
  toolCallName?: string;
  actionLabel?: string;
  parentSessionId?: string;
  subagentTask?: string;
  subagentTypeName?: string;
  subagentRole?: string;
  subagentRoleBucket?: string;
  subagentPolicyMatch?: string;
};

export function buildActiveSessionMap(
  hasPendingLog: boolean,
  liveActiveSessions: unknown[] | null | undefined,
): Map<string, ActiveSessionLiveInfo> | null {
  if (!hasPendingLog || !liveActiveSessions || liveActiveSessions.length === 0) return null;
  const map = new Map<string, ActiveSessionLiveInfo>();
  for (const item of liveActiveSessions) {
    const raw: any = item;
    if (raw.is_retiring) continue;
    const reqId = String(raw.request_id || raw.id || '').trim();
    if (!reqId) continue;
    map.set(reqId, {
      phase: raw.flow_phase || raw.phase,
      actionKind: raw.action_kind || raw.actionKind,
      toolCallName: raw.tool_call_name || raw.toolCallName,
      actionLabel: raw.action_label || raw.actionLabel,
      parentSessionId: raw.parent_session_id || raw.parentSessionId || undefined,
      subagentTask: raw.subagent_task || raw.subagentTask || undefined,
      subagentTypeName: raw.subagent_type_name || raw.subagentTypeName || undefined,
      subagentRole: raw.subagent_role || raw.subagentRole || undefined,
      subagentRoleBucket: raw.subagent_role_bucket || raw.subagentRoleBucket || undefined,
      subagentPolicyMatch: raw.subagent_policy_match || raw.subagentPolicyMatch || undefined,
    });
  }
  return map;
}

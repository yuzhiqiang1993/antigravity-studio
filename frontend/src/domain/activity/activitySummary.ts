import type { I18nDictionary } from '../../i18n';
import type { ActivityLog, ActivityLogPage, SessionItem } from '../../types';
import { workspaceFileName } from '../../utils/path';
import { pickPrimarySplitP50Tps } from './activityPresentation';

export interface ActivityStatsSnapshot {
  total_count: number;
  failed_count: number;
  average_first_token_ms: number;
  first_token_samples: number;
  average_tps: number;
  tps_samples: number;
  exact_p50_tps?: number;
  exact_tps_samples?: number;
  estimated_p50_tps?: number;
  estimated_tps_samples?: number;
  average_e2e_tps: number;
  p50_e2e_tps?: number;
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
    exact_p50_tps: 0,
    exact_tps_samples: 0,
    estimated_p50_tps: 0,
    estimated_tps_samples: 0,
    average_e2e_tps: 0,
    p50_e2e_tps: 0,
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

  const exactSamples = stats.exact_tps_samples ?? 0;
  const exactP50 = exactSamples > 0 && (stats.exact_p50_tps ?? 0) > 0 ? stats.exact_p50_tps! : null;
  const estimatedSamples = stats.estimated_tps_samples ?? 0;
  const estimatedP50 =
    estimatedSamples > 0 && (stats.estimated_p50_tps ?? 0) > 0 ? stats.estimated_p50_tps! : null;

  const primarySplit = pickPrimarySplitP50Tps(exactP50, exactSamples, estimatedP50, estimatedSamples);
  const legacyGenerationTps =
    primarySplit == null && stats.tps_samples > 0 && stats.average_tps > 0 ? stats.average_tps : null;
  const generationTps = primarySplit?.value ?? legacyGenerationTps;
  const tpsIsEstimated = primarySplit ? primarySplit.isEstimated : false;
  const tpsSampleCount = primarySplit ? primarySplit.sampleCount : legacyGenerationTps != null ? stats.tps_samples : 0;

  const rawE2e = (stats.p50_e2e_tps ?? 0) > 0 ? stats.p50_e2e_tps! : stats.average_e2e_tps;
  const e2eTps = generationTps == null && stats.e2e_tps_samples > 0 && rawE2e > 0 ? rawE2e : null;
  const tpsValue = generationTps ?? e2eTps;
  const cacheAvailable = stats.cache_samples > 0;
  return {
    ttftSplit,
    durationSplit,
    generationTps,
    exactP50,
    exactSamples,
    estimatedP50,
    estimatedSamples,
    tpsIsEstimated,
    tpsSampleCount,
    e2eTps,
    e2eSamples: stats.e2e_tps_samples,
    tpsValue,
    cacheAvailable,
  };
}

export function activityColumnLabels(s: I18nDictionary) {
  return {
    colTime: s.activityColTime,
    colAction: s.activityColAction,
    colSession: s.activityColSession,
    colModel: s.activityColModel,
    colAccount: s.activityColAccount,
    colProvider: s.activityColProvider,
    colRouteTarget: s.activityColRouteTarget,
    colTtft: s.activityColTtft,
    colDuration: s.activityColDuration,
    colRate: s.activityColRate,
    colCache: s.activityColCache,
    colContext: s.activityColContext,
  };
}

export function buildActivityStreamLabels(s: I18nDictionary) {
  return {
    statusFailed: s.activityStatusFailed,
    pending: s.activityPending,
    cancelled: s.activityRequestCancelled,
    relay: s.accountsPoolStrategyRelay || s.activityStrategyRelay,
    sticky: s.accountsPoolStrategySticky || s.activityStrategySticky,
    roundRobin: s.accountsPoolStrategyRoundRobin || s.activityStrategyRoundRobin,
    resetFirst: s.accountsPoolStrategyResetFirst || s.activityStrategyResetFirst,
    subagent: s.activityBadgeSubagent,
    subagentTitle: s.activityBadgeSubagentTitle,
    officialAccount: s.activityDefaultAccount,
    ...activityColumnLabels(s),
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
  backgroundTaskCount?: number;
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
    if (!item || typeof item !== 'object') continue;
    const raw = item as Record<string, unknown>;
    if (raw.is_retiring) continue;
    const reqId = String(raw.request_id || raw.id || '').trim();
    if (!reqId) continue;
    map.set(reqId, {
      phase: (raw.flow_phase || raw.phase) as string | undefined,
      actionKind: (raw.action_kind || raw.actionKind) as string | undefined,
      toolCallName: (raw.tool_call_name || raw.toolCallName) as string | undefined,
      actionLabel: (raw.action_label || raw.actionLabel) as string | undefined,
      backgroundTaskCount:
        typeof raw.background_task_count === 'number'
          ? raw.background_task_count
          : typeof raw.backgroundTaskCount === 'number'
            ? raw.backgroundTaskCount
            : undefined,
      parentSessionId: ((raw.parent_session_id || raw.parentSessionId) as string | undefined) || undefined,
      subagentTask: ((raw.subagent_task || raw.subagentTask) as string | undefined) || undefined,
      subagentTypeName: ((raw.subagent_type_name || raw.subagentTypeName) as string | undefined) || undefined,
      subagentRole: ((raw.subagent_role || raw.subagentRole) as string | undefined) || undefined,
      subagentRoleBucket: ((raw.subagent_role_bucket || raw.subagentRoleBucket) as string | undefined) || undefined,
      subagentPolicyMatch: ((raw.subagent_policy_match || raw.subagentPolicyMatch) as string | undefined) || undefined,
    });
  }
  return map;
}

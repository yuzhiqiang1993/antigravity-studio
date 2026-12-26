import { isSameSessionSummary } from './filterAndSorter.ts';
import type { SessionItem } from '../../types';
import { getSessionSources, isSessionSourceInferred, normalizeSessionSource, type SessionSourceType, type SessionSummary } from './types.ts';

const HOSTS: Record<string, SessionSourceType> = {
  standalone_app: 'STANDALONE_APP',
  ide: 'IDE',
  cli: 'CLI',
  vscode: 'VSCODE',
};
const HOST_ORDER = Object.keys(HOSTS);

function isUnknownHost(host: string) {
  return !Object.prototype.hasOwnProperty.call(HOSTS, host);
}

export function mapSessionItemToSummary(item: SessionItem): SessionSummary {
  const hasNewSources = item.source_hosts != null || item.source_inferred_hosts != null || item.source_inferred != null || item.source_detection_incomplete != null;
  const rawHosts = Array.isArray(item.source_hosts) ? item.source_hosts : [];
  const rawInferredHosts = Array.isArray(item.source_inferred_hosts) ? item.source_inferred_hosts : null;
  const legacySource = normalizeSessionSource(item.source_type);
  const sourceHosts: SessionSourceType[] = [];
  let sourceInferredHosts: SessionSourceType[] = [];
  // 四个可识别的宿主按协议顺序取并集。缺失推断列表的旧快照沿用整行标记。
  if (hasNewSources) {
    for (const key of HOST_ORDER) {
      const inferred = rawInferredHosts?.includes(key);
      if (inferred || rawHosts.includes(key)) sourceHosts.push(HOSTS[key]);
      if (inferred) sourceInferredHosts.push(HOSTS[key]);
    }
    if (!rawInferredHosts && item.source_inferred) sourceInferredHosts = sourceHosts;
  } else if (legacySource) {
    sourceHosts.push(legacySource);
  }
  // 多个宿主可引用同一会话，按后端选中的物理来源确定接力方向。
  const handoffSource = sourceHosts.length === 1 ? sourceHosts[0] : legacySource;
  return {
    id: item.id,
    // 缺省标题只在界面补齐，避免接力或重命名时写回译文。
    title: item.title || '',
    stepCount: item.step_count || 0,
    modelCallCount: item.model_call_count || 0,
    totalTokens: item.total_tokens || 0,
    contextTokens: item.context_tokens || 0,
    contextBreakdown: item.context_breakdown ?? null,
    lastModelId: item.last_model_id || undefined,
    sizeBytes: item.size_bytes || 0,
    updatedAtEpochMillis: item.updated_at_epoch_millis || Date.now(),
    workspacePath: item.workspace_path || '',
    workspacePaths: item.workspace_paths || (item.workspace_path ? [item.workspace_path] : []),
    workspaceName: item.workspace_name || '',
    sourceType: hasNewSources ? null : legacySource,
    handoffTarget: handoffSource === 'CLI' ? 'shared_app' : 'cli',
    sourceHosts,
    sourceInferredHosts,
    sourceInferred: Boolean(item.source_inferred),
    sourceDetectionIncomplete: Boolean(item.source_detection_incomplete),
    sourceUnknown: sourceHosts.length === 0 || rawHosts.some(isUnknownHost) || Boolean(rawInferredHosts?.some(isUnknownHost)),
    hostDetail: hasNewSources ? undefined : item.host_detail || item.client_source_name || undefined,
    isSubagent: Boolean(item.is_subagent),
    subagentCount: item.subagent_count ?? 0,
    activeSubagentCount: item.active_subagent_count ?? 0,
    isAbnormal: Boolean(item.is_abnormal),
    isEmpty: Boolean(item.is_empty),
    isPinned: Boolean(item.is_pinned),
    directoryPath: item.brain_path,
  };
}

export function mapSessionItems(items: SessionItem[]): SessionSummary[] {
  const byId = new Map<string, SessionSummary>();
  for (const item of items) {
    const next = mapSessionItemToSummary(item);
    const previous = byId.get(next.id);
    if (!previous) {
      byId.set(next.id, next);
      continue;
    }
    const sources = new Set<SessionSourceType>();
    const confirmed = new Set<SessionSourceType>();
    for (const summary of [previous, next]) {
      for (const source of getSessionSources(summary)) {
        sources.add(source);
        if (!isSessionSourceInferred(summary, source)) confirmed.add(source);
      }
    }
    byId.set(next.id, {
      ...previous,
      modelCallCount: Math.max(previous.modelCallCount || 0, next.modelCallCount || 0),
      totalTokens: Math.max(previous.totalTokens || 0, next.totalTokens || 0),
      contextTokens: Math.max(previous.contextTokens || 0, next.contextTokens || 0),
      contextBreakdown: next.contextBreakdown || previous.contextBreakdown || null,
      lastModelId: next.lastModelId || previous.lastModelId,
      subagentCount: Math.max(previous.subagentCount || 0, next.subagentCount || 0),
      activeSubagentCount: Math.max(previous.activeSubagentCount || 0, next.activeSubagentCount || 0),
      sourceHosts: [...sources],
      sourceInferredHosts: [...sources].filter((host) => !confirmed.has(host)),
      sourceInferred: previous.sourceInferred || next.sourceInferred,
      sourceDetectionIncomplete: previous.sourceDetectionIncomplete || next.sourceDetectionIncomplete,
      sourceUnknown: previous.sourceUnknown || next.sourceUnknown,
    });
  }
  return [...byId.values()];
}

// 顺序稳定的轮询按位置比较。插入、删除或重排才建立 ID 索引，后台子会话不占用主列表位置。
export function reconcileSessionSummaries(previous: SessionSummary[], summaries: SessionSummary[]): SessionSummary[] {
  const rows = summaries.filter((row) => !row.isSubagent);
  if (!previous.length) return rows.length ? rows : previous;

  let byId: Map<string, SessionSummary> | undefined;
  let changed = rows.length !== previous.length;
  for (let i = 0; i < rows.length; i++) {
    const item = rows[i];
    let old: SessionSummary | undefined = previous[i];
    if (old?.id !== item.id) {
      byId ??= new Map(previous.map((row) => [row.id, row]));
      old = byId.get(item.id);
      changed = true;
    }
    if (old && isSameSessionSummary(old, item)) rows[i] = old;
    else changed = true;
  }
  return changed ? rows : previous;
}

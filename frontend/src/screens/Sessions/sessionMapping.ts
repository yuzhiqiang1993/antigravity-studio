import type { SessionItem } from '../../types';
import { normalizeSessionSource, type SessionSourceType, type SessionSummary } from './types';

// 局部扩展载荷类型，避免依赖尚未生成的 RPC 绑定。
type SessionItemWithSources = SessionItem & {
  model_call_count?: number;
  source_hosts?: string[];
  source_inferred_hosts?: string[];
  source_inferred?: boolean;
  source_detection_incomplete?: boolean;
};

const HOSTS: Record<string, SessionSourceType> = {
  standalone_app: 'STANDALONE_APP',
  ide: 'IDE',
  cli: 'CLI',
  vscode: 'VSCODE',
};
const HOST_ORDER: SessionSourceType[] = ['STANDALONE_APP', 'IDE', 'CLI', 'VSCODE'];

export function mapSessionItemToSummary(item: SessionItemWithSources): SessionSummary {
  const hasNewSources = item.source_hosts != null || item.source_inferred_hosts != null || item.source_inferred != null || item.source_detection_incomplete != null;
  const rawHosts = Array.isArray(item.source_hosts) ? item.source_hosts : [];
  const rawInferredHosts = Array.isArray(item.source_inferred_hosts) ? item.source_inferred_hosts : null;
  const isKnownHost = (host: string) => Object.prototype.hasOwnProperty.call(HOSTS, host);
  const hosts = new Set([...rawHosts, ...rawInferredHosts ?? []].filter(isKnownHost).map((host) => HOSTS[host]));
  const inferredHosts = new Set((rawInferredHosts ?? []).filter(isKnownHost).map((host) => HOSTS[host]));
  const legacySource = normalizeSessionSource(item.source_type);
  const sourceHosts = hasNewSources ? HOST_ORDER.filter((host) => hosts.has(host)) : legacySource ? [legacySource] : [];
  const sourceInferredHosts = rawInferredHosts !== null
    ? sourceHosts.filter((host) => inferredHosts.has(host))
    : item.source_inferred ? sourceHosts : [];
  return {
    id: item.id,
    title: item.title || `会话 (${item.id.slice(0, 8)})`,
    preview: '',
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
    sourceHosts,
    sourceInferredHosts,
    sourceInferred: Boolean(item.source_inferred),
    sourceDetectionIncomplete: Boolean(item.source_detection_incomplete),
    sourceUnknown: sourceHosts.length === 0 || (hasNewSources && [...rawHosts, ...rawInferredHosts ?? []].some((host) => !isKnownHost(host))),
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

export function mapSessionItems(items: SessionItemWithSources[]): SessionSummary[] {
  const byId = new Map<string, SessionSummary>();
  for (const item of items) {
    const next = mapSessionItemToSummary(item);
    const previous = byId.get(next.id);
    if (!previous) {
      byId.set(next.id, next);
      continue;
    }
    const sources = new Set([...previous.sourceHosts ?? [], ...next.sourceHosts ?? []]);
    const confirmed = new Set([
      ...(previous.sourceHosts ?? []).filter((host) => !previous.sourceInferredHosts?.includes(host)),
      ...(next.sourceHosts ?? []).filter((host) => !next.sourceInferredHosts?.includes(host)),
    ]);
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

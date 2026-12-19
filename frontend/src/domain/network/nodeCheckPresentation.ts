import { BYTES_PER_MIB } from '../../utils/format.ts';
import type { NodeCheckActiveItem, NodeCheckResult, NodeCheckSnapshot } from '../../types/ipc';
import type { I18nDictionary } from '../../i18n';
import { interpolateMessage } from '../../i18n';

export type NodeCheckResultGroup = 'failed' | 'pending' | 'passed' | 'region' | 'unsupported' | 'component';

interface NodeCheckGroupSummary {
  id: NodeCheckResultGroup;
  title: string;
  results: NodeCheckResult[];
}

interface NodeCheckResultSummary {
  recommendations: NodeCheckResult[];
  directResult: NodeCheckResult | undefined;
  groups: NodeCheckGroupSummary[];
}

export function nodeResultGroup(status: string): NodeCheckResultGroup {
  if (status === 'passed') return 'passed';
  if (['unreachable', 'unstable', 'transfer', 'certificate'].includes(status)) return 'failed';
  if (status === 'unsupported') return 'region';
  if (status === 'unsupported_protocol' || status === 'insecure_transport') return 'unsupported';
  if (status === 'kernel') return 'component';
  return 'pending';
}

export function nodeResultStatusLabel(status: string, s: I18nDictionary): string {
  const labels: Record<string, string> = {
    passed: s.nodeCheckPassed,
    candidate: s.nodeCheckCandidate,
    region_unknown: s.nodeCheckUnknownRegion,
    unsupported: s.nodeCheckUnsupported,
    unreachable: s.nodeCheckUnreachable,
    rate_limited: s.nodeCheckRateLimited,
    insecure_transport: s.nodeCheckInsecure,
    certificate: s.nodeCheckCertificate,
    region_limited: s.nodeCheckRegionLimited,
    deferred: s.nodeCheckDeferred,
    unstable: s.nodeCheckUnstable,
    transfer: s.nodeCheckTransfer,
    busy: s.nodeCheckBusy,
    kernel: s.nodeCheckKernelFailure,
    unsupported_protocol: s.nodeCheckProtocolUnsupported,
  };
  return labels[status] || s.nodeCheckError;
}

export function formatNodeThroughput(bytesPerSecond: number): string {
  return (bytesPerSecond / BYTES_PER_MIB).toFixed(2) + ' MiB/s';
}

function positiveLatency(ms: number): number {
  return ms > 0 ? ms : Number.MAX_SAFE_INTEGER;
}

function comparePassedQuality(a: NodeCheckResult, b: NodeCheckResult): number {
  return (
    positiveLatency(a.worst_ms) - positiveLatency(b.worst_ms) ||
    b.bytes_per_sec - a.bytes_per_sec ||
    positiveLatency(a.mean_ms) - positiveLatency(b.mean_ms) ||
    positiveLatency(a.latency_ms) - positiveLatency(b.latency_ms)
  );
}

function compareRankedNodes(a: NodeCheckResult, b: NodeCheckResult): number {
  const aRanked = a.rank > 0;
  const bRanked = b.rank > 0;
  if (aRanked && bRanked && a.rank !== b.rank) return a.rank - b.rank;
  if (aRanked !== bRanked) return aRanked ? -1 : 1;
  return comparePassedQuality(a, b);
}

function sortGroupResults(id: NodeCheckResultGroup, items: NodeCheckResult[]): NodeCheckResult[] {
  if (id === 'passed') {
    return items.sort(compareRankedNodes);
  }
  if (id === 'pending') {
    return items.sort(
      (a, b) =>
        Number(b.status === 'candidate') - Number(a.status === 'candidate') ||
        Number(b.success > 0 || b.transfers > 0) - Number(a.success > 0 || a.transfers > 0) ||
        positiveLatency(a.latency_ms) - positiveLatency(b.latency_ms),
    );
  }
  return items.sort(
    (a, b) =>
      Number(b.success > 0 || b.transfers > 0) - Number(a.success > 0 || a.transfers > 0) ||
      positiveLatency(a.latency_ms) - positiveLatency(b.latency_ms),
  );
}

export function summarizeNodeCheckResults(
  results: readonly NodeCheckResult[],
  s: I18nDictionary,
): NodeCheckResultSummary {
  const rankedCandidates: NodeCheckResult[] = [];
  let directResult: NodeCheckResult | undefined;
  const grouped: Record<NodeCheckResultGroup, NodeCheckResult[]> = {
    failed: [],
    pending: [],
    passed: [],
    region: [],
    unsupported: [],
    component: [],
  };

  for (const result of results) {
    // 兼容旧版落盘报告：已通过复测但未标 rank 的节点按实测表现顺延排入榜单。
    if (result.rank > 0 || result.status === 'passed') {
      rankedCandidates.push(result);
    }
    if (!directResult && result.protocol === 'direct') directResult = result;
    grouped[nodeResultGroup(result.status)].push(result);
  }
  rankedCandidates.sort(compareRankedNodes);
  const recommendations = rankedCandidates.map((item, index) =>
    item.rank > 0 ? item : { ...item, rank: index + 1 },
  );

  const rankByItem = new Map<NodeCheckResult, number>();
  rankedCandidates.forEach((item, index) => {
    rankByItem.set(item, item.rank > 0 ? item.rank : index + 1);
  });

  const defs: ReadonlyArray<{ id: NodeCheckResultGroup; title: string }> = [
    { id: 'passed', title: s.nodeCheckPassed },
    { id: 'failed', title: s.nodeCheckMeasuredFailed },
    { id: 'pending', title: s.nodeCheckPending },
    { id: 'region', title: s.nodeCheckRegionExcluded },
    { id: 'unsupported', title: s.nodeCheckNotTested },
    { id: 'component', title: s.nodeCheckComponentIssue },
  ];

  const groups = defs
    .map((group) => ({
      ...group,
      results: sortGroupResults(group.id, grouped[group.id]).map((item) => {
        const effectiveRank = rankByItem.get(item);
        return effectiveRank && item.rank <= 0 ? { ...item, rank: effectiveRank } : item;
      }),
    }))
    .filter((group) => group.results.length > 0);

  return { recommendations, directResult, groups };
}

export function effectiveNodeCheckReport(
  snapshot: NodeCheckSnapshot,
  lastCompleted: NodeCheckSnapshot | null,
): NodeCheckSnapshot | null {
  if (snapshot.results.length > 0) return snapshot;
  if (lastCompleted && lastCompleted.results.length > 0) return lastCompleted;
  return null;
}

export function nodeCheckProgress({ completed, total }: Pick<NodeCheckSnapshot, 'completed' | 'total'>) {
  return Math.min(100, Math.round((completed / Math.max(total, 1)) * 100));
}

export function nodeCheckStageLabel(stage: string, s: I18nDictionary): string {
  const labels: Record<string, string> = {
    idle: s.nodeCheckStageIdle,
    preparing: s.nodeCheckStagePreparing,
    screening: s.nodeCheckStageScreening,
    deep: s.nodeCheckStageDeep,
    cancelling: s.nodeCheckStageCancelling,
    cancelled: s.nodeCheckStageCancelled,
    completed: s.nodeCheckStageCompleted,
    failed: s.nodeCheckStageFailed,
    waiting: s.nodeCheckStageWaiting,
  };
  return labels[stage] || s.nodeCheckStageIdle;
}

export function formatActiveNodeStep(item: NodeCheckActiveItem, s: I18nDictionary): string {
  switch (item.step) {
    case 'region':
      return item.latency_ms && item.latency_ms > 0
        ? `${s.nodeCheckStepRegion} · ${item.latency_ms} ms`
        : s.nodeCheckStepRegion;
    case 'requests': {
      const base = interpolateMessage(s.nodeCheckStepRequests, {
        current: item.current ?? 0,
        total: item.total ?? 3,
      });
      return item.latency_ms && item.latency_ms > 0 ? `${base} · ${item.latency_ms} ms` : base;
    }
    case 'transfer':
      return interpolateMessage(s.nodeCheckStepTransfer, {
        current: item.current ?? 0,
        total: item.total ?? 2,
      });
    default:
      return s.nodeCheckStepReach;
  }
}

export function formatNodeCheckTimestamp(timestampMs?: number): string {
  if (!timestampMs || timestampMs <= 0) return '';
  const date = new Date(timestampMs);
  const now = new Date();
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate();
  if (sameDay) {
    return date.toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    });
  }
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  const hm = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });
  return `${month}/${day} ${hm}`;
}

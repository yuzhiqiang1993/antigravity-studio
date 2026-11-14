import type { ActivityStreamRowItem } from './streamRowBuilders';

export interface RouteSignature {
  account: string | null;
  displayModel: string;
  upstreamModel: string | null;
}

export interface ActivityClusterEntry<T extends { item: ActivityStreamRowItem }> {
  entry: T;
  accountChanged: boolean;
  modelChanged: boolean;
}

export interface ActivityClusterGroup<T extends { item: ActivityStreamRowItem }> {
  kind: 'session' | 'standalone';
  key: string;
  headerItem: ActivityStreamRowItem;
  headerSignature: RouteSignature;
  entries: ActivityClusterEntry<T>[];
}

function normalizeModel(value?: string | null): string {
  return (value || '').replace(/^models\//i, '').trim().toLowerCase();
}

export function extractRouteSignature(item: ActivityStreamRowItem): RouteSignature {
  const account = item.isOfficial
    ? (item.routedAccount || item.hostAccount || null)
    : (item.providerName || null);
  return {
    account: account ? account.trim() : null,
    displayModel: item.displayModel.trim(),
    upstreamModel: item.upstreamModel ? item.upstreamModel.trim() : null,
  };
}

function sameSessionCluster(a: ActivityStreamRowItem, b: ActivityStreamRowItem): boolean {
  if (!a.sessionId || !b.sessionId) return false;
  return (
    a.sessionId === b.sessionId &&
    a.clientLabel === b.clientLabel &&
    Boolean(a.isSubagent) === Boolean(b.isSubagent)
  );
}

/**
 * 将连续的同会话请求聚合成一个时间线聚落；无 sessionId 的系统/后台请求保持单行独立展示。
 */
export function groupActivityStreamRows<T extends { item: ActivityStreamRowItem }>(
  items: T[],
): ActivityClusterGroup<T>[] {
  const groups: ActivityClusterGroup<T>[] = [];

  for (const entry of items) {
    const { item } = entry;
    const prev = groups[groups.length - 1];

    if (prev && prev.kind === 'session' && sameSessionCluster(prev.headerItem, item)) {
      const sig = extractRouteSignature(item);
      const accountChanged = Boolean(
        sig.account && prev.headerSignature.account && sig.account !== prev.headerSignature.account,
      );
      const modelChanged =
        normalizeModel(sig.upstreamModel || sig.displayModel) !==
        normalizeModel(prev.headerSignature.upstreamModel || prev.headerSignature.displayModel);

      prev.entries.push({ entry, accountChanged, modelChanged });
      continue;
    }

    const sig = extractRouteSignature(item);
    const kind: 'session' | 'standalone' = item.sessionId ? 'session' : 'standalone';
    groups.push({
      kind,
      key: `${kind}:${item.id}`,
      headerItem: item,
      headerSignature: sig,
      entries: [{ entry, accountChanged: false, modelChanged: false }],
    });
  }

  return groups;
}

import type { ActivityStreamRowItem } from './streamRowBuilders';

export type ActivityListMode = 'cluster' | 'timeline';
export type ActivityListDensity = 'detailed' | 'compact';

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

const SESSION_ACCENT_PALETTE = [
  '#4F46E5', // Indigo
  '#0D9488', // Teal
  '#D97706', // Amber
  '#0284C7', // Sky
  '#E11D48', // Rose
  '#7C3AED', // Violet
] as const;

export function sessionAccentColor(sessionId?: string | null): string {
  if (!sessionId) return '#64748B';
  let hash = 0;
  for (let i = 0; i < sessionId.length; i += 1) {
    hash = ((hash << 5) - hash + sessionId.charCodeAt(i)) | 0;
  }
  return SESSION_ACCENT_PALETTE[Math.abs(hash) % SESSION_ACCENT_PALETTE.length];
}

export function shortSessionAnchor(sessionId?: string | null): string {
  if (!sessionId) return '';
  const cleaned = sessionId.replace(/[^a-zA-Z0-9]/g, '');
  if (!cleaned) return `#${sessionId.slice(0, 4)}`;
  return `#${cleaned.slice(-4).toLowerCase()}`;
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

function sessionBucketKey(item: ActivityStreamRowItem): string {
  return `${item.sessionId}::${item.clientLabel}::${item.isSubagent ? '1' : '0'}`;
}

/**
 * 将同会话并发/交错请求在当前列表窗口内聚合成一个时间线聚落（不被后台辅助任务或其它会话打断）；
 * 无 sessionId 的系统/后台请求保持单行独立展示；mode === 'timeline' 时保持严格时间顺序平铺。
 */
export function groupActivityStreamRows<T extends { item: ActivityStreamRowItem }>(
  items: T[],
  mode: ActivityListMode = 'cluster',
): ActivityClusterGroup<T>[] {
  const groups: ActivityClusterGroup<T>[] = [];
  const sessionGroupMap = new Map<string, ActivityClusterGroup<T>>();

  for (const entry of items) {
    const { item } = entry;
    if (mode === 'cluster' && item.sessionId) {
      const bucketKey = sessionBucketKey(item);
      const existing = sessionGroupMap.get(bucketKey);
      if (existing) {
        existing.entries.push({ entry, accountChanged: false, modelChanged: false });
        continue;
      }

      const group: ActivityClusterGroup<T> = {
        kind: 'session',
        key: `session:${bucketKey}:${item.id}`,
        headerItem: item,
        headerSignature: extractRouteSignature(item),
        entries: [{ entry, accountChanged: false, modelChanged: false }],
      };
      sessionGroupMap.set(bucketKey, group);
      groups.push(group);
      continue;
    }

    groups.push({
      kind: 'standalone',
      key: `standalone:${item.id}`,
      headerItem: item,
      headerSignature: extractRouteSignature(item),
      entries: [{ entry, accountChanged: false, modelChanged: false }],
    });
  }

  // 修正差量基线：优先选取组内第一条已完成且解析出真实路由/模型的条目作为聚落头签名，
  // 防止最新一条处于 pending 时因仅有路由组名导致下面历史行全部误报 modelChanged。
  for (const group of groups) {
    if (group.kind !== 'session') continue;
    const resolved = group.entries.find(
      ({ entry }) =>
        entry.item.statusTone !== 'pending' &&
        Boolean(entry.item.upstreamModel || entry.item.routedAccount || entry.item.providerName),
    );
    const baseItem = resolved ? resolved.entry.item : group.entries[0].entry.item;
    const baseSig = extractRouteSignature(baseItem);
    const baseModel = normalizeModel(baseSig.upstreamModel || baseSig.displayModel);

    group.headerItem = baseItem;
    group.headerSignature = baseSig;

    for (const itemEntry of group.entries) {
      const child = itemEntry.entry.item;
      const sig = extractRouteSignature(child);
      itemEntry.accountChanged = Boolean(
        sig.account && baseSig.account && sig.account !== baseSig.account,
      );
      const childModel = normalizeModel(sig.upstreamModel || sig.displayModel);
      itemEntry.modelChanged = Boolean(
        !(child.statusTone === 'pending' && !sig.upstreamModel) &&
          childModel &&
          baseModel &&
          childModel !== baseModel,
      );
    }
  }

  return groups;
}

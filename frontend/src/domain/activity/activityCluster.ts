import { resolveClusterSessionId, type ActivityStreamRowItem } from './streamRowBuilders';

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
  const clientKey = item.clientKind && item.clientKind !== 'other' ? item.clientKind : item.clientLabel;
  return `${resolveClusterSessionId(item)}::${clientKey}`;
}

/**
 * 将同会话（含同父会话下的子代理）并发/交错请求在当前列表窗口内聚合成一个时间线聚落（不被后台辅助任务或其它会话打断）；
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
    const clusterSessionId = resolveClusterSessionId(item);
    if (mode === 'cluster' && clusterSessionId) {
      const bucketKey = sessionBucketKey(item);
      const existing = sessionGroupMap.get(bucketKey);
      if (existing) {
        existing.entries.push({ entry, accountChanged: false, modelChanged: false });
        continue;
      }

      const group: ActivityClusterGroup<T> = {
        kind: 'session',
        key: `session:${bucketKey}`,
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

  // 修正差量基线与聚落头元数据：
  // 1) 差量签名优先选取组内第一条已完成且解析出真实路由/模型的条目（优先主会话），
  //    防止最新一条处于 pending 时因仅有路由组名导致下面历史行全部误报 modelChanged；
  // 2) 聚落头只要组内存在主会话请求，就优先以主会话条目为代表，避免子代理状态误标整张父卡片。
  for (const group of groups) {
    if (group.kind !== 'session') continue;
    const isResolvedRoute = ({ entry }: ActivityClusterEntry<T>) =>
      entry.item.statusTone !== 'pending' &&
      Boolean(entry.item.upstreamModel || entry.item.routedAccount || entry.item.providerName);

    const isPrimary = ({ entry }: ActivityClusterEntry<T>) =>
      !entry.item.isSubagent &&
      entry.item.visualCategory !== 'prompt_optimize' &&
      entry.item.visualCategory !== 'title_generation';
    const resolvedPrimary = group.entries.find((item) => isPrimary(item) && isResolvedRoute(item));
    const resolvedAny = resolvedPrimary ?? group.entries.find(isResolvedRoute);
    const firstPrimary = resolvedPrimary ?? group.entries.find(isPrimary);
    const baseItem = resolvedAny ? resolvedAny.entry.item : (firstPrimary ?? group.entries[0]).entry.item;
    const headerSource = (firstPrimary ?? resolvedAny ?? group.entries[0]).entry.item;
    const fallbackTitle = headerSource.sessionTitle || group.entries.find(({ entry }) => entry.item.sessionTitle)?.entry.item.sessionTitle;
    const fallbackWs = headerSource.workspaceName
      ? { name: headerSource.workspaceName, path: headerSource.workspacePath }
      : (() => {
          const found = group.entries.find(({ entry }) => entry.item.workspaceName)?.entry.item;
          return found ? { name: found.workspaceName, path: found.workspacePath } : null;
        })();

    const headerItem =
      headerSource.sessionTitle === fallbackTitle && headerSource.workspaceName === fallbackWs?.name
        ? headerSource
        : {
            ...headerSource,
            sessionTitle: fallbackTitle,
            workspaceName: fallbackWs?.name,
            workspacePath: fallbackWs?.path,
          };

    const baseSig = extractRouteSignature(baseItem);
    const baseModel = normalizeModel(baseSig.displayModel || baseSig.upstreamModel);

    group.headerItem = headerItem;
    group.headerSignature = baseSig;

    for (const itemEntry of group.entries) {
      const child = itemEntry.entry.item;
      const sig = extractRouteSignature(child);
      itemEntry.accountChanged = Boolean(
        sig.account && baseSig.account && sig.account !== baseSig.account,
      );
      const childModel = normalizeModel(sig.displayModel || sig.upstreamModel);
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

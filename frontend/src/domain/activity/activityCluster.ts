import { resolveClusterSessionId } from './streamRowSession.ts';
import type { ActivityStreamRowItem } from './streamRowTypes';

export type ActivityListMode = 'cluster' | 'timeline';
export type ActivityListDensity = 'detailed' | 'compact';

type Row = { item: ActivityStreamRowItem };

export interface ActivityClusterGroup<T extends Row> {
  kind: 'session' | 'standalone';
  key: string;
  headerItem: ActivityStreamRowItem;
  entries: T[];
}

function resolveSessionHeader(entries: Row[]): ActivityStreamRowItem {
  // 优先使用已解析路由的主会话行。即使主会话仍在等待，也不要让子代理或辅助任务代表整组。
  const isPrimary = ({ item }: Row) =>
    !item.isSubagent && item.visualCategory !== 'prompt_optimize' &&
    item.visualCategory !== 'prompt_prediction' && item.visualCategory !== 'title_generation';
  const isResolved = ({ item }: Row) =>
    item.statusTone !== 'pending' && Boolean(item.upstreamModel || item.routedAccount || item.providerName);
  const header = (
    entries.find((row) => isPrimary(row) && isResolved(row)) ??
    entries.find(isPrimary) ?? entries.find(isResolved) ?? entries[0]
  ).item;
  const sessionTitle = header.sessionTitle || entries.find(({ item }) => item.sessionTitle)?.item.sessionTitle;
  const workspace = header.workspaceName ? header : entries.find(({ item }) => item.workspaceName)?.item;
  if (header.sessionTitle === sessionTitle && header.workspaceName === workspace?.workspaceName) return header;
  return { ...header, sessionTitle, workspaceName: workspace?.workspaceName, workspacePath: workspace?.workspacePath };
}

/** 按根会话和客户端合并交错请求，保留首次出现的顺序。无会话的请求单独展示。 */
export function groupActivityStreamRows<T extends Row>(
  items: T[],
  mode: ActivityListMode = 'cluster',
): ActivityClusterGroup<T>[] {
  const groups: ActivityClusterGroup<T>[] = [];
  const sessions = new Map<string, ActivityClusterGroup<T>>();

  for (const entry of items) {
    const { item } = entry;
    const sessionId = mode === 'cluster' ? resolveClusterSessionId(item) : '';
    if (!sessionId) {
      groups.push({ kind: 'standalone', key: `standalone:${item.id}`, headerItem: item, entries: [entry] });
      continue;
    }

    const client = item.clientKind && item.clientKind !== 'other' ? item.clientKind : item.clientLabel;
    const key = `session:${sessionId}::${client}`;
    let group = sessions.get(key);
    if (!group) {
      group = { kind: 'session', key, headerItem: item, entries: [] };
      sessions.set(key, group);
      groups.push(group);
    }
    group.entries.push(entry);
  }

  for (const group of sessions.values()) {
    group.headerItem = resolveSessionHeader(group.entries);
  }
  return groups;
}

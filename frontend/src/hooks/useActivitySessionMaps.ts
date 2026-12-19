import { useEffect, useMemo } from 'react';
import { useShallow } from 'zustand/react/shallow';
import type { ActivityLog, SessionItem } from '../types';
import { buildSessionTitleMap, buildSessionWorkspaceMap } from '../domain/activity/activitySummary';
import type { TopologySession } from '../domain/topology/types';
import { useSessionStore } from '../stores/useSessionStore';

// 会话摘要还包含用量、最近调用和位置等信息。只有以下展示字段变化时才需要重建索引。
function createMetadataSelector() {
  let previous: SessionItem[] = [];
  let input = previous;
  return ({ sessions }: { sessions: SessionItem[] }) => {
    if (sessions === input) return previous;
    input = sessions;
    if (sessions.length !== previous.length || sessions.some((next, i) => {
      const old = previous[i];
      return next.id !== old.id || next.title !== old.title ||
        next.workspace_path !== old.workspace_path || next.workspace_name !== old.workspace_name;
    })) previous = sessions;
    return previous;
  };
}

export function useActivitySessionMetadata() {
  const selectMetadata = useMemo(createMetadataSelector, []);
  return useSessionStore(selectMetadata);
}

/** 只提取当前列表没有记录的实时标题，不让 Token 心跳重建整个标题索引。 */
function activeTitleOverrides(sessions: TopologySession[] | undefined, recorded: Map<string, string>) {
  const extra = new Map<string, string>();
  for (const session of sessions ?? []) {
    const id = session.sessionId?.trim();
    const title = session.sessionTitle?.trim();
    if (id && title && !recorded.has(id) && !extra.has(id)) extra.set(id, title);
  }
  return extra;
}

/**
 * 统一从全局 `useSessionStore`、活动日志与在途拓扑会话构建：
 * - `sessionTitleMap`: `Map<string, string>`
 * - `sessionWorkspaceMap`: `Map<string, { name: string; path?: string }>`
 */
export function useActivitySessionMaps(
  logs?: ActivityLog[],
  activeSessions?: TopologySession[],
) {
  const storeSessions = useActivitySessionMetadata();

  useEffect(() => {
    if (useSessionStore.getState().sessions.length === 0) {
      void useSessionStore.getState().fetchSessions();
    }
  }, []);

  const recorded = useMemo(() => buildSessionTitleMap(storeSessions, logs ?? []), [storeSessions, logs]);
  const selectTitles = useShallow((sessions: TopologySession[] | undefined) => activeTitleOverrides(sessions, recorded));
  const live = selectTitles(activeSessions);
  const sessionTitleMap = useMemo(() => {
    if (live.size === 0) return recorded;
    const titles = new Map(recorded);
    for (const [id, title] of live) titles.set(id, title);
    return titles;
  }, [recorded, live]);

  const sessionWorkspaceMap = useMemo(
    () => buildSessionWorkspaceMap(storeSessions),
    [storeSessions],
  );

  return { sessionTitleMap, sessionWorkspaceMap };
}

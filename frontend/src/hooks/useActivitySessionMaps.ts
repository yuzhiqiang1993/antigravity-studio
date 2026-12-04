import { useEffect, useMemo } from 'react';
import type { ActivityLog } from '../types';
import { buildSessionTitleMap, buildSessionWorkspaceMap } from '../domain/activity/activitySummary';
import type { TopologySession } from '../domain/topology/types';
import { useSessionStore } from '../stores/useSessionStore';

/**
 * 统一从全局 `useSessionStore`、活动日志与在途拓扑会话构建：
 * - `sessionTitleMap`: `Map<string, string>`
 * - `sessionWorkspaceMap`: `Map<string, { name: string; path?: string }>`
 */
export function useActivitySessionMaps(
  logs?: ActivityLog[],
  activeSessions?: TopologySession[],
) {
  const storeSessions = useSessionStore((state) => state.sessions);

  useEffect(() => {
    if (useSessionStore.getState().sessions.length === 0) {
      void useSessionStore.getState().fetchSessions();
    }
  }, []);

  const sessionTitleMap = useMemo(() => {
    const map = buildSessionTitleMap(storeSessions, logs ?? []);
    if (activeSessions) {
      for (const sess of activeSessions) {
        const sid = sess.sessionId?.trim();
        const title = sess.sessionTitle?.trim();
        if (sid && title && !map.has(sid)) {
          map.set(sid, title);
        }
      }
    }
    return map;
  }, [storeSessions, logs, activeSessions]);

  const sessionWorkspaceMap = useMemo(
    () => buildSessionWorkspaceMap(storeSessions),
    [storeSessions],
  );

  return { sessionTitleMap, sessionWorkspaceMap };
}

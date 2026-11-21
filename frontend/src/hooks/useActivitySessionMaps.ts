import { useEffect, useMemo } from 'react';
import type { ActivityLog } from '../types';
import type { TopologySession } from '../domain/topology/types';
import { useSessionStore } from '../stores/useSessionStore';
import { workspaceFileName } from '../utils/path';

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
    const map = new Map<string, string>();
    for (const sess of storeSessions) {
      if (sess.id && sess.title?.trim()) {
        map.set(sess.id, sess.title.trim());
      }
    }
    if (logs) {
      for (const log of logs) {
        const sid = log.session_id?.trim();
        const title = log.session_title?.trim();
        if (sid && title) {
          map.set(sid, title);
        }
      }
    }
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

  const sessionWorkspaceMap = useMemo(() => {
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
  }, [storeSessions]);

  return { sessionTitleMap, sessionWorkspaceMap };
}

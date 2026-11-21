import { useCallback, useEffect, useRef, useState } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

/**
 * 订阅并安全刷新各宿主当前活跃邮箱（内置版本号守卫，防止迟到的初始快照覆盖最新清空事件）。
 */
export function useHostActiveEmails(enabled = true) {
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const guardRef = useRef(createLatestRequestGuard());

  const refreshHostActiveEmails = useCallback(async () => {
    const token = guardRef.current.next();
    const emails = await StudioApi.getHostActiveEmails();
    if (guardRef.current.isCurrent(token)) {
      setHostActiveEmails(emails);
    }
    return emails;
  }, []);

  useEffect(() => {
    if (!enabled) return;
    let disposed = false;
    void refreshHostActiveEmails().catch(() => {});
    const unlisten = StudioEvents.onHostActiveEmailsChanged((emails) => {
      if (disposed) return;
      guardRef.current.invalidate();
      setHostActiveEmails(emails);
    });
    return () => {
      disposed = true;
      guardRef.current.invalidate();
      if (typeof unlisten === 'function') unlisten();
    };
  }, [enabled, refreshHostActiveEmails]);

  return { hostActiveEmails, setHostActiveEmails, refreshHostActiveEmails };
}

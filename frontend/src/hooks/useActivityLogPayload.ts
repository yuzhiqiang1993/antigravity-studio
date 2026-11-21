import { useEffect, useState } from 'react';
import type { ActivityPayload } from '../types';
import { StudioApi } from '../ipc/bindings';

/**
 * 按需加载单条活动日志的请求/响应 Payload（带取消守卫，防止快速切换日志行时旧结果串台）。
 */
export function useActivityLogPayload(
  logOrId: string | { id?: string } | null | undefined,
  enabled = true
) {
  const logId = typeof logOrId === 'string' ? logOrId : logOrId?.id ?? null;
  const [payload, setPayload] = useState<ActivityPayload | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!logId || !enabled) {
      setPayload(null);
      setLoading(false);
      return;
    }
    let cancelled = false;
    setPayload(null);
    setLoading(true);
    StudioApi.getLogPayload(logId)
      .then((res) => {
        if (!cancelled) setPayload(res);
      })
      .catch(() => {
        if (!cancelled) setPayload(null);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [enabled, logId]);

  return { payload, loading, loadingPayload: loading };
}

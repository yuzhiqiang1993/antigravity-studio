import { useCallback, useEffect, useRef, useState } from 'react';
import { copyTextToClipboard } from '../utils/clipboard';

export const COPY_FEEDBACK_MS = {
  brief: 1200,
  activity: 1500,
  link: 1600,
  standard: 1800,
  extended: 2000,
} as const;

/**
 * 通用复制反馈 Hook：
 * 自动管理定时器清理、卸载防泄漏与并发请求版本号防晚到回调串台。
 */
export function useCopyFeedback<K extends string = string>(
  durationMs: number = COPY_FEEDBACK_MS.standard,
  copy = copyTextToClipboard,
) {
  const [copiedKey, setCopiedKey] = useState<K | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const seqRef = useRef(0);
  const mountedRef = useRef(true);

  const clearTimer = useCallback(() => {
    if (timerRef.current !== null) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  const clear = useCallback(() => {
    seqRef.current += 1;
    clearTimer();
    if (mountedRef.current) {
      setCopiedKey(null);
    }
  }, [clearTimer]);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      seqRef.current += 1;
      clearTimer();
    };
  }, [clearTimer]);

  const triggerCopy = useCallback(
    async (key: K, text: string, successNotice?: string): Promise<boolean> => {
      const token = ++seqRef.current;
      clearTimer();
      const isCurrent = () => mountedRef.current && token === seqRef.current;
      const ok = await copy(text, successNotice, isCurrent);
      if (!isCurrent()) return false;
      setCopiedKey(ok ? key : null);
      if (ok) {
        timerRef.current = setTimeout(() => {
          timerRef.current = null;
          if (isCurrent()) setCopiedKey(null);
        }, durationMs);
      }
      return ok;
    },
    [clearTimer, copy, durationMs],
  );

  return { copiedKey, triggerCopy, clear };
}

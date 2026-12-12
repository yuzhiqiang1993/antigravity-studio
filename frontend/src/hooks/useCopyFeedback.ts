import { useCallback, useEffect, useRef, useState } from 'react';
import { copyTextToClipboard } from '../utils/clipboard';

/**
 * 通用复制反馈 Hook：
 * 自动管理定时器清理、卸载防泄漏与并发请求版本号防晚到回调串台。
 */
export function useCopyFeedback<K extends string = string>(durationMs = 1800) {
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

  const scheduleCopied = useCallback(
    (key: K, token: number): boolean => {
      if (!mountedRef.current || token !== seqRef.current) return false;
      setCopiedKey(key);
      clearTimer();
      timerRef.current = setTimeout(() => {
        timerRef.current = null;
        if (mountedRef.current && token === seqRef.current) {
          setCopiedKey(null);
        }
      }, durationMs);
      return true;
    },
    [clearTimer, durationMs],
  );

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

  const markCopied = useCallback(
    (key: K) => {
      const token = ++seqRef.current;
      scheduleCopied(key, token);
    },
    [scheduleCopied],
  );

  const triggerCopy = useCallback(
    async (key: K, text: string, successNotice?: string): Promise<boolean> => {
      const token = ++seqRef.current;
      clearTimer();
      const isCurrent = () => mountedRef.current && token === seqRef.current;
      const ok = await copyTextToClipboard(text, successNotice, isCurrent);
      if (!isCurrent()) return false;
      if (!ok) {
        setCopiedKey(null);
        return false;
      }
      return scheduleCopied(key, token);
    },
    [clearTimer, scheduleCopied],
  );

  return { copiedKey, triggerCopy, markCopied, clear };
}

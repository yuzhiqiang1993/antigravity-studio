import { useCallback, useEffect, useRef, useState } from 'react';

/**
 * 通用复制反馈 Hook：
 * 自动管理定时器清理、卸载防泄漏与并发请求版本号防晚到回调串台。
 */
export function useCopyFeedback<K extends string = string>(durationMs = 1800) {
  const [copiedKey, setCopiedKey] = useState<K | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const seqRef = useRef(0);
  const mountedRef = useRef(true);

  const clear = useCallback(() => {
    seqRef.current += 1;
    if (timerRef.current !== null) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    if (mountedRef.current) {
      setCopiedKey(null);
    }
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      seqRef.current += 1;
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, []);

  const triggerCopy = useCallback(
    async (key: K, text: string): Promise<boolean> => {
      const token = ++seqRef.current;
      try {
        await navigator.clipboard.writeText(text);
        if (!mountedRef.current || token !== seqRef.current) return false;
        setCopiedKey(key);
        if (timerRef.current !== null) clearTimeout(timerRef.current);
        timerRef.current = setTimeout(() => {
          timerRef.current = null;
          if (mountedRef.current && token === seqRef.current) {
            setCopiedKey(null);
          }
        }, durationMs);
        return true;
      } catch {
        return false;
      }
    },
    [durationMs],
  );

  return { copiedKey, triggerCopy, clear };
}

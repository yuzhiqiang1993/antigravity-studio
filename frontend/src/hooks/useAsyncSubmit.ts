import { useCallback, useRef, useState } from 'react';

/**
 * 通用防重入异步提交 Hook：
 * 结合同步 ref 锁 + React submitting 状态 + 错误信息管理。
 */
export function useAsyncSubmit() {
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pendingRef = useRef(false);

  const run = useCallback(async <T,>(task: () => Promise<T>): Promise<T | undefined> => {
    if (pendingRef.current) return undefined;
    pendingRef.current = true;
    setSubmitting(true);
    setError(null);
    try {
      return await task();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      throw err;
    } finally {
      pendingRef.current = false;
      setSubmitting(false);
    }
  }, []);

  const clearError = useCallback(() => setError(null), []);

  return { submitting, error, setError, clearError, run, pendingRef };
}

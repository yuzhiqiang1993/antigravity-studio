import { useCallback, useEffect, useRef, useState } from 'react';
import type { AccountOperationFeedback } from '../../../domain/quota/types';

export interface AccountSwitchBridge {
  switchingAccountId: string | null;
  setSwitchingAccountId: React.Dispatch<React.SetStateAction<string | null>>;
  beginSwitchFeedback: (accountId: string) => number;
  finishSwitchFeedback: (
    accountId: string,
    id: number,
    message: string,
    kind: 'SUCCESS' | 'WARNING' | 'ERROR'
  ) => void;
}

export interface UseAccountSwitchFeedbackResult extends AccountSwitchBridge {
  switchFeedbackByAccountId: Record<string, AccountOperationFeedback>;
}

/**
 * 管理账号切换的进行中状态与卡片内短时操作反馈，并在卸载时自动清理未到期定时器。
 */
export function useAccountSwitchFeedback(
  switchingLabel: string
): UseAccountSwitchFeedbackResult {
  const [switchingAccountId, setSwitchingAccountId] = useState<string | null>(null);
  const [switchFeedbackByAccountId, setSwitchFeedbackByAccountId] = useState<
    Record<string, AccountOperationFeedback>
  >({});
  const mounted = useRef(false);
  const sequenceRef = useRef(0);
  const timersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());

  useEffect(() => {
    mounted.current = true;
    const timers = timersRef.current;
    return () => {
      mounted.current = false;
      timers.forEach((timer) => window.clearTimeout(timer));
      timers.clear();
    };
  }, []);

  const beginSwitchFeedback = useCallback(
    (accountId: string): number => {
      const id = ++sequenceRef.current;
      setSwitchFeedbackByAccountId((prev) => ({
        ...prev,
        [accountId]: { id, message: switchingLabel, kind: null },
      }));
      return id;
    },
    [switchingLabel]
  );

  const finishSwitchFeedback = useCallback(
    (
      accountId: string,
      id: number,
      message: string,
      kind: 'SUCCESS' | 'WARNING' | 'ERROR'
    ) => {
      if (!mounted.current) return;
      setSwitchFeedbackByAccountId((prev) => {
        if (prev[accountId]?.id !== id) return prev;
        return { ...prev, [accountId]: { id, message, kind } };
      });
      const existing = timersRef.current.get(accountId);
      if (existing) window.clearTimeout(existing);
      const timer = window.setTimeout(() => {
        timersRef.current.delete(accountId);
        setSwitchFeedbackByAccountId((prev) => {
          if (prev[accountId]?.id !== id) return prev;
          const next = { ...prev };
          delete next[accountId];
          return next;
        });
      }, 2400);
      timersRef.current.set(accountId, timer);
    },
    []
  );

  return {
    switchingAccountId,
    setSwitchingAccountId,
    switchFeedbackByAccountId,
    beginSwitchFeedback,
    finishSwitchFeedback,
  };
}

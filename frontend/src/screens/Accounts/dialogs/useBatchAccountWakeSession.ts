import { useCallback, useEffect, useRef, useState, type Dispatch, type RefObject, type SetStateAction } from 'react';
import type { TranslationContext } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { readErrorMessage } from '../../../utils/errorMessage';
import { createLatestRequestGuard, type LatestRequestGuard } from '../../../utils/latestRequestGuard';
import { notify } from '../../../stores/useNotificationStore';
import {
  EMPTY_WAKE_PROGRESS,
  type AccountWakeProgress,
  type AccountWakeTarget,
} from './AccountWakeComponents';
import { collectInactiveWakeAccountIds } from '../../../domain/quota/wakeWindows';
import { mapBackendWakeProgress } from '../../../domain/quota/wakeProgress';

/**
 * 批量账号唤醒向导会话 Hook：
 * 管理后端任务准备/恢复、进度事件流、选择集同步与启动/中止动作。
 */
export function useBatchAccountWakeSession(params: {
  enabled: boolean;
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  t: TranslationContext['t'];
  onEnterResults: () => void;
  onRevertConfigure: () => void;
  onResetCustomConcurrency: () => void;
}) {
  const {
    enabled,
    accounts,
    quotas,
    t,
    onEnterResults,
    onRevertConfigure,
    onResetCustomConcurrency,
  } = params;

  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [progress, setProgress] = useState<AccountWakeProgress>(EMPTY_WAKE_PROGRESS);
  const progressRef = useRef(progress);
  const initialAccountsRef = useRef(accounts);
  progressRef.current = progress;
  initialAccountsRef.current = accounts;

  const [progressReads] = useState(createLatestRequestGuard);
  const saveSelection = useBatchWakeSubscription(
    enabled, setProgress, setSelectedIds, onEnterResults, initialAccountsRef, progressRef, progressReads, t,
  );

  const { setSelection, selectOnlyInactive } = useBatchWakeSelection(
    quotas, saveSelection, setSelectedIds, onResetCustomConcurrency,
  );

  const startBatchWake = useCallback(
    async (
      selectedAccounts: AccountInfo[],
      targets: AccountWakeTarget[],
      concurrency: number,
      prompt: string,
    ) => {
      try {
        await StudioApi.startAccountWake({
          account_ids: selectedAccounts.map((account) => account.id),
          targets,
          concurrency,
          prompt,
        });
      } catch (err: unknown) {
        notify.error(readErrorMessage(err) || t('accountsWakeStatusFailed'));
        onRevertConfigure();
      }
    },
    [t, onRevertConfigure],
  );

  const stopBatchWake = useCallback(async () => {
    const request = progressReads.next();
    try {
      const stopped = await StudioApi.stopAccountWake();
      if (progressReads.isCurrent(request)) setProgress(mapBackendWakeProgress(stopped));
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || t('accountsWakeStatusFailed'));
    }
  }, [progressReads, t]);

  return {
    selectedIds,
    progress,
    setSelection,
    selectOnlyInactive,
    startBatchWake,
    stopBatchWake,
  };
}

function useBatchWakeSelection(
  quotas: Record<string, AccountQuotaSnapshot>,
  saveSelection: ReturnType<typeof useBatchWakeSubscription>,
  setSelectedIds: Dispatch<SetStateAction<Set<string>>>,
  onResetCustomConcurrency: () => void,
) {
  const applySelection = useCallback(
    (select: string[], deselect: string[]) => {
      if (!select.length && !deselect.length) return;
      setSelectedIds((prev) => {
        const next = new Set(prev);
        deselect.forEach((id) => next.delete(id));
        select.forEach((id) => next.add(id));
        return next;
      });
      onResetCustomConcurrency();
      if (deselect.length) saveSelection.current?.(deselect, false);
      if (select.length) saveSelection.current?.(select, true);
    },
    [onResetCustomConcurrency, saveSelection],
  );

  const setSelection = useCallback(
    (ids: string[], selected: boolean) => selected ? applySelection(ids, []) : applySelection([], ids),
    [applySelection],
  );

  const selectOnlyInactive = useCallback(
    (filteredAccounts: AccountInfo[], flags: { wakeGemini: boolean; wakeClaude: boolean }) => {
      const inactive = new Set(collectInactiveWakeAccountIds(filteredAccounts, quotas, flags));
      const scope = new Set(filteredAccounts.map((account) => account.id));
      applySelection([...inactive], [...scope].filter((id) => !inactive.has(id)));
    },
    [quotas, applySelection],
  );

  return { setSelection, selectOnlyInactive };
}

function useBatchWakeSubscription(
  enabled: boolean,
  setProgress: Dispatch<SetStateAction<AccountWakeProgress>>,
  setSelectedIds: Dispatch<SetStateAction<Set<string>>>,
  onEnterResults: () => void,
  initialAccountsRef: RefObject<AccountInfo[]>,
  progressRef: RefObject<AccountWakeProgress>,
  progressReads: LatestRequestGuard,
  t: TranslationContext['t'],
) {
  const saveSelection = useRef<((ids: string[], selected: boolean) => void) | null>(null);
  useEffect(() => {
    if (!enabled) return;
    let active = true;
    // 空 ID 列表在 RPC 中表示全部账号。只串行提交本次筛选内的非空变更。
    let pending = Promise.resolve();
    saveSelection.current = (ids, selected) => {
      pending = pending.then(async () => {
        if (!active) return;
        const request = progressReads.next();
        const next = await StudioApi.setAccountWakeSelection(ids, selected);
        if (active && progressReads.isCurrent(request)) setProgress(mapBackendWakeProgress(next));
      }).catch(() => {});
    };
    const applyProgress = (next: AccountWakeProgress) => {
      const wasRunning = progressRef.current.isRunning;
      progressRef.current = next;
      setProgress(next);
      if (next.isRunning && !wasRunning) onEnterResults();
      setSelectedIds(
        new Set(
          Object.entries(next.states)
            .filter(([, state]) => state.isSelected)
            .map(([accountID]) => accountID)
        )
      );
    };

    const initialize = async () => {
      try {
        const request = progressReads.next();
        const current = await StudioApi.getAccountWakeProgress();
        if (!active || !progressReads.isCurrent(request)) return;
        if (current && current.is_running) {
          applyProgress(mapBackendWakeProgress(current));
          return;
        }
        const prepared = await StudioApi.prepareAccountWake(
          initialAccountsRef.current.map((account) => ({
            account_id: account.id,
            email: account.profile?.email || '',
          }))
        );
        if (active && progressReads.isCurrent(request)) applyProgress(mapBackendWakeProgress(prepared));
      } catch (err) {
        console.error('Failed to prepare account wake:', err);
      }
    };
    const unbind = StudioEvents.onAccountWakeProgress((next) => {
      if (!active || !next) return;
      // 快捷唤醒也复用该事件，但只在非批量快照里临时附带运行中的单号明细。
      if (!next.is_running && Object.values(next.states || {}).some((item) => item.status === 'RUNNING')) return;
      progressReads.invalidate();
      const mapped = mapBackendWakeProgress(next);
      const wasRunning = progressRef.current.isRunning;
      applyProgress(mapped);
      if (wasRunning && !mapped.isRunning) {
        notify[mapped.successCount > 0 && mapped.failedCount === 0 ? 'success' : 'warning'](
          t('accountsWakeSuccessNotice', { count: mapped.successCount })
        );
      }
    });
    void initialize();

    return () => {
      active = false;
      progressReads.invalidate();
      saveSelection.current = null;
      unbind();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, progressReads, t]);
  return saveSelection;
}

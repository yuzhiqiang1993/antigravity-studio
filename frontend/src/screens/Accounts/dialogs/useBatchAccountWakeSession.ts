import { useCallback, useEffect, useRef, useState, type Dispatch, type RefObject, type SetStateAction } from 'react';
import type { TranslationContext } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import {
  EMPTY_WAKE_PROGRESS,
  type AccountWakeProgress,
  type AccountWakeTarget,
} from './AccountWakeComponents';
import { collectInactiveWakeAccountIds, mapBackendWakeProgress } from './accountWakeDefaults';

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

  useBatchWakeSubscription(enabled, setProgress, setSelectedIds, onEnterResults, initialAccountsRef, progressRef, t);

  const setSelection = useCallback(
    (ids: string[], selected: boolean) => {
      setSelectedIds((prev) => {
        const next = new Set(prev);
        ids.forEach((id) => (selected ? next.add(id) : next.delete(id)));
        return next;
      });
      onResetCustomConcurrency();
      StudioApi.setAccountWakeSelection(ids, selected)
        .then((next) => setProgress(mapBackendWakeProgress(next)))
        .catch(() => undefined);
    },
    [onResetCustomConcurrency],
  );

  const selectOnlyInactive = useCallback(
    (
      filteredAccounts: AccountInfo[],
      flags: { wakeGemini: boolean; wakeClaude: boolean },
    ) => {
      const inactiveIds = collectInactiveWakeAccountIds(filteredAccounts, quotas, flags);
      const scope = new Set(filteredAccounts.map((a) => a.id));
      const scopeIDs = Array.from(scope);
      setSelectedIds((prev) => {
        const next = new Set(prev);
        scope.forEach((id) => {
          if (inactiveIds.includes(id)) next.add(id);
          else next.delete(id);
        });
        return next;
      });
      Promise.all([
        StudioApi.setAccountWakeSelection(scopeIDs, false),
        StudioApi.setAccountWakeSelection(inactiveIds, true),
      ])
        .then(([, next]) => setProgress(mapBackendWakeProgress(next)))
        .catch(() => undefined);
      onResetCustomConcurrency();
    },
    [quotas, onResetCustomConcurrency],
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
    try {
      const stopped = await StudioApi.stopAccountWake();
      setProgress(mapBackendWakeProgress(stopped));
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || t('accountsWakeStatusFailed'));
    }
  }, [t]);

  return {
    selectedIds,
    progress,
    setSelection,
    selectOnlyInactive,
    startBatchWake,
    stopBatchWake,
  };
}

function useBatchWakeSubscription(
  enabled: boolean,
  setProgress: Dispatch<SetStateAction<AccountWakeProgress>>,
  setSelectedIds: Dispatch<SetStateAction<Set<string>>>,
  onEnterResults: () => void,
  initialAccountsRef: RefObject<AccountInfo[]>,
  progressRef: RefObject<AccountWakeProgress>,
  t: TranslationContext['t'],
) {
  useEffect(() => {
    if (!enabled) return;
    let active = true;
    const applyProgress = (next: AccountWakeProgress) => {
      if (!active) return;
      setProgress(next);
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
        const current = await StudioApi.getAccountWakeProgress();
        if (!active) return;
        if (current && current.is_running) {
          applyProgress(mapBackendWakeProgress(current));
          onEnterResults();
          return;
        }
        const prepared = await StudioApi.prepareAccountWake(
          initialAccountsRef.current.map((account) => ({
            account_id: account.id,
            email: account.profile?.email || '',
          }))
        );
        applyProgress(mapBackendWakeProgress(prepared));
      } catch (err) {
        console.error('Failed to prepare account wake:', err);
      }
    };
    void initialize();

    const unbind = StudioEvents.onAccountWakeProgress((next) => {
      const mapped = mapBackendWakeProgress(next);
      const wasRunning = progressRef.current.isRunning;
      applyProgress(mapped);
      if (wasRunning && !mapped.isRunning) {
        notify[mapped.successCount > 0 && mapped.failedCount === 0 ? 'success' : 'warning'](
          t('accountsWakeSuccessNotice', { count: mapped.successCount })
        );
      }
    });

    return () => {
      active = false;
      unbind();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, t]);
}

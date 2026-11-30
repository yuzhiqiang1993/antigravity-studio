import { useCallback, useEffect, useRef, useState, type Dispatch, type RefObject, type SetStateAction } from 'react';
import type { TranslationContext } from '../../../i18n';
import type { AccountInfo } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import type { AccountWakeProgress, AccountWakeStep, AccountWakeTarget } from './AccountWakeComponents';
import {
  mapBackendWakeItemState,
  singleWakeSessions,
  updateSingleWakeProgress,
} from './accountWakeDefaults';

export interface SingleAccountWakeConfig {
  wakeGemini: boolean;
  wakeClaude: boolean;
  wakePrompt: string;
  defaultPrompt: string;
}

/**
 * 单账号快捷唤醒会话 Hook：
 * 独立管理单号后台唤醒进度、增量事件推送、启动与中止，不与批量向导状态串扰。
 */
export function useSingleAccountWakeSession(params: {
  enabled: boolean;
  accountId: string | null | undefined;
  targetAccount: AccountInfo | null;
  defaultPrompt: string;
  t: TranslationContext['t'];
  onEnterResults: () => void;
}) {
  const { enabled, accountId, targetAccount, defaultPrompt, t, onEnterResults } = params;
  const existingSession = enabled && accountId ? singleWakeSessions.get(accountId) : undefined;
  const resumeRunning = Boolean(existingSession?.progress.isRunning);

  const [progress, setProgress] = useState<AccountWakeProgress>(() => {
    if (!enabled || !accountId) {
      return { isRunning: false, totalCount: 0, finishedCount: 0, successCount: 0, failedCount: 0, states: {} };
    }
    if (resumeRunning && existingSession) return existingSession.progress;
    return {
      isRunning: false,
      totalCount: 1,
      finishedCount: 0,
      successCount: 0,
      failedCount: 0,
      states: { [accountId]: { isSelected: true, status: 'PENDING' } },
    };
  });
  const [elapsedMs, setElapsedMs] = useState<number>(
    resumeRunning && existingSession
      ? Math.max(0, Date.now() - existingSession.startedAtMs)
      : existingSession?.elapsedMs ?? 0,
  );
  const [startedAtMs, setStartedAtMs] = useState<number>(
    resumeRunning && existingSession ? existingSession.startedAtMs : 0,
  );
  const progressRef = useRef(progress);
  progressRef.current = progress;

  useSingleWakeSubscription(enabled, accountId, progressRef, defaultPrompt, setProgress, setElapsedMs, setStartedAtMs, onEnterResults);

  const startSingleWake = useStartSingleWake(targetAccount, setStartedAtMs, t);

  const stopSingleWake = useCallback(async () => {
    if (!targetAccount) return;
    const id = targetAccount.id;
    try {
      await StudioApi.stopQuickWakeAccount(id);
      updateSingleWakeProgress(id, {
        ...progressRef.current,
        isRunning: false,
        finishedCount: 1,
        failedCount: 1,
        states: {
          [id]: {
            isSelected: true,
            status: 'FAILED',
            errorMessage: t('accountsWakeStatusStopped'),
          },
        },
      });
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || t('accountsWakeStatusFailed'));
    }
  }, [targetAccount, t]);

  return {
    existingSession,
    resumeRunning,
    progress,
    elapsedMs,
    startedAtMs,
    startSingleWake,
    stopSingleWake,
    initialStep: (resumeRunning ? 'EXECUTION_RESULTS' : 'CONFIGURE_MODELS') as AccountWakeStep,
  };
}

function useSingleWakeSubscription(
  enabled: boolean,
  accountId: string | null | undefined,
  progressRef: RefObject<AccountWakeProgress>,
  defaultPrompt: string,
  setProgress: Dispatch<SetStateAction<AccountWakeProgress>>,
  setElapsedMs: Dispatch<SetStateAction<number>>,
  setStartedAtMs: Dispatch<SetStateAction<number>>,
  onEnterResults: () => void,
) {
  useEffect(() => {
    if (!enabled || !accountId) return;
    let session = singleWakeSessions.get(accountId);
    if (!session) {
      session = {
        progress: progressRef.current,
        wakeGemini: true,
        wakeClaude: true,
        wakePrompt: defaultPrompt,
        startedAtMs: 0,
        elapsedMs: 0,
        listeners: new Set(),
      };
      singleWakeSessions.set(accountId, session);
    }
    const listener = (next: AccountWakeProgress, nextElapsed: number) => {
      setProgress(next);
      setElapsedMs(nextElapsed);
      if (!next.isRunning) setStartedAtMs(0);
    };
    session.listeners.add(listener);
    if (session.progress.isRunning) {
      setProgress(session.progress);
      setStartedAtMs(session.startedAtMs);
      setElapsedMs(Math.max(0, Date.now() - session.startedAtMs));
      onEnterResults();
    }

    const unbindEvents = StudioEvents.onAccountWakeProgress((next) => {
      const currentSession = singleWakeSessions.get(accountId);
      const item = next?.states?.[accountId];
      if (!currentSession || !currentSession.progress.isRunning || !item) return;
      const prevItem = currentSession.progress.states[accountId];
      updateSingleWakeProgress(accountId, {
        ...currentSession.progress,
        states: {
          ...currentSession.progress.states,
          [accountId]: mapBackendWakeItemState(item, {
            isSelected: prevItem?.isSelected ?? true,
            status: 'RUNNING',
            prompt: item.prompt ?? currentSession.wakePrompt,
            errorMessage: prevItem?.errorMessage ?? item.error_message ?? null,
          }),
        },
      });
    });

    return () => {
      session?.listeners.delete(listener);
      const current = singleWakeSessions.get(accountId);
      if (current && !current.progress.isRunning && current.listeners.size === 0) {
        singleWakeSessions.delete(accountId);
      }
      unbindEvents();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, accountId]);
}

function useStartSingleWake(
  targetAccount: AccountInfo | null,
  setStartedAtMs: Dispatch<SetStateAction<number>>,
  t: TranslationContext['t'],
) {
  return useCallback(
    async (targets: AccountWakeTarget[], cfg: SingleAccountWakeConfig) => {
      if (!targetAccount) return;
      const id = targetAccount.id;
      const effectivePrompt = cfg.wakePrompt.trim() || cfg.defaultPrompt;
      const started = Date.now();
      const runningProgress: AccountWakeProgress = {
        isRunning: true,
        totalCount: 1,
        finishedCount: 0,
        successCount: 0,
        failedCount: 0,
        states: { [id]: { isSelected: true, status: 'RUNNING', prompt: effectivePrompt } },
      };
      const existing = singleWakeSessions.get(id);
      setStartedAtMs(started);
      singleWakeSessions.set(id, {
        progress: runningProgress,
        wakeGemini: cfg.wakeGemini,
        wakeClaude: cfg.wakeClaude,
        wakePrompt: effectivePrompt,
        startedAtMs: started,
        elapsedMs: 0,
        listeners: existing?.listeners ?? new Set(),
      });
      updateSingleWakeProgress(id, runningProgress, 0);

      try {
        const res = await StudioApi.quickWakeAccount(id, targets, effectivePrompt);
        if (!singleWakeSessions.get(id)?.progress.isRunning) return;
        if (res) {
          const isSuccess = res.status === 'SUCCESS' || res.status === 'PARTIAL_SUCCESS';
          updateSingleWakeProgress(id, {
            isRunning: false,
            totalCount: 1,
            finishedCount: 1,
            successCount: isSuccess ? 1 : 0,
            failedCount: isSuccess ? 0 : 1,
            states: { [id]: mapBackendWakeItemState(res, { isSelected: true }) },
          });
          if (isSuccess) {
            notify.success(t('accountsWakeSingleSuccessNotice'));
            void useAccountStore.getState().refreshAccountQuota(id).catch(() => { });
          } else if (res.status === 'RATE_LIMITED') {
            notify.warning(t('accountsWakeStatusRateLimited'));
          } else {
            notify.error(res.error_message || t('accountsWakeStatusFailed'));
          }
          void useAccountStore.getState().fetchAccounts().catch(() => { });
        }
      } catch (err: unknown) {
        if (!singleWakeSessions.get(id)?.progress.isRunning) return;
        notify.error(readErrorMessage(err) || t('accountsWakeStatusFailed'));
        updateSingleWakeProgress(id, {
          isRunning: false,
          totalCount: 1,
          finishedCount: 1,
          successCount: 0,
          failedCount: 1,
          states: { [id]: { isSelected: true, status: 'FAILED', errorMessage: readErrorMessage(err) } },
        });
      }
    },
    [targetAccount, t]
  );
}

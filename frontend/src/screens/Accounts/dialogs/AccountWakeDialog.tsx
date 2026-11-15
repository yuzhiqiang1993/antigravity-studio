import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import type { TierFilterValue } from '../TierFilterChips';
import {
  EMPTY_WAKE_PROGRESS,
  type AccountWakeProgress,
  type AccountWakeStep,
  type AccountWakeTarget,
} from './AccountWakeComponents';
import {
  collectInactiveWakeAccountIds,
  mapBackendWakeItemState,
  mapBackendWakeProgress,
  singleWakeSessions,
  updateSingleWakeProgress,
} from './accountWakeDefaults';
import {
  AccountWakeDialogFooter,
  AccountWakeDialogHeader,
  AccountWakeNavigationBar,
  AccountWakeStepContent,
  buildWakeTierFilterOptions,
  collectWakeTagStats,
  computeWakeTierCounts,
  filterWakeAccounts,
} from './AccountWakeStepViews';

/**
 * 一键唤醒向导
 *
 * 支持两种模式：
 * 1. 批量向导模式（从顶栏唤起）：三步向导（选账号 -> 配置模型 -> 执行汇总），尺寸 860x660
 * 2. 单账号快捷模式（从账号卡片菜单唤起）：紧凑尺寸 580px，直达模型与参数配置，单号并发探测且执行完成后自动刷新配额。
 */
export interface AccountWakeDialogProps {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  isDark?: boolean;
  initialSelectedAccountId?: string | null;
  onDismiss: () => void;
}

export const AccountWakeDialog: React.FC<AccountWakeDialogProps> = ({
  accounts,
  quotas,
  isPrivacyMode,
  isDark = false,
  initialSelectedAccountId,
  onDismiss,
}) => {
  const { t } = useTranslation();
  const isSingleMode = Boolean(initialSelectedAccountId);
  const targetAccount = useMemo(
    () => (isSingleMode ? accounts.find((a) => a.id === initialSelectedAccountId) ?? null : null),
    [accounts, initialSelectedAccountId, isSingleMode]
  );

  const existingSingleSession =
    isSingleMode && initialSelectedAccountId
      ? singleWakeSessions.get(initialSelectedAccountId)
      : undefined;
  const resumeRunningSingle = Boolean(existingSingleSession?.progress.isRunning);

  const [currentStep, setCurrentStep] = useState<AccountWakeStep>(
    isSingleMode
      ? resumeRunningSingle
        ? 'EXECUTION_RESULTS'
        : 'CONFIGURE_MODELS'
      : 'SELECT_ACCOUNTS'
  );
  const [selectedIds, setSelectedIds] = useState<Set<string>>(
    initialSelectedAccountId ? new Set([initialSelectedAccountId]) : new Set()
  );
  const [tierFilter, setTierFilter] = useState<TierFilterValue>('ALL');
  const [selectedTagFilter, setSelectedTagFilter] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');

  const [wakeGemini, setWakeGemini] = useState(
    resumeRunningSingle && existingSingleSession ? existingSingleSession.wakeGemini : true
  );
  const [wakeArgon, setWakeArgon] = useState(
    resumeRunningSingle && existingSingleSession ? existingSingleSession.wakeArgon : true
  );
  const [wakeClaude, setWakeClaude] = useState(
    resumeRunningSingle && existingSingleSession ? existingSingleSession.wakeClaude : true
  );
  const [customConcurrency, setCustomConcurrency] = useState<number | null>(null);
  const [wakePrompt, setWakePrompt] = useState(
    resumeRunningSingle && existingSingleSession ? existingSingleSession.wakePrompt : ''
  );

  const [progress, setProgress] = useState<AccountWakeProgress>(
    isSingleMode && initialSelectedAccountId
      ? resumeRunningSingle && existingSingleSession
        ? existingSingleSession.progress
        : {
            isRunning: false,
            totalCount: 1,
            finishedCount: 0,
            successCount: 0,
            failedCount: 0,
            states: {
              [initialSelectedAccountId]: {
                isSelected: true,
                status: 'PENDING',
              },
            },
          }
      : EMPTY_WAKE_PROGRESS
  );
  const [expandedAccountIds, setExpandedAccountIds] = useState<string[]>(
    initialSelectedAccountId ? [initialSelectedAccountId] : []
  );
  const [elapsedMs, setElapsedMs] = useState<number>(
    resumeRunningSingle && existingSingleSession
      ? Math.max(0, Date.now() - existingSingleSession.startedAtMs)
      : existingSingleSession?.elapsedMs ?? 0
  );
  const progressRef = useRef(progress);
  const initialAccountsRef = useRef(accounts);
  progressRef.current = progress;

  const defaultPrompt = t('accountsWakeDefaultPrompt');

  useEffect(() => {
    if (resumeRunningSingle && existingSingleSession?.wakePrompt) {
      return;
    }
    setWakePrompt(defaultPrompt);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultPrompt]);

  // 单账号模式订阅后台进行中的单号唤醒进度与后端子目标增量推送
  useEffect(() => {
    if (!isSingleMode || !initialSelectedAccountId) return;
    let session = singleWakeSessions.get(initialSelectedAccountId);
    if (!session) {
      session = {
        progress: progressRef.current,
        wakeGemini: true,
        wakeArgon: true,
        wakeClaude: true,
        wakePrompt: defaultPrompt,
        startedAtMs: 0,
        elapsedMs: 0,
        listeners: new Set(),
      };
      singleWakeSessions.set(initialSelectedAccountId, session);
    }
    const listener = (next: AccountWakeProgress, nextElapsed: number) => {
      setProgress(next);
      setElapsedMs(nextElapsed);
    };
    session.listeners.add(listener);
    if (session.progress.isRunning) {
      setProgress(session.progress);
      setElapsedMs(Math.max(0, Date.now() - session.startedAtMs));
      setCurrentStep('EXECUTION_RESULTS');
    }

    const unbindEvents = StudioEvents.onAccountWakeProgress((next) => {
      const currentSession = singleWakeSessions.get(initialSelectedAccountId);
      const item = next?.states?.[initialSelectedAccountId];
      if (!currentSession || !currentSession.progress.isRunning || !item) return;
      const prevItem = currentSession.progress.states[initialSelectedAccountId];
      updateSingleWakeProgress(initialSelectedAccountId, {
        ...currentSession.progress,
        states: {
          ...currentSession.progress.states,
          [initialSelectedAccountId]: mapBackendWakeItemState(item, {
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
      const current = singleWakeSessions.get(initialSelectedAccountId);
      if (current && !current.progress.isRunning && current.listeners.size === 0) {
        singleWakeSessions.delete(initialSelectedAccountId);
      }
      unbindEvents();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isSingleMode, initialSelectedAccountId]);

  // 单账号执行中的实时秒表
  useEffect(() => {
    if (!isSingleMode || !initialSelectedAccountId || !progress.isRunning) return;
    const timer = window.setInterval(() => {
      const session = singleWakeSessions.get(initialSelectedAccountId);
      if (session && session.startedAtMs > 0) {
        setElapsedMs(Math.max(0, Date.now() - session.startedAtMs));
      }
    }, 100);
    return () => window.clearInterval(timer);
  }, [isSingleMode, initialSelectedAccountId, progress.isRunning]);

  // 后端托管任务进度（仅批量向导模式接入全局事件与准备接口；单账号模式独立运作避免状态串扰）
  useEffect(() => {
    if (isSingleMode) return;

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
          setCurrentStep('EXECUTION_RESULTS');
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
    initialize();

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
  }, [isSingleMode, t]);

  const tierCounts = useMemo(() => computeWakeTierCounts(accounts, quotas), [accounts, quotas]);

  const tierFilterOptions = useMemo(
    () => buildWakeTierFilterOptions(t, accounts.length, tierCounts),
    [t, accounts.length, tierCounts]
  );

  useEffect(() => {
    if (tierFilter !== 'ALL' && tierCounts[tierFilter] === 0) {
      setTierFilter('ALL');
    }
  }, [tierFilter, tierCounts]);

  const { allAvailableTags, tagCounts } = useMemo(() => collectWakeTagStats(accounts), [accounts]);

  useEffect(() => {
    if (selectedTagFilter != null && !allAvailableTags.includes(selectedTagFilter)) {
      setSelectedTagFilter(null);
    }
  }, [selectedTagFilter, allAvailableTags]);

  const filteredAccounts = useMemo(
    () => filterWakeAccounts(accounts, quotas, tierFilter, selectedTagFilter, searchQuery),
    [accounts, quotas, tierFilter, selectedTagFilter, searchQuery]
  );

  const selectedCount = isSingleMode ? 1 : accounts.filter((a) => selectedIds.has(a.id)).length;
  const filteredSelectedCount = filteredAccounts.filter((a) => selectedIds.has(a.id)).length;
  const isAllFilteredSelected =
    filteredAccounts.length > 0 && filteredSelectedCount === filteredAccounts.length;
  const selectedAccounts =
    isSingleMode && targetAccount
      ? [targetAccount]
      : accounts.filter((a) => selectedIds.has(a.id));

  const recommendedConcurrency = Math.max(1, Math.ceil(selectedCount / 2));
  const effectiveConcurrency = Math.min(
    Math.max(customConcurrency ?? recommendedConcurrency, 1),
    Math.max(selectedCount, 1)
  );

  const activeTargets: AccountWakeTarget[] = [];
  if (wakeGemini) activeTargets.push('GEMINI');
  if (wakeArgon) activeTargets.push('ARGON');
  if (wakeClaude) activeTargets.push('CLAUDE');

  const isRunning = progress.isRunning;

  // ---------- 选择操作 ----------
  const setSelection = (ids: string[], selected: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      ids.forEach((id) => (selected ? next.add(id) : next.delete(id)));
      return next;
    });
    setCustomConcurrency(null);
    StudioApi.setAccountWakeSelection(ids, selected)
      .then((next) => setProgress(mapBackendWakeProgress(next)))
      .catch(() => undefined);
  };

  const handleSelectAll = () => setSelection(filteredAccounts.map((a) => a.id), true);
  const handleDeselectAll = () => setSelection(filteredAccounts.map((a) => a.id), false);

  const handleSelectOnlyInactive = () => {
    const inactiveIds = collectInactiveWakeAccountIds(filteredAccounts, quotas, {
      wakeGemini,
      wakeArgon,
      wakeClaude,
    });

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
    setCustomConcurrency(null);
  };

  const handleToggleAccountSelect = (accountId: string, selected: boolean) => {
    setSelection([accountId], selected);
  };

  // ---------- 执行 ----------
  const handleStart = async () => {
    if (selectedCount === 0 || activeTargets.length === 0 || isRunning) return;
    setCurrentStep('EXECUTION_RESULTS');

    if (isSingleMode && targetAccount) {
      const accountId = targetAccount.id;
      const effectivePrompt = wakePrompt.trim() || defaultPrompt;
      const startedAtMs = Date.now();
      const runningProgress: AccountWakeProgress = {
        isRunning: true,
        totalCount: 1,
        finishedCount: 0,
        successCount: 0,
        failedCount: 0,
        states: {
          [accountId]: {
            isSelected: true,
            status: 'RUNNING',
            prompt: effectivePrompt,
          },
        },
      };
      const existing = singleWakeSessions.get(accountId);
      singleWakeSessions.set(accountId, {
        progress: runningProgress,
        wakeGemini,
        wakeArgon,
        wakeClaude,
        wakePrompt: effectivePrompt,
        startedAtMs,
        elapsedMs: 0,
        listeners: existing?.listeners ?? new Set(),
      });
      updateSingleWakeProgress(accountId, runningProgress, 0);

      try {
        const res = await StudioApi.quickWakeAccount(
          accountId,
          activeTargets,
          effectivePrompt
        );
        if (!singleWakeSessions.get(accountId)?.progress.isRunning) {
          return;
        }
        if (res) {
          const isSuccess = res.status === 'SUCCESS' || res.status === 'PARTIAL_SUCCESS';
          updateSingleWakeProgress(accountId, {
            isRunning: false,
            totalCount: 1,
            finishedCount: 1,
            successCount: isSuccess ? 1 : 0,
            failedCount: isSuccess ? 0 : 1,
            states: {
              [accountId]: mapBackendWakeItemState(res, {
                isSelected: true,
              }),
            },
          });

          if (isSuccess) {
            notify.success(t('accountsWakeSingleSuccessNotice'));
            // 唤醒成功自动串联静默更新该账号最新配额快照
            void useAccountStore.getState().refreshAccountQuota(accountId).catch(() => {});
          } else if (res.status === 'RATE_LIMITED') {
            notify.warning(t('accountsWakeStatusRateLimited'));
          } else {
            notify.error(res.error_message || t('accountsWakeStatusFailed'));
          }
          void useAccountStore.getState().fetchAccounts().catch(() => {});
        }
      } catch (err: any) {
        if (!singleWakeSessions.get(accountId)?.progress.isRunning) {
          return;
        }
        notify.error(err?.message || t('accountsWakeStatusFailed'));
        updateSingleWakeProgress(accountId, {
          isRunning: false,
          totalCount: 1,
          finishedCount: 1,
          successCount: 0,
          failedCount: 1,
          states: {
            [accountId]: {
              isSelected: true,
              status: 'FAILED',
              errorMessage: err?.message,
            },
          },
        });
      }
      return;
    }

    try {
      await StudioApi.startAccountWake({
        account_ids: selectedAccounts.map((account) => account.id),
        targets: activeTargets,
        concurrency: effectiveConcurrency,
        prompt: wakePrompt.trim() || defaultPrompt,
      });
    } catch (err: any) {
      notify.error(err?.message || t('accountsWakeStatusFailed'));
      setCurrentStep('CONFIGURE_MODELS');
    }
  };

  const handleStop = async () => {
    if (isSingleMode && targetAccount) {
      const accountId = targetAccount.id;
      try {
        await StudioApi.stopQuickWakeAccount(accountId);
        updateSingleWakeProgress(accountId, {
          ...progressRef.current,
          isRunning: false,
          finishedCount: 1,
          failedCount: 1,
          states: {
            [accountId]: {
              isSelected: true,
              status: 'FAILED',
              errorMessage: '唤醒任务已中止',
            },
          },
        });
      } catch (err: any) {
        notify.error(err?.message || t('accountsWakeStatusFailed'));
      }
      return;
    }

    try {
      const stopped = await StudioApi.stopAccountWake();
      setProgress(mapBackendWakeProgress(stopped));
    } catch (err: any) {
      notify.error(err?.message || t('accountsWakeStatusFailed'));
    }
  };

  // ---------- 步骤切换守卫 ----------
  const canGoToStep = (step: AccountWakeStep): boolean => {
    if (isRunning) return false;
    if (isSingleMode) return step !== 'SELECT_ACCOUNTS';
    if (step === 'CONFIGURE_MODELS') return selectedCount > 0;
    if (step === 'EXECUTION_RESULTS')
      return progress.finishedCount > 0 || progress.totalCount > 0;
    return true;
  };

  const handleSelectStep = (step: AccountWakeStep) => {
    if (!canGoToStep(step)) return;
    setCurrentStep(step);
  };

  const targetSnapshot = targetAccount ? quotas[targetAccount.id] : null;

  return (
    <StudioDialogScaffold
      bare
      title={isSingleMode ? t('accountsWakeSingleTitle') : t('accountsWakeTitle')}
      maxWidth={isSingleMode ? 580 : 860}
      height={isSingleMode ? undefined : 660}
      maxHeight="92vh"
      cardStyle={{ minWidth: isSingleMode ? 480 : 640 }}
      onDismiss={onDismiss}
      disableBackdropClose={isRunning}
      disableEscapeKey={isRunning}
    >
      <div className={`flex w-full flex-col p-6 ${isSingleMode ? '' : 'h-full'}`}>
        <AccountWakeDialogHeader isSingleMode={isSingleMode} onDismiss={onDismiss} />

        <AccountWakeNavigationBar
          isSingleMode={isSingleMode}
          targetAccount={targetAccount}
          targetSnapshot={targetSnapshot}
          isPrivacyMode={isPrivacyMode}
          isDark={isDark}
          currentStep={currentStep}
          selectedCount={selectedCount}
          progress={progress}
          onSelectStep={handleSelectStep}
        />

        <AccountWakeStepContent
          currentStep={currentStep}
          accounts={accounts}
          filteredAccounts={filteredAccounts}
          selectedAccounts={selectedAccounts}
          selectedCount={selectedCount}
          progress={progress}
          quotas={quotas}
          isPrivacyMode={isPrivacyMode}
          isDark={isDark}
          tierFilterOptions={tierFilterOptions}
          tierFilter={tierFilter}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          selectedTagFilter={selectedTagFilter}
          searchQuery={searchQuery}
          isAllFilteredSelected={isAllFilteredSelected}
          wakeGemini={wakeGemini}
          wakeArgon={wakeArgon}
          wakeClaude={wakeClaude}
          effectiveConcurrency={effectiveConcurrency}
          recommendedConcurrency={recommendedConcurrency}
          wakePrompt={wakePrompt}
          defaultPrompt={defaultPrompt}
          isSingleMode={isSingleMode}
          targetAccount={targetAccount}
          targetSnapshot={targetSnapshot}
          expandedAccountIds={expandedAccountIds}
          elapsedMs={elapsedMs}
          onTierFilterChanged={setTierFilter}
          onTagFilterChanged={setSelectedTagFilter}
          onSearchQueryChanged={setSearchQuery}
          onSelectAll={handleSelectAll}
          onDeselectAll={handleDeselectAll}
          onSelectOnlyInactive={handleSelectOnlyInactive}
          onToggleAccountSelect={handleToggleAccountSelect}
          onToggleWakeGemini={setWakeGemini}
          onToggleWakeArgon={setWakeArgon}
          onToggleWakeClaude={setWakeClaude}
          onConcurrencyChange={setCustomConcurrency}
          onPromptChange={setWakePrompt}
          onResetPrompt={() => setWakePrompt(defaultPrompt)}
          onToggleExpanded={(accountId) =>
            setExpandedAccountIds((prev) =>
              prev.includes(accountId)
                ? prev.filter((id) => id !== accountId)
                : [...prev, accountId]
            )
          }
        />

        <AccountWakeDialogFooter
          isSingleMode={isSingleMode}
          currentStep={currentStep}
          selectedCount={selectedCount}
          effectiveConcurrency={effectiveConcurrency}
          activeTargetCount={activeTargets.length}
          isRunning={isRunning}
          progress={progress}
          onDismiss={onDismiss}
          onStepChange={setCurrentStep}
          onStart={handleStart}
          onStop={handleStop}
        />
      </div>
    </StudioDialogScaffold>
  );
};

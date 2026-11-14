import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  X,
  Zap,
  ArrowRight,
  ArrowLeft,
  Check,
  Settings2,
  ExternalLink,
  Loader2,
  UserCircle2,
} from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioSegmentedControl } from '../StudioForm';
import type { TierFilterOption, TierFilterValue } from '../TierFilterChips';
import { resolveTierGroup, type TierGroup } from '../tierResolver';
import { AccountWakeStepSelectView } from './AccountWakeStepSelectView';
import { AccountWakeStepConfigureView } from './AccountWakeStepConfigureView';
import { AccountWakeStepResultsView } from './AccountWakeStepResultsView';
import {
  AccountWakeProgress,
  AccountWakeStep,
  AccountWakeTarget,
  AccountWakeTierBadge,
  EMPTY_WAKE_PROGRESS,
  familyFiveHourCountdown,
} from './AccountWakeComponents';
import { mapBackendWakeProgress } from './accountWakeDefaults';
import { isClaudeEligibleAccount, maskEmail } from '../types';
import { argonQuotaDisplay } from '../argonQuota';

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

interface SingleWakeSession {
  progress: AccountWakeProgress;
  wakeGemini: boolean;
  wakeArgon: boolean;
  wakeClaude: boolean;
  wakePrompt: string;
  startedAtMs: number;
  elapsedMs: number;
  listeners: Set<(next: AccountWakeProgress, elapsedMs: number) => void>;
}

const singleWakeSessions = new Map<string, SingleWakeSession>();

function updateSingleWakeProgress(
  accountId: string,
  progress: AccountWakeProgress,
  elapsedMs?: number
) {
  const session = singleWakeSessions.get(accountId);
  if (!session) return;
  session.progress = progress;
  if (elapsedMs != null) {
    session.elapsedMs = elapsedMs;
  } else if (session.startedAtMs > 0) {
    session.elapsedMs = Math.max(0, Date.now() - session.startedAtMs);
  }
  session.listeners.forEach((listener) => listener(progress, session.elapsedMs));
  if (!progress.isRunning && session.listeners.size === 0) {
    singleWakeSessions.delete(accountId);
  }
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
      updateSingleWakeProgress(initialSelectedAccountId, {
        ...currentSession.progress,
        states: {
          ...currentSession.progress.states,
          [initialSelectedAccountId]: {
            ...currentSession.progress.states[initialSelectedAccountId],
            status: 'RUNNING',
            prompt: item.prompt ?? currentSession.wakePrompt,
            geminiModel: item.gemini_model,
            geminiMessage: item.gemini_message,
            geminiResponse: item.gemini_response,
            geminiSuccess: item.gemini_success,
            geminiAssignedStatus: item.gemini_assigned_status,
            geminiSkipped: item.gemini_skipped,
            argonModel: item.argon_model,
            argonMessage: item.argon_message,
            argonResponse: item.argon_response,
            argonSuccess: item.argon_success,
            argonAssignedStatus: item.argon_assigned_status,
            argonSkipped: item.argon_skipped,
            claudeModel: item.claude_model,
            claudeMessage: item.claude_message,
            claudeResponse: item.claude_response,
            claudeSuccess: item.claude_success,
            claudeAssignedStatus: item.claude_assigned_status,
            claudeSkipped: item.claude_skipped,
          },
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

  const tierCounts = useMemo(() => {
    const counts: Record<TierGroup, number> = {
      ULTRA: 0,
      PRO: 0,
      FREE: 0,
      UNAVAILABLE: 0,
      UNKNOWN: 0,
    };
    for (const account of accounts) {
      counts[resolveTierGroup(quotas[account.id], account.status)] += 1;
    }
    return counts;
  }, [accounts, quotas]);

  const tierFilterOptions = useMemo<TierFilterOption[]>(() => {
    const options: TierFilterOption[] = [
      { value: 'ALL', label: t('accountsTierFilterAll'), count: accounts.length },
    ];
    const groups: Array<[TierGroup, string]> = [
      ['ULTRA', t('accountsTierGroupUltra')],
      ['PRO', t('accountsTierGroupPro')],
      ['FREE', t('accountsTierGroupFree')],
      ['UNAVAILABLE', t('accountsTierGroupUnavailable')],
      ['UNKNOWN', t('accountsTierGroupUnknown')],
    ];
    for (const [group, label] of groups) {
      if (tierCounts[group] > 0) {
        options.push({ value: group, label, count: tierCounts[group] });
      }
    }
    return options;
  }, [t, accounts.length, tierCounts]);

  useEffect(() => {
    if (tierFilter !== 'ALL' && tierCounts[tierFilter] === 0) {
      setTierFilter('ALL');
    }
  }, [tierFilter, tierCounts]);

  const { allAvailableTags, tagCounts } = useMemo(() => {
    const counts: Record<string, number> = {};
    const set = new Set<string>();
    accounts.forEach((acc) => {
      (acc.tags || []).forEach((tag) => {
        const trimmed = tag.trim();
        if (trimmed) {
          set.add(trimmed);
          counts[trimmed] = (counts[trimmed] || 0) + 1;
        }
      });
    });
    return { allAvailableTags: Array.from(set).sort(), tagCounts: counts };
  }, [accounts]);

  useEffect(() => {
    if (selectedTagFilter != null && !allAvailableTags.includes(selectedTagFilter)) {
      setSelectedTagFilter(null);
    }
  }, [selectedTagFilter, allAvailableTags]);

  const filteredAccounts = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return accounts.filter((acc) => {
      const matchTier =
        tierFilter === 'ALL' || resolveTierGroup(quotas[acc.id], acc.status) === tierFilter;
      const matchTag =
        selectedTagFilter == null || (acc.tags || []).includes(selectedTagFilter);
      if (query === '') return matchTier && matchTag;
      const email = (acc.profile?.email || '').toLowerCase();
      const name = (acc.profile?.name || '').toLowerCase();
      const note = (acc.custom_note || '').toLowerCase();
      const tags = (acc.tags || []).join(' ').toLowerCase();
      const matchSearch =
        email.includes(query) || name.includes(query) || note.includes(query) || tags.includes(query);
      return matchTier && matchTag && matchSearch;
    });
  }, [accounts, quotas, tierFilter, selectedTagFilter, searchQuery]);

  const selectedCount = isSingleMode ? 1 : accounts.filter((a) => selectedIds.has(a.id)).length;
  const filteredSelectedCount = filteredAccounts.filter((a) => selectedIds.has(a.id)).length;
  const isAllFilteredSelected =
    filteredAccounts.length > 0 && filteredSelectedCount === filteredAccounts.length;
  const selectedAccounts = isSingleMode && targetAccount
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
    const now = Math.floor(Date.now() / 1000);
    const inactiveIds: string[] = [];
    filteredAccounts.forEach((acc) => {
      const snapshot = quotas[acc.id];
      if (!snapshot) {
        inactiveIds.push(acc.id);
        return;
      }
      const geminiActive = familyFiveHourCountdown(snapshot, 'gemini', now) != null;
      const claudeActive = familyFiveHourCountdown(snapshot, 'claude', now) != null;
      const argonDisp = argonQuotaDisplay(snapshot);
      const argonActive = argonDisp?.weekly?.resetTimeEpochSeconds
        ? (argonDisp.weekly.resetTimeEpochSeconds ?? 0) > now
        : geminiActive;

      const inactive =
        (wakeGemini && !geminiActive) ||
        (wakeArgon && argonDisp?.state === 'independent' && !argonActive) ||
        (wakeClaude && isClaudeEligibleAccount(acc, snapshot) && !claudeActive);
      if (inactive) inactiveIds.push(acc.id);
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
              [accountId]: {
                isSelected: true,
                status: res.status,
                prompt: res.prompt,
                geminiModel: res.gemini_model,
                geminiMessage: res.gemini_message,
                geminiResponse: res.gemini_response,
                geminiSuccess: res.gemini_success,
                geminiAssignedStatus: res.gemini_assigned_status,
                geminiSkipped: res.gemini_skipped,
                argonModel: res.argon_model,
                argonMessage: res.argon_message,
                argonResponse: res.argon_response,
                argonSuccess: res.argon_success,
                argonAssignedStatus: res.argon_assigned_status,
                argonSkipped: res.argon_skipped,
                claudeModel: res.claude_model,
                claudeMessage: res.claude_message,
                claudeResponse: res.claude_response,
                claudeSuccess: res.claude_success,
                claudeAssignedStatus: res.claude_assigned_status,
                claudeSkipped: res.claude_skipped,
                errorMessage: res.error_message,
              },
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

  const stepBadge = (step: AccountWakeStep): string | null => {
    if (step === 'SELECT_ACCOUNTS') return selectedCount > 0 ? String(selectedCount) : null;
    if (step === 'EXECUTION_RESULTS')
      return progress.isRunning
        ? null
        : progress.finishedCount > 0 || progress.totalCount > 0
          ? `${progress.finishedCount}/${progress.totalCount}`
          : null;
    return null;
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
        {/* 1. Header 顶栏 */}
        <div
          className="flex w-full items-center justify-between pb-3.5 border-b shrink-0"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)',
          }}
        >
          <div className="flex items-center gap-3.5">
            <span
              className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl border shadow-xs transition-transform"
              style={{
                background:
                  'linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 85%, transparent) 0%, color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent) 100%)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)',
              }}
            >
              <Zap size={22} className="stroke-[2.2]" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
            </span>
            <div className="flex flex-col gap-0.5">
              <div className="flex items-center gap-2">
                <h2 className="text-[18px] font-bold tracking-tight text-[var(--studio-text-primary,#0F172A)]">
                  {isSingleMode ? t('accountsWakeSingleTitle') : t('accountsWakeTitle')}
                </h2>
                <span
                  className="rounded-full px-2 py-0.5 text-[10px] font-semibold tracking-wide border select-none"
                  style={{
                    backgroundColor:
                      'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                    borderColor:
                      'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 25%, transparent)',
                    color: 'var(--md-sys-color-primary, #0284C7)',
                  }}
                >
                  {t('accountsWakeBadgeWindow')}
                </span>
              </div>
              <p className="text-[12px] text-[var(--studio-text-tertiary,#475569)]">
                {t('accountsWakeDesc')}
              </p>
            </div>
          </div>

          <button
            type="button"
            onClick={onDismiss}
            className="flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-muted)] transition-colors hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10"
            aria-label={t('commonClose')}
          >
            <X size={18} />
          </button>
        </div>

        {/* 2. 导航/单账号极简身份条（对齐 AccountSwitchDialog 风格，不堆叠重复配额胶囊） */}
        {isSingleMode && targetAccount ? (
          <div className="w-full pt-3.5 pb-2 shrink-0">
            <div
              className="flex w-full items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 80%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 38%, transparent)',
              }}
            >
              <div className="flex min-w-0 flex-1 items-center gap-2.5">
                <span
                  className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full"
                  style={{
                    backgroundColor:
                      'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 75%, transparent)',
                  }}
                >
                  <UserCircle2
                    size={16}
                    style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                  />
                </span>
                <span className="truncate text-[13.5px] font-semibold leading-snug text-[var(--studio-text-primary,#0F172A)]">
                  {isPrivacyMode
                    ? maskEmail(targetAccount.profile?.email || '')
                    : targetAccount.profile?.email || ''}
                </span>
                {targetAccount.custom_note && (
                  <span className="truncate text-[11.5px] font-medium text-[var(--studio-text-tertiary,#475569)]">
                    ({targetAccount.custom_note})
                  </span>
                )}
              </div>

              <AccountWakeTierBadge account={targetAccount} snapshot={targetSnapshot} isDark={isDark} />
            </div>
          </div>
        ) : (
          <div className="w-full pt-3.5 pb-2 shrink-0">
            <StudioSegmentedControl<AccountWakeStep>
              items={[
                {
                  key: 'SELECT_ACCOUNTS',
                  label: t('accountsWakeStep1Title'),
                  badge: stepBadge('SELECT_ACCOUNTS'),
                },
                {
                  key: 'CONFIGURE_MODELS',
                  label: t('accountsWakeStep2Title'),
                  badge: stepBadge('CONFIGURE_MODELS'),
                },
                {
                  key: 'EXECUTION_RESULTS',
                  label: t('accountsWakeStep3Title'),
                  badge: stepBadge('EXECUTION_RESULTS'),
                },
              ]}
              selectedKey={currentStep}
              onSelect={handleSelectStep}
              height={36}
              equalWidth
              className="w-full"
            />
          </div>
        )}

        {/* 3. 内容区 */}
        <div className="flex min-h-0 w-full flex-1 flex-col py-1 overflow-hidden mt-1">
          {currentStep === 'SELECT_ACCOUNTS' && (
            <AccountWakeStepSelectView
              filteredAccounts={filteredAccounts}
              totalAccountCount={accounts.length}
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
              onTierFilterChanged={setTierFilter}
              onTagFilterChanged={setSelectedTagFilter}
              onSearchQueryChanged={setSearchQuery}
              onSelectAll={handleSelectAll}
              onDeselectAll={handleDeselectAll}
              onSelectOnlyInactive={handleSelectOnlyInactive}
              onToggleAccountSelect={handleToggleAccountSelect}
            />
          )}

          {currentStep === 'CONFIGURE_MODELS' && (
            <AccountWakeStepConfigureView
              selectedCount={selectedCount}
              wakeGemini={wakeGemini}
              wakeArgon={wakeArgon}
              wakeClaude={wakeClaude}
              effectiveConcurrency={effectiveConcurrency}
              recommendedConcurrency={recommendedConcurrency}
              wakePrompt={wakePrompt}
              defaultPrompt={defaultPrompt}
              hideConcurrency={isSingleMode}
              singleAccount={isSingleMode ? targetAccount : null}
              singleSnapshot={isSingleMode ? targetSnapshot : null}
              onToggleWakeGemini={setWakeGemini}
              onToggleWakeArgon={setWakeArgon}
              onToggleWakeClaude={setWakeClaude}
              onConcurrencyChange={setCustomConcurrency}
              onPromptChange={setWakePrompt}
              onResetPrompt={() => setWakePrompt(defaultPrompt)}
            />
          )}

          {currentStep === 'EXECUTION_RESULTS' && (
            <AccountWakeStepResultsView
              selectedAccounts={selectedAccounts}
              progress={progress}
              quotas={quotas}
              isPrivacyMode={isPrivacyMode}
              isDark={isDark}
              expandedAccountIds={expandedAccountIds}
              wakePrompt={wakePrompt}
              wakeGemini={wakeGemini}
              wakeArgon={wakeArgon}
              wakeClaude={wakeClaude}
              isSingleMode={isSingleMode}
              elapsedMs={isSingleMode ? elapsedMs : undefined}
              onToggleExpanded={(accountId) =>
                setExpandedAccountIds((prev) =>
                  prev.includes(accountId)
                    ? prev.filter((id) => id !== accountId)
                    : [...prev, accountId]
                )
              }
            />
          )}
        </div>

        {/* 4. Footer 底栏 */}
        <div
          className="flex w-full items-center justify-between pt-3.5 mt-2 border-t shrink-0"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)',
          }}
        >
          {/* 左区 */}
          <div className="flex min-w-0 items-center gap-2">
            {!isSingleMode && currentStep === 'SELECT_ACCOUNTS' && (
              <div
                className="flex items-center gap-2 rounded-lg border px-2.5 py-1 text-[12px] font-medium"
                style={{
                  backgroundColor:
                    'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 85%, transparent)',
                  borderColor:
                    'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
                  color: 'var(--studio-text-secondary, #334155)',
                }}
              >
                <span className="flex items-center gap-1.5 font-semibold text-[var(--studio-text-primary,#0F172A)]">
                  <Check size={14} className="text-[var(--md-sys-color-primary,#0284C7)]" />
                  {t('accountsWakeSelectedStats', { count: selectedCount })}
                </span>
                <span className="text-slate-300 dark:text-slate-600">·</span>
                <span className="text-[var(--studio-text-muted,#64748B)]">
                  {t('accountsWakeConcurrencyStats', { count: effectiveConcurrency })}
                </span>
              </div>
            )}

            {!isSingleMode && currentStep === 'CONFIGURE_MODELS' && (
              <FooterButton
                label={t('accountsWakePrevStep')}
                icon={<ArrowLeft size={16} />}
                variant="tonal"
                onClick={() => setCurrentStep('SELECT_ACCOUNTS')}
              />
            )}

            {!isSingleMode && currentStep === 'EXECUTION_RESULTS' && isRunning && (
              <div
                className="flex items-center gap-2 rounded-lg border px-3 py-1 text-[12px] font-semibold"
                style={{
                  backgroundColor:
                    'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                  borderColor:
                    'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 30%, transparent)',
                  color: 'var(--md-sys-color-primary, #0284C7)',
                }}
              >
                <Loader2 size={14} className="animate-spin" />
                <span>
                  {t('accountsWakeStatusRunning', {
                    current: Math.min(progress.finishedCount + 1, progress.totalCount),
                    total: progress.totalCount,
                  })}
                </span>
              </div>
            )}
          </div>

          {/* 右区 */}
          <div className="flex shrink-0 items-center gap-2">
            {!isSingleMode && currentStep === 'SELECT_ACCOUNTS' && (
              <>
                <FooterButton
                  label={t('commonCancel')}
                  variant="outlined"
                  onClick={onDismiss}
                />
                <FooterButton
                  label={`${t('accountsWakeNextStep')} (${selectedCount})`}
                  icon={<ArrowRight size={16} />}
                  variant="primary"
                  disabled={selectedCount === 0}
                  onClick={() => setCurrentStep('CONFIGURE_MODELS')}
                />
              </>
            )}

            {currentStep === 'CONFIGURE_MODELS' && (
              <>
                <FooterButton label={t('commonCancel')} variant="outlined" onClick={onDismiss} />
                <FooterButton
                  label={isSingleMode ? t('accountsWakeExecuteNow') : t('accountsWakeStartBtn')}
                  icon={<Zap size={16} />}
                  variant="primary"
                  disabled={selectedCount === 0 || activeTargets.length === 0}
                  onClick={handleStart}
                />
              </>
            )}

            {currentStep === 'EXECUTION_RESULTS' &&
              (isRunning ? (
                <>
                  <FooterButton
                    label={t('accountsWakeStopBtn')}
                    variant="outlined"
                    isDestructive
                    onClick={handleStop}
                  />
                  <FooterButton
                    label={t('accountsWakeRunInBackground')}
                    icon={<ExternalLink size={16} />}
                    variant="primary"
                    onClick={onDismiss}
                  />
                </>
              ) : (
                <>
                  <FooterButton
                    label={t('accountsWakeReconfigure')}
                    icon={<Settings2 size={16} />}
                    variant="tonal"
                    onClick={() => setCurrentStep('CONFIGURE_MODELS')}
                  />
                  <FooterButton
                    label={t('accountsWakeCompleteBtn')}
                    icon={<Check size={16} />}
                    variant="primary"
                    onClick={onDismiss}
                  />
                </>
              ))}
          </div>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};

/** 底部按钮（对齐 App M3 现代设计语言） */
const FooterButton: React.FC<{
  label: string;
  icon?: React.ReactNode;
  variant: 'primary' | 'tonal' | 'outlined';
  disabled?: boolean;
  isDestructive?: boolean;
  onClick: () => void;
}> = ({ label, icon, variant, disabled = false, isDestructive = false, onClick }) => {
  const styles = (() => {
    if (disabled) {
      return {
        backgroundColor:
          variant === 'outlined'
            ? 'transparent'
            : 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 8%, transparent)',
        color: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 35%, transparent)',
        borderColor:
          variant === 'outlined'
            ? 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)'
            : 'transparent',
      };
    }
    if (isDestructive) {
      return {
        backgroundColor: 'var(--studio-status-destructive, #B91C1C)',
        color: 'var(--studio-status-on-destructive, #FFFFFF)',
        borderColor: 'var(--studio-status-destructive-border, rgba(185,28,28,0.40))',
      };
    }
    switch (variant) {
      case 'primary':
        return {
          backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
          color: 'var(--md-sys-color-on-primary, #FFFFFF)',
          borderColor: 'transparent',
          boxShadow: '0 1px 3px rgba(2, 132, 199, 0.25)',
        };
      case 'tonal':
        return {
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 85%, transparent)',
          color: 'var(--studio-text-primary, #0F172A)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)',
        };
      default:
        return {
          backgroundColor: 'transparent',
          color: 'var(--studio-text-secondary, #334155)',
          borderColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        };
    }
  })();

  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={`flex h-[36px] items-center gap-1.5 rounded-xl border px-3.5 text-[12.5px] font-semibold transition-all select-none ${
        disabled
          ? 'cursor-not-allowed opacity-60'
          : 'cursor-pointer hover:brightness-105 active:scale-[0.98]'
      }`}
      style={styles}
    >
      {icon}
      <span>{label}</span>
    </button>
  );
};

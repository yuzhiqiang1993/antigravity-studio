import React, { useEffect, useMemo, useRef, useState } from 'react';
import { X, Zap, ArrowRight, ArrowLeft, Check, Settings2, ExternalLink, Loader2 } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioSegmentedControl } from '../StudioForm';
import { AccountWakeStepSelectView } from './AccountWakeStepSelectView';
import { AccountWakeStepConfigureView } from './AccountWakeStepConfigureView';
import { AccountWakeStepResultsView } from './AccountWakeStepResultsView';
import {
  AccountWakeProgress,
  AccountWakeStep,
  AccountWakeTarget,
  EMPTY_WAKE_PROGRESS,
} from './AccountWakeComponents';
import { mapBackendWakeProgress } from './accountWakeDefaults';
import { isClaudeEligibleAccount } from '../types';
import { argonQuotaDisplay } from '../argonQuota';

/**
 * 一键唤醒三步向导
 * （1:1 对齐 CMP `dialogs/AccountWakeDialog.kt`，固定尺寸 860×660）
 *
 * 步骤一：选择账号（标签筛选 + 快捷选择 + 搜索）
 * 步骤二：模型与参数（目标模型族 + 模型选择 + 并发数 + 提示词）
 * 步骤三：执行与结果（进度总览 + 结果卡片流）
 */
export interface AccountWakeDialogProps {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  initialSelectedAccountId?: string | null;
  onDismiss: () => void;
}

export const AccountWakeDialog: React.FC<AccountWakeDialogProps> = ({
  accounts,
  quotas,
  isPrivacyMode,
  initialSelectedAccountId,
  onDismiss,
}) => {
  const { t } = useTranslation();

  const [currentStep, setCurrentStep] = useState<AccountWakeStep>('SELECT_ACCOUNTS');
  const [selectedIds, setSelectedIds] = useState<Set<string>>(
    initialSelectedAccountId ? new Set([initialSelectedAccountId]) : new Set()
  );
  const [selectedTagFilter, setSelectedTagFilter] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');

  const [wakeGemini, setWakeGemini] = useState(true);
  const [wakeArgon, setWakeArgon] = useState(true);
  const [wakeClaude, setWakeClaude] = useState(true);
  const [customConcurrency, setCustomConcurrency] = useState<number | null>(null);
  const [wakePrompt, setWakePrompt] = useState('');

  const [progress, setProgress] = useState<AccountWakeProgress>(EMPTY_WAKE_PROGRESS);
  const [expandedAccountIds, setExpandedAccountIds] = useState<string[]>([]);
  const progressRef = useRef(progress);
  const initialAccountsRef = useRef(accounts);
  progressRef.current = progress;

  const defaultPrompt = t('accountsWakeDefaultPrompt');

  useEffect(() => {
    setWakePrompt(defaultPrompt);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultPrompt]);

  // 后端托管任务进度：弹窗关闭后任务继续运行，重新打开可恢复观察。
  useEffect(() => {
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
        if (current && (current.is_running || current.total_count > 0)) {
          applyProgress(mapBackendWakeProgress(current));
          if (current.is_running || current.finished_count > 0) setCurrentStep('EXECUTION_RESULTS');
          return;
        }
        const prepared = await StudioApi.prepareAccountWake(
          initialAccountsRef.current.map((account) => ({
            account_id: account.id,
            email: account.profile?.email || '',
          }))
        );
        if (initialSelectedAccountId) {
          await StudioApi.setAccountWakeSelection([], false);
          const selected = await StudioApi.setAccountWakeSelection([initialSelectedAccountId], true);
          applyProgress(mapBackendWakeProgress(selected));
        } else {
          applyProgress(mapBackendWakeProgress(prepared));
        }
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
  }, [initialSelectedAccountId, t]);

  const allAvailableTags = useMemo(
    () => Array.from(new Set(accounts.flatMap((a) => a.tags || []))).sort(),
    [accounts]
  );

  const filteredAccounts = useMemo(
    () =>
      accounts.filter((acc) => {
        const matchTag =
          selectedTagFilter == null || (acc.tags || []).includes(selectedTagFilter);
        const email = (acc.profile?.email || '').toLowerCase();
        const matchSearch =
          searchQuery.trim() === '' || email.includes(searchQuery.trim().toLowerCase());
        return matchTag && matchSearch;
      }),
    [accounts, selectedTagFilter, searchQuery]
  );

  const selectedCount = accounts.filter((a) => selectedIds.has(a.id)).length;
  const filteredSelectedCount = filteredAccounts.filter((a) => selectedIds.has(a.id)).length;
  const isAllFilteredSelected =
    filteredAccounts.length > 0 && filteredSelectedCount === filteredAccounts.length;
  const selectedAccounts = accounts.filter((a) => selectedIds.has(a.id));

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
      const models = snapshot.models || [];
      const isActive = (family: string) =>
        models.some(
          (m) =>
            (m.family || '').toLowerCase() === family &&
            m.window === '5h' &&
            (m.resetTimeEpochSeconds ?? 0) > now
        );
      const geminiActive = isActive('gemini');
      const claudeActive = isActive('claude');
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

  return (
    <StudioDialogScaffold
      bare
      title={t('accountsWakeTitle')}
      maxWidth={860}
      height={660}
      maxHeight="92vh"
      cardStyle={{ minWidth: 640 }}
      onDismiss={onDismiss}
      disableBackdropClose={isRunning}
      disableEscapeKey={isRunning}
    >
      <div className="flex h-full w-full flex-col p-6">
        {/* 1. Header 顶栏 */}
        <div className="flex w-full items-center justify-between pb-4 border-b shrink-0" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 30%, transparent)' }}>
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
                  {t('accountsWakeTitle')}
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
            disabled={isRunning}
            onClick={onDismiss}
            className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-lg transition-colors ${
              isRunning
                ? 'cursor-not-allowed opacity-50'
                : 'cursor-pointer text-[var(--studio-text-muted)] hover:bg-black/5 dark:hover:bg-white/10 hover:text-[var(--studio-text-primary)]'
            }`}
            aria-label={t('commonClose')}
          >
            <X size={18} />
          </button>
        </div>

        {/* 2. 三段导航 */}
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

        {/* 3. 内容区 */}
        <div className="flex min-h-0 w-full flex-1 flex-col py-1 overflow-hidden">
          {currentStep === 'SELECT_ACCOUNTS' && (
            <AccountWakeStepSelectView
              filteredAccounts={filteredAccounts}
              progress={progress}
              quotas={quotas}
              isPrivacyMode={isPrivacyMode}
              allAvailableTags={allAvailableTags}
              selectedTagFilter={selectedTagFilter}
              searchQuery={searchQuery}
              isAllFilteredSelected={isAllFilteredSelected}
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
              expandedAccountIds={expandedAccountIds}
              wakePrompt={wakePrompt}
              wakeGemini={wakeGemini}
              wakeArgon={wakeArgon}
              wakeClaude={wakeClaude}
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
            {currentStep === 'SELECT_ACCOUNTS' && (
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
                <span className="flex items-center gap-1.5 text-[var(--studio-text-primary,#0F172A)]">
                  <Check size={14} className="text-[var(--md-sys-color-primary,#0284C7)]" />
                  <strong>{selectedCount}</strong> 个账号已选
                </span>
                <span className="text-slate-300 dark:text-slate-600">·</span>
                <span className="text-[var(--studio-text-muted,#64748B)]">
                  并发 {effectiveConcurrency}
                </span>
              </div>
            )}

            {currentStep === 'CONFIGURE_MODELS' && (
              <FooterButton
                label={t('accountsWakePrevStep')}
                icon={<ArrowLeft size={16} />}
                variant="tonal"
                onClick={() => setCurrentStep('SELECT_ACCOUNTS')}
              />
            )}

            {currentStep === 'EXECUTION_RESULTS' && isRunning && (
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
            {currentStep === 'SELECT_ACCOUNTS' && (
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
                  label={t('accountsWakeStartBtn')}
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

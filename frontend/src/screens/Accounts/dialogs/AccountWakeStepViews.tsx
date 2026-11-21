import React from 'react';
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
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/StudioSegmented';
import type { TierFilterOption, TierFilterValue } from '../TierFilterChips';
import { resolveTierGroup, type TierGroup } from '../../../domain/quota/tierResolver';
import { AccountWakeStepSelectView } from './AccountWakeStepSelectView';
import { AccountWakeStepConfigureView } from './AccountWakeStepConfigureView';
import { AccountWakeStepResultsView } from './AccountWakeStepResultsView';
import {
  AccountWakeTierBadge,
  FooterButton,
  type AccountWakeProgress,
  type AccountWakeStep,
} from './AccountWakeComponents';
import { maskEmail } from '../../../domain/quota/types';

export type WakeTranslator = ReturnType<typeof useTranslation>['t'];

/** 统计各账号层级下的账号数量。 */
export function computeWakeTierCounts(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
): Record<TierGroup, number> {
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
}

/** 构造唤醒选择步的层级筛选选项。 */
export function buildWakeTierFilterOptions(
  t: WakeTranslator,
  totalCount: number,
  tierCounts: Record<TierGroup, number>,
): TierFilterOption[] {
  const options: TierFilterOption[] = [
    { value: 'ALL', label: t('accountsTierFilterAll'), count: totalCount },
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
}

/** 收集可用标签及其账号计数。 */
export function collectWakeTagStats(accounts: AccountInfo[]): {
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
} {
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
}

/** 按层级、标签与关键字筛选可唤醒账号。 */
export function filterWakeAccounts(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  tierFilter: TierFilterValue,
  selectedTagFilter: string | null,
  searchQuery: string,
): AccountInfo[] {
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
}

/** 解析步骤分段控件徽章文案。 */
export function resolveWakeStepBadge(
  step: AccountWakeStep,
  selectedCount: number,
  progress: AccountWakeProgress,
): string | null {
  if (step === 'SELECT_ACCOUNTS') return selectedCount > 0 ? String(selectedCount) : null;
  if (step === 'EXECUTION_RESULTS') {
    return progress.isRunning
      ? null
      : progress.finishedCount > 0 || progress.totalCount > 0
        ? `${progress.finishedCount}/${progress.totalCount}`
        : null;
  }
  return null;
}

export interface AccountWakeDialogHeaderProps {
  isSingleMode: boolean;
  onDismiss: () => void;
}

/** 唤醒向导顶栏。 */
export const AccountWakeDialogHeader: React.FC<AccountWakeDialogHeaderProps> = ({
  isSingleMode,
  onDismiss,
}) => {
  const { t } = useTranslation();
  return (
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
          <Zap
            size={22}
            className="stroke-[2.2]"
            style={{ color: 'var(--md-sys-color-on-primary-container, #075985)' }}
          />
        </span>
        <div className="flex flex-col gap-0.5">
          <div className="flex items-center gap-2">
            <h2 className="text-[18px] font-bold tracking-tight text-[var(--studio-text-primary,#0F172A)]">
              {isSingleMode ? t('accountsWakeSingleTitle') : t('accountsWakeTitle')}
            </h2>
            <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold tracking-wide border select-none studio-badge-active">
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
  );
};

export interface AccountWakeNavigationBarProps {
  isSingleMode: boolean;
  targetAccount: AccountInfo | null;
  targetSnapshot: AccountQuotaSnapshot | null | undefined;
  isPrivacyMode: boolean;
  isDark: boolean;
  currentStep: AccountWakeStep;
  selectedCount: number;
  progress: AccountWakeProgress;
  onSelectStep: (step: AccountWakeStep) => void;
}

/** 唤醒向导导航区：单账号显示身份条，批量显示三步分段条。 */
export const AccountWakeNavigationBar: React.FC<AccountWakeNavigationBarProps> = ({
  isSingleMode,
  targetAccount,
  targetSnapshot,
  isPrivacyMode,
  isDark,
  currentStep,
  selectedCount,
  progress,
  onSelectStep,
}) => {
  const { t } = useTranslation();

  if (isSingleMode && targetAccount) {
    return (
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
                style={{ color: 'var(--md-sys-color-on-primary-container, #075985)' }}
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
    );
  }

  const wakeStepOption = (step: AccountWakeStep, label: string) => {
    const rawBadge = resolveWakeStepBadge(step, selectedCount, progress);
    const num = rawBadge != null && rawBadge !== '' ? Number(rawBadge) : NaN;
    return Number.isFinite(num)
      ? { value: step, label, count: num }
      : { value: step, label, badge: rawBadge ?? undefined };
  };

  return (
    <div className="w-full pt-3.5 pb-2 shrink-0">
      <StudioSegmented<AccountWakeStep>
        options={[
          wakeStepOption('SELECT_ACCOUNTS', t('accountsWakeStep1Title')),
          wakeStepOption('CONFIGURE_MODELS', t('accountsWakeStep2Title')),
          wakeStepOption('EXECUTION_RESULTS', t('accountsWakeStep3Title')),
        ]}
        value={currentStep}
        onChange={onSelectStep}
        size="md"
        height={36}
        equalWidth
        className="w-full"
      />
    </div>
  );
};

export interface AccountWakeStepContentProps {
  currentStep: AccountWakeStep;
  accounts: AccountInfo[];
  filteredAccounts: AccountInfo[];
  selectedAccounts: AccountInfo[];
  selectedCount: number;
  progress: AccountWakeProgress;
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  isDark: boolean;
  tierFilterOptions: TierFilterOption[];
  tierFilter: TierFilterValue;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  selectedTagFilter: string | null;
  searchQuery: string;
  isAllFilteredSelected: boolean;
  wakeGemini: boolean;
  wakeArgon: boolean;
  wakeClaude: boolean;
  effectiveConcurrency: number;
  recommendedConcurrency: number;
  wakePrompt: string;
  defaultPrompt: string;
  isSingleMode: boolean;
  targetAccount: AccountInfo | null;
  targetSnapshot: AccountQuotaSnapshot | null | undefined;
  expandedAccountIds: string[];
  elapsedMs: number;
  startedAtMs?: number;
  onTierFilterChanged: (tier: TierFilterValue) => void;
  onTagFilterChanged: (tag: string | null) => void;
  onSearchQueryChanged: (q: string) => void;
  onSelectAll: () => void;
  onDeselectAll: () => void;
  onSelectOnlyInactive: () => void;
  onToggleAccountSelect: (accountId: string, selected: boolean) => void;
  onToggleWakeGemini: (checked: boolean) => void;
  onToggleWakeArgon: (checked: boolean) => void;
  onToggleWakeClaude: (checked: boolean) => void;
  onConcurrencyChange: (value: number | null) => void;
  onPromptChange: (prompt: string) => void;
  onResetPrompt: () => void;
  onToggleExpanded: (accountId: string) => void;
}

/** 唤醒向导内容分发容器。 */
export const AccountWakeStepContent: React.FC<AccountWakeStepContentProps> = ({
  currentStep,
  accounts,
  filteredAccounts,
  selectedAccounts,
  selectedCount,
  progress,
  quotas,
  isPrivacyMode,
  isDark,
  tierFilterOptions,
  tierFilter,
  allAvailableTags,
  tagCounts,
  selectedTagFilter,
  searchQuery,
  isAllFilteredSelected,
  wakeGemini,
  wakeArgon,
  wakeClaude,
  effectiveConcurrency,
  recommendedConcurrency,
  wakePrompt,
  defaultPrompt,
  isSingleMode,
  targetAccount,
  targetSnapshot,
  expandedAccountIds,
  elapsedMs,
  startedAtMs,
  onTierFilterChanged,
  onTagFilterChanged,
  onSearchQueryChanged,
  onSelectAll,
  onDeselectAll,
  onSelectOnlyInactive,
  onToggleAccountSelect,
  onToggleWakeGemini,
  onToggleWakeArgon,
  onToggleWakeClaude,
  onConcurrencyChange,
  onPromptChange,
  onResetPrompt,
  onToggleExpanded,
}) => (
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
        onTierFilterChanged={onTierFilterChanged}
        onTagFilterChanged={onTagFilterChanged}
        onSearchQueryChanged={onSearchQueryChanged}
        onSelectAll={onSelectAll}
        onDeselectAll={onDeselectAll}
        onSelectOnlyInactive={onSelectOnlyInactive}
        onToggleAccountSelect={onToggleAccountSelect}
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
        onToggleWakeGemini={onToggleWakeGemini}
        onToggleWakeArgon={onToggleWakeArgon}
        onToggleWakeClaude={onToggleWakeClaude}
        onConcurrencyChange={onConcurrencyChange}
        onPromptChange={onPromptChange}
        onResetPrompt={onResetPrompt}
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
        startedAtMs={isSingleMode ? startedAtMs : undefined}
        onToggleExpanded={onToggleExpanded}
      />
    )}
  </div>
);

export interface AccountWakeDialogFooterProps {
  isSingleMode: boolean;
  currentStep: AccountWakeStep;
  selectedCount: number;
  effectiveConcurrency: number;
  activeTargetCount: number;
  isRunning: boolean;
  progress: AccountWakeProgress;
  onDismiss: () => void;
  onStepChange: (step: AccountWakeStep) => void;
  onStart: () => void;
  onStop: () => void;
}

/** 唤醒向导底栏操作区。 */
export const AccountWakeDialogFooter: React.FC<AccountWakeDialogFooterProps> = ({
  isSingleMode,
  currentStep,
  selectedCount,
  effectiveConcurrency,
  activeTargetCount,
  isRunning,
  progress,
  onDismiss,
  onStepChange,
  onStart,
  onStop,
}) => {
  const { t } = useTranslation();

  return (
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
              <Check size={14} className="text-[var(--studio-text-accent,#075985)]" />
              {t('accountsWakeSelectedStats', { count: selectedCount })}
            </span>
            <span className="text-[var(--studio-text-muted)]">·</span>
            <span className="text-[var(--studio-text-muted,#4B5B70)]">
              {t('accountsWakeConcurrencyStats', { count: effectiveConcurrency })}
            </span>
          </div>
        )}

        {!isSingleMode && currentStep === 'CONFIGURE_MODELS' && (
          <FooterButton
            label={t('accountsWakePrevStep')}
            icon={<ArrowLeft size={16} />}
            variant="tonal"
            onClick={() => onStepChange('SELECT_ACCOUNTS')}
          />
        )}

        {!isSingleMode && currentStep === 'EXECUTION_RESULTS' && isRunning && (
          <div className="flex items-center gap-2 rounded-lg border px-3 py-1 text-[12px] font-semibold studio-badge-active">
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
            <FooterButton label={t('commonCancel')} variant="outlined" onClick={onDismiss} />
            <FooterButton
              label={`${t('accountsWakeNextStep')} (${selectedCount})`}
              icon={<ArrowRight size={16} />}
              variant="primary"
              disabled={selectedCount === 0}
              onClick={() => onStepChange('CONFIGURE_MODELS')}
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
              disabled={selectedCount === 0 || activeTargetCount === 0}
              onClick={onStart}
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
                onClick={onStop}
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
                onClick={() => onStepChange('CONFIGURE_MODELS')}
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
  );
};

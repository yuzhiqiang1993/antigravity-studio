import React, { useMemo, useRef, useState } from 'react';
import { Route, Check, Search, TriangleAlert, Info, ChevronDown } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioSelect } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import {
  ALL_RELAY_STRATEGIES,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  PRESET_CANDIDATE_MIN_PERCENTS,
  formatQuotaPercent,
  maskEmail,
  isClaudeEligibleAccount,
} from '../types';
import {
  DEFAULT_ACCOUNT_POOL_STRATEGY,
  accountPoolStrategyLabel,
} from '../../../utils/accountPoolStrategy';
import {
  isRelayTokenInvalid,
  relayAccountPercent,
  relayCandidateIDsInPriority,
  relayCandidateRank,
  relayCandidateSearchText,
  relayCandidateSelectionState,
  relayDisableReasonTooltipKey,
  resolveRelayPoolDisableReason,
  type RelayCandidateContext,
} from './accountPoolRelayLogic';
import type { AccountPoolRelayConfig, AccountPoolRelayStrategy } from '../types';
import { matchesCapabilityFilter, type CapabilityFilter, type SchedulingGroup } from '../modelCapabilities';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';

function normalizeExcludedIDs(ids: string[] | undefined, accounts: AccountInfo[]): Set<string> {
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').toLowerCase(),
      account.id,
    ])
  );
  return new Set(
    (ids || []).map((id) => byEmail.get(String(id).toLowerCase()) || id)
  );
}

export interface AccountPoolRelayConfigDialogProps {
  open: boolean;
  onClose: () => void;
  config: AccountPoolRelayConfig;
  configRevision: number | null;
  onRefreshConfig: () => Promise<{ config: AccountPoolRelayConfig; revision: number }>;
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  topRelayAccounts: AccountInfo[];
  previewGroup: SchedulingGroup;
  onPreviewGroupChange: (group: SchedulingGroup) => void;

  activeHostEmails?: string[];
  ideActiveEmail?: string;
  appCliActiveEmail?: string;
  isPrivacyMode: boolean;
  onSave: (config: AccountPoolRelayConfig, expectedRevision: number) => Promise<void | boolean>;
  isDark: boolean;
}

const STRATEGY_DETAILS = {
  FAILOVER_RELAY: { descKey: 'relayDialogStrategyFailoverDesc', summaryKey: 'relayDialogStrategyFailoverTooltip' },
  RESET_FIRST: { descKey: 'relayDialogStrategyResetFirstDesc', summaryKey: 'relayDialogStrategyResetFirstTooltip' },
  STICKY_SESSION: { descKey: 'relayDialogStrategyStickyDesc', summaryKey: 'relayDialogStrategyStickyTooltip' },
  ROUND_ROBIN: { descKey: 'relayDialogStrategyRoundRobinDesc', summaryKey: 'relayDialogStrategyRoundRobinTooltip' },
} as const;

const COOLDOWNS = [15, 30, 60, 120, 300];

export const AccountPoolRelayConfigDialog: React.FC<AccountPoolRelayConfigDialogProps> = ({
  open,
  onClose,
  config: initialConfig,
  configRevision,
  onRefreshConfig,
  accounts,
  quotas,
  topRelayAccounts,
  previewGroup,
  onPreviewGroupChange,

  activeHostEmails,
  ideActiveEmail,
  appCliActiveEmail,
  isPrivacyMode,
  onSave,
  isDark,
}) => {
  const { t } = useTranslation();
  const [baseRevision, setBaseRevision] = useState(configRevision);
  const [enabled, setEnabled] = useState(initialConfig.enabled ?? true);
  const [strategy, setStrategy] = useState<AccountPoolRelayStrategy>(
    initialConfig.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY
  );
  const [candidateMinPercent, setCandidateMinPercent] = useState(
    initialConfig.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT
  );
  const [cooldownSeconds, setCooldownSeconds] = useState(
    initialConfig.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS
  );
  const [excludedIDs, setExcludedIDs] = useState<Set<string>>(() =>
    normalizeExcludedIDs(initialConfig.excluded_account_ids, accounts)
  );
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const [capabilityFilter, setCapabilityFilter] = useState<CapabilityFilter>('all');
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [saveError, setSaveError] = useState('');

  const resetDraft = (config: AccountPoolRelayConfig, revision: number | null) => {
    setEnabled(config.enabled ?? true);
    setStrategy(config.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY);
    setCandidateMinPercent(config.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT);
    setCooldownSeconds(config.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS);
    setExcludedIDs(normalizeExcludedIDs(config.excluded_account_ids, accounts));
    setBaseRevision(revision);
    setSaveError('');
  };

  React.useEffect(() => {
    resetDraft(initialConfig, configRevision);
    setSearchQuery('');
    setSelectedTag(null);
    setCapabilityFilter('all');
    // 每次重新打开时从权威配置重建草稿；账号列表刷新不应覆盖未保存编辑。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const hostAccountIDs = useMemo(() => {
    const emails = new Set(
      (activeHostEmails ?? [ideActiveEmail, appCliActiveEmail])
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    const ids = new Set(
      accounts
        .filter((account) => emails.has(String(account.profile?.email || '').toLowerCase()))
        .map((account) => account.id)
    );
    if (activeHostEmails === undefined && ids.size === 0) {
      const active = accounts.find((account) => account.is_active);
      if (active) ids.add(active.id);
    }
    return ids;
  }, [accounts, activeHostEmails, ideActiveEmail, appCliActiveEmail]);

  const candidates = accounts;
  const hasClaudeAccounts = useMemo(
    () => accounts.some((account) => isClaudeEligibleAccount(account, quotas[account.id])),
    [accounts, quotas]
  );
  const hasHydrogenAccounts = useMemo(
    () => accounts.some((account) => matchesCapabilityFilter(quotas[account.id], 'hydrogen')),
    [accounts, quotas]
  );

  const capabilityOptions = useMemo(() => {
    const opts = [
      { value: 'all' as CapabilityFilter, label: t('accountsCapabilityAll') },
      { value: 'argon' as CapabilityFilter, label: t('accountsSupportsArgon') },
    ];
    if (hasHydrogenAccounts) {
      opts.push({ value: 'hydrogen' as CapabilityFilter, label: t('accountsSupportsHydrogen') });
    }
    if (hasClaudeAccounts) {
      opts.push({ value: 'opus55' as CapabilityFilter, label: t('accountsSupportsOpus55') });
    }
    return opts;
  }, [hasHydrogenAccounts, hasClaudeAccounts, t]);

  const candidateTags = useMemo(
    () => Array.from(new Set(candidates.flatMap((account) => account.tags || []))).sort(),
    [candidates]
  );

  const filteredCandidates = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return candidates.filter((account) => {
      if (!matchesCapabilityFilter(quotas[account.id], capabilityFilter)) return false;
      if (selectedTag && !(account.tags || []).includes(selectedTag)) return false;
      return query === '' || relayCandidateSearchText(account).includes(query);
    });
  }, [candidates, quotas, capabilityFilter, searchQuery, selectedTag]);

  const savedExcludedIDs = normalizeExcludedIDs(initialConfig.excluded_account_ids, accounts);
  const previewMatchesDraft = baseRevision !== null && baseRevision === configRevision &&
    enabled === initialConfig.enabled && strategy === initialConfig.strategy &&
    candidateMinPercent === initialConfig.candidate_min_percent &&
    cooldownSeconds === initialConfig.rate_limit_cooldown_seconds &&
    excludedIDs.size === savedExcludedIDs.size && [...excludedIDs].every((id) => savedExcludedIDs.has(id));
  const relayContext: RelayCandidateContext = {
    quotas,
    schedulingGroup: previewMatchesDraft ? previewGroup : undefined,
    excludedIDs,
    servingIDs: hostAccountIDs,
    topRelayAccountIDs: topRelayAccounts.map((account) => account.id),
    candidateMinPercent,
  };
  const orderedCandidateIDs = relayCandidateIDsInPriority(candidates, relayContext);
  const primaryStandbyID = orderedCandidateIDs[0] || null;

  const { selectedCount: selectedCandidateCount } = relayCandidateSelectionState(candidates, quotas, excludedIDs);
  const visibleSelection = relayCandidateSelectionState(filteredCandidates, quotas, excludedIDs);
  const isFiltered = capabilityFilter !== 'all' || selectedTag != null || searchQuery.trim() !== '';

  const setCandidateSelected = (accountID: string, selected: boolean) => {
    setExcludedIDs((previous) => {
      const next = new Set(previous);
      if (selected) next.delete(accountID);
      else next.add(accountID);
      return next;
    });
  };

  const setVisibleCandidatesSelected = (selected: boolean) => {
    setExcludedIDs((previous) => {
      const next = new Set(previous);
      filteredCandidates.forEach((account) => {
        if (isRelayTokenInvalid(account, quotas[account.id])) return;
        if (selected) next.delete(account.id);
        else next.add(account.id);
      });
      return next;
    });
  };

  const handleClose = () => {
    if (!savingRef.current) onClose();
  };

  const relayDisableHostIDs = useMemo(() => {
    if (hostAccountIDs.size > 0) return hostAccountIDs;
    return new Set(
      accounts
        .filter((acc) => acc.is_active && acc.status !== 'ERROR' && acc.status !== 'EXPIRED')
        .map((acc) => acc.id)
    );
  }, [accounts, hostAccountIDs]);

  const relayDisableReason = resolveRelayPoolDisableReason(accounts, quotas, excludedIDs, relayDisableHostIDs);
  const insufficientAccounts = relayDisableReason !== null;
  const effectiveEnabled = !insufficientAccounts && enabled;
  const switchDisabledTooltip = relayDisableReason ? t(relayDisableReasonTooltipKey(relayDisableReason)) : '';

  const handleSave = async () => {
    if (savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setSaveError('');
    try {
      await runConfigSave(
        () => {
          if (baseRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
          return onSave({
            enabled: effectiveEnabled,
            strategy,
            candidate_min_percent: candidateMinPercent,
            rate_limit_cooldown_seconds: cooldownSeconds,
            excluded_account_ids: Array.from(excludedIDs),
          }, baseRevision);
        },
        onClose,
        (error) => setSaveError(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) })),
      );
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  const handleRefreshConfig = async () => {
    if (savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    try {
      await runConfigSave(async () => {
        const latest = await onRefreshConfig();
        resetDraft(latest.config, latest.revision);
      }, () => {}, (error) => setSaveError(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) })));
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  if (!open) return null;

  const strategyDetails = STRATEGY_DETAILS[strategy];

  return (
    <StudioDialogScaffold
      title={t('accountsRelayConfigTitle' as never) || '智能切号与自动接力调度配置'}
      icon={<Route size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
      maxWidth={1040}
      contentClassName="flex min-h-0 flex-col !overflow-hidden max-sm:!overflow-y-auto"
      onDismiss={handleClose}
      disableBackdropClose={saving}
      actions={
        <div className="flex w-full flex-col gap-2">
          {(saveError || baseRevision !== configRevision) && (
            <p role="alert" className="break-words text-xs text-[var(--md-sys-color-error)]">
              {saveError || t('accountsRelayConfigStale')}
            </p>
          )}
          <div className="flex items-center justify-end gap-2.5">
            {(saveError || baseRevision !== configRevision || baseRevision === null) && (
              <StudioButton type="button" variant="outlined" size="sm" disabled={saving} onClick={handleRefreshConfig}>
                {t('accountsRelayConfigRefreshDraft')}
              </StudioButton>
            )}
            <StudioButton
              type="button"
              variant="outlined"
              size="sm"
              onClick={handleClose}
              disabled={saving}
            >
              {t('commonCancel' as never) || '取消'}
            </StudioButton>
            <StudioButton
              type="button"
              size="sm"
              loading={saving}
              disabled={baseRevision === null}
              onClick={handleSave}
            >
              {t('commonSave' as never) || '保存策略'}
            </StudioButton>
          </div>
        </div>
      }
    >
      <fieldset disabled={saving} aria-busy={saving} className="m-0 flex h-[min(680px,calc(88vh-164px))] min-h-0 min-w-0 flex-col gap-3 border-0 p-0 max-sm:h-auto max-sm:shrink-0">
        {/* 沿用 CMP 的紧凑配置区，将剩余高度全部交给账号池。 */}
        <section
          className="shrink-0 rounded-xl border px-3 py-2.5"
          aria-label={t('relayDialogStrategyLabel')}
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 70%, transparent)'
              : 'var(--md-sys-color-surface-container-low, #F8FAFC)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          <div className="flex flex-wrap items-center justify-between gap-x-5 gap-y-2">
            <StudioTooltip
              text={switchDisabledTooltip}
              enabled={insufficientAccounts}
            >
              <div title={insufficientAccounts ? undefined : t('accountsRelayEnableHint')}>
                <StudioSwitch
                  checked={effectiveEnabled}
                  disabled={insufficientAccounts}
                  onChange={(val) => {
                    if (!insufficientAccounts) setEnabled(val);
                  }}
                  size="sm"
                  label={<span className="text-xs font-semibold">{t('accountsRelayEnableSwitch')}</span>}
                />
              </div>
            </StudioTooltip>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <div className="flex items-center gap-2 text-[11px] text-[var(--studio-text-secondary)]" title={t('accountsRelayThresholdHint')}>
                <span>{t('accountsRelayThresholdLabel')}</span>
                <StudioSelect
                  value={candidateMinPercent}
                  onChange={setCandidateMinPercent}
                  size="sm"
                  minWidth={90}
                  triggerClassName="font-semibold text-[var(--studio-text-accent)]"
                  options={Array.from(new Set([...PRESET_CANDIDATE_MIN_PERCENTS, candidateMinPercent]))
                    .sort((a, b) => a - b)
                    .map((value) => ({
                      value,
                      label: `${value}%`,
                    }))}
                />
              </div>
              <div className="flex items-center gap-2 text-[11px] text-[var(--studio-text-secondary)]">
                <span>{t('accountsRelayCooldownLabel')}</span>
                <StudioSelect
                  value={cooldownSeconds}
                  onChange={setCooldownSeconds}
                  size="sm"
                  minWidth={90}
                  triggerClassName="font-semibold text-[var(--studio-text-primary)]"
                  options={Array.from(new Set([...COOLDOWNS, cooldownSeconds]))
                    .sort((a, b) => a - b)
                    .map((value) => ({
                      value,
                      label: `${value}s`,
                    }))}
                />
              </div>
            </div>
          </div>

          <fieldset className="mt-2.5 flex min-w-0 items-center gap-3 max-sm:flex-col max-sm:items-stretch">
            <legend className="sr-only">{t('relayDialogStrategyLabel')}</legend>
            <span aria-hidden="true" className="shrink-0 text-xs font-semibold text-[var(--studio-text-secondary)]">{t('relayDialogStrategyLabel')}</span>
            <div className="grid flex-1 grid-cols-4 gap-1.5 max-sm:grid-cols-2">
              {ALL_RELAY_STRATEGIES.map((key) => (
                <label
                  key={key}
                  title={t(STRATEGY_DETAILS[key].summaryKey)}
                  className={`relative flex cursor-pointer items-center justify-center gap-1.5 rounded-lg border px-2 py-1.5 text-xs font-semibold transition-colors motion-reduce:transition-none ${
                    key === strategy
                      ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                      : 'border-[var(--md-sys-color-outline-variant)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container)]'
                  }`}
                >
                  <input
                    type="radio"
                    name="account-pool-relay-strategy"
                    value={key}
                    checked={key === strategy}
                    onChange={() => setStrategy(key)}
                    className="peer sr-only"
                  />
                  <span className="absolute inset-0 rounded-lg peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-[var(--md-sys-color-primary)]" />
                  <span className="flex h-3 w-3 shrink-0 items-center justify-center">
                    {key === strategy && <Check size={12} strokeWidth={3} />}
                  </span>
                  {accountPoolStrategyLabel(key, t)}
                </label>
              ))}
            </div>
          </fieldset>

          <div className="mt-2 flex items-center gap-1.5 text-[11px] text-[var(--studio-text-secondary)]">
            <Info size={13} className="shrink-0 text-[var(--md-sys-color-primary)]" />
            <p className="min-w-0 flex-1 truncate" title={effectiveEnabled ? t(strategyDetails.summaryKey) : t('accountsRelayEnableHint')}>
              {effectiveEnabled ? t(strategyDetails.summaryKey) : t('accountsRelayEnableHint')}
            </p>
            <details className="group relative shrink-0">
              <summary className="flex cursor-pointer list-none items-center gap-1 rounded px-1 text-[var(--studio-text-accent)] focus-visible:outline-2 focus-visible:outline-offset-2">
                {t('relayDialogStrategyRulesHelp')}
                <ChevronDown size={12} className="transition-transform group-open:rotate-180 motion-reduce:transition-none" />
              </summary>
              <div className="absolute right-0 top-full z-10 mt-2 max-h-[min(360px,40vh)] w-[min(420px,70vw)] overflow-y-auto overscroll-contain rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-high)] p-4 text-xs leading-relaxed text-[var(--studio-text-secondary)] shadow-lg max-sm:max-h-[min(300px,35vh)]">
                <p className="mb-2 font-semibold text-[var(--studio-text-primary)]">{accountPoolStrategyLabel(strategy, t)}</p>
                <p>{t(strategyDetails.descKey)}</p>
                <p className="mt-3 border-t border-[var(--md-sys-color-outline-variant)] pt-3">{t('accountsRelayThresholdHint')}</p>
              </div>
            </details>
          </div>
        </section>

        {/* 工具栏保持可见，仅账号列表独立滚动。 */}
        <section className="flex min-h-0 flex-1 flex-col gap-2 max-sm:flex-none" aria-label={t('relayDialogCandidateSectionTitle')}>
          <div className="flex shrink-0 flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                {t('relayDialogCandidateSectionTitle')}
              </span>
              <span className="rounded bg-[var(--md-sys-color-surface-variant)] px-1.5 py-0.5 text-[10px] text-[var(--md-sys-color-on-surface-variant)]">
                {t('relayDialogCandidateCount', {
                  selected: selectedCandidateCount,
                  total: candidates.length,
                })}
                {isFiltered && (
                  <span className="ml-2 text-[var(--studio-text-accent)]">
                    {t('relayDialogVisibleSelectionCount', {
                      selected: visibleSelection.selectedCount,
                      total: filteredCandidates.length,
                    })}
                  </span>
                )}
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-1.5 max-sm:w-full">
              <div title={t('accountsUnifiedPoolHint')}>
                <StudioSelect value={capabilityFilter} onChange={setCapabilityFilter} size="sm" options={capabilityOptions} />
              </div>
              <FilterChip
                label={t('relayDialogSelectAll')}
                selected={visibleSelection.allSelected}
                disabled={visibleSelection.selectableCount === 0}
                title={t('relayDialogSelectionScopeHint')}
                onClick={() => setVisibleCandidatesSelected(true)}
              />
              <FilterChip
                label={t('relayDialogDeselectAll')}
                selected={visibleSelection.noneSelected}
                disabled={visibleSelection.selectableCount === 0}
                title={t('relayDialogSelectionScopeHint')}
                onClick={() => setVisibleCandidatesSelected(false)}
              />
              <label
                className="flex h-7 w-[220px] items-center gap-1.5 rounded-md border px-2 transition-colors focus-within:border-[var(--md-sys-color-primary)] max-sm:w-full"
                style={{
                  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  backgroundColor:
                    'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
                }}
              >
                <Search size={13} style={{ color: 'var(--studio-text-muted, #64748B)' }} />
                <input
                  value={searchQuery}
                  onChange={(event) => setSearchQuery(event.target.value)}
                  placeholder={t('relayDialogSearchPlaceholder')}
                  aria-label={t('relayDialogSearchPlaceholder')}
                  className="min-w-0 flex-1 bg-transparent text-[11px] outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
                  style={{ color: 'var(--studio-text-primary, #0F172A)' }}
                />
              </label>
            </div>
          </div>

          <p className="text-[11px] leading-relaxed text-[var(--studio-text-secondary)]">{t('accountsUnifiedPoolHint')}</p>
          <div className="flex shrink-0 flex-wrap items-center gap-2 text-[11px] text-[var(--studio-text-secondary)]">
            <span>{t('relayDialogPreviewGroup')}</span>
            <StudioSelect value={previewGroup} onChange={onPreviewGroupChange} size="sm" options={[
              { value: 'gemini' as const, label: 'Gemini' },
              { value: 'gemini-argon' as const, label: 'Argon' },
              ...(hasClaudeAccounts ? [{ value: 'claude' as const, label: 'Claude' }] : []),
            ]} />
            <span>{t(previewMatchesDraft ? 'relayDialogPreviewHint' : 'relayDialogPreviewDraftHint')}</span>
          </div>

          {candidateTags.length > 0 && (
            <div className="flex shrink-0 items-center gap-1.5 overflow-x-auto pb-0.5">
              <span className="shrink-0 text-[11px] text-[var(--studio-text-muted,#64748B)]">
                {t('accountsTagSection')}:
              </span>
              <FilterChip
                label={`${t('accountsTagAll')} (${candidates.length})`}
                selected={selectedTag == null}
                onClick={() => setSelectedTag(null)}
              />
              {candidateTags.map((tag) => (
                <FilterChip
                  key={tag}
                  label={`${tag} (${candidates.filter((account) => (account.tags || []).includes(tag)).length})`}
                  selected={selectedTag === tag}
                  onClick={() => setSelectedTag((current) => (current === tag ? null : tag))}
                />
              ))}
            </div>
          )}

          {enabled && selectedCandidateCount === 0 && (
            <div
              role="status"
              className="flex shrink-0 items-center gap-2 rounded-lg border px-3 py-2 text-[11px]"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 55%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--studio-status-warning, #92400E) 40%, transparent)',
                color: 'var(--studio-status-on-warning-container, #78350F)',
              }}
            >
              <TriangleAlert size={14} />
              {t('relayDialogEmptyCandidateWarning')}
            </div>
          )}

          <div
            className="min-h-0 flex-1 overflow-y-auto overscroll-contain rounded-lg border p-1.5 max-sm:h-[320px] max-sm:flex-none"
            tabIndex={0}
            role="group"
            aria-label={t('relayDialogCandidateSectionTitle')}
            style={{
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 22%, transparent)',
            }}
          >
            {candidates.length === 0 ? (
              <EmptyCandidate text={t('relayDialogCandidateEmptyList')} />
            ) : filteredCandidates.length === 0 ? (
              <EmptyCandidate
                text={
                  selectedTag && searchQuery.trim() === ''
                      ? t('relayDialogEmptyTagCandidate')
                      : t('relayDialogCandidateEmptySearch')
                }
              />
            ) : (
              filteredCandidates.map((account) => {
                const snapshot = quotas[account.id];
                const invalidToken = isRelayTokenInvalid(account, snapshot);
                const included = !invalidToken && !excludedIDs.has(account.id);
                const rank = relayCandidateRank(
                  account,
                  relayContext,
                  primaryStandbyID
                );
                const geminiPercent = relayAccountPercent(account, snapshot, 'gemini');
                const claudePercent = relayAccountPercent(account, snapshot, 'claude');
                return (
                  <div
                    key={account.id}
                    data-selected={included}
                    className={`flex min-h-8 flex-wrap items-center gap-x-2 gap-y-1 rounded-md px-2 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] focus-within:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] motion-reduce:transition-none ${included ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,transparent)]' : ''} ${invalidToken ? 'opacity-60' : ''}`}
                  >
                    <input
                      type="checkbox"
                      checked={included}
                      disabled={invalidToken}
                      aria-label={isPrivacyMode ? maskEmail(account.profile?.email || '') : account.profile?.email || account.id}
                      onChange={(event) => setCandidateSelected(account.id, event.target.checked)}
                      className="h-3.5 w-3.5 accent-[var(--md-sys-color-primary)] disabled:cursor-not-allowed"
                    />
                    <div className="min-w-0 flex-1 max-sm:basis-[calc(100%-32px)]">
                      <div className="flex min-w-0 items-center gap-1.5">
                        <span
                          className="truncate font-mono text-[12px] text-[var(--studio-text-primary,#0F172A)]"
                          title={isPrivacyMode ? maskEmail(account.profile?.email || '') : account.profile?.email || account.id}
                        >
                          {isPrivacyMode
                            ? maskEmail(account.profile?.email || '')
                            : account.profile?.email || account.id}
                        </span>
                        {(account.tags || []).slice(0, 2).map((tag) => (
                          <button
                            key={tag}
                            type="button"
                            onClick={() => setSelectedTag(tag)}
                            title={tag}
                            className="max-w-24 shrink-0 truncate rounded bg-[var(--md-sys-color-primary-container)] px-1 py-px text-[10px] text-[var(--md-sys-color-on-primary-container)]"
                          >
                            {tag}
                          </button>
                        ))}
                        {account.custom_note && (
                          <span
                            title={account.custom_note}
                            className="min-w-0 max-w-[35%] truncate text-[11px] text-[var(--studio-text-secondary,#334155)]"
                          >
                            {account.custom_note}
                          </span>
                        )}
                      </div>
                    </div>
                    <QuotaPill label="Gemini" percent={geminiPercent} />
                    {hasClaudeAccounts && (
                      <QuotaPill label="Claude" percent={claudePercent} />
                    )}
                    <RankBadge rank={rank} />
                  </div>
                );
              })
            )}
          </div>
        </section>
      </fieldset>
    </StudioDialogScaffold>
  );
};

const FilterChip: React.FC<{
  label: string;
  selected: boolean;
  onClick: () => void;
  disabled?: boolean;
  title?: string;
}> = ({ label, selected, onClick, disabled = false, title }) => (
  <button
    type="button"
    onClick={onClick}
    aria-pressed={selected}
    disabled={disabled}
    title={title}
    className="inline-flex h-7 shrink-0 items-center justify-center gap-1 rounded-md border px-2 text-[11px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)] disabled:cursor-not-allowed disabled:opacity-40 motion-reduce:transition-none"
    style={{
      backgroundColor: selected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
      borderColor: selected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--md-sys-color-outline-variant, #CBD5E1)',
      color: selected
        ? 'var(--md-sys-color-on-primary, #FFFFFF)'
        : 'var(--studio-text-secondary, #334155)',
    }}
  >
    <span aria-hidden="true" className="flex w-3 shrink-0 justify-center">
      {selected && <Check size={12} strokeWidth={2.5} />}
    </span>
    {label}
  </button>
);

const EmptyCandidate: React.FC<{ text: string }> = ({ text }) => (
  <div className="flex min-h-[72px] items-center justify-center px-4 text-center text-[11px] text-[var(--studio-text-muted,#64748B)]">
    {text}
  </div>
);

const QuotaPill: React.FC<{ label: string; percent: number | null }> = ({ label, percent }) => {
  const color =
    percent == null
      ? 'var(--studio-text-muted, #64748B)'
      : percent > 20
        ? 'var(--studio-status-success, #047857)'
        : percent > 0
          ? 'var(--studio-status-warning, #92400E)'
          : 'var(--md-sys-color-error, #B91C1C)';
  return (
    <span
      className="shrink-0 rounded border px-1.5 py-px font-mono text-[10px] tabular-nums"
      style={{
        color,
        borderColor: 'color-mix(in srgb, currentColor 30%, transparent)',
        backgroundColor: 'color-mix(in srgb, currentColor 8%, transparent)',
      }}
    >
      {label}: {percent == null ? '--' : `${formatQuotaPercent(percent)}%`}
    </span>
  );
};

const RankBadge: React.FC<{ rank: ReturnType<typeof relayCandidateRank> }> = ({ rank }) => {
  const { t } = useTranslation();
  const labels: Record<string, string> = {
    PRIMARY: t('relayDialogStandbyPrimary'),
    SECONDARY: t('relayDialogStandbySecondary'),
    STANDBY: t('relayDialogStandbyNormal'),
    LOW_QUOTA: t('relayDialogStandbyLowQuota'),
    INVALID_TOKEN: t('relayDialogStandbyInvalidToken'),
    EXCLUDED: t('relayDialogStandbyExcluded'),
    SERVING: t('relayDialogHostAccount'),
  };
  const color =
    rank === 'PRIMARY'
      ? 'var(--studio-status-success, #047857)'
      : rank === 'LOW_QUOTA'
        ? 'var(--studio-status-warning, #92400E)'
        : rank === 'INVALID_TOKEN'
          ? 'var(--md-sys-color-error, #B91C1C)'
          : 'var(--studio-text-secondary, #334155)';
  return (
    <span
      className="shrink-0 rounded px-1.5 py-px text-[10px] font-semibold"
      style={{
        color,
        backgroundColor: 'color-mix(in srgb, currentColor 10%, transparent)',
      }}
    >
      {labels[rank] || labels.STANDBY}
    </span>
  );
};

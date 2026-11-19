import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Route, Check, Search, TriangleAlert, Info, ChevronDown } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioSelect } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useModelStore } from '../../../stores/useModelStore';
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
import { accountPoolStrategyLabel } from '../../../utils/accountPoolStrategy';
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
import type { SchedulingGroup } from '../modelCapabilities';
import { resolveAccountTierBadge, sortAccountsByTier } from '../tierBadge';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import { ModelDispatchConfigSection } from './ModelDispatchConfigSection';
import {
  aggregateDispatchModelSeries,
  hasModelDispatchRules,
  normalizeModelPreferredAccountsMap,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
  resolveModelPriorityFallback,
} from './modelDispatchLogic';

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
  initialModelDispatchEnabled?: boolean | null;
  initialDispatchTab?: 'accounts' | 'pool' | null;
  focusAccountId?: string | null;
}

const STRATEGY_DETAILS = {
  FAILOVER_RELAY: {
    descKey: 'relayDialogStrategyFailoverDesc',
    summaryKey: 'relayDialogStrategyFailoverTooltip',
    briefKey: 'relayDialogStrategyFailoverBrief',
  },
  RESET_FIRST: {
    descKey: 'relayDialogStrategyResetFirstDesc',
    summaryKey: 'relayDialogStrategyResetFirstTooltip',
    briefKey: 'relayDialogStrategyResetFirstBrief',
  },
  STICKY_SESSION: {
    descKey: 'relayDialogStrategyStickyDesc',
    summaryKey: 'relayDialogStrategyStickyTooltip',
    briefKey: 'relayDialogStrategyStickyBrief',
  },
  ROUND_ROBIN: {
    descKey: 'relayDialogStrategyRoundRobinDesc',
    summaryKey: 'relayDialogStrategyRoundRobinTooltip',
    briefKey: 'relayDialogStrategyRoundRobinBrief',
  },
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
  initialModelDispatchEnabled,
  initialDispatchTab,
  focusAccountId,
}) => {
  const { t } = useTranslation();
  const [baseRevision, setBaseRevision] = useState(configRevision);
  const [enabled, setEnabled] = useState(initialConfig.enabled ?? true);
  const [modelDispatchEnabled, setModelDispatchEnabled] = useState<boolean>(
    () => initialModelDispatchEnabled ?? resolveModelDispatchEnabled(initialConfig)
  );
  const [strategy, setStrategy] = useState<AccountPoolRelayStrategy>(
    () => resolveCorePoolStrategy(initialConfig)
  );
  const [priorityFallback, setPriorityFallback] = useState<boolean>(() =>
    resolveModelPriorityFallback(initialConfig)
  );
  const [modelPreferredAccounts, setModelPreferredAccounts] = useState<Record<string, string[]>>(() =>
    normalizeModelPreferredAccountsMap(initialConfig.model_preferred_accounts)
  );
  const [dispatchTab, setDispatchTab] = useState<'accounts' | 'pool'>(
    initialDispatchTab ?? 'accounts'
  );
  const rawCatalogModels = useModelStore((state) => state.officialCatalog?.models);
  const catalogModels = useMemo(() => rawCatalogModels ?? [], [rawCatalogModels]);
  const [cooldownScopesByAccount, setCooldownScopesByAccount] = useState<Record<string, string[]>>({});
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
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [saveError, setSaveError] = useState('');

  const resetDraft = (
    config: AccountPoolRelayConfig,
    revision: number | null,
    overrideModelDispatchEnabled?: boolean | null,
  ) => {
    const nextModelDispatchEnabled =
      overrideModelDispatchEnabled ?? resolveModelDispatchEnabled(config);
    setEnabled(overrideModelDispatchEnabled === true ? true : (config.enabled ?? true));
    setModelDispatchEnabled(nextModelDispatchEnabled);
    setStrategy(resolveCorePoolStrategy(config));
    setPriorityFallback(resolveModelPriorityFallback(config));
    setModelPreferredAccounts(normalizeModelPreferredAccountsMap(config.model_preferred_accounts));
    setCandidateMinPercent(config.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT);
    setCooldownSeconds(config.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS);
    setExcludedIDs(normalizeExcludedIDs(config.excluded_account_ids, accounts));
    setBaseRevision(revision);
    setSaveError('');
  };

  useEffect(() => {
    if (!open) return;
    resetDraft(initialConfig, configRevision, initialModelDispatchEnabled);
    setDispatchTab(initialDispatchTab ?? 'accounts');
    setSearchQuery('');
    setSelectedTag(null);
    // 每次重新打开时从权威配置重建草稿；账号列表刷新不应覆盖未保存编辑。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialModelDispatchEnabled, initialDispatchTab]);

  useEffect(() => {
    if (!open || !modelDispatchEnabled) return;
    void useModelStore.getState().ensureAvailableOfficialCatalog();
  }, [open, modelDispatchEnabled]);

  useEffect(() => {
    if (!open || !modelDispatchEnabled) {
      setCooldownScopesByAccount({});
      return;
    }
    let cancelled = false;
    const loadCooldownScopes = () => {
      StudioApi.getAccountPoolCooldownScopes?.()
        .then((scopes) => {
          if (!cancelled && scopes && typeof scopes === 'object') {
            setCooldownScopesByAccount(scopes);
          }
        })
        .catch(() => {});
    };
    loadCooldownScopes();
    const unsubServing = StudioEvents.onAccountPoolServingChanged?.(() => loadCooldownScopes());
    const unsubActivity = StudioEvents.onActivityLogAppended?.(() => loadCooldownScopes());
    return () => {
      cancelled = true;
      if (typeof unsubServing === 'function') unsubServing();
      if (typeof unsubActivity === 'function') unsubActivity();
    };
  }, [open, modelDispatchEnabled, accounts, quotas]);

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

  const candidates = useMemo(() => {
    const tierSorted = sortAccountsByTier(accounts, quotas);
    return tierSorted.sort((a, b) => {
      const invalidA = isRelayTokenInvalid(a, quotas[a.id]) ? 1 : 0;
      const invalidB = isRelayTokenInvalid(b, quotas[b.id]) ? 1 : 0;
      return invalidA - invalidB;
    });
  }, [accounts, quotas]);
  const hasClaudeAccounts = useMemo(
    () => accounts.some((account) => isClaudeEligibleAccount(account, quotas[account.id])),
    [accounts, quotas]
  );

  const candidateTags = useMemo(
    () => Array.from(new Set(candidates.flatMap((account) => account.tags || []))).sort(),
    [candidates]
  );

  const filteredCandidates = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return candidates.filter((account) => {
      if (selectedTag && !(account.tags || []).includes(selectedTag)) return false;
      return query === '' || relayCandidateSearchText(account).includes(query);
    });
  }, [candidates, searchQuery, selectedTag]);

  const savedExcludedIDs = normalizeExcludedIDs(initialConfig.excluded_account_ids, accounts);
  const previewMatchesDraft = baseRevision !== null && baseRevision === configRevision &&
    enabled === initialConfig.enabled &&
    modelDispatchEnabled === resolveModelDispatchEnabled(initialConfig) &&
    strategy === resolveCorePoolStrategy(initialConfig) &&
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
  const isFiltered = selectedTag != null || searchQuery.trim() !== '';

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

  const normalizedPreferredAccounts = useMemo(
    () => normalizeModelPreferredAccountsMap(modelPreferredAccounts),
    [modelPreferredAccounts],
  );
  const draftHasDispatchRules = hasModelDispatchRules({
    model_preferred_accounts: normalizedPreferredAccounts,
  });
  const modelDispatchMissingRules =
    effectiveEnabled && modelDispatchEnabled && !draftHasDispatchRules;

  const existingDispatchModelIds = useMemo(
    () => Object.keys(normalizedPreferredAccounts),
    [normalizedPreferredAccounts],
  );

  const dispatchModelOptions = useMemo(
    () => aggregateDispatchModelSeries(catalogModels, quotas, existingDispatchModelIds),
    [catalogModels, quotas, existingDispatchModelIds],
  );

  const handleSave = async () => {
    if (savingRef.current) return;
    if (modelDispatchMissingRules) {
      setSaveError(t('relayDialogDispatchRulesRequiredWarning'));
      return;
    }
    savingRef.current = true;
    setSaving(true);
    setSaveError('');
    try {
      await runConfigSave(
        () => {
          if (baseRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
          return onSave({
            enabled: effectiveEnabled,
            model_dispatch_enabled: modelDispatchEnabled,
            strategy,
            candidate_min_percent: candidateMinPercent,
            rate_limit_cooldown_seconds: cooldownSeconds,
            excluded_account_ids: Array.from(excludedIDs),
            model_priority_fallback: priorityFallback,
            model_preferred_accounts: normalizedPreferredAccounts,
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
  const isPoolView = !modelDispatchEnabled || dispatchTab === 'pool';
  const configuredPriorityModelCount = Object.keys(normalizedPreferredAccounts).length;
  const candidateCountPill = (
    <span className="rounded-md bg-[var(--md-sys-color-surface-variant)] px-2 py-0.5 text-[11px] font-medium text-[var(--md-sys-color-on-surface-variant)]">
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
  );
  const rulesHelpDetails = (
    <details className="group relative shrink-0 text-[11px] text-[var(--studio-text-secondary)]">
      <summary className="flex cursor-pointer list-none items-center gap-1 rounded-md px-1.5 py-1 text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] focus-visible:outline-2 focus-visible:outline-offset-2">
        <Info size={12} className="shrink-0" />
        <span>{t('relayDialogStrategyRulesHelp')}</span>
        <ChevronDown size={12} className="transition-transform group-open:rotate-180 motion-reduce:transition-none" />
      </summary>
      <div className="absolute right-0 top-full z-30 mt-2 max-h-[min(360px,40vh)] w-[min(420px,72vw)] overflow-y-auto overscroll-contain rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-high)] p-4 text-xs leading-relaxed text-[var(--studio-text-secondary)] shadow-lg max-sm:max-h-[min(300px,35vh)]">
        {modelDispatchEnabled && (
          <div className="mb-3 border-b border-[var(--md-sys-color-outline-variant)] pb-3">
            <p className="mb-1.5 font-semibold text-[var(--studio-text-primary)]">{t('accountsPoolModelDispatchLabel')}</p>
            <p>{t('relayDialogStrategyModelDispatchDesc')}</p>
          </div>
        )}
        <p className="mb-2 font-semibold text-[var(--studio-text-primary)]">{accountPoolStrategyLabel(strategy, t)}</p>
        <p>{t(strategyDetails.descKey)}</p>
        <p className="mt-3 border-t border-[var(--md-sys-color-outline-variant)] pt-3">{t('accountsRelayThresholdHint')}</p>
      </div>
    </details>
  );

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
          {(saveError || modelDispatchMissingRules || baseRevision !== configRevision) && (
            <p role="alert" className="break-words text-xs text-[var(--md-sys-color-error)]">
              {saveError ||
                (modelDispatchMissingRules
                  ? t('relayDialogDispatchRulesRequiredWarning')
                  : t('accountsRelayConfigStale'))}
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
              disabled={baseRevision === null || modelDispatchMissingRules}
              onClick={handleSave}
            >
              {t('commonSave' as never) || '保存策略'}
            </StudioButton>
          </div>
        </div>
      }
    >
      <fieldset
        disabled={saving}
        aria-busy={saving}
        className="m-0 grid h-[min(640px,calc(86vh-156px))] min-h-0 min-w-0 grid-cols-[288px_minmax(0,1fr)] gap-4 border-0 p-0 max-md:h-auto max-md:grid-cols-1 max-md:shrink-0"
      >
        {/* 左侧策略控制轨：总开关、安全阈值、调度策略与分流细项统一收敛于一块浅面板 */}
        <aside
          className="flex min-h-0 flex-col overflow-y-auto overscroll-contain rounded-2xl border p-3 max-md:overflow-visible"
          aria-label={t('relayDialogStrategyLabel')}
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 68%, transparent)'
              : 'var(--md-sys-color-surface-container-low, #F8FAFC)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
          }}
        >
          <div className="shrink-0 space-y-2">
            <StudioTooltip text={switchDisabledTooltip} enabled={insufficientAccounts}>
              <div title={insufficientAccounts ? undefined : t('accountsRelayEnableHint')}>
                <StudioSwitch
                  checked={effectiveEnabled}
                  disabled={insufficientAccounts}
                  onChange={(val) => {
                    if (!insufficientAccounts) setEnabled(val);
                  }}
                  size="sm"
                  className="w-full"
                  label={
                    <span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
                      {t('accountsRelayEnableSwitch')}
                    </span>
                  }
                />
              </div>
            </StudioTooltip>

            <div className="space-y-1.5 pt-0.5">
              <div
                className="flex items-center justify-between gap-2 text-xs text-[var(--studio-text-secondary)]"
                title={t('accountsRelayThresholdHint')}
              >
                <span className="truncate">{t('accountsRelayThresholdLabel')}</span>
                <StudioSelect
                  value={candidateMinPercent}
                  onChange={setCandidateMinPercent}
                  size="sm"
                  minWidth={80}
                  triggerClassName="font-semibold text-[var(--studio-text-accent)]"
                  options={Array.from(new Set([...PRESET_CANDIDATE_MIN_PERCENTS, candidateMinPercent]))
                    .sort((a, b) => a - b)
                    .map((value) => ({
                      value,
                      label: `${value}%`,
                    }))}
                />
              </div>
              <div className="flex items-center justify-between gap-2 text-xs text-[var(--studio-text-secondary)]">
                <span className="truncate">{t('accountsRelayCooldownLabel')}</span>
                <StudioSelect
                  value={cooldownSeconds}
                  onChange={setCooldownSeconds}
                  size="sm"
                  minWidth={80}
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

          {/* 独立高优先级层：模型分流开关与核心分流选项（位于 4 选 1 调度策略之上） */}
          <div
            className="mt-3 shrink-0 rounded-xl border p-2.5 transition-colors"
            style={{
              backgroundColor: modelDispatchEnabled
                ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #DBEAFE) 42%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 35%, transparent)',
              borderColor: modelDispatchEnabled
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
            }}
          >
            <StudioSwitch
              checked={modelDispatchEnabled}
              onChange={setModelDispatchEnabled}
              size="sm"
              className="w-full"
              label={
                <span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
                  {t('accountsPoolModelDispatchLabel')}
                </span>
              }
              description={
                <span className="text-[11px] leading-snug text-[var(--studio-text-muted)]">
                  {t('relayDialogModelDispatchSectionDesc')}
                </span>
              }
            />

            {modelDispatchEnabled && (
              <div className="mt-2.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] pt-2">
                <StudioSwitch
                  checked={priorityFallback}
                  onChange={setPriorityFallback}
                  size="sm"
                  className="w-full"
                  label={
                    <span className="text-xs font-semibold text-[var(--studio-text-primary)]">
                      {t('relayDialogPriorityFallbackLabel')}
                    </span>
                  }
                  description={
                    <span className="text-[11px] leading-snug text-[var(--studio-text-muted)]">
                      {priorityFallback
                        ? t('relayDialogPriorityFallbackOnHint')
                        : t('relayDialogPriorityFallbackOffHint')}
                    </span>
                  }
                />
              </div>
            )}
          </div>

          <fieldset className="mt-3 shrink-0 border-0 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] p-0 pt-2.5">
            <legend className="sr-only">{t('relayDialogStrategyLabel')}</legend>
            <div className="mb-1.5 px-1 text-[11px] font-semibold text-[var(--studio-text-muted)]">
              {t('relayDialogStrategyLabel')}
            </div>
            <div className="space-y-1">
              {ALL_RELAY_STRATEGIES.map((key) => {
                const selected = key === strategy;
                return (
                  <label
                    key={key}
                    title={t(STRATEGY_DETAILS[key].summaryKey)}
                    className={`relative flex cursor-pointer items-center gap-2 rounded-xl px-2 py-1.5 transition-colors motion-reduce:transition-none ${
                      selected
                        ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                        : 'text-[var(--studio-text-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)]'
                    }`}
                  >
                    <input
                      type="radio"
                      name="account-pool-relay-strategy"
                      value={key}
                      checked={selected}
                      onChange={() => setStrategy(key)}
                      className="peer sr-only"
                    />
                    <span className="pointer-events-none absolute inset-0 rounded-xl peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-[var(--md-sys-color-primary)]" />
                    <span
                      aria-hidden="true"
                      className={`h-4 w-1 shrink-0 rounded-full transition-colors ${
                        selected ? 'bg-[var(--md-sys-color-primary)]' : 'bg-transparent'
                      }`}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-semibold leading-snug">
                          {accountPoolStrategyLabel(key, t)}
                        </span>
                        {selected && (
                          <Check size={13} strokeWidth={2.5} className="shrink-0 text-[var(--md-sys-color-on-primary-container)]" />
                        )}
                      </div>
                      <p
                        className={`mt-px truncate text-[11px] leading-snug ${
                          selected
                            ? 'text-[color-mix(in_srgb,var(--md-sys-color-on-primary-container)_80%,transparent)]'
                            : 'text-[var(--studio-text-muted)]'
                        }`}
                      >
                        {t(STRATEGY_DETAILS[key].briefKey)}
                      </p>
                    </div>
                  </label>
                );
              })}
            </div>
          </fieldset>
        </aside>

        {/* 右侧主工作台：按账号限模型或账号池管理 */}
        <div className="flex min-h-0 min-w-0 flex-1 flex-col gap-2.5 max-md:flex-none">
          <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] pb-2">
            {modelDispatchEnabled ? (
              <div className="flex items-center gap-1.5" role="tablist" aria-label={t('accountsPoolModelDispatchLabel')}>
                <FilterChip
                  label={
                    configuredPriorityModelCount > 0
                      ? `${t('relayDialogDispatchTabModels')} (${configuredPriorityModelCount})`
                      : t('relayDialogDispatchTabModels')
                  }
                  selected={dispatchTab === 'accounts'}
                  onClick={() => setDispatchTab('accounts')}
                />
                <FilterChip
                  label={`${t('relayDialogCandidateSectionTitle')} (${selectedCandidateCount}/${candidates.length})`}
                  selected={dispatchTab === 'pool'}
                  onClick={() => setDispatchTab('pool')}
                />
              </div>
            ) : (
              <div className="flex items-center gap-2">
                <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
                  {t('relayDialogCandidateSectionTitle')}
                </span>
                {candidateCountPill}
              </div>
            )}

            <div className="flex items-center gap-2">
              {modelDispatchEnabled && isPoolView && candidateCountPill}
              {rulesHelpDetails}
            </div>
          </div>

          {!isPoolView ? (
            <section className="flex min-h-0 flex-1 flex-col gap-2 max-sm:flex-none" aria-label={t('accountsPoolModelDispatchLabel')}>
              <ModelDispatchConfigSection
                accounts={candidates}
                quotas={quotas}
                excludedIDs={excludedIDs}
                cooldownScopesByAccount={cooldownScopesByAccount}
                modelOptions={dispatchModelOptions}
                preferredAccounts={modelPreferredAccounts}
                focusAccountId={focusAccountId}
                isPrivacyMode={isPrivacyMode}
                isDark={isDark}
                onChangePreferredAccounts={setModelPreferredAccounts}
              />
            </section>
          ) : (
            <section className="flex min-h-0 flex-1 flex-col gap-2 max-sm:flex-none" aria-label={t('relayDialogCandidateSectionTitle')}>
              <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                <label
                  className="flex h-7 min-w-[180px] flex-1 items-center gap-1.5 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
                  style={{
                    borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                    backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                  }}
                >
                  <Search size={13} style={{ color: 'var(--studio-text-muted, #64748B)' }} />
                  <input
                    value={searchQuery}
                    onChange={(event) => setSearchQuery(event.target.value)}
                    placeholder={t('relayDialogSearchPlaceholder')}
                    aria-label={t('relayDialogSearchPlaceholder')}
                    className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
                    style={{ color: 'var(--studio-text-primary, #0F172A)' }}
                  />
                </label>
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
              </div>

              {candidateTags.length > 0 && (
                <div className="flex shrink-0 flex-wrap items-center gap-1.5 text-[11px] text-[var(--studio-text-secondary)]">
                  <span className="shrink-0 text-[var(--studio-text-muted,#64748B)]">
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

              <div
                className="flex shrink-0 flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-[var(--studio-text-secondary)]"
                title={t('accountsUnifiedPoolHint')}
              >
                <span className="shrink-0 text-[var(--studio-text-muted,#64748B)]">
                  {t('relayDialogPreviewGroup')}
                </span>
                <StudioSelect
                  value={previewGroup}
                  onChange={onPreviewGroupChange}
                  size="sm"
                  options={[
                    { value: 'gemini' as const, label: 'Gemini' },
                    { value: 'gemini-argon' as const, label: 'Argon' },
                    ...(hasClaudeAccounts ? [{ value: 'claude' as const, label: 'Claude' }] : []),
                  ]}
                />
                <span className="text-[var(--studio-text-muted)] max-sm:hidden">
                  {t(previewMatchesDraft ? 'relayDialogPreviewHint' : 'relayDialogPreviewDraftHint')}
                </span>
              </div>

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
                className="min-h-0 flex-1 divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_28%,transparent)] overflow-y-auto overscroll-contain rounded-xl border p-1 max-md:h-[320px] max-md:flex-none"
                tabIndex={0}
                role="group"
                aria-label={t('relayDialogCandidateSectionTitle')}
                style={{
                  borderColor:
                    'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
                  backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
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
                    const tierBadge = resolveAccountTierBadge(snapshot, account.profile?.tier, isDark);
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
                        className={`flex min-h-9 flex-wrap items-center gap-x-2 gap-y-1 rounded-lg px-2.5 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] focus-within:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] motion-reduce:transition-none ${included ? '' : 'opacity-70'} ${invalidToken ? 'opacity-50' : ''}`}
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
                          <div className="flex min-w-0 items-center gap-2">
                            <span
                              title={tierBadge.tooltipKey ? t(tierBadge.tooltipKey) : undefined}
                              className="inline-flex h-[18px] shrink-0 items-center rounded border px-1.5 text-[10px] font-bold leading-none tracking-wide"
                              style={{
                                backgroundColor: tierBadge.style.bg,
                                color: tierBadge.style.text,
                                borderColor: tierBadge.style.border,
                              }}
                            >
                              {t(tierBadge.labelKey)}
                            </span>
                            <span
                              className="truncate font-mono text-[12px] text-[var(--studio-text-primary,#0F172A)]"
                              title={isPrivacyMode ? maskEmail(account.profile?.email || '') : account.profile?.email || account.id}
                            >
                              {isPrivacyMode
                                ? maskEmail(account.profile?.email || '')
                                : account.profile?.email || account.id}
                            </span>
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
          )}
        </div>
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
    className="inline-flex h-7 shrink-0 items-center justify-center gap-1 rounded-lg border px-2.5 text-[11px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)] disabled:cursor-not-allowed disabled:opacity-40 motion-reduce:transition-none"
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
  const badgeClass =
    percent == null
      ? 'studio-badge-neutral'
      : percent > 20
        ? 'studio-badge-success'
        : percent > 0
          ? 'studio-badge-warning'
          : 'studio-badge-error';
  return (
    <span
      className={`shrink-0 rounded border px-1.5 py-px font-mono text-[10px] tabular-nums ${badgeClass}`}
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
  const badgeClass =
    rank === 'PRIMARY'
      ? 'studio-badge-success'
      : rank === 'LOW_QUOTA'
        ? 'studio-badge-warning'
        : rank === 'INVALID_TOKEN'
          ? 'studio-badge-error'
          : 'studio-badge-neutral';
  return (
    <span
      className={`shrink-0 rounded border px-1.5 py-px text-[10px] font-semibold ${badgeClass}`}
    >
      {labels[rank] || labels.STANDBY}
    </span>
  );
};

import React, { useEffect, useMemo, useReducer, useRef, useState } from 'react';
import { Route, Info, ChevronDown } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useModelStore } from '../../../stores/useModelStore';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import type { ModelDispatchEvaluation } from '../../../types/ipc';
import { createLatestRequestGuard } from '../../../utils/latestRequestGuard';
import {
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  isClaudeEligibleAccount,
  type AccountPoolRelayConfig,
  type AccountPoolRelayStrategy,
} from '../../../domain/quota/types';
import { accountPoolStrategyLabel } from '../../../utils/accountPoolStrategy';
import {
  isRelayTokenInvalid,
  relayCandidateIDsInPriority,
  relayCandidateSearchText,
  relayCandidateSelectionState,
  relayDisableReasonTooltipKey,
  resolveRelayPoolDisableReason,
  type RelayCandidateContext,
} from '../../../domain/quota/accountPoolRelayLogic';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import { sortAccountsByTier } from '../tierBadge';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import { ModelDispatchConfigSection } from './ModelDispatchConfigSection';
import {
  RelayStrategySidebar,
  STRATEGY_DETAILS,
  COOLDOWNS,
} from './RelayStrategySidebar';
import {
  RelayCandidatePoolSection,
  FilterChip,
} from './RelayCandidatePoolSection';
import {
  aggregateDispatchModelSeries,
  hasModelDispatchRules,
  normalizeModelPreferredAccountsMap,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
  resolveModelPriorityFallback,
} from '../../../domain/quota/modelDispatchLogic';

export { STRATEGY_DETAILS, COOLDOWNS };

export function normalizeExcludedIDs(ids: string[] | undefined, accounts: AccountInfo[]): Set<string> {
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

interface RelayDialogDraftState {
  baseRevision: number | null;
  enabled: boolean;
  modelDispatchEnabled: boolean;
  strategy: AccountPoolRelayStrategy;
  priorityFallback: boolean;
  modelPreferredAccounts: Record<string, string[]>;
  dispatchTab: 'accounts' | 'pool';
  candidateMinPercent: number;
  cooldownSeconds: number;
  excludedIDs: Set<string>;
  saveError: string;
}

type RelayDialogDraftAction =
  | { type: 'PATCH'; patch: Partial<RelayDialogDraftState> }
  | {
      type: 'SET_PREFERRED_ACCOUNTS';
      updater:
        | Record<string, string[]>
        | ((prev: Record<string, string[]>) => Record<string, string[]>);
    }
  | {
      type: 'UPDATE_EXCLUDED';
      updater: (prev: Set<string>) => Set<string>;
    }
  | {
      type: 'RESET';
      config: AccountPoolRelayConfig;
      revision: number | null;
      accounts: AccountInfo[];
      overrideModelDispatchEnabled?: boolean | null;
      dispatchTab?: 'accounts' | 'pool';
    };

function createInitialRelayDialogDraft(
  config: AccountPoolRelayConfig,
  revision: number | null,
  accounts: AccountInfo[],
  initialModelDispatchEnabled?: boolean | null,
  initialDispatchTab?: 'accounts' | 'pool' | null,
): RelayDialogDraftState {
  const nextModelDispatchEnabled =
    initialModelDispatchEnabled ?? resolveModelDispatchEnabled(config);
  return {
    baseRevision: revision,
    enabled: initialModelDispatchEnabled === true ? true : (config.enabled ?? true),
    modelDispatchEnabled: nextModelDispatchEnabled,
    strategy: resolveCorePoolStrategy(config),
    priorityFallback: resolveModelPriorityFallback(config),
    modelPreferredAccounts: normalizeModelPreferredAccountsMap(config.model_preferred_accounts),
    dispatchTab: initialDispatchTab ?? 'accounts',
    candidateMinPercent: config.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT,
    cooldownSeconds: config.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
    excludedIDs: normalizeExcludedIDs(config.excluded_account_ids, accounts),
    saveError: '',
  };
}

function relayDialogDraftReducer(
  state: RelayDialogDraftState,
  action: RelayDialogDraftAction,
): RelayDialogDraftState {
  switch (action.type) {
    case 'PATCH':
      return { ...state, ...action.patch };
    case 'SET_PREFERRED_ACCOUNTS': {
      const next =
        typeof action.updater === 'function'
          ? action.updater(state.modelPreferredAccounts)
          : action.updater;
      return { ...state, modelPreferredAccounts: next };
    }
    case 'UPDATE_EXCLUDED':
      return { ...state, excludedIDs: action.updater(state.excludedIDs) };
    case 'RESET': {
      const next = createInitialRelayDialogDraft(
        action.config,
        action.revision,
        action.accounts,
        action.overrideModelDispatchEnabled,
        action.dispatchTab ?? state.dispatchTab,
      );
      return next;
    }
    default:
      return state;
  }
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
  const [draft, dispatchDraft] = useReducer(relayDialogDraftReducer, undefined, () =>
    createInitialRelayDialogDraft(
      initialConfig,
      configRevision,
      accounts,
      initialModelDispatchEnabled,
      initialDispatchTab,
    )
  );
  const {
    baseRevision,
    enabled,
    modelDispatchEnabled,
    strategy,
    priorityFallback,
    modelPreferredAccounts,
    dispatchTab,
    candidateMinPercent,
    cooldownSeconds,
    excludedIDs,
    saveError,
  } = draft;

  const rawCatalogModels = useModelStore((state) => state.officialCatalog?.models);
  const catalogModels = useMemo(() => rawCatalogModels ?? [], [rawCatalogModels]);
  const [dispatchEvaluation, setDispatchEvaluation] = useState<ModelDispatchEvaluation | null>(null);
  const evalGuardRef = useRef(createLatestRequestGuard());
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);

  const resetDraft = (
    config: AccountPoolRelayConfig,
    revision: number | null,
    overrideModelDispatchEnabled?: boolean | null,
    overrideDispatchTab?: 'accounts' | 'pool',
  ) => {
    dispatchDraft({
      type: 'RESET',
      config,
      revision,
      accounts,
      overrideModelDispatchEnabled,
      dispatchTab: overrideDispatchTab,
    });
  };

  useEffect(() => {
    if (!open) return;
    resetDraft(
      initialConfig,
      configRevision,
      initialModelDispatchEnabled,
      initialDispatchTab ?? 'accounts',
    );
    setSearchQuery('');
    setSelectedTag(null);
    // 每次重新打开时从权威配置重建草稿；账号列表刷新不应覆盖未保存编辑。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialModelDispatchEnabled, initialDispatchTab]);

  useEffect(() => {
    if (!open || !modelDispatchEnabled) return;
    void useModelStore.getState().ensureAvailableOfficialCatalog();
  }, [open, modelDispatchEnabled]);

  const excludedIDList = useMemo(() => Array.from(excludedIDs).sort(), [excludedIDs]);

  useEffect(() => {
    if (!open || !modelDispatchEnabled) {
      evalGuardRef.current.invalidate();
      setDispatchEvaluation(null);
      return;
    }
    let cancelled = false;
    const loadEvaluation = () => {
      const token = evalGuardRef.current.next();
      const evalDraft: AccountPoolRelayConfig = {
        enabled: true,
        model_dispatch_enabled: true,
        strategy,
        candidate_min_percent: candidateMinPercent,
        rate_limit_cooldown_seconds: cooldownSeconds,
        excluded_account_ids: excludedIDList,
        model_priority_fallback: priorityFallback,
        model_preferred_accounts: modelPreferredAccounts,
      };
      StudioApi.evaluateModelDispatch?.(evalDraft)
        .then((evaluation) => {
          if (!cancelled && evalGuardRef.current.isCurrent(token) && evaluation) {
            setDispatchEvaluation(evaluation);
          }
        })
        .catch(() => {});
    };
    loadEvaluation();
    const unsubServing = StudioEvents.onAccountPoolServingChanged?.(() => loadEvaluation());
    const unsubActivity = StudioEvents.onActivityLogAppended?.(() => loadEvaluation());
    return () => {
      cancelled = true;
      evalGuardRef.current.invalidate();
      if (typeof unsubServing === 'function') unsubServing();
      if (typeof unsubActivity === 'function') unsubActivity();
    };
  }, [
    open,
    modelDispatchEnabled,
    strategy,
    candidateMinPercent,
    cooldownSeconds,
    excludedIDList,
    priorityFallback,
    modelPreferredAccounts,
  ]);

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

  // 单次 O(N) 遍历同时构建排好序的唯一标签列表与各标签计数 Map
  const { candidateTags, candidateTagCounts } = useMemo(() => {
    const counts = new Map<string, number>();
    for (const account of candidates) {
      for (const tag of account.tags || []) {
        counts.set(tag, (counts.get(tag) || 0) + 1);
      }
    }
    return {
      candidateTags: Array.from(counts.keys()).sort(),
      candidateTagCounts: counts,
    };
  }, [candidates]);

  const filteredCandidates = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return candidates.filter((account) => {
      if (selectedTag && !(account.tags || []).includes(selectedTag)) return false;
      return query === '' || relayCandidateSearchText(account).includes(query);
    });
  }, [candidates, searchQuery, selectedTag]);

  const savedExcludedIDs = normalizeExcludedIDs(initialConfig.excluded_account_ids, accounts);
  const previewMatchesDraft =
    baseRevision !== null &&
    baseRevision === configRevision &&
    enabled === initialConfig.enabled &&
    modelDispatchEnabled === resolveModelDispatchEnabled(initialConfig) &&
    strategy === resolveCorePoolStrategy(initialConfig) &&
    candidateMinPercent === initialConfig.candidate_min_percent &&
    cooldownSeconds === initialConfig.rate_limit_cooldown_seconds &&
    excludedIDs.size === savedExcludedIDs.size &&
    [...excludedIDs].every((id) => savedExcludedIDs.has(id));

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
    dispatchDraft({
      type: 'UPDATE_EXCLUDED',
      updater: (previous) => {
        const next = new Set(previous);
        if (selected) next.delete(accountID);
        else next.add(accountID);
        return next;
      },
    });
  };

  const setVisibleCandidatesSelected = (selected: boolean) => {
    dispatchDraft({
      type: 'UPDATE_EXCLUDED',
      updater: (previous) => {
        const next = new Set(previous);
        filteredCandidates.forEach((account) => {
          if (isRelayTokenInvalid(account, quotas[account.id])) return;
          if (selected) next.delete(account.id);
          else next.add(account.id);
        });
        return next;
      },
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

  const dispatchModelOptions = useMemo(() => {
    if (dispatchEvaluation && dispatchEvaluation.series_options.length > 0) {
      return dispatchEvaluation.series_options.map((opt) => ({
        seriesKey: opt.seriesKey,
        displayName: opt.displayName,
        family: (opt.family === 'claude' || opt.family === 'gemini' ? opt.family : 'other') as
          | 'claude'
          | 'gemini'
          | 'other',
        hasActiveAccountSupport: opt.hasActiveAccountSupport,
        onlyInDisabledSnapshots: opt.onlyInDisabledSnapshots,
        ...(opt.sortOrder !== undefined ? { sortOrder: opt.sortOrder } : {}),
        aliases: opt.aliases ?? [],
      }));
    }
    return aggregateDispatchModelSeries(catalogModels, quotas, existingDispatchModelIds);
  }, [dispatchEvaluation, catalogModels, quotas, existingDispatchModelIds]);

  const handleSave = async () => {
    if (savingRef.current) return;
    if (modelDispatchMissingRules) {
      dispatchDraft({ type: 'PATCH', patch: { saveError: t('relayDialogDispatchRulesRequiredWarning') } });
      return;
    }
    savingRef.current = true;
    setSaving(true);
    dispatchDraft({ type: 'PATCH', patch: { saveError: '' } });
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
        (error) =>
          dispatchDraft({
            type: 'PATCH',
            patch: { saveError: t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) }) },
          }),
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
      await runConfigSave(
        async () => {
          const latest = await onRefreshConfig();
          resetDraft(latest.config, latest.revision);
        },
        () => {},
        (error) =>
          dispatchDraft({
            type: 'PATCH',
            patch: { saveError: t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) }) },
          }),
      );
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
        <RelayStrategySidebar
          isDark={isDark}
          effectiveEnabled={effectiveEnabled}
          insufficientAccounts={insufficientAccounts}
          switchDisabledTooltip={switchDisabledTooltip}
          candidateMinPercent={candidateMinPercent}
          cooldownSeconds={cooldownSeconds}
          modelDispatchEnabled={modelDispatchEnabled}
          priorityFallback={priorityFallback}
          strategy={strategy}
          onEnabledChange={(val) => dispatchDraft({ type: 'PATCH', patch: { enabled: val } })}
          onCandidateMinPercentChange={(val) => dispatchDraft({ type: 'PATCH', patch: { candidateMinPercent: val } })}
          onCooldownSecondsChange={(val) => dispatchDraft({ type: 'PATCH', patch: { cooldownSeconds: val } })}
          onModelDispatchEnabledChange={(val) => dispatchDraft({ type: 'PATCH', patch: { modelDispatchEnabled: val } })}
          onPriorityFallbackChange={(val) => dispatchDraft({ type: 'PATCH', patch: { priorityFallback: val } })}
          onStrategyChange={(val) => dispatchDraft({ type: 'PATCH', patch: { strategy: val } })}
        />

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
                  onClick={() => dispatchDraft({ type: 'PATCH', patch: { dispatchTab: 'accounts' } })}
                />
                <FilterChip
                  label={`${t('relayDialogCandidateSectionTitle')} (${selectedCandidateCount}/${candidates.length})`}
                  selected={dispatchTab === 'pool'}
                  onClick={() => dispatchDraft({ type: 'PATCH', patch: { dispatchTab: 'pool' } })}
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
                availabilityBySeries={dispatchEvaluation?.availability}
                modelOptions={dispatchModelOptions}
                preferredAccounts={modelPreferredAccounts}
                focusAccountId={focusAccountId}
                isPrivacyMode={isPrivacyMode}
                isDark={isDark}
                onChangePreferredAccounts={(updater) =>
                  dispatchDraft({ type: 'SET_PREFERRED_ACCOUNTS', updater })
                }
              />
            </section>
          ) : (
            <RelayCandidatePoolSection
              candidates={candidates}
              filteredCandidates={filteredCandidates}
              quotas={quotas}
              excludedIDs={excludedIDs}
              relayContext={relayContext}
              primaryStandbyID={primaryStandbyID}
              hasClaudeAccounts={hasClaudeAccounts}
              candidateTags={candidateTags}
              candidateTagCounts={candidateTagCounts}
              searchQuery={searchQuery}
              selectedTag={selectedTag}
              visibleSelection={visibleSelection}
              selectedCandidateCount={selectedCandidateCount}
              enabled={enabled}
              previewGroup={previewGroup}
              previewMatchesDraft={previewMatchesDraft}
              isPrivacyMode={isPrivacyMode}
              isDark={isDark}
              onSearchQueryChange={setSearchQuery}
              onSelectedTagChange={setSelectedTag}
              onPreviewGroupChange={onPreviewGroupChange}
              onSetCandidateSelected={setCandidateSelected}
              onSetVisibleCandidatesSelected={setVisibleCandidatesSelected}
            />
          )}
        </div>
      </fieldset>
    </StudioDialogScaffold>
  );
};

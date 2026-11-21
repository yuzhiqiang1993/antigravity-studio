import { useEffect, useMemo, useRef, useState } from 'react';
import { StudioApi } from '../../../../ipc/bindings';
import { StudioEvents } from '../../../../ipc/events';
import { useModelStore } from '../../../../stores/useModelStore';
import type { ModelDispatchEvaluation } from '../../../../types/ipc';
import { createLatestRequestGuard } from '../../../../utils/latestRequestGuard';
import type { AccountPoolRelayConfig } from '../../../../domain/quota/types';
import { aggregateDispatchModelSeries } from '../../../../domain/quota/modelDispatchLogic';
import type { AccountQuotaSnapshot } from '../../../../types';
import type { RelayDialogDraftState } from './relayDraft';

export function useRelayDispatchEvaluation(open: boolean, draft: RelayDialogDraftState,
  quotas: Record<string, AccountQuotaSnapshot>, normalizedPreferredAccounts: Record<string, string[]>,
) {
  const { modelDispatchEnabled, strategy, candidateMinPercent, cooldownSeconds, excludedIDs,
    priorityFallback, modelPreferredAccounts } = draft;
  const rawCatalogModels = useModelStore((state) => state.officialCatalog?.models);
  const catalogModels = useMemo(() => rawCatalogModels ?? [], [rawCatalogModels]);
  const [dispatchEvaluation, setDispatchEvaluation] = useState<ModelDispatchEvaluation | null>(null);
  const evalGuardRef = useRef(createLatestRequestGuard());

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
  return { dispatchEvaluation, dispatchModelOptions };
}

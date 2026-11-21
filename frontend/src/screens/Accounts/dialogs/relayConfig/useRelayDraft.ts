import { useEffect, useReducer, useRef, useState } from 'react';
import { useTranslation } from '../../../../i18n';
import { configSaveErrorMessage, runConfigSave } from '../../../../utils/configSave';
import type { AccountPoolRelayConfigDialogProps } from '../AccountPoolRelayConfigDialog';
import { createInitialRelayDialogDraft, relayDialogDraftReducer } from './relayDraft';

export function useRelayDraft(props: AccountPoolRelayConfigDialogProps) {
  const { config, configRevision, accounts, open, initialModelDispatchEnabled, initialDispatchTab } = props;
  const [draft, dispatchDraft] = useReducer(relayDialogDraftReducer, undefined, () =>
    createInitialRelayDialogDraft(config, configRevision, accounts, initialModelDispatchEnabled, initialDispatchTab));

  useEffect(() => {
    if (!open) return;
    dispatchDraft({ type: 'RESET', config, revision: configRevision, accounts,
      overrideModelDispatchEnabled: initialModelDispatchEnabled, dispatchTab: initialDispatchTab ?? 'accounts' });
    // Reopen from the authoritative snapshot; a background refresh must not replace unsaved edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialModelDispatchEnabled, initialDispatchTab]);
  return { draft, dispatchDraft };
}

export function useRelayDraftSave(
  { onSave, onRefreshConfig, onClose, accounts }: AccountPoolRelayConfigDialogProps,
  { draft, dispatchDraft }: ReturnType<typeof useRelayDraft>,
  enabled: boolean, normalizedPreferredAccounts: Record<string, string[]>, modelDispatchMissingRules: boolean,
) {
  const { t } = useTranslation();
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const setError = (saveError: string) => dispatchDraft({ type: 'PATCH', patch: { saveError } });

  async function withSaveLock(operation: () => Promise<void | boolean>, onSuccess: () => void) {
    if (savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    try {
      await runConfigSave(operation, onSuccess, (err) => {
        setError(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(err) }));
      });
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  }

  async function save() {
    if (savingRef.current) return;
    if (modelDispatchMissingRules) return setError(t('relayDialogDispatchRulesRequiredWarning'));
    setError('');
    await withSaveLock(async () => {
      if (draft.baseRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
      return onSave({
        enabled,
        model_dispatch_enabled: draft.modelDispatchEnabled,
        strategy: draft.strategy,
        candidate_min_percent: draft.candidateMinPercent,
        rate_limit_cooldown_seconds: draft.cooldownSeconds,
        excluded_account_ids: Array.from(draft.excludedIDs),
        model_priority_fallback: draft.priorityFallback,
        model_preferred_accounts: normalizedPreferredAccounts,
      }, draft.baseRevision);
    }, onClose);
  }
  async function refresh() {
    await withSaveLock(async () => {
      const { config, revision } = await onRefreshConfig();
      dispatchDraft({ type: 'RESET', config, revision, accounts });
    }, () => {});
  }
  function close() {
    if (!savingRef.current) onClose();
  }
  return { saving, save, refresh, close };
}

import { useReducer, useRef, useState } from 'react';
import { useTranslation } from '../../../../i18n';
import { configSaveErrorMessage, runConfigSave } from '../../../../utils/configSave';
import {
  createInitialRelayDialogDraft,
  relayDialogDraftReducer,
  type AccountPoolRelayConfigDialogProps,
} from './relayDraft';

export function useRelayDraft(props: AccountPoolRelayConfigDialogProps) {
  const { config, configRevision, accounts } = props;
  // 弹窗按需挂载。仅首次打开及手动刷新时读取快照，保留编辑期间的草稿。
  const [draft, dispatchDraft] = useReducer(relayDialogDraftReducer, undefined, () =>
    createInitialRelayDialogDraft(config, configRevision, accounts));
  return { draft, dispatchDraft };
}

export function useRelayDraftSave(
  { onSave, onRefreshConfig, onClose, accounts }: AccountPoolRelayConfigDialogProps,
  { draft, dispatchDraft }: ReturnType<typeof useRelayDraft>,
  enabled: boolean,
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
        setError(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(err, t('commonUnknownError')) }));
      });
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  }

  async function save() {
    if (savingRef.current) return;
    setError('');
    await withSaveLock(async () => {
      if (draft.baseRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
      return onSave({
        enabled,
        strategy: draft.strategy,
        candidate_min_percent: draft.candidateMinPercent,
        rate_limit_cooldown_seconds: draft.cooldownSeconds,
        excluded_account_ids: Array.from(draft.excludedIDs),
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

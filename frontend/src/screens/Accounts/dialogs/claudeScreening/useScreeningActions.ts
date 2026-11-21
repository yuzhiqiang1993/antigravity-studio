import { useMemo, useState } from 'react';
import { StudioApi } from '../../../../ipc/bindings';
import { useTranslation } from '../../../../i18n';
import { notify } from '../../../../stores/useNotificationStore';
import type { AccountInfo } from '../../../../types';
import type { ClaudeScreeningDialogProps } from '../ClaudeScreeningDialog';
import type { ScreeningSession } from './useClaudeScreeningSession';
import { isUntested, setScreeningAccountSelected } from './selection';

export function useScreeningSelection(accounts: AccountInfo[], { progress, setProgress, rounds }: ScreeningSession) {
  async function toggleAccount(account: AccountInfo, selected: boolean) {
    if (progress.is_running) return;
    try {
      await StudioApi.toggleClaudeScreeningAccount(account.id, selected);
      setProgress((prev) => setScreeningAccountSelected(prev, account, rounds, selected));
    } catch (err) {
      console.error('Failed to toggle account:', err);
    }
  }

  async function selectAll(selected: boolean) {
    if (progress.is_running) return;
    try {
      await StudioApi.setAllClaudeScreeningSelected(selected);
      setProgress((prev) => ({ ...prev, states: Object.fromEntries(Object.entries(prev.states)
        .map(([id, state]) => [id, { ...state, is_selected: selected }])) }));
    } catch (err) {
      console.error('Failed to set all accounts selection:', err);
    }
  }

  async function selectUntestedOnly() {
    if (progress.is_running) return;
    try {
      await StudioApi.setAllClaudeScreeningSelected(false);
      const states = { ...progress.states };
      for (const account of accounts) {
        const selected = isUntested(account);
        if (selected) await StudioApi.toggleClaudeScreeningAccount(account.id, true);
        if (states[account.id]) states[account.id] = { ...states[account.id], is_selected: selected };
      }
      setProgress((prev) => ({ ...prev, states }));
    } catch (err) {
      console.error('Failed to select untested only:', err);
    }
  }
  return { toggleAccount, selectAll, selectUntestedOnly };
}

export function useScreeningActions(
  { progress, selectedModelIds, rounds, concurrency }: ScreeningSession,
  { onDismiss, onApplied }: Pick<ClaudeScreeningDialogProps, 'onDismiss' | 'onApplied'>,
) {
  const { t } = useTranslation();
  const [isApplying, setIsApplying] = useState(false);
  const selectedCount = useMemo(() => Object.values(progress.states).filter((s) => s.is_selected).length, [progress.states]);

  async function start() {
    if (progress.is_running) return;
    if (!selectedModelIds.size) return notify.warning(t('claudeScreeningModelsTitle'));
    if (!selectedCount) return notify.warning(t('claudeScreeningSelectAll'));
    try {
      await StudioApi.startClaudeScreening([...selectedModelIds], rounds, concurrency);
    } catch (err: any) {
      notify.error(err?.message || 'Failed to start screening');
    }
  }
  async function stop() {
    try {
      await StudioApi.stopClaudeScreening();
      notify.info(t('claudeScreeningStopped'));
    } catch (err: any) {
      notify.error(err?.message || 'Failed to stop screening');
    }
  }
  async function apply() {
    setIsApplying(true);
    try {
      const count = await StudioApi.applyClaudeScreeningResults();
      notify.success(t('claudeScreeningAppliedNotice', { count }));
      onApplied?.();
      onDismiss();
    } catch (err: any) {
      notify.error(err?.message || 'Failed to apply screening results');
    } finally {
      setIsApplying(false);
    }
  }
  function close() {
    if (progress.is_running) notify.info(t('claudeScreeningRunningNotice'));
    onDismiss();
  }
  return { selectedCount, start, stop, apply, close, isApplying };
}

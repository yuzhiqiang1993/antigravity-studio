import React, { useCallback, useEffect, useMemo, useState } from 'react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import type { TierFilterValue } from '../TierFilterChips';
import type { AccountWakeStep, AccountWakeTarget } from './AccountWakeComponents';
import {
  AccountWakeDialogFooter,
  AccountWakeDialogHeader,
  AccountWakeNavigationBar,
  AccountWakeStepContent,
  buildWakeTierFilterOptions,
  collectWakeTagStats,
  computeWakeTierCounts,
  filterWakeAccounts,
} from './AccountWakeStepViews';
import { useSingleAccountWakeSession } from './useSingleAccountWakeSession';
import { useBatchAccountWakeSession } from './useBatchAccountWakeSession';

export interface AccountWakeDialogProps {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  isPrivacyMode: boolean;
  isDark?: boolean;
  initialSelectedAccountId?: string | null;
  onDismiss: () => void;
}

/**
 * 一键唤醒向导（单号会话与批量会话状态已分别解耦至独立 Hook）。
 */
export const AccountWakeDialog: React.FC<AccountWakeDialogProps> = (props) => {
  const { onDismiss, isPrivacyMode, isDark = false, accounts, quotas } = props;

  const wakeSessionsState = useWakeSessions(props);
  const { isSingleMode, t, targetAccount, currentStep, setCurrentStep, tierFilter, selectedTagFilter,
    searchQuery, defaultPrompt, expandedAccountIds, singleSession, setTierFilter, setSelectedTagFilter,
    setSearchQuery, batchSession, setCustomConcurrency, setExpandedAccountIds } = wakeSessionsState;
  const wakeTargetsState = useWakeTargets(wakeSessionsState);
  const { progress, wakeGemini, wakeArgon, wakeClaude, wakePrompt, setWakeGemini, setWakeArgon, setWakeClaude,
    setWakePrompt } = wakeTargetsState;

  const wakeSelectionState = useWakeSelection(props, wakeSessionsState, wakeTargetsState);
  const { selectedCount, filteredAccounts, selectedAccounts, tierFilterOptions, allAvailableTags, tagCounts,
    isAllFilteredSelected, effectiveConcurrency, recommendedConcurrency } = wakeSelectionState;

  const wakeCommandsState = useWakeCommands(props, wakeSessionsState, wakeTargetsState, wakeSelectionState);
  const { isRunning, targetSnapshot, canGoToStep, activeTargets, handleStart, handleStop } = wakeCommandsState;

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
        <AccountWakeDialogHeader isSingleMode={isSingleMode} onDismiss={onDismiss} />

        <AccountWakeNavigationBar
          isSingleMode={isSingleMode}
          targetAccount={targetAccount}
          targetSnapshot={targetSnapshot}
          isPrivacyMode={isPrivacyMode}
          isDark={isDark}
          currentStep={currentStep}
          selectedCount={selectedCount}
          progress={progress}
          onSelectStep={(step) => {
            if (canGoToStep(step)) setCurrentStep(step);
          }}
        />

        <AccountWakeStepContent
          currentStep={currentStep}
          accounts={accounts}
          filteredAccounts={filteredAccounts}
          selectedAccounts={selectedAccounts}
          selectedCount={selectedCount}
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
          wakeGemini={wakeGemini}
          wakeArgon={wakeArgon}
          wakeClaude={wakeClaude}
          effectiveConcurrency={effectiveConcurrency}
          recommendedConcurrency={recommendedConcurrency}
          wakePrompt={wakePrompt}
          defaultPrompt={defaultPrompt}
          isSingleMode={isSingleMode}
          targetAccount={targetAccount}
          targetSnapshot={targetSnapshot}
          expandedAccountIds={expandedAccountIds}
          elapsedMs={singleSession.elapsedMs}
          startedAtMs={singleSession.startedAtMs}
          onTierFilterChanged={setTierFilter}
          onTagFilterChanged={setSelectedTagFilter}
          onSearchQueryChanged={setSearchQuery}
          onSelectAll={() => batchSession.setSelection(filteredAccounts.map((a) => a.id), true)}
          onDeselectAll={() => batchSession.setSelection(filteredAccounts.map((a) => a.id), false)}
          onSelectOnlyInactive={() =>
            batchSession.selectOnlyInactive(filteredAccounts, { wakeGemini, wakeArgon, wakeClaude })
          }
          onToggleAccountSelect={(accountId, selected) => batchSession.setSelection([accountId], selected)}
          onToggleWakeGemini={setWakeGemini}
          onToggleWakeArgon={setWakeArgon}
          onToggleWakeClaude={setWakeClaude}
          onConcurrencyChange={setCustomConcurrency}
          onPromptChange={setWakePrompt}
          onResetPrompt={() => setWakePrompt(defaultPrompt)}
          onToggleExpanded={(accountId) =>
            setExpandedAccountIds((prev) =>
              prev.includes(accountId) ? prev.filter((id) => id !== accountId) : [...prev, accountId],
            )
          }
        />

        <AccountWakeDialogFooter
          isSingleMode={isSingleMode}
          currentStep={currentStep}
          selectedCount={selectedCount}
          effectiveConcurrency={effectiveConcurrency}
          activeTargetCount={activeTargets.length}
          isRunning={isRunning}
          progress={progress}
          onDismiss={onDismiss}
          onStepChange={setCurrentStep}
          onStart={handleStart}
          onStop={handleStop}
        />
      </div>
    </StudioDialogScaffold>
  );
};

function useWakeSessions(
  { initialSelectedAccountId, accounts, quotas }: AccountWakeDialogProps
) {
  const { t } = useTranslation();
  const defaultPrompt = t('accountsWakeDefaultPrompt');
  const isSingleMode = Boolean(initialSelectedAccountId);
  const targetAccount = useMemo(
    () => (isSingleMode ? accounts.find((a) => a.id === initialSelectedAccountId) ?? null : null),
    [accounts, initialSelectedAccountId, isSingleMode],
  );

  const [currentStep, setCurrentStep] = useState<AccountWakeStep>(
    isSingleMode ? 'CONFIGURE_MODELS' : 'SELECT_ACCOUNTS',
  );
  const [tierFilter, setTierFilter] = useState<TierFilterValue>('ALL');
  const [selectedTagFilter, setSelectedTagFilter] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [customConcurrency, setCustomConcurrency] = useState<number | null>(null);
  const [expandedAccountIds, setExpandedAccountIds] = useState<string[]>(
    initialSelectedAccountId ? [initialSelectedAccountId] : [],
  );

  const enterResults = useCallback(() => setCurrentStep('EXECUTION_RESULTS'), []);
  const revertConfigure = useCallback(() => setCurrentStep('CONFIGURE_MODELS'), []);
  const resetCustomConcurrency = useCallback(() => setCustomConcurrency(null), []);

  const singleSession = useSingleAccountWakeSession({
    enabled: isSingleMode,
    accountId: initialSelectedAccountId,
    targetAccount,
    defaultPrompt,
    t,
    onEnterResults: enterResults,
  });
  const batchSession = useBatchAccountWakeSession({
    enabled: !isSingleMode,
    accounts,
    quotas,
    t,
    onEnterResults: enterResults,
    onRevertConfigure: revertConfigure,
    onResetCustomConcurrency: resetCustomConcurrency,
  });
  return {
    singleSession, defaultPrompt, isSingleMode, batchSession, t, tierFilter, setTierFilter,
    selectedTagFilter, setSelectedTagFilter, searchQuery, targetAccount, customConcurrency,
    setCurrentStep, currentStep, expandedAccountIds, setSearchQuery, setCustomConcurrency,
    setExpandedAccountIds
  };
}

function useWakeTargets(
  { singleSession, defaultPrompt, isSingleMode, batchSession }: ReturnType<typeof useWakeSessions>
) {
  const [wakeGemini, setWakeGemini] = useState(
    singleSession.resumeRunning && singleSession.existingSession ? singleSession.existingSession.wakeGemini : true,
  );
  const [wakeArgon, setWakeArgon] = useState(
    singleSession.resumeRunning && singleSession.existingSession ? singleSession.existingSession.wakeArgon : true,
  );
  const [wakeClaude, setWakeClaude] = useState(
    singleSession.resumeRunning && singleSession.existingSession ? singleSession.existingSession.wakeClaude : true,
  );
  const [wakePrompt, setWakePrompt] = useState(
    singleSession.resumeRunning && singleSession.existingSession ? singleSession.existingSession.wakePrompt : '',
  );

  useEffect(() => {
    if (singleSession.resumeRunning && singleSession.existingSession?.wakePrompt) return;
    setWakePrompt(defaultPrompt);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultPrompt]);

  const progress = isSingleMode ? singleSession.progress : batchSession.progress;
  const selectedIds = batchSession.selectedIds;
  return {
    selectedIds, wakeGemini, wakeArgon, wakeClaude, progress, wakePrompt, setWakeGemini, setWakeArgon,
    setWakeClaude, setWakePrompt
  };
}

function useWakeSelection(
  { accounts, quotas }: AccountWakeDialogProps,
  { t, tierFilter, setTierFilter, selectedTagFilter, setSelectedTagFilter, searchQuery, isSingleMode,
    targetAccount, customConcurrency }: ReturnType<typeof useWakeSessions>,
  { selectedIds }: ReturnType<typeof useWakeTargets>
) {
  const tierCounts = useMemo(() => computeWakeTierCounts(accounts, quotas), [accounts, quotas]);
  const tierFilterOptions = useMemo(
    () => buildWakeTierFilterOptions(t, accounts.length, tierCounts),
    [t, accounts.length, tierCounts],
  );
  useEffect(() => {
    if (tierFilter !== 'ALL' && tierCounts[tierFilter] === 0) setTierFilter('ALL');
  }, [tierFilter, tierCounts]);

  const { allAvailableTags, tagCounts } = useMemo(() => collectWakeTagStats(accounts), [accounts]);
  useEffect(() => {
    if (selectedTagFilter != null && !allAvailableTags.includes(selectedTagFilter)) {
      setSelectedTagFilter(null);
    }
  }, [selectedTagFilter, allAvailableTags]);

  const filteredAccounts = useMemo(
    () => filterWakeAccounts(accounts, quotas, tierFilter, selectedTagFilter, searchQuery),
    [accounts, quotas, tierFilter, selectedTagFilter, searchQuery],
  );

  const selectedCount = isSingleMode ? 1 : accounts.filter((a) => selectedIds.has(a.id)).length;
  const filteredSelectedCount = filteredAccounts.filter((a) => selectedIds.has(a.id)).length;
  const isAllFilteredSelected = filteredAccounts.length > 0 && filteredSelectedCount === filteredAccounts.length;
  const selectedAccounts =
    isSingleMode && targetAccount
      ? [targetAccount]
      : accounts.filter((a) => selectedIds.has(a.id));

  const recommendedConcurrency = Math.max(1, Math.ceil(selectedCount / 2));
  const effectiveConcurrency = Math.min(
    Math.max(customConcurrency ?? recommendedConcurrency, 1),
    Math.max(selectedCount, 1),
  );
  return {
    selectedCount, selectedAccounts, effectiveConcurrency, filteredAccounts, tierFilterOptions,
    allAvailableTags, tagCounts, isAllFilteredSelected, recommendedConcurrency
  };
}

function useWakeCommands(
  { quotas }: AccountWakeDialogProps,
  { setCurrentStep, isSingleMode, singleSession, defaultPrompt, batchSession, targetAccount }: ReturnType<typeof useWakeSessions>,
  { wakeGemini, wakeArgon, wakeClaude, progress, wakePrompt }: ReturnType<typeof useWakeTargets>,
  { selectedCount, selectedAccounts, effectiveConcurrency }: ReturnType<typeof useWakeSelection>
) {
  const activeTargets: AccountWakeTarget[] = [];
  if (wakeGemini) activeTargets.push('GEMINI');
  if (wakeArgon) activeTargets.push('ARGON');
  if (wakeClaude) activeTargets.push('CLAUDE');
  const isRunning = progress.isRunning;

  const handleStart = async () => {
    if (selectedCount === 0 || activeTargets.length === 0 || isRunning) return;
    setCurrentStep('EXECUTION_RESULTS');
    if (isSingleMode) {
      await singleSession.startSingleWake(activeTargets, {
        wakeGemini,
        wakeArgon,
        wakeClaude,
        wakePrompt,
        defaultPrompt,
      });
      return;
    }
    await batchSession.startBatchWake(
      selectedAccounts,
      activeTargets,
      effectiveConcurrency,
      wakePrompt.trim() || defaultPrompt,
    );
  };

  const handleStop = async () => {
    if (isSingleMode) {
      await singleSession.stopSingleWake();
      return;
    }
    await batchSession.stopBatchWake();
  };

  const canGoToStep = (step: AccountWakeStep): boolean => {
    if (isRunning) return false;
    if (isSingleMode) return step !== 'SELECT_ACCOUNTS';
    if (step === 'CONFIGURE_MODELS') return selectedCount > 0;
    if (step === 'EXECUTION_RESULTS') return progress.finishedCount > 0 || progress.totalCount > 0;
    return true;
  };

  const targetSnapshot = targetAccount ? quotas[targetAccount.id] : null;
  return { isRunning, targetSnapshot, canGoToStep, activeTargets, handleStart, handleStop };
}

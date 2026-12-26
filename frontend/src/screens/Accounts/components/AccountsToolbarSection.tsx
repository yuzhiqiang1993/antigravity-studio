import React, { useEffect, useMemo } from 'react';
import { AccountsTopBar } from './AccountsTopBar';
import { AccountPoolDashboard } from './AccountPoolDashboard';
import { TierFilterChips } from './TierFilterChips';
import { BrowserProfilesEntryPill } from '../../../components/browser/BrowserProfilesEntryPill';
import { QuotaValueEntryPill } from '../../../components/shared/QuotaValueEntryPill';
import type { QuotaValueTierKey } from '../../../domain/usage/quotaValueLogic';
import { noDragStyle, topBarDragRegionStyle } from '../../../utils/windowControls';
import { SORT_MODE_DEFAULT_DIRECTION } from '../../../domain/quota/types';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { accountProxyConfigs, sameProxyConfigs, useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import type { useAccountsView, useScreenRelay, useAccountList, useAccountCommands } from '../hooks/useAccountsScreenModel';
import type { useAccountsDialogState } from '../hooks/useAccountsDialogState';

interface AccountsToolbarSectionProps {
  view: ReturnType<typeof useAccountsView>;
  dialogs: ReturnType<typeof useAccountsDialogState>;
  relay: ReturnType<typeof useScreenRelay>;
  list: ReturnType<typeof useAccountList>;
  commands: ReturnType<typeof useAccountCommands>;
  exportAccountCount: number;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
  onOpenQuotaValue?: (opts?: { family?: 'claude' | 'gemini'; tier?: QuotaValueTierKey }) => void;
}

function AccountsToolbarHeading({
  title,
  trailing,
  children,
}: {
  title: string;
  trailing?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <div
      className="-mx-8 flex flex-wrap items-center justify-between gap-3 px-8 pt-5 app-region-drag cursor-default"
      data-app-region="drag"
      style={topBarDragRegionStyle('2rem')}
    >
      <div className="flex min-w-0 items-center gap-3">
        <h1
          className="shrink-0 text-2xl font-bold tracking-tight"
          style={{ color: 'var(--studio-text-accent)' }}
        >
          {title}
        </h1>
        <div className="min-w-0" data-app-region="no-drag" style={noDragStyle}>
          {children}
        </div>
      </div>

      {trailing && (
        <div className="shrink-0" data-app-region="no-drag" style={noDragStyle}>
          {trailing}
        </div>
      )}
    </div>
  );
}

function AccountsQuotaValueTrigger({
  modelTab,
  tierFilter,
  isDark,
  onOpenQuotaValue,
}: {
  modelTab: ReturnType<typeof useAccountsView>['modelTab'];
  tierFilter: ReturnType<typeof useAccountsView>['tierFilter'];
  isDark: boolean;
  onOpenQuotaValue?: AccountsToolbarSectionProps['onOpenQuotaValue'];
}) {
  if (!onOpenQuotaValue) return null;
  const preferredTier: QuotaValueTierKey | undefined =
    tierFilter === 'PRO' ? 'PRO' : tierFilter === 'FREE' ? 'FREE' : undefined;
  return (
    <QuotaValueEntryPill
      family={modelTab === 'CLAUDE' ? 'claude' : 'gemini'}
      preferredTier={preferredTier}
      isDark={isDark}
      onClick={onOpenQuotaValue}
    />
  );
}

export const AccountsToolbarSection: React.FC<AccountsToolbarSectionProps> = ({
  view, dialogs, relay, list, commands, exportAccountCount,
  onCopyAllAccounts, onExportAccountsToFile, onOpenQuotaValue,
}) => {
  const {
    s, isDark, isDebugMode, tierFilter, setTierFilter, searchQuery, setSearchQuery, sortMode, setSortMode,
    setSortDirection, sortDirection, modelTab, isRefreshingAll, quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds, isPrivacyMode, togglePrivacyMode,
    cardViewConfig, updateCardViewConfig, resetCardViewConfig, selectedTag, setSelectedTag,
  } = view;
  useAccountProxyEgress();
  useEffect(() => {
    void useBrowserProfileStore.getState().ensureLoaded();
  }, []);

  return (
    <div className="shrink-0 px-8 pb-1.5 space-y-3 z-20">
      <AccountsToolbarHeading
        title={s.navAccounts}
        trailing={
          <div className="flex items-center gap-2">
            <BrowserProfilesEntryPill
              isDark={isDark}
              onOpenManage={() => dialogs.setShowBrowserProfilesModal(true)}
            />
            <AccountsQuotaValueTrigger
              modelTab={modelTab} tierFilter={tierFilter} isDark={isDark} onOpenQuotaValue={onOpenQuotaValue}
            />
          </div>
        }
      >
        <TierFilterChips options={list.tierFilterOptions} value={tierFilter} onChange={setTierFilter} />
      </AccountsToolbarHeading>

      <AccountsTopBar
        searchQuery={searchQuery}
        onSearchQueryChange={setSearchQuery}
        sortMode={sortMode}
        onSortModeChange={(mode) => {
          setSortMode(mode);
          setSortDirection(SORT_MODE_DEFAULT_DIRECTION[mode]);
        }}
        direction={sortDirection}
        onDirectionChange={setSortDirection}
        modelTab={modelTab}
        onAddAccountClick={() => dialogs.setShowAddModal(true)}
        isRefreshingQuotas={isRefreshingAll}
        onRefreshAllQuotas={() => {
          if (!isRefreshingAll) dialogs.setRefreshConfirmTarget({ mode: 'batch' });
        }}
        quotaAutoRefreshEnabled={quotaAutoRefreshEnabled}
        quotaBackgroundAutoRefreshEnabled={view.quotaBackgroundAutoRefreshEnabled}
        quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
        quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
        onOpenQuotaRefreshConfigDialog={() => dialogs.setShowQuotaRefreshModal(true)}
        isPrivacyMode={isPrivacyMode}
        onTogglePrivacyMode={togglePrivacyMode}
        cardViewConfig={cardViewConfig}
        onUpdateCardViewConfig={updateCardViewConfig}
        onResetCardViewConfig={resetCardViewConfig}
        isDebugMode={isDebugMode}
        accounts={list.targetScopeAccounts}
        allAvailableTags={list.allAvailableTags}
        tagCounts={list.tagCounts}
        selectedTag={selectedTag}
        onSelectTag={setSelectedTag}
        onManageTags={() => dialogs.setShowManageTagsModal(true)}
        onOpenBrowserProfiles={() => dialogs.setShowBrowserProfilesModal(true)}
        onOpenQuickLinks={() => { dialogs.setAccountForQuickLinks(null); dialogs.setShowQuickLinksModal(true); }}
        onOpenWakeDialog={() => { dialogs.setWakeAccountId(null); dialogs.setShowWakeModal(true); }}
        isWakeRunning={relay.accountWakeProgress?.is_running ?? false}
        wakeFinishedCount={relay.accountWakeProgress?.finished_count ?? 0}
        wakeTotalCount={relay.accountWakeProgress?.total_count ?? 0}
        onOpenClaudeScreening={() => { dialogs.setClaudeScreeningAccountId(null); dialogs.setShowClaudeScreeningModal(true); }}
        isClaudeScreeningRunning={relay.claudeScreeningProgress?.is_running ?? false}
        claudeScreeningFinishedCount={relay.claudeScreeningProgress?.finished_count ?? 0}
        claudeScreeningTotalCount={relay.claudeScreeningProgress?.total_count ?? 0}
        exportAccountCount={exportAccountCount}
        onCopyAllAccounts={onCopyAllAccounts}
        onExportAccountsToFile={onExportAccountsToFile}
        onCleanInvalidAccounts={commands.handleCleanInvalidAccounts}
        isDark={isDark}
        poolRelayContent={
          <PoolToolbar
            view={view} list={list} relay={relay} commands={commands} dialogs={dialogs}
            onOpenQuotaValue={onOpenQuotaValue}
          />
        }
      />
    </div>
  );
};

function PoolToolbar({ view, relay, list, commands, dialogs, onOpenQuotaValue }: Pick<AccountsToolbarSectionProps,
  'view' | 'relay' | 'list' | 'commands' | 'dialogs' | 'onOpenQuotaValue'
>) {
  const { accounts, quotas, modelTab, isPrivacyMode, tierFilter, setTierFilter, isDark } = view;
  const servingAccountIdsByFamily = useServingAccountIdsByFamily(list.relayByGroupByAccountId);
  return (
    <fieldset disabled={relay.relaySaving || dialogs.showRelayConfigModal} aria-busy={relay.relaySaving} className="m-0 min-w-0 border-0 p-0">
      <AccountPoolDashboard
        excludedAccountSet={relay.excludedAccountSet}
        poolAccountCount={relay.poolAccountCount}
        relayDisableReason={relay.relayDisableReason}
        relayConfig={relay.relayConfig}
        onToggleEnabled={relay.handleToggleRelayEnabled}
        onSelectStrategy={relay.handleSelectStrategy}
        onUpdateCandidateMinPercent={relay.handleUpdateCandidateMinPercent}
        onOpenSettings={() => {
          if (!relay.relaySavePending.current) {
            dialogs.setShowRelayConfigModal(true);
          }
        }}
        modelTab={modelTab}
        onSelectModelTab={list.handleSelectModelTab}
        geminiCount={list.geminiCount}
        claudeCount={list.claudeCount}
        accounts={accounts}
        quotas={quotas}
        isPrivacyMode={isPrivacyMode}
        canFilterPool={list.showPoolFilter}
        isPoolFilterActive={tierFilter === 'POOL'}
        servingAccountIdsByFamily={servingAccountIdsByFamily}
        onFilterPool={() => setTierFilter(tierFilter === 'POOL' ? 'ALL' : 'POOL')}
        onSelectUltraTier={(acc, tier) => {
          void commands.handleUpdateAccountUltraTier(acc, tier);
        }}
        onOpenQuotaValue={onOpenQuotaValue}
        isDark={isDark}
      />
    </fieldset>
  );
}

function useServingAccountIdsByFamily(
  relayByGroupByAccountId: ReturnType<typeof useAccountList>['relayByGroupByAccountId'],
) {
  return useMemo(() => {
    const gemini = new Set<string>();
    const claude = new Set<string>();
    for (const [accountId, byGroup] of relayByGroupByAccountId.entries()) {
      if (byGroup.gemini?.isServing) gemini.add(accountId);
      if (byGroup.claude?.isServing) claude.add(accountId);
    }
    return { gemini, claude };
  }, [relayByGroupByAccountId]);
}

function useAccountProxyEgress() {
  useEffect(() => {
    const store = useEgressRegionStore.getState();
    void store.refreshAntigravityRegions();
    void store.detectAccountProxyEgress();
    return useAccountStore.subscribe((current, previous) => {
      if (current.accounts !== previous.accounts && !sameProxyConfigs(
        accountProxyConfigs(current.accounts), accountProxyConfigs(previous.accounts),
      )) {
        void store.detectAccountProxyEgress();
      }
    });
  }, []);
}

import React, { useEffect } from 'react';
import { AccountsTopBar } from './AccountsTopBar';
import { AccountPoolDashboard } from './AccountPoolDashboard';
import { TierFilterChips } from './TierFilterChips';
import { dragRegionStyle, noDragStyle } from '../../../utils/windowControls';
import { SORT_MODE_DEFAULT_DIRECTION } from '../../../domain/quota/types';
import { useAccountStore } from '../../../stores/useAccountStore';
import { accountProxyConfigs, sameProxyConfigs, useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import type { useAccountsView, useScreenRelay, useAccountList, useAccountCommands } from '../hooks/useAccountsScreenModel';
import type { useAccountsDialogState } from '../hooks/useAccountsDialogState';

export interface AccountsToolbarSectionProps {
  view: ReturnType<typeof useAccountsView>;
  dialogs: ReturnType<typeof useAccountsDialogState>;
  relay: ReturnType<typeof useScreenRelay>;
  list: ReturnType<typeof useAccountList>;
  commands: ReturnType<typeof useAccountCommands>;
  exportAccountCount: number;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
}

function AccountsToolbarHeading({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div
      className="-mx-8 flex flex-wrap items-center justify-between gap-3 px-8 pt-5 app-region-drag cursor-default"
      data-app-region="drag"
      style={dragRegionStyle}
    >
      <div className="flex min-w-0 items-center gap-3">
        <h1
          className="shrink-0 text-2xl font-bold tracking-tight"
          style={{ color: 'var(--studio-text-accent, #075985)' }}
        >
          {title}
        </h1>
        <div className="min-w-0" data-app-region="no-drag" style={noDragStyle}>
          {children}
        </div>
      </div>
    </div>
  );
}

export const AccountsToolbarSection: React.FC<AccountsToolbarSectionProps> = ({
  view,
  dialogs,
  relay,
  list,
  commands,
  exportAccountCount,
  onCopyAllAccounts,
  onExportAccountsToFile,
}) => {
  const {
    s, isDark, tierFilter, setTierFilter, searchQuery, setSearchQuery, sortMode, setSortMode,
    setSortDirection, sortDirection, modelTab, isRefreshingAll, quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds, isPrivacyMode, togglePrivacyMode,
    isCompactMode, toggleCompactMode, selectedTag, setSelectedTag, accounts, quotas,
  } = view;
  const { globalEgress, isDetectingEgress } = useAccountsEgress();

  return (
    <div className="shrink-0 px-8 pb-1.5 space-y-3 z-20">
      <AccountsToolbarHeading title={s.navAccounts}>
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
        quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
        quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
        onOpenQuotaRefreshConfigDialog={() => dialogs.setShowQuotaRefreshModal(true)}
        isPrivacyMode={isPrivacyMode}
        onTogglePrivacyMode={togglePrivacyMode}
        isCompactMode={isCompactMode}
        onToggleCompactMode={toggleCompactMode}
        accounts={list.targetScopeAccounts}
        allAvailableTags={list.allAvailableTags}
        tagCounts={list.tagCounts}
        selectedTag={selectedTag}
        onSelectTag={setSelectedTag}
        onManageTags={() => dialogs.setShowManageTagsModal(true)}
        onOpenQuickLinks={() => dialogs.setShowQuickLinksModal(true)}
        onOpenWakeDialog={() => {
          dialogs.setWakeAccountId(null);
          dialogs.setShowWakeModal(true);
        }}
        isWakeRunning={relay.accountWakeProgress?.is_running ?? false}
        wakeFinishedCount={relay.accountWakeProgress?.finished_count ?? 0}
        wakeTotalCount={relay.accountWakeProgress?.total_count ?? 0}
        onOpenClaudeScreening={() => {
          dialogs.setClaudeScreeningAccountId(null);
          dialogs.setShowClaudeScreeningModal(true);
        }}
        isClaudeScreeningRunning={relay.claudeScreeningProgress?.is_running ?? false}
        claudeScreeningFinishedCount={relay.claudeScreeningProgress?.finished_count ?? 0}
        claudeScreeningTotalCount={relay.claudeScreeningProgress?.total_count ?? 0}
        exportAccountCount={exportAccountCount}
        onCopyAllAccounts={onCopyAllAccounts}
        onExportAccountsToFile={onExportAccountsToFile}
        onCleanInvalidAccounts={commands.handleCleanInvalidAccounts}
        isDark={isDark}
        poolRelayContent={
          <fieldset disabled={relay.relaySaving || dialogs.showRelayConfigModal} aria-busy={relay.relaySaving} className="m-0 min-w-0 border-0 p-0">
            <AccountPoolDashboard
              totalAccountCount={accounts.length}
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
              globalEgress={globalEgress}
              isDetectingGlobalEgress={isDetectingEgress}
              onRefreshEgress={() => void useEgressRegionStore.getState().refreshAllEgress()}
              accounts={list.targetScopeAccounts}
              quotas={quotas}
              isDark={isDark}
            />
          </fieldset>
        }
      />
    </div>
  );
};

function useVisibleEgressRefresh() {
  useEffect(() => {
    const refresh = () => {
      if (document.visibilityState === 'visible') {
        void useEgressRegionStore.getState().refreshAntigravityRegions();
      }
    };
    let lastProbeAt = Number.NEGATIVE_INFINITY;
    const refreshOnActivation = () => {
      if (document.visibilityState === 'hidden') {
        lastProbeAt = Number.NEGATIVE_INFINITY;
        return;
      }
      const now = performance.now();
      // 窗口恢复可能同时触发 focus 和 visibilitychange。
      if (now - lastProbeAt < 800) return;
      lastProbeAt = now;
      void useEgressRegionStore.getState().detectGlobalEgress();
      refresh();
    };
    refreshOnActivation();
    const interval = window.setInterval(refresh, 15 * 60_000);
    document.addEventListener('visibilitychange', refreshOnActivation);
    window.addEventListener('focus', refreshOnActivation);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', refreshOnActivation);
      window.removeEventListener('focus', refreshOnActivation);
    };
  }, []);
}

function useAccountsEgress() {
  const globalEgress = useEgressRegionStore((st) => st.globalEgress);
  const isDetectingGlobal = useEgressRegionStore((st) => st.isDetectingGlobal);
  const isDetectingAccounts = useEgressRegionStore((st) => st.isDetectingAccounts);
  useVisibleEgressRefresh();

  useEffect(() => {
    const store = useEgressRegionStore.getState();
    void store.detectAccountProxyEgress();
    return useAccountStore.subscribe((current, previous) => {
      if (current.accounts !== previous.accounts && !sameProxyConfigs(
        accountProxyConfigs(current.accounts), accountProxyConfigs(previous.accounts),
      )) {
        void store.detectAccountProxyEgress();
      }
    });
  }, []);

  return { globalEgress, isDetectingEgress: isDetectingGlobal || isDetectingAccounts };
}

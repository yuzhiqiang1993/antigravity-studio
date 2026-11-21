import React, { useEffect, useMemo, useRef } from 'react';
import { RefreshCw } from 'lucide-react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import { useAccountStore } from '../../stores/useAccountStore';
import { useModelStore } from '../../stores/useModelStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useAccountViewStore } from '../../stores/useAccountViewStore';
import { useTranslation } from '../../i18n';
import { AccountsTopBar } from './AccountsTopBar';
import { AccountPoolDashboard } from './AccountPoolDashboard';
import { AccountCardItem, EMPTY_SESSIONS, type AccountCardHandlers } from './AccountCardItem';
import { resolveAccountHostActivity } from './accountRelayBadges';
import {
  type AccountCardState,
  isAccountPoolMember,
  maskEmail,
  SORT_MODE_DEFAULT_DIRECTION,
} from '../../domain/quota/types';
import { TierFilterChips } from './TierFilterChips';
import { useAccountActions } from './useAccountActions';
import { useQuotaResetClock } from '../../hooks/useQuotaResetClock';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';
import { AccountsDialogsHost } from './dialogs/AccountsDialogsHost';
import { useAccountsDialogState } from './hooks/useAccountsDialogState';
import { useAccountSwitchAction } from './hooks/useAccountSwitchAction';
import { useAccountsRuntimeSync } from './hooks/useAccountsRuntimeSync';
import { useRelayConfigActions } from './hooks/useRelayConfigActions';
import { useAccountsListPipeline } from './hooks/useAccountsListPipeline';

const AccountExportDialog = React.lazy(() =>
  import('./dialogs/AccountExportDialog').then((m) => ({ default: m.AccountExportDialog }))
);
const AccountAPIDebugDialog = React.lazy(() =>
  import('./dialogs/AccountAPIDebugDialog').then((m) => ({ default: m.AccountAPIDebugDialog }))
);

const EMPTY_RELAY_BY_GROUP: NonNullable<AccountCardState['relayByGroup']> = {};
const EMPTY_PREFERRED_MODELS: string[] = [];

export interface AccountsScreenProps {
  accounts?: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot>;
  onRefresh?: () => void;
  isDark?: boolean;
  onNavigateToSession?: (sessionId: string) => void;
  openRelayConfigRequest?: {
    nonce: number;
    modelDispatchEnabled?: boolean;
    tab?: 'accounts' | 'pool';
    focusAccountId?: string | null;
  } | null;
  onConsumeOpenRelayConfigRequest?: () => void;
}

export const AccountsScreen: React.FC<AccountsScreenProps> = ({
  accounts: propAccounts,
  quotas: propQuotas,
  onRefresh = () => {},
  isDark = false,
  onNavigateToSession,
  openRelayConfigRequest,
  onConsumeOpenRelayConfigRequest,
}) => {
  const storeAccounts = useAccountStore((s) => s.accounts);
  const customTags = useAccountStore((s) => s.customTags);
  const suppressedHostSyncEmails = useAccountStore((s) => s.suppressedHostSyncEmails);
  const storeQuotas = useAccountStore((s) => s.quotas);
  const accounts = propAccounts ?? storeAccounts;
  const quotas = propQuotas ?? storeQuotas;
  const quotaRefreshFailures = useAccountStore((state) => state.quotaRefreshFailures);
  const availabilityNowSeconds = useQuotaResetClock(quotas);
  const { t, s, language } = useTranslation();
  const isDebugMode = useModelStore((state) => Boolean(state.config?.developer_mode));

  // 1. 页面级视图与筛选状态
  const modelTab = useAccountViewStore((s) => s.modelTab);
  const setModelTab = useAccountViewStore((s) => s.setModelTab);
  const searchQuery = useAccountViewStore((s) => s.searchQuery);
  const setSearchQuery = useAccountViewStore((s) => s.setSearchQuery);
  const selectedTag = useAccountViewStore((s) => s.selectedTag);
  const setSelectedTag = useAccountViewStore((s) => s.setSelectedTag);
  const tierFilter = useAccountViewStore((s) => s.tierFilter);
  const setTierFilter = useAccountViewStore((s) => s.setTierFilter);
  const sortMode = useAccountViewStore((s) => s.sortMode);
  const setSortMode = useAccountViewStore((s) => s.setSortMode);
  const sortDirection = useAccountViewStore((s) => s.sortDirection);
  const setSortDirection = useAccountViewStore((s) => s.setSortDirection);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isCompactMode = useAccountViewStore((state) => state.isCompactMode);
  const toggleCompactMode = useAccountViewStore((state) => state.toggleCompactMode);

  // 2. 刷新进度与自动刷新配置
  const refreshingAccountIds = useAccountStore((state) => state.refreshingAccountIds);
  const isRefreshingAll = useAccountStore((state) => state.isRefreshingAll);
  const quotaRefreshStates = useAccountStore((state) => state.quotaRefreshStates);
  const quotaAutoRefreshEnabled = useModelStore((state) => state.config?.quota_auto_refresh_enabled ?? true);
  const quotaActiveIntervalSeconds = useModelStore((state) => state.config?.quota_active_interval_seconds ?? 60);
  const quotaBackgroundIntervalSeconds = useModelStore((state) => state.config?.quota_background_interval_seconds ?? 1800);

  // 3. 弹窗状态收敛
  const {
    debugAccount,
    setDebugAccount,
    showAddModal,
    setShowAddModal,
    exportMode,
    setExportMode,
    showWakeModal,
    setShowWakeModal,
    wakeAccountId,
    setWakeAccountId,
    showSwitchModal,
    setShowSwitchModal,
    accountToSwitch,
    setAccountToSwitch,
    showAnomalyModal,
    setShowAnomalyModal,
    accountForAnomaly,
    setAccountForAnomaly,
    showTagsModal,
    setShowTagsModal,
    accountForTags,
    setAccountForTags,
    showManageTagsModal,
    setShowManageTagsModal,
    showProxyModal,
    setShowProxyModal,
    accountForProxy,
    setAccountForProxy,
    showQuotaRefreshModal,
    setShowQuotaRefreshModal,
    showRelayConfigModal,
    setShowRelayConfigModal,
    relayDialogDraft,
    setRelayDialogDraft,
    showClaudeScreeningModal,
    setShowClaudeScreeningModal,
    claudeScreeningAccountId,
    setClaudeScreeningAccountId,
    openModelDispatchDialog,
  } = useAccountsDialogState({
    isDebugMode,
    openRelayConfigRequest,
    onConsumeOpenRelayConfigRequest,
  });

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode, setDebugAccount]);

  // 4. 切号动作与宿主状态
  const {
    hosts,
    refreshSwitchHosts,
    switchingAccountId,
    setSwitchingAccountId,
    switchFeedbackByAccountId,
    beginSwitchFeedback,
    finishSwitchFeedback,
  } = useAccountSwitchAction(t('accountsSwitching'));

  // 5. 运行态同步（在途会话、宿主活跃邮箱、服务分配、筛查/唤醒进度）
  const {
    activeSessions,
    resolvedHostEmails,
    refreshHostActiveEmails,
    claudeScreeningProgress,
    accountWakeProgress,
    activeRelayAssignments,
    refreshServingState,
    unimportedHostEmail,
  } = useAccountsRuntimeSync({
    accounts,
    hosts,
    suppressedHostSyncEmails,
    quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds,
  });

  // 6. 账号池接力与模型分流操作
  const {
    configRevision,
    relayConfig,
    excludedAccountSet,
    preferredModelsByAccountId,
    relaySavePending,
    relaySaving,
    poolAccountCount,
    relayDisableReason,
    dashboardHostAccount,
    relayPreviewGroup,
    setRelayPreviewGroup,
    topRelayAccounts,
    saveRelayConfig,
    refreshRelayConfig,
    handleSelectStrategy,
    handleToggleModelDispatch,
    handleToggleRelayEnabled,
    handleUpdateCandidateMinPercent,
  } = useRelayConfigActions({
    accounts,
    quotas,
    modelTab,
    resolvedHostEmails,
    refreshServingState,
    setRelayDialogDraft,
    setShowRelayConfigModal,
    openModelDispatchDialog,
    t,
    language,
  });

  // 7. 账号列表筛选、分级、排序、活跃置顶与 FLIP 网格管线
  const {
    claudeCount,
    geminiCount,
    targetScopeAccounts,
    tierFilterOptions,
    handleSelectModelTab,
    allAvailableTags,
    tagCounts,
    targetFamily,
    accountActivity,
    relayByGroupByAccountId,
    visibleAccounts,
    setIsGridHovered,
    renderedAccounts,
    gridContainerRef,
    transitionRef,
  } = useAccountsListPipeline({
    accounts,
    quotas,
    customTags,
    modelTab,
    setModelTab,
    searchQuery,
    selectedTag,
    tierFilter,
    setTierFilter,
    sortMode,
    setSortMode,
    sortDirection,
    setSortDirection,
    isCompactMode,
    isPrivacyMode,
    availabilityNowSeconds,
    activeSessions,
    activeRelayAssignments,
    resolvedHostEmails,
    relayConfig,
    dashboardHostAccount,
    t,
  });

  // 8. 账号业务操作（刷新 / 删除 / 置顶 / 失效清理 / 导出 / 复制）
  const exportAccountCount = accounts.filter((account) => account.has_refresh_token === true).length;
  const {
    handleRefreshAllQuotas,
    handleRefreshSingleAccount,
    handleDeleteAccount,
    handleTogglePin,
    handleCleanInvalidAccounts,
    handleAccountExport,
    handleCopyToken,
    handleCopyEmail,
  } = useAccountActions({
    isPrivacyMode,
    exportMode,
    exportAccountCount,
    resolvedHostEmails,
    onRefresh,
  });

  const handlersRef = useRef<AccountCardHandlers>({} as AccountCardHandlers);
  handlersRef.current = {
    onSetActive: (acc) => {
      setAccountToSwitch(acc);
      setShowSwitchModal(true);
    },
    onRefresh: handleRefreshSingleAccount,
    onCopyToken: handleCopyToken,
    onDelete: handleDeleteAccount,
    onTogglePin: handleTogglePin,
    onCopyEmail: handleCopyEmail,
    onConfigureProxy: (acc) => {
      setAccountForProxy(acc);
      setShowProxyModal(true);
    },
    onConfigureModelDispatch: (acc) => openModelDispatchDialog(acc.id),
    onWake: (accountId) => {
      setWakeAccountId(accountId);
      setShowWakeModal(true);
    },
    onManageTags: (acc) => {
      setAccountForTags(acc);
      setShowTagsModal(true);
    },
    onScreenClaude: (accountId) => {
      setClaudeScreeningAccountId(accountId);
      setShowClaudeScreeningModal(true);
    },
    onNavigateToSession: (sessionId) => onNavigateToSession?.(sessionId),
    onDebugAPI: (acc) => setDebugAccount({ id: acc.id, email: acc.profile?.email || acc.id }),
    onOpenAnomaly: (acc) => {
      setAccountForAnomaly(acc);
      setShowAnomalyModal(true);
    },
  };

  const stableHandlers = useMemo<AccountCardHandlers>(() => ({
    onSetActive: (acc) => handlersRef.current.onSetActive(acc),
    onRefresh: (id) => handlersRef.current.onRefresh(id),
    onCopyToken: (acc) => handlersRef.current.onCopyToken(acc),
    onDelete: (acc) => handlersRef.current.onDelete(acc),
    onTogglePin: (id) => handlersRef.current.onTogglePin(id),
    onCopyEmail: (acc) => handlersRef.current.onCopyEmail(acc),
    onConfigureProxy: (acc) => handlersRef.current.onConfigureProxy(acc),
    onConfigureModelDispatch: (acc) => handlersRef.current.onConfigureModelDispatch(acc),
    onWake: (id) => handlersRef.current.onWake(id),
    onManageTags: (acc) => handlersRef.current.onManageTags(acc),
    onScreenClaude: (id) => handlersRef.current.onScreenClaude(id),
    onNavigateToSession: (sid) => handlersRef.current.onNavigateToSession(sid),
    onDebugAPI: (acc) => handlersRef.current.onDebugAPI(acc),
    onOpenAnomaly: (acc) => handlersRef.current.onOpenAnomaly(acc),
  }), []);
  const hasNavigateToSession = Boolean(onNavigateToSession);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 顶部吸顶区域（Header + 一体化 TopBar） */}
      <div className="shrink-0 px-8 pt-5 pb-2 space-y-3 z-20">
        <div
          className="flex flex-wrap items-center justify-between gap-3 app-region-drag cursor-default"
          data-app-region="drag"
          style={dragRegionStyle}
        >
          <div className="flex min-w-0 items-center gap-3">
            <h1
              className="shrink-0 text-2xl font-bold tracking-tight"
              style={{ color: 'var(--studio-text-accent, #075985)' }}
            >
              {s.navAccounts || '账号'}
            </h1>
            <div className="min-w-0" style={noDragStyle}>
              <TierFilterChips
                options={tierFilterOptions}
                value={tierFilter}
                onChange={setTierFilter}
              />
            </div>
          </div>
        </div>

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
          onAddAccountClick={() => setShowAddModal(true)}
          isRefreshingQuotas={isRefreshingAll}
          onRefreshAllQuotas={handleRefreshAllQuotas}
          quotaAutoRefreshEnabled={quotaAutoRefreshEnabled}
          quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
          quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          onOpenQuotaRefreshConfigDialog={() => setShowQuotaRefreshModal(true)}
          isPrivacyMode={isPrivacyMode}
          onTogglePrivacyMode={togglePrivacyMode}
          isCompactMode={isCompactMode}
          onToggleCompactMode={toggleCompactMode}
          accounts={targetScopeAccounts}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          selectedTag={selectedTag}
          onSelectTag={setSelectedTag}
          onManageTags={() => setShowManageTagsModal(true)}
          onOpenModelDispatch={() => {
            if (!relaySavePending.current) openModelDispatchDialog(null);
          }}
          onOpenWakeDialog={() => {
            setWakeAccountId(null);
            setShowWakeModal(true);
          }}
          isWakeRunning={accountWakeProgress?.is_running ?? false}
          wakeFinishedCount={accountWakeProgress?.finished_count ?? 0}
          wakeTotalCount={accountWakeProgress?.total_count ?? 0}
          onOpenClaudeScreening={() => {
            setClaudeScreeningAccountId(null);
            setShowClaudeScreeningModal(true);
          }}
          isClaudeScreeningRunning={claudeScreeningProgress?.is_running ?? false}
          claudeScreeningFinishedCount={claudeScreeningProgress?.finished_count ?? 0}
          claudeScreeningTotalCount={claudeScreeningProgress?.total_count ?? 0}
          exportAccountCount={exportAccountCount}
          onCopyAllAccounts={() => setExportMode('copy')}
          onExportAccountsToFile={() => setExportMode('file')}
          onCleanInvalidAccounts={handleCleanInvalidAccounts}
          isDark={isDark}
          poolRelayContent={
            <fieldset disabled={relaySaving || showRelayConfigModal} aria-busy={relaySaving} className="m-0 min-w-0 border-0 p-0">
              <AccountPoolDashboard
                totalAccountCount={accounts.length}
                poolAccountCount={poolAccountCount}
                relayDisableReason={relayDisableReason}
                relayConfig={relayConfig}
                onToggleEnabled={handleToggleRelayEnabled}
                onToggleModelDispatch={handleToggleModelDispatch}
                onSelectStrategy={handleSelectStrategy}
                onUpdateCandidateMinPercent={handleUpdateCandidateMinPercent}
                onOpenSettings={() => {
                  if (!relaySavePending.current) {
                    setRelayDialogDraft(null);
                    setShowRelayConfigModal(true);
                  }
                }}
                modelTab={modelTab}
                onSelectModelTab={handleSelectModelTab}
                geminiCount={geminiCount}
                claudeCount={claudeCount}
                accounts={targetScopeAccounts}
                quotas={quotas}
                isDark={isDark}
              />
            </fieldset>
          }
        />
      </div>

      {/* 独立内部滚动区域 */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0">
        <div ref={transitionRef} className="w-full min-h-full">
          {unimportedHostEmail && (
            <div
              className="mb-3 flex items-center gap-2 rounded-lg border px-3.5 py-2 text-xs font-medium"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 25%, transparent)',
                color: 'var(--studio-text-primary, #0F172A)',
              }}
            >
              <RefreshCw size={14} className="animate-spin shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />
              <span>{t('accountsHostUnimportedNotice', { email: unimportedHostEmail })}</span>
            </div>
          )}
          {visibleAccounts.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-20 text-[var(--studio-text-muted)]">
              <p className="text-sm">
                {tierFilter === 'ALL' ? '没有匹配的账号' : t('accountsTierFilteredEmpty')}
              </p>
              <button
                type="button"
                onClick={() => {
                  setSearchQuery('');
                  setSelectedTag(null);
                  setTierFilter('ALL');
                }}
                className="mt-3 text-xs text-[var(--studio-text-accent)] underline cursor-pointer"
              >
                {t('accountsTierClearFilters')}
              </button>
            </div>
          ) : (
            <div
              ref={gridContainerRef}
              onPointerEnter={() => setIsGridHovered(true)}
              onPointerLeave={() => setIsGridHovered(false)}
              className={
                isCompactMode
                  ? 'grid grid-cols-1 min-[540px]:grid-cols-2 min-[880px]:grid-cols-3 min-[1240px]:grid-cols-4 min-[1600px]:grid-cols-5 gap-3 pb-12'
                  : 'grid grid-cols-1 min-[640px]:grid-cols-2 min-[1000px]:grid-cols-3 min-[1480px]:grid-cols-4 gap-4 pb-12'
              }
            >
              {renderedAccounts.map((acc) => {
                const snap = quotas[acc.id] || null;
                const isSingleRefreshing = quotaRefreshStates[acc.id]?.isRefreshing ?? refreshingAccountIds.has(acc.id);
                const hostActivity = resolveAccountHostActivity(acc, resolvedHostEmails);
                const activity = accountActivity.get(acc.id);
                const isGeminiActive = activity?.gemini ?? false;
                const isArgonActive = activity?.argon ?? false;
                const isClaudeActive = activity?.claude ?? false;
                const isActivelyServing = modelTab === 'GEMINI' ? isGeminiActive || isArgonActive : isClaudeActive;
                const servingModelFamily =
                  modelTab === 'GEMINI' && isArgonActive && !isGeminiActive ? 'gemini-argon' : targetFamily;
                const isInPool = isAccountPoolMember(acc, snap ?? undefined, excludedAccountSet);
                const quotaRefreshFailed =
                  quotaRefreshFailures[acc.id] !== undefined &&
                  (!snap || snap.fetchedAt <= quotaRefreshFailures[acc.id]);

                return (
                  <AccountCardItem
                    key={acc.id}
                    acc={acc}
                    snap={snap}
                    isSingleRefreshing={isSingleRefreshing}
                    quotaRefreshState={quotaRefreshStates[acc.id]}
                    quotaRefreshFailed={quotaRefreshFailed}
                    availabilityNowSeconds={availabilityNowSeconds}
                    isPrivacyMode={isPrivacyMode}
                    isIdeActive={hostActivity.isIdeActive}
                    isAppCliActive={hostActivity.isAppCliActive}
                    isAppActive={hostActivity.isAppActive}
                    isSwitching={switchingAccountId === acc.id}
                    switchFeedback={switchFeedbackByAccountId[acc.id] ?? null}
                    relayByGroup={relayByGroupByAccountId.get(acc.id) ?? EMPTY_RELAY_BY_GROUP}
                    rawAccountSessions={activity?.sessions ?? EMPTY_SESSIONS}
                    isInPool={isInPool}
                    isActivelyServing={isActivelyServing}
                    servingModelFamily={servingModelFamily}
                    isGeminiActive={isGeminiActive}
                    isArgonActive={isArgonActive}
                    isClaudeActive={isClaudeActive}
                    preferredModels={preferredModelsByAccountId.get(acc.id) ?? EMPTY_PREFERRED_MODELS}
                    isDebugMode={isDebugMode}
                    modelTab={modelTab}
                    isDark={isDark}
                    isCompactMode={isCompactMode}
                    hasNavigateToSession={hasNavigateToSession}
                    handlers={stableHandlers}
                    s={s}
                  />
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* 全量 Dialog 挂载（Suspense 懒加载包装，按需挂载） */}
      <React.Suspense fallback={null}>
        {exportMode && (
          <AccountExportDialog
            mode={exportMode}
            accountCount={exportAccountCount}
            onConfirm={handleAccountExport}
            onDismiss={() => setExportMode(null)}
          />
        )}
        {isDebugMode && debugAccount && accounts.some((acc) => acc.id === debugAccount.id) && (
          <AccountAPIDebugDialog
            key={debugAccount.id}
            accountId={debugAccount.id}
            accountEmail={isPrivacyMode ? maskEmail(debugAccount.email) : debugAccount.email}
            onDismiss={() => setDebugAccount(null)}
          />
        )}
        <AccountsDialogsHost
          showAddModal={showAddModal}
          setShowAddModal={setShowAddModal}
          onRefresh={onRefresh}
          showSwitchModal={showSwitchModal}
          setShowSwitchModal={setShowSwitchModal}
          accountToSwitch={accountToSwitch}
          setAccountToSwitch={setAccountToSwitch}
          switchingAccountId={switchingAccountId}
          setSwitchingAccountId={setSwitchingAccountId}
          beginSwitchFeedback={beginSwitchFeedback}
          finishSwitchFeedback={finishSwitchFeedback}
          refreshSwitchHosts={refreshSwitchHosts}
          refreshHostActiveEmails={refreshHostActiveEmails}
          refreshServingState={refreshServingState}
          showAnomalyModal={showAnomalyModal}
          setShowAnomalyModal={setShowAnomalyModal}
          accountForAnomaly={accountForAnomaly}
          setAccountForAnomaly={setAccountForAnomaly}
          handleRefreshSingleAccount={handleRefreshSingleAccount}
          showTagsModal={showTagsModal}
          setShowTagsModal={setShowTagsModal}
          accountForTags={accountForTags}
          setAccountForTags={setAccountForTags}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          showManageTagsModal={showManageTagsModal}
          setShowManageTagsModal={setShowManageTagsModal}
          selectedTag={selectedTag}
          setSelectedTag={setSelectedTag}
          showProxyModal={showProxyModal}
          setShowProxyModal={setShowProxyModal}
          accountForProxy={accountForProxy}
          setAccountForProxy={setAccountForProxy}
          showWakeModal={showWakeModal}
          setShowWakeModal={setShowWakeModal}
          wakeAccountId={wakeAccountId}
          setWakeAccountId={setWakeAccountId}
          showRelayConfigModal={showRelayConfigModal}
          setShowRelayConfigModal={(open) => {
            setShowRelayConfigModal(open);
            if (!open) setRelayDialogDraft(null);
          }}
          relayDialogDraft={relayDialogDraft}
          relayConfig={relayConfig}
          configRevision={configRevision}
          refreshRelayConfig={refreshRelayConfig}
          topRelayAccounts={topRelayAccounts}
          relayPreviewGroup={relayPreviewGroup}
          setRelayPreviewGroup={setRelayPreviewGroup}
          resolvedHostEmails={resolvedHostEmails}
          onSave={saveRelayConfig}
          saveRelayConfig={saveRelayConfig}
          showQuotaRefreshModal={showQuotaRefreshModal}
          setShowQuotaRefreshModal={setShowQuotaRefreshModal}
          quotaAutoRefreshEnabled={quotaAutoRefreshEnabled}
          quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
          quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          showClaudeScreeningModal={showClaudeScreeningModal}
          setShowClaudeScreeningModal={setShowClaudeScreeningModal}
          claudeScreeningAccountId={claudeScreeningAccountId}
          setClaudeScreeningAccountId={setClaudeScreeningAccountId}
          targetScopeAccounts={targetScopeAccounts}
          accounts={accounts}
          isPrivacyMode={isPrivacyMode}
          isDark={isDark}
          quotas={quotas}
          hosts={hosts}
        />
      </React.Suspense>
    </div>
  );
};

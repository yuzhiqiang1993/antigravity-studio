import React from 'react';
import { RefreshCw } from 'lucide-react';
import { AccountCardItem, EMPTY_SESSIONS, type AccountCardHandlers } from './AccountCardItem';
import { resolveAccountHostActivity } from '../lib/accountRelayBadges';
import type { AccountInfo } from '../../../types';
import type { AccountCardState, AccountOperationFeedback } from '../../../domain/quota/types';
import type { AccountCardViewConfig } from '../../../domain/quota/cardViewConfig';
import { isSameProxyConfig } from '../../../stores/accountRecordEquality';
import { useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import type { useAccountsView, useScreenRelay, useAccountList } from '../hooks/useAccountsScreenModel';

const EMPTY_RELAY_BY_GROUP: NonNullable<AccountCardState['relayByGroup']> = {};

export interface AccountsGridSectionProps {
  hasNavigateToSession: boolean;
  view: ReturnType<typeof useAccountsView>;
  relay: ReturnType<typeof useScreenRelay>;
  list: ReturnType<typeof useAccountList>;
  switchingAccountId: string | null;
  switchFeedbackByAccountId: Record<string, AccountOperationFeedback>;
  stableHandlers: AccountCardHandlers;
}

function renderEmptyAccountsState(params: {
  tierFilter: ReturnType<typeof useAccountsView>['tierFilter'];
  setSearchQuery: ReturnType<typeof useAccountsView>['setSearchQuery'];
  setSelectedTag: ReturnType<typeof useAccountsView>['setSelectedTag'];
  setTierFilter: ReturnType<typeof useAccountsView>['setTierFilter'];
  t: ReturnType<typeof useAccountsView>['t'];
}) {
  const { tierFilter, setSearchQuery, setSelectedTag, setTierFilter, t } = params;
  return (
    <div className="flex flex-col items-center justify-center py-20 text-[var(--studio-text-muted)]">
      <p className="text-sm">
        {tierFilter === 'ALL'
          ? t('accountsNoMatchingAccounts')
          : tierFilter === 'POOL'
            ? t('accountsPoolFilteredEmpty')
            : t('accountsTierFilteredEmpty')}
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
  );
}

function resolveHiddenMatchNotice(params: {
  selectedTag: string | null;
  searchQuery: string;
  visibleAccounts: AccountInfo[];
  cardViewConfig: AccountCardViewConfig;
  t: ReturnType<typeof useAccountsView>['t'];
}): { text: string; actionLabel: string; patch: Partial<AccountCardViewConfig> } | null {
  const { selectedTag, searchQuery, visibleAccounts, cardViewConfig, t } = params;
  if (visibleAccounts.length === 0) return null;

  if (selectedTag && !cardViewConfig.showCustomTags) {
    return {
      text: t('accountsHiddenTagMatchHint', { tag: selectedTag, count: visibleAccounts.length }),
      actionLabel: t('accountsHiddenTagRevealAction'),
      patch: { showCustomTags: true },
    };
  }

  const q = searchQuery.trim().toLowerCase();
  if (!q) return null;

  const emailOrNameMatches = (acc: AccountInfo) => {
    const email = (acc.profile?.email || '').toLowerCase();
    const name = (acc.profile?.name || '').toLowerCase();
    return email.includes(q) || name.includes(q);
  };

  if (
    cardViewConfig.noteMode === 'hidden' &&
    visibleAccounts.some((acc) => !emailOrNameMatches(acc) && (acc.custom_note || '').toLowerCase().includes(q))
  ) {
    return {
      text: t('accountsHiddenNoteMatchHint'),
      actionLabel: t('accountsHiddenNoteRevealAction'),
      patch: { noteMode: 'filled' },
    };
  }

  if (
    !cardViewConfig.showCustomTags &&
    visibleAccounts.some(
      (acc) => !emailOrNameMatches(acc) && (acc.tags || []).some((tag) => tag.toLowerCase().includes(q)),
    )
  ) {
    return {
      text: t('accountsHiddenSearchTagMatchHint'),
      actionLabel: t('accountsHiddenTagRevealAction'),
      patch: { showCustomTags: true },
    };
  }

  return null;
}

function HiddenMatchBanner({
  notice,
  onReveal,
}: {
  notice: { text: string; actionLabel: string; patch: Partial<AccountCardViewConfig> };
  onReveal: (patch: Partial<AccountCardViewConfig>) => void;
}) {
  return (
    <div
      role="status"
      className="mb-3 flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2 text-xs"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary-container) 52%, var(--md-sys-color-surface))',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 28%, transparent)',
        color: 'var(--md-sys-color-on-primary-container)',
      }}
    >
      <span className="min-w-0 truncate font-medium">{notice.text}</span>
      <button
        type="button"
        onClick={() => onReveal(notice.patch)}
        className="h-6.5 shrink-0 cursor-pointer rounded-md border px-2.5 text-[11.5px] font-semibold transition-colors hover:brightness-95"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 42%, transparent)',
          color: 'var(--md-sys-color-on-primary-container)',
        }}
      >
        {notice.actionLabel}
      </button>
    </div>
  );
}

function renderAccountGridItem(
  acc: AccountInfo,
  ctx: {
    view: ReturnType<typeof useAccountsView>;
    relay: ReturnType<typeof useScreenRelay>;
    list: ReturnType<typeof useAccountList>;
    accountEgressById: ReturnType<typeof useEgressRegionStore.getState>['accountEgressById'];
    switchingAccountId: string | null;
    switchFeedbackByAccountId: Record<string, AccountOperationFeedback>;
    hasNavigateToSession: boolean;
    stableHandlers: AccountCardHandlers;
  },
) {
  const { view, relay, list, accountEgressById, switchingAccountId, switchFeedbackByAccountId, hasNavigateToSession, stableHandlers } = ctx;
  const {
    s, isDark, cardViewConfig, quotas, quotaRefreshStates, refreshingAccountIds,
    checkingAvailabilityAccountIds, modelTab, quotaRefreshFailures,
    availabilityNowSeconds, isPrivacyMode, isDebugMode,
  } = view;
  const snap = quotas[acc.id] || null;
  const isCheckingAvailability = checkingAvailabilityAccountIds.has(acc.id);
  const isSingleRefreshing =
    Boolean(quotaRefreshStates[acc.id]?.isRefreshing) ||
    refreshingAccountIds.has(acc.id) ||
    isCheckingAvailability;
  const hostActivity = resolveAccountHostActivity(acc, relay.resolvedHostEmails);
  const activity = list.accountActivity.get(acc.id);
  const isGeminiActive = activity?.gemini ?? false;
  const isClaudeActive = activity?.claude ?? false;
  const isActivelyServing = modelTab === 'GEMINI' ? isGeminiActive : isClaudeActive;
  const quotaRefreshFailed =
    quotaRefreshFailures[acc.id] !== undefined &&
    (!snap || snap.fetchedAt <= quotaRefreshFailures[acc.id]);
  const probe = accountEgressById[acc.id];
  const proxyEgress = probe && isSameProxyConfig(probe.config, acc.proxy_config) ? probe.result : null;

  return (
    <AccountCardItem
      key={acc.id}
      acc={acc}
      snap={snap}
      isSingleRefreshing={isSingleRefreshing}
      isCheckingAvailability={isCheckingAvailability}
      quotaRefreshState={quotaRefreshStates[acc.id]}
      quotaRefreshFailed={quotaRefreshFailed}
      availabilityNowSeconds={availabilityNowSeconds}
      isPrivacyMode={isPrivacyMode}
      isIdeActive={hostActivity.isIdeActive}
      isAppCliActive={hostActivity.isAppCliActive}
      isAppActive={hostActivity.isAppActive}
      isSwitching={switchingAccountId === acc.id}
      switchFeedback={switchFeedbackByAccountId[acc.id] ?? null}
      relayByGroup={list.relayByGroupByAccountId.get(acc.id) ?? EMPTY_RELAY_BY_GROUP}
      activeSessions={activity?.sessions ?? EMPTY_SESSIONS}
      isActivelyServing={isActivelyServing}
      servingModelFamily={list.targetFamily}
      isGeminiActive={isGeminiActive}
      isClaudeActive={isClaudeActive}
      isDebugMode={isDebugMode}
      modelTab={modelTab}
      isDark={isDark}
      cardViewConfig={cardViewConfig}
      proxyEgress={proxyEgress}
      hasNavigateToSession={hasNavigateToSession}
      handlers={stableHandlers}
      s={s}
    />
  );
}

export const AccountsGridSection: React.FC<AccountsGridSectionProps> = ({
  hasNavigateToSession,
  view,
  relay,
  list,
  switchingAccountId,
  switchFeedbackByAccountId,
  stableHandlers,
}) => {
  const {
    t, tierFilter, searchQuery, selectedTag, setSearchQuery, setSelectedTag, setTierFilter,
    cardViewConfig, updateCardViewConfig, isCompactMode,
  } = view;
  const { unimportedHostEmail } = relay;
  const { transitionRef, visibleAccounts, gridContainerRef, setIsGridHovered, renderedAccounts } = list;
  const accountEgressById = useEgressRegionStore((st) => st.accountEgressById);
  const hiddenNotice = resolveHiddenMatchNotice({
    selectedTag,
    searchQuery,
    visibleAccounts,
    cardViewConfig,
    t,
  });

  return (
    <div className="flex-1 overflow-y-auto px-8 pb-8 pt-3.5 min-h-0">
      <div ref={transitionRef} className="@container w-full min-h-full">
        {unimportedHostEmail && (
          <div
            className="mb-3 flex items-center gap-2 rounded-lg border px-3.5 py-2 text-xs font-medium"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 25%, transparent)',
              color: 'var(--studio-text-primary)',
            }}
          >
            <RefreshCw size={14} className="animate-spin shrink-0 text-[var(--md-sys-color-primary)]" />
            <span>{t('accountsHostUnimportedNotice', { email: unimportedHostEmail })}</span>
          </div>
        )}

        {hiddenNotice && <HiddenMatchBanner notice={hiddenNotice} onReveal={updateCardViewConfig} />}

        {visibleAccounts.length === 0 ? (
          renderEmptyAccountsState({ tierFilter, setSearchQuery, setSelectedTag, setTierFilter, t })
        ) : (
          <div
            ref={gridContainerRef}
            onPointerEnter={() => setIsGridHovered(true)}
            onPointerLeave={() => setIsGridHovered(false)}
            className={
              isCompactMode
                ? 'grid grid-cols-1 @[480px]:grid-cols-2 @[740px]:grid-cols-3 @[1000px]:grid-cols-4 @[1320px]:grid-cols-5 gap-3 pb-12'
                : 'grid grid-cols-1 @[560px]:grid-cols-2 @[860px]:grid-cols-3 @[1220px]:grid-cols-4 gap-4 pb-12'
            }
          >
            {renderedAccounts.map((acc) =>
              renderAccountGridItem(acc, {
                view,
                relay,
                list,
                accountEgressById,
                switchingAccountId,
                switchFeedbackByAccountId,
                hasNavigateToSession,
                stableHandlers,
              }),
            )}
          </div>
        )}
      </div>
    </div>
  );
};

import React from 'react';
import { RefreshCw } from 'lucide-react';
import { AccountCardItem, EMPTY_SESSIONS, type AccountCardHandlers } from './AccountCardItem';
import { resolveAccountHostActivity } from './accountRelayBadges';
import { type AccountCardState, type AccountOperationFeedback, isAccountPoolMember } from '../../domain/quota/types';
import type { useAccountsView, useScreenRelay, useAccountList } from './useAccountsScreenModel';

const EMPTY_RELAY_BY_GROUP: NonNullable<AccountCardState['relayByGroup']> = {};
const EMPTY_PREFERRED_MODELS: string[] = [];

export interface AccountsGridSectionProps {
  hasNavigateToSession: boolean;
  view: ReturnType<typeof useAccountsView>;
  relay: ReturnType<typeof useScreenRelay>;
  list: ReturnType<typeof useAccountList>;
  switchingAccountId: string | null;
  switchFeedbackByAccountId: Record<string, AccountOperationFeedback>;
  stableHandlers: AccountCardHandlers;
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
    t, s, isDark, tierFilter, setSearchQuery, setSelectedTag, setTierFilter, isCompactMode,
    quotas, quotaRefreshStates, refreshingAccountIds, modelTab, quotaRefreshFailures,
    availabilityNowSeconds, isPrivacyMode, isDebugMode,
  } = view;
  const { unimportedHostEmail, resolvedHostEmails, excludedAccountSet, preferredModelsByAccountId } = relay;
  const { transitionRef, visibleAccounts, gridContainerRef, setIsGridHovered, renderedAccounts, accountActivity, targetFamily, relayByGroupByAccountId } = list;

  return (
    <div className="flex-1 overflow-y-auto px-8 pb-8 pt-3.5 min-h-0">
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
              {tierFilter === 'ALL' ? t('accountsNoMatchingAccounts') : t('accountsTierFilteredEmpty')}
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
              const isSingleRefreshing = Boolean(quotaRefreshStates[acc.id]?.isRefreshing) || refreshingAccountIds.has(acc.id);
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
  );
};

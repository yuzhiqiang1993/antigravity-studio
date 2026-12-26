import React, { useMemo } from 'react';
import { useShallow } from 'zustand/react/shallow';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { didQuotaBoundaryCross } from '../../../domain/quota/quotaBuckets';
import { isSameProxyConfig } from '../../../stores/accountRecordEquality';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import type { I18nDictionary } from '../../../i18n';
import type { AccountCardViewConfig } from '../../../domain/quota/cardViewConfig';
import { AccountCard } from './AccountCard';
import type { AccountRuntimeSession } from '../../../domain/quota/accountActivity';
import {
  toUiModel,
  resolveAccountAnomaly,
  type AccountModelTab,
  type AccountCardActions,
  type AccountCardState,
  type AccountOperationFeedback,
  type UltraTierPreference,
} from '../../../domain/quota/types';

export const EMPTY_SESSIONS: AccountRuntimeSession[] = [];

export interface AccountCardHandlers {
  onSetActive: (acc: AccountInfo) => void;
  onRefresh: (accountId: string) => void;
  onCheckAvailability: (accountId: string) => void;
  onCopyToken: (acc: AccountInfo) => void;
  onDelete: (acc: AccountInfo) => void;
  onTogglePin: (accountId: string) => void;
  onConfigureProxy: (acc: AccountInfo) => void;
  onConfigureBrowser: (acc: AccountInfo) => void;
  onWake: (accountId: string) => void;
  onManageTags: (acc: AccountInfo) => void;
  onEditNote: (acc: AccountInfo, anchorEl?: HTMLElement | null) => void;
  onDeleteNote: (acc: AccountInfo) => void;
  onSelectUltraTier: (acc: AccountInfo, ultraTier: UltraTierPreference) => void;
  onScreenClaude: (accountId: string) => void;
  onNavigateToSession: (sessionId: string) => void;
  onDebugAPI: (acc: AccountInfo) => void;
  onOpenAnomaly: (acc: AccountInfo) => void;
  onOpenBankedResets: (acc: AccountInfo) => void;
  onOpenQuickLinks: (acc: AccountInfo) => void;
  onReauth: (acc: AccountInfo, openBrowser?: boolean) => void;
  onOpenExternalUrl: (url: string, accountId?: string) => void;
}

interface AccountCardItemProps {
  acc: AccountInfo;
  snap: AccountQuotaSnapshot | null;
  availabilityNowSeconds: number;
  isPrivacyMode: boolean;
  isIdeActive: boolean;
  isAppCliActive: boolean;
  isAppActive: boolean;
  isSwitching: boolean;
  switchFeedback: AccountOperationFeedback | null;
  relayByGroup: NonNullable<AccountCardState['relayByGroup']>;
  activeSessions: AccountRuntimeSession[];
  isActivelyServing: boolean;
  servingModelFamily: string;
  isGeminiActive: boolean;
  isClaudeActive: boolean;
  isDebugMode: boolean;
  modelTab: AccountModelTab;
  isDark: boolean;
  cardViewConfig: AccountCardViewConfig;
  hasNavigateToSession: boolean;
  handlers: AccountCardHandlers;
  s: I18nDictionary;
}

function useAccountCardState(props: AccountCardItemProps) {
  const {
    acc, snap, availabilityNowSeconds,
    isPrivacyMode, isIdeActive, isAppCliActive, isAppActive, isSwitching, switchFeedback,
    relayByGroup, activeSessions, isActivelyServing, servingModelFamily, isGeminiActive,
    isClaudeActive, isDebugMode, modelTab,
  } = props;
  // 单号刷新、筛查及出口探测不需要让整个网格重新构建卡片。
  const { isSingleRefreshing, isCheckingAvailability, quotaRefreshState, quotaRefreshFailed } =
    useAccountStore(useShallow((st) => {
      const isCheckingAvailability = st.checkingAvailabilityAccountIds.has(acc.id);
      const quotaRefreshState = st.quotaRefreshStates[acc.id];
      const failedAt = st.quotaRefreshFailures[acc.id];
      return {
        isSingleRefreshing: Boolean(quotaRefreshState?.isRefreshing) ||
          st.refreshingAccountIds.has(acc.id) || isCheckingAvailability,
        isCheckingAvailability,
        quotaRefreshState,
        quotaRefreshFailed: failedAt !== undefined && (!snap || snap.fetchedAt <= failedAt),
      };
    }));
  const proxyEgress = useEgressRegionStore((st) => {
    const probe = st.accountEgressById[acc.id];
    return probe && isSameProxyConfig(probe.config, acc.proxy_config) ? probe.result : null;
  });
  return useMemo<AccountCardState>(() => ({
    isRefreshing: isSingleRefreshing,
    isCheckingAvailability,
    quotaRefreshState,
    quotaRefreshFailed,
    availabilityNowSeconds,
    isPrivacyMode,
    isIdeActive,
    isAppCliActive,
    isAppActive,
    isSwitching,
    switchFeedback,
    relayByGroup,
    activeSessions,
    isActivelyServing,
    servingModelFamily,
    isGeminiActive,
    isClaudeActive,
    isPinned: acc.is_pinned,
    isDebugMode,
    proxyEgress,
    modelTab,
  }), [
    isSingleRefreshing, isCheckingAvailability, quotaRefreshState, quotaRefreshFailed, availabilityNowSeconds,
    isPrivacyMode, isIdeActive, isAppCliActive, isAppActive, isSwitching, switchFeedback,
    relayByGroup, activeSessions, isActivelyServing, servingModelFamily,
    isGeminiActive, isClaudeActive, acc.is_pinned,
    isDebugMode, proxyEgress, modelTab,
  ]);
}

export const AccountCardItem = React.memo<AccountCardItemProps>((props) => {
  const { acc, snap, isDark, cardViewConfig, hasNavigateToSession, isDebugMode, handlers, s } = props;
  const cardUiModel = useMemo(() => toUiModel(acc), [acc]);
  const anomaly = useMemo(
    () => resolveAccountAnomaly(cardUiModel, snap, s),
    [cardUiModel, snap, s]
  );
  const cardState = useAccountCardState(props);
  const cardActions = useAccountCardActions(handlers, acc, hasNavigateToSession, isDebugMode);
  const onOpenAnomaly = useMemo(() => () => handlers.onOpenAnomaly(acc), [acc, handlers]);

  return (
    <div
      data-flip-id={acc.id}
      className="flex w-full flex-col"
    >
      <AccountCard
        account={cardUiModel}
        quotaSnapshot={snap}
        state={cardState}
        actions={cardActions}
        anomaly={anomaly}
        onOpenAnomaly={onOpenAnomaly}
        isDark={isDark}
        viewConfig={cardViewConfig}
      />
    </div>
  );
}, areAccountCardItemPropsEqual);

function areAccountCardItemPropsEqual(prev: AccountCardItemProps, next: AccountCardItemProps): boolean {
  const keys = Object.keys(prev) as Array<keyof AccountCardItemProps>;
  for (const key of keys) {
    if (key === 'availabilityNowSeconds') continue;
    if (!Object.is(prev[key], next[key])) return false;
  }
  return !didQuotaBoundaryCross(next.snap, prev.availabilityNowSeconds, next.availabilityNowSeconds);
}


function useAccountCardActions(handlers: AccountCardHandlers, acc: AccountInfo, hasNavigateToSession: boolean, isDebugMode: boolean) {
  return useMemo<AccountCardActions>(() => ({
    onSetActive: () => handlers.onSetActive(acc),
    onRefresh: () => handlers.onRefresh(acc.id),
    onCheckAvailability: () => handlers.onCheckAvailability(acc.id),
    onCopyToken: () => handlers.onCopyToken(acc),
    onDelete: () => handlers.onDelete(acc),
    onTogglePin: () => handlers.onTogglePin(acc.id),
    onConfigureProxy: () => handlers.onConfigureProxy(acc),
    onConfigureBrowser: () => handlers.onConfigureBrowser(acc),
    onWake: () => handlers.onWake(acc.id),
    onManageTags: () => handlers.onManageTags(acc),
    onEditNote: (anchorEl) => handlers.onEditNote(acc, anchorEl),
    onDeleteNote: () => handlers.onDeleteNote(acc),
    onSelectUltraTier: (ultraTier) => handlers.onSelectUltraTier(acc, ultraTier),
    onScreenClaude: () => handlers.onScreenClaude(acc.id),
    onOpenBankedResets: () => handlers.onOpenBankedResets(acc),
    onOpenQuickLinks: () => handlers.onOpenQuickLinks(acc),
    onNavigateToSession: hasNavigateToSession ? handlers.onNavigateToSession : null,
    onDebugAPI: isDebugMode ? () => handlers.onDebugAPI(acc) : null,
    onReauth: (openBrowser) => handlers.onReauth(acc, openBrowser),
    onOpenExternalUrl: (url) => handlers.onOpenExternalUrl(url, acc.id),
  }), [acc, handlers, isDebugMode, hasNavigateToSession]);
}

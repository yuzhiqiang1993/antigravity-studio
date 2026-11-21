import React, { useMemo } from 'react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import type { QuotaRefreshState } from '../../types/ipc';
import type { I18nDictionary } from '../../i18n';
import { AccountCard } from './AccountCard';
import { runtimeSchedulingGroup } from '../../domain/quota/modelCapabilities';
import type { AccountRuntimeSession } from '../../domain/quota/accountActivity';
import {
  toUiModel,
  resolveAccountAnomaly,
  type AccountModelTab,
  type AccountCardActions,
  type AccountCardState,
  type AccountOperationFeedback,
} from '../../domain/quota/types';

export const EMPTY_SESSIONS: AccountRuntimeSession[] = [];

export interface AccountCardHandlers {
  onSetActive: (acc: AccountInfo) => void;
  onRefresh: (accountId: string) => void;
  onCopyToken: (acc: AccountInfo) => void;
  onDelete: (acc: AccountInfo) => void;
  onTogglePin: (accountId: string) => void;
  onCopyEmail: (acc: AccountInfo) => void;
  onConfigureProxy: (acc: AccountInfo) => void;
  onConfigureModelDispatch: (acc: AccountInfo) => void;
  onWake: (accountId: string) => void;
  onManageTags: (acc: AccountInfo) => void;
  onScreenClaude: (accountId: string) => void;
  onNavigateToSession: (sessionId: string) => void;
  onDebugAPI: (acc: AccountInfo) => void;
  onOpenAnomaly: (acc: AccountInfo) => void;
  onReauth: () => void;
  onOpenExternalUrl: (url: string) => void;
}

interface AccountCardItemProps {
  acc: AccountInfo;
  snap: AccountQuotaSnapshot | null;
  isSingleRefreshing: boolean;
  quotaRefreshState: QuotaRefreshState | undefined;
  quotaRefreshFailed: boolean;
  availabilityNowSeconds: number;
  isPrivacyMode: boolean;
  isIdeActive: boolean;
  isAppCliActive: boolean;
  isAppActive: boolean;
  isSwitching: boolean;
  switchFeedback: AccountOperationFeedback | null;
  relayByGroup: NonNullable<AccountCardState['relayByGroup']>;
  rawAccountSessions: AccountRuntimeSession[];
  isInPool: boolean;
  isActivelyServing: boolean;
  servingModelFamily: string;
  isGeminiActive: boolean;
  isArgonActive: boolean;
  isClaudeActive: boolean;
  preferredModels: string[];
  isDebugMode: boolean;
  modelTab: AccountModelTab;
  isDark: boolean;
  isCompactMode: boolean;
  hasNavigateToSession: boolean;
  handlers: AccountCardHandlers;
  s: I18nDictionary;
}

export const AccountCardItem = React.memo<AccountCardItemProps>(({
  acc,
  snap,
  isSingleRefreshing,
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
  rawAccountSessions,
  isInPool,
  isActivelyServing,
  servingModelFamily,
  isGeminiActive,
  isArgonActive,
  isClaudeActive,
  preferredModels,
  isDebugMode,
  modelTab,
  isDark,
  isCompactMode,
  hasNavigateToSession,
  handlers,
  s,
}) => {
  const cardUiModel = useMemo(() => toUiModel(acc), [acc]);
  const anomaly = useMemo(
    () => resolveAccountAnomaly(cardUiModel, snap, s),
    [cardUiModel, snap, s]
  );
  const accSessions = useMemo(() => {
    if (rawAccountSessions.length === 0) return EMPTY_SESSIONS;
    const filtered = rawAccountSessions.filter((session) =>
      modelTab === 'CLAUDE'
        ? runtimeSchedulingGroup(session) === 'claude'
        : runtimeSchedulingGroup(session) !== 'claude'
    );
    return filtered.length === 0 ? EMPTY_SESSIONS : filtered;
  }, [rawAccountSessions, modelTab]);

  const cardState = useMemo<AccountCardState>(() => ({
    isRefreshing: isSingleRefreshing,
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
    activeSessions: accSessions,
    isInPool,
    isActivelyServing,
    servingModelFamily,
    isGeminiActive,
    isArgonActive,
    isClaudeActive,
    isPinned: acc.is_pinned,
    preferredModels: preferredModels.length > 0 ? preferredModels : undefined,
    isDebugMode,
    modelTab,
  }), [
    isSingleRefreshing,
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
    accSessions,
    isInPool,
    isActivelyServing,
    servingModelFamily,
    isGeminiActive,
    isArgonActive,
    isClaudeActive,
    acc.is_pinned,
    preferredModels,
    isDebugMode,
    modelTab,
  ]);

  const cardActions = useAccountCardActions(handlers, acc, hasNavigateToSession, isDebugMode);

  const onOpenAnomaly = useMemo(
    () => () => handlers.onOpenAnomaly(acc),
    [acc, handlers]
  );

  return (
    <div data-flip-id={acc.id} className="flex w-full flex-col">
      <AccountCard
        account={cardUiModel}
        quotaSnapshot={snap}
        state={cardState}
        actions={cardActions}
        anomaly={anomaly}
        onOpenAnomaly={onOpenAnomaly}
        isDark={isDark}
        isCompact={isCompactMode}
      />
    </div>
  );
});


function useAccountCardActions(handlers: AccountCardHandlers, acc: AccountInfo, hasNavigateToSession: boolean, isDebugMode: boolean) {
  return useMemo<AccountCardActions>(() => ({
    onSetActive: () => handlers.onSetActive(acc),
    onRefresh: () => handlers.onRefresh(acc.id),
    onCopyToken: () => handlers.onCopyToken(acc),
    onDelete: () => handlers.onDelete(acc),
    onTogglePin: () => handlers.onTogglePin(acc.id),
    onCopyEmail: () => handlers.onCopyEmail(acc),
    onConfigureProxy: () => handlers.onConfigureProxy(acc),
    onConfigureModelDispatch: () => handlers.onConfigureModelDispatch(acc),
    onWake: () => handlers.onWake(acc.id),
    onManageTags: () => handlers.onManageTags(acc),
    onScreenClaude: () => handlers.onScreenClaude(acc.id),
    onNavigateToSession: hasNavigateToSession ? handlers.onNavigateToSession : null,
    onDebugAPI: isDebugMode ? () => handlers.onDebugAPI(acc) : null,
    onReauth: handlers.onReauth,
    onOpenExternalUrl: handlers.onOpenExternalUrl,
  }), [acc, handlers, isDebugMode, hasNavigateToSession]);
}

import React, { useMemo } from 'react';
import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../../types';
import type { QuotaRefreshState } from '../../../types/ipc';
import type { I18nDictionary } from '../../../i18n';
import { AccountCard } from './AccountCard';
import { runtimeSchedulingGroup } from '../../../domain/quota/modelCapabilities';
import type { AccountRuntimeSession } from '../../../domain/quota/accountActivity';
import {
  toUiModel,
  resolveAccountAnomaly,
  type AccountModelTab,
  type AccountCardActions,
  type AccountCardState,
  type AccountOperationFeedback,
} from '../../../domain/quota/types';

export const EMPTY_SESSIONS: AccountRuntimeSession[] = [];

export interface AccountCardHandlers {
  onSetActive: (acc: AccountInfo) => void;
  onRefresh: (accountId: string) => void;
  onCheckAvailability: (accountId: string) => void;
  onCopyToken: (acc: AccountInfo) => void;
  onDelete: (acc: AccountInfo) => void;
  onTogglePin: (accountId: string) => void;
  onCopyEmail: (acc: AccountInfo) => void;
  onConfigureProxy: (acc: AccountInfo) => void;
  onWake: (accountId: string) => void;
  onManageTags: (acc: AccountInfo) => void;
  onEditNote: (acc: AccountInfo, anchorEl?: HTMLElement | null) => void;
  onDeleteNote: (acc: AccountInfo) => void;
  onScreenClaude: (accountId: string) => void;
  onNavigateToSession: (sessionId: string) => void;
  onDebugAPI: (acc: AccountInfo) => void;
  onOpenAnomaly: (acc: AccountInfo) => void;
  onOpenBankedResets: (acc: AccountInfo) => void;
  onReauth: () => void;
  onOpenExternalUrl: (url: string) => void;
}

interface AccountCardItemProps {
  acc: AccountInfo;
  snap: AccountQuotaSnapshot | null;
  isSingleRefreshing: boolean;
  isCheckingAvailability: boolean;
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
  isClaudeActive: boolean;
  isDebugMode: boolean;
  searchQuery: string;
  isEditingNote: boolean;
  modelTab: AccountModelTab;
  isDark: boolean;
  isCompactMode: boolean;
  hasNavigateToSession: boolean;
  handlers: AccountCardHandlers;
  s: I18nDictionary;
}

function useAccountCardState(props: AccountCardItemProps, accSessions: AccountRuntimeSession[]) {
  const {
    acc, isSingleRefreshing, isCheckingAvailability, quotaRefreshState, quotaRefreshFailed, availabilityNowSeconds,
    isPrivacyMode, isIdeActive, isAppCliActive, isAppActive, isSwitching, switchFeedback,
    relayByGroup, isInPool, isActivelyServing, servingModelFamily, isGeminiActive,
    isClaudeActive, isDebugMode, searchQuery, isEditingNote, modelTab,
  } = props;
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
    activeSessions: accSessions,
    isInPool,
    isActivelyServing,
    servingModelFamily,
    isGeminiActive,
    isClaudeActive,
    isPinned: acc.is_pinned,
    isDebugMode,
    searchQuery,
    isEditingNote,
    modelTab,
  }), [
    isSingleRefreshing, isCheckingAvailability, quotaRefreshState, quotaRefreshFailed, availabilityNowSeconds,
    isPrivacyMode, isIdeActive, isAppCliActive, isAppActive, isSwitching, switchFeedback,
    relayByGroup, accSessions, isInPool, isActivelyServing, servingModelFamily,
    isGeminiActive, isClaudeActive, acc.is_pinned,
    isDebugMode, searchQuery, isEditingNote, modelTab,
  ]);
}

export const AccountCardItem = React.memo<AccountCardItemProps>((props) => {
  const { acc, snap, rawAccountSessions, modelTab, isDark, isCompactMode, hasNavigateToSession, isDebugMode, handlers, s } = props;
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

  const cardState = useAccountCardState(props, accSessions);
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
        isCompact={isCompactMode}
      />
    </div>
  );
}, areAccountCardItemPropsEqual);

function didQuotaBoundaryCross(
  snap: AccountQuotaSnapshot | null,
  prevNow: number,
  nextNow: number,
): boolean {
  if (!snap || prevNow === nextNow) return false;
  const low = Math.min(prevNow, nextNow);
  const high = Math.max(prevNow, nextNow);
  const crossed = (bucket: ModelQuotaInfo) => {
    const resetSec = Number.isFinite(bucket.resetTimeEpochSeconds)
      ? bucket.resetTimeEpochSeconds!
      : bucket.resetTimeIso
        ? Date.parse(bucket.resetTimeIso) / 1000
        : NaN;
    return Number.isFinite(resetSec) && resetSec > low && resetSec <= high;
  };
  if (snap.groups?.some((group) => group.buckets?.some(crossed))) return true;
  if (snap.models?.some(crossed)) return true;
  return false;
}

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
    onCopyEmail: () => handlers.onCopyEmail(acc),
    onConfigureProxy: () => handlers.onConfigureProxy(acc),
    onWake: () => handlers.onWake(acc.id),
    onManageTags: () => handlers.onManageTags(acc),
    onEditNote: (anchorEl) => handlers.onEditNote(acc, anchorEl),
    onDeleteNote: () => handlers.onDeleteNote(acc),
    onScreenClaude: () => handlers.onScreenClaude(acc.id),
    onOpenBankedResets: () => handlers.onOpenBankedResets(acc),
    onNavigateToSession: hasNavigateToSession ? handlers.onNavigateToSession : null,
    onDebugAPI: isDebugMode ? () => handlers.onDebugAPI(acc) : null,
    onReauth: handlers.onReauth,
    onOpenExternalUrl: handlers.onOpenExternalUrl,
  }), [acc, handlers, isDebugMode, hasNavigateToSession]);
}

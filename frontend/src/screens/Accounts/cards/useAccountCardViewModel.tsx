import { deriveCardAnomalyState } from '../../../domain/quota/accountAnomaly';
import React, { useMemo } from 'react';
import { Check, TriangleAlert, CircleAlert } from 'lucide-react';
import type { AccountQuotaSnapshot, ModelQuotaInfo } from '../../../types';
import type { AccountProxyConfig } from '../../../types/ipc';
import { RefreshIcon } from '../../../components/icons/StudioIcons';
import { type TranslationContext, useTranslation } from '../../../i18n';
import {
  type AccountAnomaly,
  type AccountCardActions,
  type AccountCardState,
  type AccountCardUiModel,
  type AccountOperationFeedback,
  effectiveClaudeActive,
  effectiveGeminiActive,
  formatAccountCardDate,
  isServingInCurrentTab,
  maskEmail,
  modelTabFamilyKey,
  normalizedDisplayGroups,
} from '../../../domain/quota/types';
import { representativeQuotaWindows } from '../../../domain/quota/quotaBuckets';
import { countAvailableBankedResets } from '../../../domain/quota/bankedResetUtils';
import {
  extractFeatureCapabilities,
  runtimeSchedulingGroup,
  type FeatureModelCapability,
  type SchedulingGroup,
} from '../../../domain/quota/modelCapabilities';
import { accountSessionStrategy, isWorkingAccountSession } from '../../../domain/quota/accountActivity';
import { calculateAccountDiagnosis, type AccountUrgencyDiagnosis } from '../../../domain/quota/displaySorter';
import { resolveAccountModelAvailability, type AccountModelAvailability } from '../../../domain/quota/accountModelAvailability';
import { resolveAccountTierBadge, type AccountTierBadgeMeta } from '../../../domain/quota/tierBadgeStyle';
import { useUsageStore } from '../../../stores/useUsageStore';
import { resolveDisplayCurrency } from '../../../domain/usage/usageWorkbench';
import {
  findAccountLiveWindow,
  formatAccountLiveTooltipLine,
  resolveReportCnyRate,
} from '../../../domain/usage/quotaValueLogic';
import {
  SessionBoundBadge,
  StrategyServingBadge,
  SuspendedBadge,
} from './AccountCardBadges';

export interface AccountCardViewModel {
  account: AccountCardUiModel;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  anomaly: AccountAnomaly | null;
  isDark: boolean;
  displayEmail: string;
  isAnyActive: boolean;
  isSwitching: boolean;
  isRefreshing: boolean;
  isRefreshingNow: boolean;
  hostTooltip: string;
  isServingNow: boolean;
  primaryColor: string;
  activeStatusLabel?: string;
  dotTooltip: string;
  isAuthFailed: boolean;
  isRestricted: boolean;
  isSuspended: boolean;
  isAnomaly: boolean;
  anomalyTone: 'error' | 'warning';
  showAnomalyPanel: boolean;
  tierBadge: AccountTierBadgeMeta | null;
  hasQuotaGroup: boolean;
  fiveHour: ModelQuotaInfo | null;
  weekly: ModelQuotaInfo | null;
  fiveHourLiveTip: string | null;
  weeklyLiveTip: string | null;
  availability: AccountModelAvailability;
  features: FeatureModelCapability[];
  diagnosis: AccountUrgencyDiagnosis | null;
  proxy: AccountProxyConfig | null | undefined;
  hasRuntimeBadges: boolean;
  currentRuntimeBadges: React.ReactNode;
  bankedResetSummary: { claimableCount: number; activeCount: number };
  operationFeedback: AccountOperationFeedback | null;
  switchFeedback: AccountOperationFeedback | null;
  refreshFeedback: AccountOperationFeedback | null;
  feedbackColor: string;
  feedbackIcon: (fb: AccountOperationFeedback | null) => React.ReactNode;
  timeStr: string;
  s: TranslationContext['s'];
  t: TranslationContext['t'];
}

function cardHostStatus(state: AccountCardState, t: TranslationContext['t']) {
  const isIdeActive = state.isIdeActive ?? false;
  const isAppCliActive = state.isAppCliActive ?? false;
  const isAppActive = state.isAppActive ?? false;
  const effectiveAppCliActive = isAppCliActive || isAppActive;
  const isAnyActive = isIdeActive || effectiveAppCliActive;

  const hostTooltip =
    isIdeActive && effectiveAppCliActive
      ? t('accountsHostTooltipCurrent')
      : isIdeActive
        ? t('accountsHostTooltipIde')
        : t('accountsHostTooltipAppCli');

  return { isAnyActive, hostTooltip };
}

function useCardLiveQuotaTips(
  accountId: string,
  currentFamily: SchedulingGroup,
  language: string,
  t: TranslationContext['t'],
) {
  const quotaValueReport = useUsageStore((st) => st.quotaValueReport);
  const displayCurrencyPref = useUsageStore((st) => st.displayCurrency);
  return useMemo(() => {
    const live = findAccountLiveWindow(quotaValueReport, accountId, currentFamily);
    if (!live) return { fiveHourLiveTip: null, weeklyLiveTip: null };
    const isEnglish = language === 'en-US';
    const currency = resolveDisplayCurrency(displayCurrencyPref, isEnglish);
    const cnyRate = resolveReportCnyRate(quotaValueReport);
    const labels = {
      observed: (tokens: string, cost: string) => t('accountsQuotaLiveObserved', { tokens, cost }),
      projectedSuffix: (cost: string) => t('accountsQuotaLiveProjectedSuffix', { cost }),
    };
    return {
      fiveHourLiveTip: formatAccountLiveTooltipLine(live.fiveHour, currency, cnyRate, isEnglish, labels),
      weeklyLiveTip: formatAccountLiveTooltipLine(live.weekly, currency, cnyRate, isEnglish, labels),
    };
  }, [quotaValueReport, accountId, currentFamily, language, displayCurrencyPref, t]);
}

export function useAccountCardViewModel(params: {
  account: AccountCardUiModel;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  state: AccountCardState;
  actions: AccountCardActions;
  anomaly: AccountAnomaly | null;
  isDark: boolean;
}): AccountCardViewModel {
  const { account, quotaSnapshot, state, actions, anomaly, isDark } = params;
  const { t, s, language } = useTranslation();

  const isPrivacyMode = state.isPrivacyMode ?? false;
  const { isAnyActive, hostTooltip } = cardHostStatus(state, t);
  const isSwitching = state.isSwitching ?? false;
  const isRefreshing = state.isRefreshing ?? false;

  const refreshFeedback: AccountOperationFeedback | null = state.refreshFeedback ?? null;
  const switchFeedback: AccountOperationFeedback | null = state.switchFeedback ?? null;

  const currentFamily = modelTabFamilyKey(state.modelTab);
  const isFamilyActive = currentFamily === 'gemini' ? effectiveGeminiActive(state) : effectiveClaudeActive(state);
  const isServingNow = isServingInCurrentTab(state);
  const activeStatusLabel = isFamilyActive
    ? t('accountsServingGroupTooltip', { group: currentFamily === 'gemini' ? 'Gemini' : 'Claude' })
    : undefined;
  const { primaryColor, groups, fiveHour, weekly, availability, features, diagnosis } =
    useCardQuotaPresentation(quotaSnapshot, account, state, currentFamily, isFamilyActive);
  const { fiveHourLiveTip, weeklyLiveTip } = useCardLiveQuotaTips(account.id, currentFamily, language, t);
  const currentRuntimeBadges = buildCardRuntimeBadges(state, isDark, actions, currentFamily, isFamilyActive);
  const bankedResetSummary = useMemo(() => countAvailableBankedResets(quotaSnapshot), [quotaSnapshot]);
  const tierBadge = useMemo(
    () => quotaSnapshot ? resolveAccountTierBadge(quotaSnapshot, null, isDark, account.ultraTier) : null,
    [quotaSnapshot, isDark, account.ultraTier],
  );
  const displayEmail = isPrivacyMode ? maskEmail(account.email) : account.email;
  const anomalyState = deriveCardAnomalyState(account, quotaSnapshot, anomaly, groups);
  const feedback = buildCardFeedback(switchFeedback, refreshFeedback, isRefreshing, quotaSnapshot, account);
  const servingTooltip = activeStatusLabel ?? t('accountsServingDotTooltip');
  const standbyTooltip = anomaly ? anomaly.badgeLabel || anomaly.title || '' : t('accountsStandbyDotTooltip');
  const dotTooltip = isAnyActive
    ? isServingNow ? `${hostTooltip} · ${servingTooltip}` : hostTooltip
    : isServingNow ? servingTooltip : standbyTooltip;

  return {
    account, quotaSnapshot, anomaly, isDark, displayEmail, isAnyActive, isSwitching, isRefreshing,
    hostTooltip, isServingNow, primaryColor, activeStatusLabel, dotTooltip, ...anomalyState,
    tierBadge, fiveHour, weekly, fiveHourLiveTip, weeklyLiveTip, availability, features, diagnosis,
    hasQuotaGroup: groups.some((group) => group.family?.toLowerCase() === currentFamily),
    proxy: account.proxyConfig, hasRuntimeBadges: Boolean(currentRuntimeBadges || anomaly != null),
    currentRuntimeBadges, bankedResetSummary, switchFeedback, refreshFeedback, ...feedback, s, t,
  };
}

function buildCardRuntimeBadges(
  state: AccountCardState,
  isDark: boolean,
  actions: AccountCardActions,
  group: SchedulingGroup,
  active: boolean,
) {
  const status = state.relayByGroup?.[group];
  const suspended = status?.suspendedBadgeLabel && status.suspendedTooltip
    ? <SuspendedBadge label={status.suspendedBadgeLabel} tooltip={status.suspendedTooltip} isDark={isDark} />
    : null;
  const strategies = active && status?.isServing ? status.servingStrategies ?? [] : [];
  let roundRobin = false;
  const sticky = new Map<string, string>();

  if (active) {
    for (const session of state.activeSessions ?? []) {
      if (!isWorkingAccountSession(session) || runtimeSchedulingGroup(session) !== group) continue;
      const strategy = accountSessionStrategy(session);
      if (strategy === 'ROUND_ROBIN') roundRobin = true;
      if (strategy === 'STICKY_SESSION') {
        const id = String(session.session_id || session.id || '');
        if (!sticky.has(id)) sticky.set(id, String(session.title || id));
      }
    }
  }

  if (!suspended && strategies.length === 0 && !roundRobin && sticky.size === 0) return null;
  return (
    <>
      {suspended}
      {strategies.includes('FAILOVER_RELAY') && <StrategyServingBadge kind="FAILOVER_RELAY" />}
      {strategies.includes('RESET_FIRST') && <StrategyServingBadge kind="RESET_FIRST" />}
      {roundRobin && <StrategyServingBadge kind="ROUND_ROBIN" />}
      {sticky.size > 0 && (
        <SessionBoundBadge
          boundSessions={Array.from(sticky)}
          isDark={isDark}
          onNavigateToSession={actions.onNavigateToSession}
        />
      )}
    </>
  );
}

function useCardQuotaPresentation(
  quotaSnapshot: AccountQuotaSnapshot | null | undefined,
  account: AccountCardUiModel,
  state: AccountCardState,
  currentFamily: SchedulingGroup,
  active: boolean,
) {
  const groups = useMemo(() => normalizedDisplayGroups(quotaSnapshot), [quotaSnapshot]);

  const result = resolveAccountModelAvailability(account, quotaSnapshot, currentFamily, active, state.availabilityNowSeconds);
  const availability: AccountModelAvailability = state.quotaRefreshFailed && result.state !== 'active' && result.state !== 'error'
    ? { state: 'unknown', reason: 'unknown' }
    : result;
  const allFeatures = useMemo(() => extractFeatureCapabilities(quotaSnapshot), [quotaSnapshot]);
  const features = useMemo(() => allFeatures.filter((f) => f.family === currentFamily), [allFeatures, currentFamily]);

  const { fiveHour, weekly } = useMemo(
    () => representativeQuotaWindows(groups, currentFamily),
    [groups, currentFamily],
  );

  const diagnosis = state.isDebugMode
    ? calculateAccountDiagnosis(state.quotaRefreshFailed ? null : quotaSnapshot, currentFamily, Math.floor(Date.now() / 1000))
    : null;

  const primaryColor = currentFamily === 'claude'
    ? 'var(--studio-model-claude)'
    : 'var(--studio-model-gemini)';
  return { primaryColor, groups, fiveHour, weekly, availability, features, diagnosis };
}

function buildCardFeedback(switchFeedback: AccountOperationFeedback | null, refreshFeedback: AccountOperationFeedback | null, isRefreshing: boolean, quotaSnapshot: AccountQuotaSnapshot | null | undefined, account: AccountCardUiModel) {
  const operationFeedback = [switchFeedback, refreshFeedback]
    .filter((f): f is AccountOperationFeedback => f != null)
    .sort((a, b) => b.id - a.id)[0] ?? null;

  const isRefreshingNow = isRefreshing || (refreshFeedback != null && refreshFeedback.kind == null);
  const lastUpdated = quotaSnapshot?.fetchedAt || account.lastUpdated;
  const timeStr = formatAccountCardDate(lastUpdated);

  const feedbackColor = (() => {
    switch (operationFeedback?.kind) {
      case 'SUCCESS':
        return 'var(--studio-text-success)';
      case 'WARNING':
        return 'var(--studio-text-warning)';
      case 'ERROR':
        return 'var(--studio-text-error)';
      default:
        return 'var(--md-sys-color-on-surface-variant)';
    }
  })();

  const feedbackIcon = (fb: AccountOperationFeedback | null): React.ReactNode => {
    if (!fb) return null;
    switch (fb.kind) {
      case 'SUCCESS':
        return <Check size={16} />;
      case 'WARNING':
        return <TriangleAlert size={16} />;
      case 'ERROR':
        return <CircleAlert size={16} />;
      default:
        return <RefreshIcon size={16} />;
    }
  };
  return { isRefreshingNow, operationFeedback, feedbackColor, feedbackIcon, timeStr };
}

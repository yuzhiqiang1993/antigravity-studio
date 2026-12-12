import React, { useMemo } from 'react';
import { Check, TriangleAlert, CircleAlert } from 'lucide-react';
import type { AccountQuotaSnapshot, ModelQuotaInfo, QuotaGroup } from '../../../types';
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
  effectiveProChannelTier,
  formatAccountCardDate,
  isServingInCurrentTab,
  isSnapshotCredentialExpired,
  maskEmail,
  modelTabFamilyKey,
  normalizedDisplayGroups,
  resolveAccountTier,
} from '../../../domain/quota/types';
import { familyQuotaBuckets, lowestQuota } from '../../../domain/quota/quotaBuckets';
import { countAvailableBankedResets } from '../../../domain/quota/bankedResetUtils';
import {
  accountCapabilities,
  extractFeatureCapabilities,
  runtimeSchedulingGroup,
  type FeatureModelCapability,
  type SchedulingGroup,
} from '../../../domain/quota/modelCapabilities';
import { accountSessionStrategy, isWorkingAccountSession } from '../../../domain/quota/accountActivity';
import { calculateAccountDiagnosis, type AccountUrgencyDiagnosis } from '../../../domain/quota/displaySorter';
import { resolveAccountModelAvailability, type AccountModelAvailability } from '../../../domain/quota/accountModelAvailability';
import { hasProAdvancedCohortBadge, resolveAccountTierStyle } from '../../../domain/quota/tierBadgeStyle';
import {
  SessionBoundBadge,
  StrategyServingBadge,
  SuspendedBadge,
  type BadgeStyle,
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
  tier: string | null;
  tierStyle: BadgeStyle | null;
  tierTooltip: string | null;
  tierLabelMap: Record<string, string>;
  hasQuotaGroup: boolean;
  fiveHour: ModelQuotaInfo | null;
  weekly: ModelQuotaInfo | null;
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

export function useAccountCardViewModel(params: {
  account: AccountCardUiModel;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  state: AccountCardState;
  actions: AccountCardActions;
  anomaly: AccountAnomaly | null;
  isDark: boolean;
}): AccountCardViewModel {
  const { account, quotaSnapshot, state, actions, anomaly, isDark } = params;
  const { t, s } = useTranslation();

  const isPrivacyMode = state.isPrivacyMode ?? false;
  const isIdeActive = state.isIdeActive ?? false;
  const isAppCliActive = state.isAppCliActive ?? false;
  const isAppActive = state.isAppActive ?? false;
  const isSwitching = state.isSwitching ?? false;
  const isRefreshing = state.isRefreshing ?? false;

  const refreshFeedback: AccountOperationFeedback | null = state.refreshFeedback ?? null;
  const switchFeedback: AccountOperationFeedback | null = state.switchFeedback ?? null;

  const effectiveAppCliActive = isAppCliActive || isAppActive;
  const isAnyActive = isIdeActive || effectiveAppCliActive;

  const hostTooltip =
    isIdeActive && effectiveAppCliActive
      ? t('accountsHostTooltipCurrent')
      : isIdeActive
        ? t('accountsHostTooltipIde')
        : t('accountsHostTooltipAppCli');

  const currentFamily = modelTabFamilyKey(state.modelTab);
  const isFamilyActive = currentFamily === 'gemini' ? effectiveGeminiActive(state) : effectiveClaudeActive(state);
  const isServingNow = isServingInCurrentTab(state);
  const activeStatusLabel = isFamilyActive
    ? t('accountsServingGroupTooltip', { group: currentFamily === 'gemini' ? 'Gemini' : 'Claude' })
    : undefined;
  const { capabilities, primaryColor, groups, fiveHour, weekly, availability, features, diagnosis } =
    useCardQuotaPresentation(quotaSnapshot, account, state, currentFamily, isFamilyActive);
  const currentRuntimeBadges = buildCardRuntimeBadges(state, isDark, actions, currentFamily, isFamilyActive);
  const bankedResetSummary = useMemo(() => countAvailableBankedResets(quotaSnapshot), [quotaSnapshot]);

  const tier = useMemo(() => resolveAccountTier(quotaSnapshot), [quotaSnapshot]);
  const proxy = account.proxyConfig;
  const hasRuntimeBadges = Boolean(currentRuntimeBadges || anomaly != null);
  const displayEmail = isPrivacyMode ? maskEmail(account.email) : account.email;

  const { isAuthFailed, isRestricted, isSuspended, isAnomaly, anomalyTone, showAnomalyPanel } = deriveCardAnomalyState(
    account,
    quotaSnapshot,
    anomaly,
    groups,
  );

  const { tierStyle, tierTooltip, tierLabelMap } = buildCardTierPresentation(quotaSnapshot, account, t, tier, isDark, capabilities);

  const { isRefreshingNow, operationFeedback, feedbackColor, feedbackIcon, timeStr } = buildCardFeedback(switchFeedback, refreshFeedback, isRefreshing, quotaSnapshot, account);

  const servingTooltip = activeStatusLabel ?? t('accountsServingDotTooltip');
  const standbyTooltip = anomaly ? anomaly.badgeLabel || anomaly.title || '' : t('accountsStandbyDotTooltip');
  const dotTooltip = isAnyActive
    ? isServingNow ? `${hostTooltip} · ${servingTooltip}` : hostTooltip
    : isServingNow ? servingTooltip : standbyTooltip;

  return {
    account,
    quotaSnapshot,
    anomaly,
    isDark,
    displayEmail,
    isAnyActive,
    isSwitching,
    isRefreshing,
    isRefreshingNow,
    hostTooltip,
    isServingNow,
    primaryColor,
    activeStatusLabel,
    dotTooltip,
    isAuthFailed,
    isRestricted,
    isSuspended,
    isAnomaly,
    anomalyTone,
    showAnomalyPanel,
    tier,
    tierStyle,
    tierTooltip,
    tierLabelMap,
    hasQuotaGroup: groups.some((group) => group.family?.toLowerCase() === currentFamily),
    fiveHour,
    weekly,
    availability,
    features,
    diagnosis,
    proxy,
    hasRuntimeBadges,
    currentRuntimeBadges,
    bankedResetSummary,
    operationFeedback,
    switchFeedback,
    refreshFeedback,
    feedbackColor,
    feedbackIcon,
    timeStr,
    s,
    t,
  };
}

function deriveCardAnomalyState(
  account: AccountCardUiModel,
  quotaSnapshot: AccountQuotaSnapshot | null | undefined,
  anomaly: AccountAnomaly | null,
  groups: QuotaGroup[],
) {
  const isRestricted = quotaSnapshot?.isForbidden === true;
  const isAnomaly = anomaly != null;
  const isAuthFailed =
    anomaly?.kind === 'expired' ||
    account.status === 'EXPIRED' ||
    (quotaSnapshot != null && isSnapshotCredentialExpired(quotaSnapshot));
  const isSuspended = anomaly?.kind === 'suspended';
  const anomalyTone: 'error' | 'warning' =
    anomaly?.kind === 'suspended' || anomaly?.kind === 'no_license' || anomaly?.kind === 'region'
      ? 'error'
      : 'warning';
  const isTerminalAnomaly =
    anomaly != null &&
    (anomaly.kind === 'suspended' ||
      anomaly.kind === 'expired' ||
      anomaly.kind === 'no_license' ||
      anomaly.kind === 'region');
  const showAnomalyPanel =
    anomaly != null && (isTerminalAnomaly || groups.length === 0);
  return { isAuthFailed, isRestricted, isSuspended, isAnomaly, anomalyTone, showAnomalyPanel };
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
      {strategies.includes('FAILOVER_RELAY') && <StrategyServingBadge kind="FAILOVER_RELAY" isDark={isDark} />}
      {strategies.includes('RESET_FIRST') && <StrategyServingBadge kind="RESET_FIRST" isDark={isDark} />}
      {roundRobin && <StrategyServingBadge kind="ROUND_ROBIN" isDark={isDark} />}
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
  const capabilities = useMemo(() => accountCapabilities(quotaSnapshot), [quotaSnapshot]);

  const result = resolveAccountModelAvailability(account, quotaSnapshot, currentFamily, active, state.availabilityNowSeconds);
  const availability: AccountModelAvailability = state.quotaRefreshFailed && result.state !== 'active' && result.state !== 'error'
    ? { state: 'unknown', reason: 'unknown' }
    : result;
  const allFeatures = useMemo(() => extractFeatureCapabilities(quotaSnapshot), [quotaSnapshot]);
  const features = useMemo(() => allFeatures.filter((f) => f.family === currentFamily), [allFeatures, currentFamily]);

  const fiveHour = lowestQuota(familyQuotaBuckets(groups, currentFamily, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, currentFamily, 'weekly'));

  const diagnosis = state.isDebugMode
    ? calculateAccountDiagnosis(state.quotaRefreshFailed ? null : quotaSnapshot, currentFamily, Math.floor(Date.now() / 1000))
    : null;

  const primaryColor = currentFamily === 'claude'
    ? 'var(--studio-model-claude)'
    : 'var(--studio-model-gemini)';
  return { capabilities, primaryColor, groups, fiveHour, weekly, availability, features, diagnosis };
}

function buildCardTierPresentation(
  quotaSnapshot: AccountQuotaSnapshot | null | undefined,
  account: AccountCardUiModel,
  t: TranslationContext['t'],
  tier: string | null,
  isDark: boolean,
  capabilities: ReturnType<typeof accountCapabilities>,
) {
  const channelTier = effectiveProChannelTier(quotaSnapshot) ?? account.proChannelTier;
  const tierLabelMap: Record<string, string> = {
    ULTRA: t('accountsTierUltra'),
    PRO: t('accountsTierPro'),
    ENTERPRISE: t('accountsTierEnterprise'),
    FREE: t('accountsTierFree'),
  };
  const liveCohortEnabled = tier === 'PRO' && capabilities.cohort === 'enabled';
  const proAdvancedBadge = tier === 'PRO' && hasProAdvancedCohortBadge(quotaSnapshot, capabilities);
  const tierStyle = tier == null
    ? null
    : resolveAccountTierStyle(tier, isDark, {
      cohortEnabled: proAdvancedBadge,
      proChannelTier: channelTier,
    });

  const tierTooltip = liveCohortEnabled
    ? t('accountsNewModelsHint')
    : proAdvancedBadge
      ? t('accountsNewModelsHistoricalHint')
      : tier === 'PRO' && channelTier === 'PROMO_GEMINI_ONLY'
        ? t('accountsTierProGeminiOnlyTooltip')
        : null;
  return { tierStyle, tierTooltip, tierLabelMap };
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
        return 'var(--studio-text-success, #064E3B)';
      case 'WARNING':
        return 'var(--studio-text-warning, #78350F)';
      case 'ERROR':
        return 'var(--studio-text-error, #7F1D1D)';
      default:
        return 'var(--md-sys-color-on-surface-variant, #475569)';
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

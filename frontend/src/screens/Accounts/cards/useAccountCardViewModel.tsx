import React, { useMemo } from 'react';
import { Check, TriangleAlert, CircleAlert } from 'lucide-react';
import type { AccountQuotaSnapshot, ModelQuotaInfo, QuotaGroup } from '../../../types';
import type { AccountProxyConfig } from '../../../types/ipc';
import { RefreshIcon } from '../../../components/icons/StudioIcons';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import {
  type AccountAnomaly,
  type AccountCardActions,
  type AccountCardState,
  type AccountCardUiModel,
  type AccountOperationFeedback,
  accountMarqueeBeamCount,
  effectiveArgonActive,
  effectiveClaudeActive,
  effectiveGeminiActive,
  effectiveProChannelTier,
  formatAccountCardDate,
  isProxyValid,
  isServingInCurrentTab,
  isSnapshotCredentialExpired,
  maskEmail,
  normalizedDisplayGroups,
  resolveAccountTier,
} from '../../../domain/quota/types';
import { argonQuotaDisplay } from '../../../domain/quota/argonQuota';
import { familyQuotaBuckets, lowestQuota } from '../../../domain/quota/quotaBuckets';
import {
  accountCapabilities,
  Capability,
  extractFeatureCapabilities,
  NewModelCohort,
  runtimeSchedulingGroup,
  type FeatureModelCapability,
  type SchedulingGroup,
} from '../../../domain/quota/modelCapabilities';
import { accountSessionStrategy, isWorkingAccountSession } from '../../../domain/quota/accountActivity';
import { calculateAccountDiagnosis, type AccountUrgencyDiagnosis } from '../displaySorter';
import { resolveAccountModelAvailability, type AccountModelAvailability } from '../accountModelAvailability';
import { hasProAdvancedCohortBadge, resolveAccountTierStyle } from '../tierBadge';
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
  beamCount: number;
  primaryColor: string;
  isGeminiServing: boolean;
  isArgonServing: boolean;
  isClaudeServing: boolean;
  effectiveArgonActive: boolean;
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
  groups: QuotaGroup[];
  fiveHour: ModelQuotaInfo | null | undefined;
  weekly: ModelQuotaInfo | null | undefined;
  argon: ReturnType<typeof argonQuotaDisplay>;
  argonWeekly: ModelQuotaInfo | null | undefined;
  geminiAvailability: AccountModelAvailability;
  argonAvailability: AccountModelAvailability;
  claudeAvailability: AccountModelAvailability;
  features: FeatureModelCapability[];
  standardGeminiFeatures: FeatureModelCapability[];
  advancedGeminiFeatures: FeatureModelCapability[];
  claudeFeatures: FeatureModelCapability[];
  diagnosis: AccountUrgencyDiagnosis | null;
  argonDiagnosis: AccountUrgencyDiagnosis | null;
  proxy: AccountProxyConfig | null | undefined;
  effectiveBoundCount: number;
  hasRuntimeBadges: boolean;
  currentRuntimeBadges: React.ReactNode;
  relayBadges: (group: SchedulingGroup, active: boolean) => React.ReactNode;
  operationFeedback: AccountOperationFeedback | null;
  switchFeedback: AccountOperationFeedback | null;
  refreshFeedback: AccountOperationFeedback | null;
  feedbackColor: string;
  feedbackIcon: (fb: AccountOperationFeedback | null) => React.ReactNode;
  timeStr: string;
  s: any;
  t: (key: any, params?: any) => string;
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

  const { currentRuntimeBadges, currentFamily, isServingNow, beamCount, effectiveBoundCount, relayBadges } = buildCardRuntimeBadges(state, isDark, actions);

  const tier = useMemo(() => resolveAccountTier(quotaSnapshot), [quotaSnapshot]);
  const proxy = account.proxyConfig;
  const hasRuntimeBadges = Boolean(currentRuntimeBadges || isProxyValid(proxy) || anomaly != null);
  const displayEmail = isPrivacyMode ? maskEmail(account.email) : account.email;

  const { capabilities, argonActive, primaryColor, groups, fiveHour, weekly, argon, argonWeekly, geminiAvailability, argonAvailability, claudeAvailability, diagnosis, argonDiagnosis } = useCardQuotaPresentation(quotaSnapshot, account, state, currentFamily);

  const { isAuthFailed, isRestricted, isSuspended, isAnomaly, anomalyTone, showAnomalyPanel } = deriveCardAnomalyState(
    account,
    quotaSnapshot,
    anomaly,
    groups,
    argonWeekly
  );

  const { tierStyle, tierTooltip, tierLabelMap, features, standardGeminiFeatures, advancedGeminiFeatures, claudeFeatures } = useCardTierPresentation(quotaSnapshot, account, t, tier, isDark, capabilities);

  const { isRefreshingNow, operationFeedback, feedbackColor, feedbackIcon, timeStr } = buildCardFeedback(switchFeedback, refreshFeedback, isRefreshing, quotaSnapshot, account);

  const { isGeminiServing, isArgonServing, isClaudeServing, dotTooltip } = describeCardActivity(state, argonActive, t, isAnyActive, isServingNow, hostTooltip, anomaly);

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
    beamCount,
    primaryColor,
    isGeminiServing,
    isArgonServing,
    isClaudeServing,
    effectiveArgonActive: argonActive,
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
    groups,
    fiveHour,
    weekly,
    argon,
    argonWeekly,
    geminiAvailability,
    argonAvailability,
    claudeAvailability,
    features,
    standardGeminiFeatures,
    advancedGeminiFeatures,
    claudeFeatures,
    diagnosis,
    argonDiagnosis,
    proxy,
    effectiveBoundCount,
    hasRuntimeBadges,
    currentRuntimeBadges,
    relayBadges,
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
  argonWeekly: ModelQuotaInfo | null | undefined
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
    anomaly != null && (isTerminalAnomaly || (groups.length === 0 && !argonWeekly));
  return { isAuthFailed, isRestricted, isSuspended, isAnomaly, anomalyTone, showAnomalyPanel };
}

function buildCardRuntimeBadges(state: AccountCardState, isDark: boolean, actions: AccountCardActions) {
  const isServingNow = isServingInCurrentTab(state);
  const beamCount = accountMarqueeBeamCount(state);
  const currentFamily = state.modelTab === 'GEMINI' ? 'gemini' : 'claude';
  const activeSessions = (state.activeSessions ?? []).filter(isWorkingAccountSession);
  const sessionLabels = (sessions: typeof activeSessions): [string, string][] => sessions.map((session) => [
    String(session.session_id || session.id || ''),
    String(session.title || session.session_id || session.id || ''),
  ]);
  const effectiveBoundCount = activeSessions.filter(
    (session) => accountSessionStrategy(session) === 'STICKY_SESSION'
  ).length;

  const relayBadges = (group: SchedulingGroup, active: boolean) => {
    const status = state.relayByGroup?.[group];
    const sessions = activeSessions.filter((session) => runtimeSchedulingGroup(session) === group);
    const servingStrategies = active && status?.isServing ? status.servingStrategies ?? [] : [];
    const roundRobin = active && sessions.some((session) => accountSessionStrategy(session) === 'ROUND_ROBIN');
    const stickySessions = active
      ? sessionLabels(sessions.filter((session) => accountSessionStrategy(session) === 'STICKY_SESSION'))
      : [];
    const suspended = status?.suspendedBadgeLabel && status.suspendedTooltip;
    if (!suspended && servingStrategies.length === 0 && !roundRobin && stickySessions.length === 0) {
      return null;
    }
    return (
      <>
        {status?.suspendedBadgeLabel && status.suspendedTooltip && (
          <SuspendedBadge label={status.suspendedBadgeLabel} tooltip={status.suspendedTooltip} isDark={isDark} />
        )}
        {servingStrategies.includes('FAILOVER_RELAY') && (
          <StrategyServingBadge kind="FAILOVER_RELAY" isDark={isDark} />
        )}
        {servingStrategies.includes('RESET_FIRST') && (
          <StrategyServingBadge kind="RESET_FIRST" isDark={isDark} />
        )}
        {servingStrategies.includes('MODEL_DISPATCH') && (
          <StrategyServingBadge kind="MODEL_DISPATCH" isDark={isDark} />
        )}
        {roundRobin && <StrategyServingBadge kind="ROUND_ROBIN" isDark={isDark} />}
        {stickySessions.length > 0 && (
          <SessionBoundBadge
            boundSessions={stickySessions}
            boundSessionCount={stickySessions.length}
            isDark={isDark}
            onNavigateToSession={actions.onNavigateToSession} />
        )}
      </>
    );
  };

  const currentRuntimeBadges = relayBadges(
    currentFamily,
    currentFamily === 'gemini' ? effectiveGeminiActive(state) : effectiveClaudeActive(state)
  );
  return { currentRuntimeBadges, currentFamily, isServingNow, beamCount, effectiveBoundCount, relayBadges };
}

function useCardQuotaPresentation(quotaSnapshot: AccountQuotaSnapshot | null | undefined, account: AccountCardUiModel, state: AccountCardState, currentFamily: string) {
  const groups = useMemo(() => normalizedDisplayGroups(quotaSnapshot), [quotaSnapshot]);
  const argon = useMemo(() => argonQuotaDisplay(quotaSnapshot), [quotaSnapshot]);
  const capabilities = accountCapabilities(quotaSnapshot);

  const resolveAvail = (group: SchedulingGroup, active: boolean): AccountModelAvailability => {
    const result = resolveAccountModelAvailability(account, quotaSnapshot, group, active, state.availabilityNowSeconds);
    return state.quotaRefreshFailed && result.state !== 'active' && result.state !== 'error'
      ? { state: 'unknown', reason: 'unknown' }
      : result;
  };
  const argonActive = effectiveArgonActive(state);
  const geminiAvailability = resolveAvail('gemini', effectiveGeminiActive(state));
  const argonAvailability = resolveAvail('gemini-argon', argonActive);
  const claudeAvailability = resolveAvail('claude', effectiveClaudeActive(state));

  const argonWeekly = argon?.weekly ??
    (argon?.state === 'shared' ? lowestQuota(familyQuotaBuckets(groups, 'gemini', 'weekly')) : undefined);
  const fiveHour = lowestQuota(familyQuotaBuckets(groups, currentFamily, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, currentFamily, 'weekly'));

  const scoreSnapshot = state.quotaRefreshFailed ? null : quotaSnapshot;
  const scoreNowSeconds = Math.floor(Date.now() / 1000);
  const diagnosis = state.isDebugMode
    ? calculateAccountDiagnosis(scoreSnapshot, state.modelTab === 'CLAUDE' ? 'claude' : 'gemini', scoreNowSeconds)
    : null;
  const argonDiagnosis = state.isDebugMode && state.modelTab === 'GEMINI'
    ? calculateAccountDiagnosis(scoreSnapshot, 'gemini-argon', scoreNowSeconds)
    : null;

  const primaryColor = state.modelTab === 'CLAUDE'
    ? 'var(--studio-model-claude)'
    : argonActive && !effectiveGeminiActive(state)
      ? 'var(--studio-model-argon)'
      : 'var(--studio-model-gemini)';
  return { capabilities, argonActive, primaryColor, groups, fiveHour, weekly, argon, argonWeekly, geminiAvailability, argonAvailability, claudeAvailability, diagnosis, argonDiagnosis };
}

function useCardTierPresentation(quotaSnapshot: AccountQuotaSnapshot | null | undefined, account: AccountCardUiModel, t: (key: I18nKey, params?: TranslationParams) => string, tier: string | null, isDark: boolean, capabilities: { argon: Capability; opus55: Capability; cohort: NewModelCohort; }) {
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

  const features = useMemo(() => extractFeatureCapabilities(quotaSnapshot), [quotaSnapshot]);
  const standardGeminiFeatures = useMemo(
    () => features.filter((f) => f.family === 'gemini' && f.quotaPool === 'standard'),
    [features]
  );
  const advancedGeminiFeatures = useMemo(
    () => features.filter((f) => f.family === 'gemini' && f.quotaPool === 'advanced'),
    [features]
  );
  const claudeFeatures = useMemo(() => features.filter((f) => f.family === 'claude'), [features]);

  const tierTooltip = liveCohortEnabled
    ? t('accountsNewModelsHint')
    : proAdvancedBadge
      ? t('accountsNewModelsHistoricalHint')
      : tier === 'PRO' && channelTier === 'PROMO_GEMINI_ONLY'
        ? t('accountsTierProGeminiOnlyTooltip')
        : null;
  return { tierStyle, tierTooltip, tierLabelMap, features, standardGeminiFeatures, advancedGeminiFeatures, claudeFeatures };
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

function describeCardActivity(state: AccountCardState, argonActive: boolean, t: (key: I18nKey, params?: TranslationParams) => string, isAnyActive: boolean, isServingNow: boolean, hostTooltip: string, anomaly: AccountAnomaly | null) {
  const isGeminiServing = state.modelTab === 'GEMINI' && effectiveGeminiActive(state);
  const isArgonServing = state.modelTab === 'GEMINI' && argonActive;
  const isClaudeServing = state.modelTab === 'CLAUDE' && effectiveClaudeActive(state);
  const activeServingGroups: string[] = [];
  if (isGeminiServing) activeServingGroups.push('Gemini');
  if (isArgonServing) activeServingGroups.push(t('accountsPoolArgonWeeklyLabel'));
  if (isClaudeServing) activeServingGroups.push('Claude');
  const servingTooltip = activeServingGroups.length > 0
    ? t('accountsServingGroupTooltip', { group: activeServingGroups.join(' · ') })
    : t('accountsServingDotTooltip');

  const dotTooltip = isAnyActive
    ? isServingNow
      ? `${hostTooltip} · ${servingTooltip}`
      : hostTooltip
    : isServingNow
      ? servingTooltip
      : anomaly != null
        ? anomaly.badgeLabel || anomaly.title || ''
        : t('accountsStandbyDotTooltip');
  return { isGeminiServing, isArgonServing, isClaudeServing, dotTooltip };
}

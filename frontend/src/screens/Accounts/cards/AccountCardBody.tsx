import React from 'react';
import { Ban, LogIn, ShieldAlert, CircleAlert, ExternalLink, TriangleAlert } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { CopyLinkButton } from '../../../components/browser/ExternalLinkActions';
import { assessAccountTargetLoginState, browserLoginWarning, resolveEffectiveTarget } from '../../../domain/browser/targetDisplay';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { notify } from '../../../stores/useNotificationStore';
import { RefreshIcon } from '../../../components/icons/StudioIcons';
import {
  inferUltraTierFromSnapshot,
  type AccountAnomaly,
  type AccountCardActions,
  type AccountCardState,
} from '../../../domain/quota/types';
import type { AccountCardViewConfig } from '../../../domain/quota/cardViewConfig';
import { AccountAnomalyBadge, ModelStatusDot } from './AccountCardBadges';
import { AccountEmailCopyButton } from './AccountCardActionButtons';
import { AccountTierBadge } from '../../../components/shared/AccountTierBadge';
import { RingQuotaMatrixBlock } from './AccountQuotaViews';
import type { AccountCardViewModel } from './useAccountCardViewModel';

interface AccountCardBodyProps {
  vm: AccountCardViewModel;
  state: AccountCardState;
  actions: AccountCardActions;
  viewConfig: AccountCardViewConfig;
  onOpenAnomaly?: () => void;
}

export const AccountCardBody: React.FC<AccountCardBodyProps> = (props) => {
  const { state, viewConfig, vm } = props;
  const showDiagnostics = Boolean(state.isDebugMode && viewConfig.showDiagnostics);

  return (
    <>
      {renderCardIdentity(props)}
      {vm.showAnomalyPanel ? (
        viewConfig.density === 'compact'
          ? renderCompactAnomalyPanel(props)
          : renderFullAnomalyPanel(props)
      ) : (
        <>
          {renderFamilyQuota(props)}
          {viewConfig.showCustomTags && renderCustomTagsRow(vm.account.tags, viewConfig.density === 'compact')}
          {showDiagnostics && renderQuotaDiagnostics(props)}
        </>
      )}
    </>
  );
};

function renderInlineStatusDot({ vm, state, actions }: AccountCardBodyProps) {
  const { showAnomalyPanel, anomalyTone, availability, isDark, t } = vm;
  if (showAnomalyPanel) {
    const color = anomalyTone === 'error' ? 'var(--studio-status-error)' : 'var(--studio-badge-warning-dot)';
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-4 w-4 shrink-0 items-center justify-center"
      >
        <span className="absolute h-3 w-3 rounded-full" style={{ backgroundColor: color, opacity: isDark ? 0.25 : 0.16 }} />
        <span className="relative h-1.5 w-1.5 rounded-full" style={{ backgroundColor: color }} />
      </span>
    );
  }

  const familyLabel = state.modelTab === 'GEMINI' ? 'Gemini' : 'Claude';
  const canScreen = state.modelTab === 'CLAUDE' && Boolean(actions.onScreenClaude);
  return (
    <button
      type="button"
      onClick={(e) => {
        if (canScreen) {
          e.stopPropagation();
          actions.onScreenClaude?.();
        }
      }}
      className={`inline-flex shrink-0 items-center ${
        canScreen ? 'cursor-pointer transition-transform hover:scale-105 active:scale-95' : 'cursor-default'
      }`}
      title={canScreen ? t('claudeScreeningTitle') : undefined}
    >
      <ModelStatusDot availability={availability} modelFamily={familyLabel} isDark={isDark} />
    </button>
  );
}

function renderCardIdentity(props: AccountCardBodyProps) {
  const { actions, vm, viewConfig, onOpenAnomaly } = props;
  const { t, displayEmail, isAnyActive, hostTooltip, isAuthFailed, tierBadge, showAnomalyPanel, anomaly, isDark } = vm;
  const isCompact = viewConfig.density === 'compact';
  const showTier = viewConfig.showTierBadge && !isAuthFailed && tierBadge != null;
  const showFallbackAnomaly = !viewConfig.showRuntimeRow && !showAnomalyPanel && anomaly != null;
  const inferredUltraTier = tierBadge?.tier === 'ULTRA' ? inferUltraTierFromSnapshot(vm.quotaSnapshot) : null;

  return (
    <div className="flex h-6 w-full items-center justify-between gap-1.5">
      <div className="flex min-w-0 flex-1 items-center gap-1">
        {!viewConfig.showRuntimeRow && renderInlineStatusDot(props)}
        <AccountEmailCopyButton
          displayEmail={displayEmail}
          copyValue={vm.account.email || vm.account.id}
          compact={isCompact}
        />
      </div>

      {(isAnyActive || showFallbackAnomaly || showTier) && (
        <div className="flex shrink-0 items-center gap-1">
          {isAnyActive && (
            <StudioTooltip text={hostTooltip} position="below">
              <span
                className="inline-flex h-5 shrink-0 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide whitespace-nowrap select-none"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--studio-status-success-container) 85%, transparent)',
                  color: 'var(--studio-status-on-success-container)',
                  borderColor: 'color-mix(in srgb, var(--studio-status-success) 30%, transparent)',
                }}
              >
                {t(isCompact ? 'accountsHostBadgeCurrentShort' : 'accountsHostBadgeCurrent')}
              </span>
            </StudioTooltip>
          )}
          {showFallbackAnomaly && (
            <AccountAnomalyBadge anomaly={anomaly} isDark={isDark} onClick={onOpenAnomaly || (() => {})} />
          )}
          {showTier && (
            <AccountTierBadge
              badge={tierBadge}
              s={vm.s}
              compact={isCompact}
              inferredUltraTier={inferredUltraTier}
              onSelectUltraTier={actions.onSelectUltraTier}
            />
          )}
        </div>
      )}
    </div>
  );
}

function resolveAnomalyAction(
  props: AccountCardBodyProps,
): { label: string; icon: React.ReactNode; onClick: () => void; disabled?: boolean; url?: string } | null {
  const { actions, onOpenAnomaly, vm } = props;
  const { anomaly, isRefreshingNow, t } = vm;
  if (!anomaly) return null;

  const openTargetUrl = () => {
    const target = anomaly.verificationUrl?.trim();
    if (target && actions.onOpenExternalUrl) {
      const { snapshot } = useBrowserProfileStore.getState();
      const { id, email } = vm.account;
      const login = assessAccountTargetLoginState(snapshot, resolveEffectiveTarget(snapshot, id), email, Boolean(snapshot?.account_bindings[id]));
      const warning = browserLoginWarning(login, email, Boolean(props.state.isPrivacyMode), t);
      if (warning) notify.warning(warning);
      actions.onOpenExternalUrl(target);
      return;
    }
    onOpenAnomaly?.();
  };

  if (anomaly.kind === 'suspended' || anomaly.kind === 'region') {
    return {
      label: t(anomaly.kind === 'suspended' ? 'accountsAnomalyAppealAction' : 'accountsAnomalyChangeRegionAction'),
      icon: <ExternalLink size={12} />,
      onClick: openTargetUrl,
      url: anomaly.verificationUrl?.trim(),
    };
  }
  if (anomaly.kind === 'expired') {
    return {
      label: t('accountsAnomalyReauthAction'),
      icon: <LogIn size={12} />,
      onClick: () => (actions.onReauth ? actions.onReauth() : onOpenAnomaly?.()),
    };
  }
  if (anomaly.kind === 'verification' || anomaly.kind === 'error') {
    return {
      label: t(anomaly.kind === 'verification' ? 'accountsAnomalyRefreshAccount' : 'accountsAnomalyRetrySync'),
      icon: <RefreshIcon size={12} className={isRefreshingNow ? 'animate-spin' : undefined} />,
      onClick: () => {
        if (!isRefreshingNow) actions.onRefresh();
      },
      disabled: isRefreshingNow,
    };
  }
  return null;
}

function anomalyStatusIcon(anomaly: AccountAnomaly, tone: 'error' | 'warning', size: number) {
  if (anomaly.kind === 'suspended') return <Ban size={size} className="shrink-0" />;
  if (anomaly.kind === 'expired') return <LogIn size={size} className="shrink-0" />;
  if (anomaly.kind === 'verification') return <ShieldAlert size={size} className="shrink-0" />;
  if (tone === 'error') return <CircleAlert size={size} className="shrink-0" />;
  return <TriangleAlert size={size} className="shrink-0" />;
}

function anomalyColors(tone: 'error' | 'warning', isDark: boolean) {
  const isError = tone === 'error';
  return {
    accent: isError ? 'var(--studio-status-error)' : 'var(--studio-status-warning)',
    bg: isError
      ? `color-mix(in srgb, var(--studio-status-error-container) ${isDark ? 34 : 58}%, transparent)`
      : `color-mix(in srgb, var(--studio-status-warning-container) ${isDark ? 34 : 58}%, transparent)`,
    border: isError
      ? `color-mix(in srgb, var(--studio-status-error) ${isDark ? 34 : 22}%, transparent)`
      : `color-mix(in srgb, var(--studio-status-warning) ${isDark ? 34 : 22}%, transparent)`,
    title: isError
      ? 'var(--studio-status-on-error-container)'
      : 'var(--studio-status-on-warning-container)',
  };
}

/** 紧凑态保底异常横条（最多 2 行可读不截断，不拉伸拉空底） */
function renderCompactAnomalyPanel(props: AccountCardBodyProps) {
  const { onOpenAnomaly, vm } = props;
  const { anomaly, anomalyTone, isDark } = vm;
  if (!anomaly) return null;
  const tone = anomalyColors(anomalyTone, isDark);
  const primaryAction = resolveAnomalyAction(props);
  const fullTooltip = `${anomaly.title}\n${anomaly.summary}`;

  return (
    <div className="my-auto flex w-full items-center py-0.5">
      <StudioTooltip text={fullTooltip} maxWidth={320} className="w-full">
        <div
          data-anomaly-kind={anomaly.kind}
          onClick={() => onOpenAnomaly?.()}
          role="button"
          tabIndex={0}
          onKeyDown={(e) => {
            if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
              e.preventDefault();
              onOpenAnomaly?.();
            }
          }}
          className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left transition-colors hover:brightness-[0.98]"
          style={{ backgroundColor: tone.bg, borderColor: tone.border }}
        >
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="flex items-center gap-1 truncate text-[11.5px] font-semibold leading-4" style={{ color: tone.title }}>
              {anomalyStatusIcon(anomaly, anomalyTone, 12)}
              <span className="truncate">{anomaly.title || anomaly.badgeLabel}</span>
            </span>
            <p
              className="m-0 line-clamp-2 text-[11px] leading-[15px]"
              style={{ color: 'var(--studio-text-secondary)' }}
            >
              {anomaly.summary}
            </p>
          </div>
          {primaryAction && (
            <button
              type="button"
              disabled={primaryAction.disabled}
              onClick={(e) => {
                e.stopPropagation();
                primaryAction.onClick();
              }}
              className="inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px] font-semibold shadow-2xs transition-all hover:brightness-95 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
              style={{
                backgroundColor: 'var(--md-sys-color-surface)',
                borderColor: `color-mix(in srgb, ${tone.accent} 32%, transparent)`,
                color: tone.title,
              }}
            >
              <span>{primaryAction.label}</span>
            </button>
          )}
          {primaryAction?.url && <CopyLinkButton url={primaryAction.url} label={primaryAction.label} />}
        </div>
      </StudioTooltip>
    </div>
  );
}

function renderFullAnomalyPanel(props: AccountCardBodyProps) {
  const { onOpenAnomaly, vm } = props;
  const { anomaly, anomalyTone, isDark, t } = vm;
  if (!anomaly) return null;
  const tone = anomalyColors(anomalyTone, isDark);
  const primaryAction = resolveAnomalyAction(props);

  return (
    <div className="flex min-h-[144px] w-full flex-1 flex-col justify-center py-1">
      <div
        data-anomaly-kind={anomaly.kind}
        className="flex w-full flex-col gap-3 rounded-xl border p-4 transition-colors"
        style={{ backgroundColor: tone.bg, borderColor: tone.border }}
      >
        <div className="flex flex-col gap-1.5">
          <div className="flex min-w-0 items-center gap-2">
            <span
              className="flex h-6.5 w-6.5 shrink-0 items-center justify-center rounded-lg"
              style={{
                backgroundColor: `color-mix(in srgb, ${tone.accent} ${isDark ? 20 : 12}%, transparent)`,
                color: tone.accent,
              }}
            >
              {anomalyStatusIcon(anomaly, anomalyTone, 15)}
            </span>
            <span className="truncate text-[13px] font-semibold leading-5" style={{ color: tone.title }}>
              {anomaly.title}
            </span>
          </div>
          <p className="m-0 text-[12px] leading-[19px]" style={{ color: 'var(--studio-text-secondary)' }}>
            {anomaly.summary}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 pt-0.5">
          {primaryAction && (
            <button
              type="button"
              disabled={primaryAction.disabled}
              onClick={primaryAction.onClick}
              className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 text-[11px] font-semibold shadow-2xs transition-all hover:brightness-95 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
              style={{
                backgroundColor: 'var(--md-sys-color-surface)',
                borderColor: `color-mix(in srgb, ${tone.accent} 32%, transparent)`,
                color: tone.title,
              }}
            >
              {primaryAction.icon}
              <span>{primaryAction.label}</span>
            </button>
          )}
          {primaryAction?.url && <CopyLinkButton url={primaryAction.url} label={primaryAction.label} />}
          <button
            type="button"
            onClick={() => onOpenAnomaly?.()}
            className="inline-flex h-7 cursor-pointer items-center rounded-lg px-2 text-[11px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
            style={{ color: 'var(--studio-text-secondary)' }}
          >
            {t('accountsAnomalyViewDetails')}
          </button>
        </div>
      </div>
    </div>
  );
}

function renderFamilyQuota({ actions, onOpenAnomaly, state, viewConfig, vm }: AccountCardBodyProps) {
  const {
    hasQuotaGroup, fiveHour, weekly, fiveHourLiveTip, weeklyLiveTip, isDark, isRefreshing, availability, isRestricted,
    quotaSnapshot, isAnomaly, anomaly, features, hasRuntimeBadges, currentRuntimeBadges,
    primaryColor, activeStatusLabel,
  } = vm;
  return (
    <RingQuotaMatrixBlock
      hasQuotaGroup={hasQuotaGroup}
      fiveHour={fiveHour}
      weekly={weekly}
      fiveHourLiveTip={fiveHourLiveTip}
      weeklyLiveTip={weeklyLiveTip}
      isDark={isDark}
      modelTab={state.modelTab}
      isRefreshing={isRefreshing}
      availability={availability}
      isForbidden={isRestricted}
      isError={!!quotaSnapshot?.isError || (isAnomaly && !isRestricted)}
      statusLabel={anomaly?.badgeLabel ?? null}
      features={features}
      onScreenClaude={actions.onScreenClaude}
      showRuntimeRow={viewConfig.showRuntimeRow}
      quotaStyle={viewConfig.quotaStyle}
      resetTimeMode={viewConfig.resetTime}
      featureModelsMode={viewConfig.featureModels}
      compact={viewConfig.density === 'compact'}
      activeColor={primaryColor}
      activeStatusLabel={activeStatusLabel}
      headerTrailing={
        hasRuntimeBadges ? (
          <>
            {currentRuntimeBadges}
            {anomaly != null && (
              <AccountAnomalyBadge anomaly={anomaly} isDark={isDark} onClick={onOpenAnomaly || (() => {})} />
            )}
          </>
        ) : null
      }
    />
  );
}

function renderCustomTagsRow(tags: string[], compact: boolean) {
  if (!tags || tags.length === 0) return null;
  const limit = compact ? 2 : 3;
  const visible = tags.slice(0, limit);
  const hiddenCount = tags.length - visible.length;
  const fullTooltip = tags.map((tag) => `# ${tag}`).join('  ');

  return (
    <div className="flex w-full flex-nowrap items-center gap-1.5 overflow-hidden">
      {visible.map((tag) => (
        <span
          key={tag}
          className="inline-flex h-[21px] max-w-[112px] items-center gap-0.5 truncate rounded-md border px-1.5 text-[11px] font-medium leading-none select-none"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 82%, transparent)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          <span style={{ color: 'var(--md-sys-color-primary)' }}>#</span>
          <span className="truncate">{tag}</span>
        </span>
      ))}
      {hiddenCount > 0 && (
        <StudioTooltip text={fullTooltip} position="below">
          <span
            className="inline-flex h-[21px] shrink-0 cursor-help items-center rounded-md px-1.5 font-mono text-[11px] font-semibold"
            style={{
              backgroundColor: 'var(--md-sys-color-surface-variant)',
              color: 'var(--studio-text-muted)',
            }}
          >
            +{hiddenCount}
          </span>
        </StudioTooltip>
      )}
    </div>
  );
}

function renderQuotaDiagnostics({ state, vm }: AccountCardBodyProps) {
  const { t, diagnosis } = vm;
  if (!diagnosis) return null;
  return (
    <div
      className="mt-auto w-full border-t pt-2"
      title={t('accountsQuotaUrgencyHint')}
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        color: 'var(--md-sys-color-on-surface-variant)',
      }}
    >
      <table className="w-full table-fixed text-[11px] leading-5">
        <caption className="mb-1 text-left text-[10px] font-medium tracking-wide">
          {t('accountsQuotaDebugScores')}
        </caption>
        <thead>
          <tr className="text-right">
            <th scope="col" className="text-left font-normal">{t('accountsQuotaScoreGroup')}</th>
            <th scope="col" className="font-normal">{t('accountsWeeklyUrgencyScore')}</th>
            <th scope="col" className="font-normal">{t('accountsFiveHourUrgencyScore')}</th>
            <th scope="col" className="font-normal">{t('accountsCombinedUrgencyScore')}</th>
          </tr>
        </thead>
        <tbody className="text-right font-mono tabular-nums">
          <tr>
            <th scope="row" className="text-left font-sans font-medium">
              {state.modelTab === 'CLAUDE' ? 'Claude' : 'Gemini'}
            </th>
            <td>{diagnosis.formattedWeeklyScore}</td>
            <td>{diagnosis.formattedFiveHourScore}</td>
            <td className="font-bold">{diagnosis.formattedCombinedScore}</td>
          </tr>
        </tbody>
      </table>
    </div>
  );
}

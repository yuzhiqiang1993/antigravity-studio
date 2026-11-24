import React from 'react';
import { Repeat, GitBranch, Ban, LogIn, ShieldAlert, CircleAlert, ExternalLink } from 'lucide-react';
import repeat from 'react-useanimations/lib/repeat';
import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioTierBadge } from '../../../components/StudioTierBadge';
import { RefreshIcon, MoreVertIcon } from '../../../components/icons/StudioIcons';
import {
  isProxyValid,
  isQuotaTrulyExhausted,
  resolveQuotaPercent,
  type AccountCardActions,
  type AccountCardState,
} from '../../../domain/quota/types';
import { QuotaRefreshCountdown } from '../QuotaRefreshCountdown';
import {
  AccountAnomalyBadge,
  AccountEmailCopyButton,
  CardActionButton,
  FeatureCapabilityBadges,
  ModelStatusDot,
  ProxyConfigBadge,
} from './AccountCardBadges';
import { RingQuotaMatrixBlock, RingQuotaRow } from './AccountQuotaViews';
import { AccountCardMenu } from './AccountCardMenu';
import type { AccountCardViewModel } from './useAccountCardViewModel';

export interface AccountFullCardBodyProps {
  vm: AccountCardViewModel;
  state: AccountCardState;
  actions: AccountCardActions;
  onOpenAnomaly?: () => void;
  menuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
}

export const AccountFullCardBody: React.FC<AccountFullCardBodyProps> = (props) => {
  const { modelTab, isDebugMode } = props.state;
  const { showAnomalyPanel, hasIndependentArgon } = props.vm;

  return (
    <div className="flex w-full flex-1 flex-col gap-2 px-4 py-3.5">
      {/* 1. 身份行：邮箱 + 备注（左） + 订阅徽章（右） */}
      {renderCardIdentity(props)}

      {/* 2. 异常状态面板 或 环形配额矩阵 */}
      {showAnomalyPanel ? (
        renderAnomalyCardPanel(props)
      ) : (
        <>
          {renderFamilyQuota(props)}
          {modelTab === 'GEMINI' && hasIndependentArgon && renderArgonQuota(props)}
          {/* 分组诊断不跨额度池相加，也不代表实际 SWRR 权重。 */}
          {isDebugMode && renderQuotaDiagnostics(props)}
        </>
      )}

      {/* 3. 底部元数据与操作栏 */}
      {renderCardActions(props)}
    </div>
  );
};

function renderCardIdentity({ actions, state, vm }: AccountFullCardBodyProps) {
  const { t, displayEmail, account, isAnyActive, hostTooltip, isAuthFailed, tier, tierStyle, tierTooltip, tierLabelMap } = vm;
  const hasRightBadges =
    isAnyActive ||
    (state.preferredModels?.length ?? 0) > 0 ||
    (!isAuthFailed && tier != null && tierStyle != null);

  return (
    <div className="flex h-6 w-full items-center justify-between gap-2">
      <div className="flex min-w-0 flex-1 items-center">
        <AccountEmailCopyButton
          displayEmail={displayEmail}
          customNote={account.customNote}
          tooltip={t('accountsEmailTooltip', { email: displayEmail })}
          onCopy={() => actions.onCopyEmail?.()}
        />
      </div>

      {hasRightBadges && (
        <div className="flex shrink-0 items-center gap-1.5">
          {isAnyActive && (
            <StudioTooltip text={hostTooltip} position="below">
              <span
                className="inline-flex h-5 shrink-0 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide whitespace-nowrap select-none"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--studio-status-success-container, #E6F2EC) 85%, transparent)',
                  color: 'var(--studio-status-on-success-container, #064E3B)',
                  borderColor: 'color-mix(in srgb, var(--studio-status-success, #065F46) 30%, transparent)',
                }}
              >
                {t('accountsHostBadgeCurrent')}
              </span>
            </StudioTooltip>
          )}
          {(state.preferredModels?.length ?? 0) > 0 && (
            <StudioTooltip
              text={t('accountsModelRestrictedBadgeTooltip', { models: state.preferredModels!.join(' · ') })}
              position="below"
            >
              <button
                type="button"
                onClick={() => actions.onConfigureModelDispatch?.()}
                className="inline-flex h-5 cursor-pointer items-center gap-1 rounded border px-1.5 text-[10px] font-semibold leading-none whitespace-nowrap transition-opacity hover:opacity-85"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-secondary-container, #E0F2FE) 72%, transparent)',
                  color: 'var(--md-sys-color-on-secondary-container, #0369A1)',
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-secondary, #0284C7) 30%, transparent)',
                }}
              >
                <GitBranch size={10} />
                <span>{t('accountsModelRestrictedBadge', { count: state.preferredModels!.length })}</span>
              </button>
            </StudioTooltip>
          )}
          {!isAuthFailed && tier != null && tierStyle && (
            tierTooltip ? (
              <StudioTooltip text={tierTooltip} position="below">
                <StudioTierBadge tier={tier} label={tierLabelMap[tier]} style={tierStyle} size="md" />
              </StudioTooltip>
            ) : (
              <StudioTierBadge tier={tier} label={tierLabelMap[tier]} style={tierStyle} size="md" />
            )
          )}
        </div>
      )}
    </div>
  );
}

function resolveAnomalyPanelAction(
  props: AccountFullCardBodyProps
): { label: string; icon: React.ReactNode; onClick: () => void; disabled?: boolean } | null {
  const { actions, onOpenAnomaly, vm } = props;
  const { anomaly, isRefreshingNow, t } = vm;
  if (!anomaly) return null;

  const openTargetUrl = () => {
    const target = anomaly.verificationUrl?.trim();
    if (target && actions.onOpenExternalUrl) {
      actions.onOpenExternalUrl(target);
      return;
    }
    onOpenAnomaly?.();
  };

  if (anomaly.kind === 'suspended') {
    return { label: t('accountsAnomalyAppealAction'), icon: <ExternalLink size={12} />, onClick: openTargetUrl };
  }
  if (anomaly.kind === 'region') {
    return { label: t('accountsAnomalyChangeRegionAction'), icon: <ExternalLink size={12} />, onClick: openTargetUrl };
  }
  if (anomaly.kind === 'expired') {
    return {
      label: t('accountsAnomalyReauthAction'),
      icon: <LogIn size={12} />,
      onClick: () => (actions.onReauth ? actions.onReauth() : onOpenAnomaly?.()),
    };
  }
  if (anomaly.kind === 'verification') {
    return { label: t('accountsAnomalyVerifyAction'), icon: <ExternalLink size={12} />, onClick: openTargetUrl };
  }
  if (anomaly.kind === 'error') {
    return {
      label: t('accountsAnomalyRetrySync'),
      icon: <RefreshIcon size={12} className={isRefreshingNow ? 'animate-spin' : undefined} />,
      onClick: () => {
        if (!isRefreshingNow) actions.onRefresh();
      },
      disabled: isRefreshingNow,
    };
  }
  return null;
}

function renderAnomalyCardPanel(props: AccountFullCardBodyProps) {
  const { actions, onOpenAnomaly, state, vm } = props;
  const { anomaly, anomalyTone, isDark, proxy, t } = vm;
  if (!anomaly) return null;

  const isErrorTone = anomalyTone === 'error';
  const accentColor = isErrorTone
    ? 'var(--studio-status-error, #B91C1C)'
    : 'var(--studio-status-warning, #92400E)';
  const containerBg = isErrorTone
    ? `color-mix(in srgb, var(--studio-status-error-container, #FDECEC) ${isDark ? 34 : 58}%, transparent)`
    : `color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) ${isDark ? 34 : 58}%, transparent)`;
  const borderColor = isErrorTone
    ? `color-mix(in srgb, var(--studio-status-error, #B91C1C) ${isDark ? 34 : 22}%, transparent)`
    : `color-mix(in srgb, var(--studio-status-warning, #92400E) ${isDark ? 34 : 22}%, transparent)`;
  const titleColor = isErrorTone
    ? 'var(--studio-status-on-error-container, #7F1D1D)'
    : 'var(--studio-status-on-warning-container, #78350F)';

  const statusIcon =
    anomaly.kind === 'suspended' ? (
      <Ban size={15} />
    ) : anomaly.kind === 'expired' ? (
      <LogIn size={15} />
    ) : anomaly.kind === 'verification' ? (
      <ShieldAlert size={15} />
    ) : (
      <CircleAlert size={15} />
    );

  const primaryAction = resolveAnomalyPanelAction(props);
  const bodyMinHeight = state.modelTab === 'GEMINI' && vm.hasIndependentArgon ? 'min-h-[251px]' : 'min-h-[154px]';

  return (
    <div className={`flex w-full flex-1 flex-col justify-center py-1 ${bodyMinHeight}`}>
      <div
        data-anomaly-kind={anomaly.kind}
        className="flex w-full flex-col gap-3 rounded-xl border p-4 transition-colors"
        style={{
          backgroundColor: containerBg,
          borderColor,
        }}
      >
        <div className="flex flex-col gap-1.5">
          <div className="flex items-start justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <span
                className="flex h-6.5 w-6.5 shrink-0 items-center justify-center rounded-lg"
                style={{
                  backgroundColor: `color-mix(in srgb, ${accentColor} ${isDark ? 20 : 12}%, transparent)`,
                  color: accentColor,
                }}
              >
                {statusIcon}
              </span>
              <span className="truncate text-[13px] font-semibold leading-5" style={{ color: titleColor }}>
                {anomaly.title}
              </span>
            </div>
            {isProxyValid(proxy) && proxy && (
              <ProxyConfigBadge
                protocol={proxy.protocol}
                host={proxy.host}
                port={proxy.port}
                isDark={isDark}
                onConfigureProxy={actions.onConfigureProxy}
              />
            )}
          </div>

          <p
            className="m-0 text-[12px] leading-[19px]"
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          >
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
                backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                borderColor: `color-mix(in srgb, ${accentColor} 32%, transparent)`,
                color: titleColor,
              }}
            >
              {primaryAction.icon}
              <span>{primaryAction.label}</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => onOpenAnomaly?.()}
            className="inline-flex h-7 cursor-pointer items-center rounded-lg px-2 text-[11px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          >
            {t('accountsAnomalyViewDetails')}
          </button>
        </div>
      </div>
    </div>
  );
}

function renderFamilyQuota({ actions, onOpenAnomaly, state, vm }: AccountFullCardBodyProps) {
  const { groups, isDark, isRefreshing, geminiAvailability, argonAvailability, claudeAvailability, isGeminiServing, isArgonServing, hasIndependentArgon, isRestricted, quotaSnapshot, isAnomaly, anomaly, standardGeminiFeatures, claudeFeatures, hasRuntimeBadges, currentRuntimeBadges, proxy } = vm;
  const { modelTab } = state;
  const mergedArgonOnlyServing = modelTab === 'GEMINI' && !hasIndependentArgon && isArgonServing && !isGeminiServing;
  const mergedDualServing = modelTab === 'GEMINI' && !hasIndependentArgon && isGeminiServing && isArgonServing;
  return (
    <RingQuotaMatrixBlock
      groups={groups}
      isDark={isDark}
      modelTab={modelTab}
      isRefreshing={isRefreshing}
      availability={modelTab === 'CLAUDE' ? claudeAvailability : mergedArgonOnlyServing ? argonAvailability : geminiAvailability}
      statusModelFamily={mergedArgonOnlyServing ? 'Argon' : undefined}
      secondaryStatusDot={
        mergedDualServing ? (
          <ModelStatusDot availability={argonAvailability} modelFamily="Argon" isDark={isDark} />
        ) : undefined
      }
      isForbidden={isRestricted}
      isError={!!quotaSnapshot?.isError || (isAnomaly && !isRestricted)}
      statusLabel={anomaly?.badgeLabel ?? null}
      features={modelTab === 'GEMINI' ? standardGeminiFeatures : claudeFeatures}
      onScreenClaude={actions.onScreenClaude}
      headerTrailing={
        hasRuntimeBadges ? (
          <>
            {currentRuntimeBadges}
            {isProxyValid(proxy) && proxy && (
              <ProxyConfigBadge
                protocol={proxy.protocol}
                host={proxy.host}
                port={proxy.port}
                isDark={isDark}
                onConfigureProxy={actions.onConfigureProxy}
              />
            )}
            {anomaly != null && (
              <AccountAnomalyBadge anomaly={anomaly} isDark={isDark} onClick={onOpenAnomaly || (() => { })} />
            )}
          </>
        ) : null
      }
    />
  );
}

function renderArgonQuota({ vm }: AccountFullCardBodyProps) {
  const { t, argonAvailability, isDark, relayBadges, effectiveArgonActive, argonWeekly, argon, advancedGeminiFeatures } = vm;
  return (
    <div
      className="w-full shrink-0 border-t py-2"
      style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
    >
      <RingQuotaRow
        title={t('accountsArgonWeekly')}
        titleTrailing={
          <>
            <ModelStatusDot availability={argonAvailability} modelFamily="Argon" isDark={isDark} />
            {relayBadges('gemini-argon', effectiveArgonActive)}
          </>
        }
        percentage={resolveQuotaPercent(argonWeekly)}
        resetTimeEpochSeconds={argonWeekly?.resetTimeEpochSeconds}
        isExhausted={isQuotaTrulyExhausted(argonWeekly)}
        isBlockedByWeekly={false}
        unavailable={!argonWeekly}
        prominentTitle
        descriptionOverride={argon?.state === 'shared' ? t('accountsArgonShared') : undefined}
        isDark={isDark}
      />
      <div className="pt-1.5">
        <FeatureCapabilityBadges
          features={advancedGeminiFeatures}
          isDark={isDark}
          emptyLabel={t('accountsNoAdvancedFeatureModels')}
        />
      </div>
    </div>
  );
}

function renderQuotaDiagnostics({ state, vm }: AccountFullCardBodyProps) {
  const { t, diagnosis, argonDiagnosis, argon } = vm;
  const { modelTab } = state;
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
            <th scope="row" className="text-left font-sans font-medium">{modelTab === 'CLAUDE' ? 'Claude' : 'Gemini'}</th>
            <td>{diagnosis.formattedWeeklyScore}</td>
            <td>{diagnosis.formattedFiveHourScore}</td>
            <td className="font-bold">{diagnosis.formattedCombinedScore}</td>
          </tr>
          {argonDiagnosis && (
            <tr>
              <th scope="row" className="text-left font-sans font-medium">Argon</th>
              {argon?.state === 'shared' ? (
                <td colSpan={3} className="font-sans">{t('accountsQuotaScoreShared')}</td>
              ) : argon?.state === 'disabled' ? (
                <td colSpan={3} className="font-sans">{t('accountsModelDisabled')}</td>
              ) : (
                <>
                  <td>{argonDiagnosis.formattedWeeklyScore}</td>
                  <td>{argonDiagnosis.formattedFiveHourScore}</td>
                  <td className="font-bold">{argonDiagnosis.formattedCombinedScore}</td>
                </>
              )}
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}

function renderCardActions({ actions, menuOpen, setMenuOpen, state, vm }: AccountFullCardBodyProps) {
  const { operationFeedback, t, timeStr, feedbackColor, isRefreshingNow, switchFeedback, feedbackIcon, isSwitching, isAnyActive, isSuspended, refreshFeedback, s } = vm;
  const { isDebugMode, quotaRefreshState } = state;
  return (
    <div className="mt-auto flex h-[34px] w-full shrink-0 items-center justify-between">
      <div className="flex min-w-0 flex-1 items-center gap-2 pr-1">
        <StudioTooltip
          text={operationFeedback?.message ?? t('accountsLastSyncTime', { time: timeStr })}
          className="min-w-0"
        >
          <span
            className="block truncate font-mono text-[11px] font-medium"
            style={{ color: feedbackColor }}
          >
            {operationFeedback?.message ?? timeStr}
          </span>
        </StudioTooltip>
        {isDebugMode && <QuotaRefreshCountdown state={quotaRefreshState} isRefreshing={isRefreshingNow} />}
      </div>

      <div
        className={`flex shrink-0 items-center gap-0.5 transition-opacity duration-150 ${
          menuOpen || isSwitching || isRefreshingNow
            ? 'opacity-100'
            : 'opacity-75 group-hover/card:opacity-100 group-focus-within/card:opacity-100'
        }`}
      >
        <CardActionButton
          animation={switchFeedback ? undefined : repeat}
          interaction="click-replay"
          icon={switchFeedback ? feedbackIcon(switchFeedback) : <Repeat size={14} />}
          playing={isSwitching}
          rotating={switchFeedback?.kind == null && switchFeedback != null}
          tooltip={
            switchFeedback?.message ??
            (isAnyActive ? t('accountsSyncToOtherHost') : t('accountsSetAsActiveTooltip'))
          }
          enabled={!isSwitching}
          onClick={actions.onSetActive}
        />

        <CardActionButton
          animation={isRefreshingNow || refreshFeedback ? undefined : refresh}
          interaction="click-replay"
          icon={refreshFeedback ? feedbackIcon(refreshFeedback) : <RefreshIcon size={14} />}
          playing={isRefreshingNow}
          tooltip={
            refreshFeedback?.message ??
            (isRefreshingNow
              ? t('accountsRefreshingTooltip')
              : isSuspended
                ? t('accountsAnomalySuspendedRefreshHint')
                : t('accountsRefreshThisTooltip'))
          }
          enabled={!isRefreshingNow}
          rotating={isRefreshingNow}
          onClick={() => {
            if (!isRefreshingNow) actions.onRefresh();
          }}
        />

        <div className="relative">
          <CardActionButton
            animation={moreVertical}
            interaction="hover"
            icon={<MoreVertIcon size={14} />}
            tooltip={menuOpen ? '' : t('accountsMoreActionsTooltip')}
            onClick={() => setMenuOpen(true)}
          />
          <AccountCardMenu
            open={menuOpen}
            onClose={() => setMenuOpen(false)}
            actions={actions}
            state={state}
            s={s}
            t={t}
            isSuspended={isSuspended}
          />
        </div>
      </div>
    </div>
  );
}

import React from 'react';
import { TriangleAlert, Ban, LogIn, ShieldAlert, CircleAlert, ChevronDown, Repeat } from 'lucide-react';
import repeat from 'react-useanimations/lib/repeat';
import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioTierBadge } from '../../../components/StudioTierBadge';
import { RefreshIcon, MoreVertIcon } from '../../../components/icons/StudioIcons';
import {
  isQuotaTrulyExhausted,
  resolveQuotaPercent,
  type AccountAnomaly,
  type AccountCardActions,
  type AccountCardState,
} from '../../../domain/quota/types';
import { QuotaRefreshCountdown } from '../QuotaRefreshCountdown';
import { AccountEmailCopyButton, CardActionButton } from './AccountCardBadges';
import { CompactQuotaBar } from './AccountQuotaViews';
import { AccountCardMenu } from './AccountCardMenu';
import type { AccountCardViewModel } from './useAccountCardViewModel';

export interface AccountCompactCardBodyProps {
  vm: AccountCardViewModel;
  state: AccountCardState;
  actions: AccountCardActions;
  onOpenAnomaly?: () => void;
  menuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
}

export const AccountCompactCardBody: React.FC<AccountCompactCardBodyProps> = (props) => {
  return (
    <div className="flex w-full flex-1 flex-col justify-between gap-1.5 px-3 py-2.5">
      {/* 1. Header: 状态指示点 + 邮箱/备注 + Tier */}
      {renderCompactIdentity(props)}

      {/* 2. 紧凑配额条列表 / 异常卡片 */}
      {renderCompactQuota(props)}

      {/* 3. Footer: 刷新时间 + 下次倒计时 + 切换/刷新/更多操作 */}
      {renderCompactFooter(props)}
    </div>
  );
};

function formatCompactSyncTime(timeStr: string): string {
  const parts = timeStr.trim().split(/\s+/);
  if (parts.length !== 2) return timeStr;
  const [datePart, clockPart] = parts;
  const now = new Date();
  const today = `${now.getFullYear()}/${String(now.getMonth() + 1).padStart(2, '0')}/${String(now.getDate()).padStart(2, '0')}`;
  if (datePart === today) return clockPart;
  const dateSegments = datePart.split('/');
  if (dateSegments.length === 3) {
    return `${dateSegments[1]}/${dateSegments[2]} ${clockPart}`;
  }
  return timeStr;
}

function renderCompactAnomalyIcon(anomaly: AccountAnomaly, anomalyTone: 'error' | 'warning') {
  if (anomaly.kind === 'suspended') return <Ban size={11} className="shrink-0" />;
  if (anomaly.kind === 'expired') return <LogIn size={11} className="shrink-0" />;
  if (anomaly.kind === 'verification') return <ShieldAlert size={11} className="shrink-0" />;
  if (anomalyTone === 'error') return <CircleAlert size={11} className="shrink-0" />;
  return <TriangleAlert size={11} className="shrink-0" />;
}

function renderCompactIdentity({ actions, vm }: AccountCompactCardBodyProps) {
  const {
    dotTooltip, isAnyActive, isServingNow, primaryColor, isAnomaly, anomalyTone,
    t, displayEmail, account, isAuthFailed, tier, tierStyle, tierTooltip, tierLabelMap,
  } = vm;
  return (
    <div className="flex h-6 w-full items-center justify-between gap-1.5">
      <div className="flex min-w-0 flex-1 items-center gap-1.5">
        <StudioTooltip text={dotTooltip} position="below">
          <span
            className="relative flex h-2.5 w-2.5 shrink-0 cursor-pointer items-center justify-center rounded-full transition-transform hover:scale-125"
            style={{
              backgroundColor: isAnyActive
                ? 'var(--studio-badge-success-dot, #065F46)'
                : isServingNow
                  ? primaryColor
                  : isAnomaly
                    ? anomalyTone === 'error'
                      ? 'var(--studio-status-error, #B91C1C)'
                      : 'var(--studio-badge-warning-dot, #92400E)'
                    : 'var(--studio-icon-muted, #4B5B70)',
              boxShadow: isAnyActive
                ? '0 0 0 2px color-mix(in srgb, var(--studio-badge-success-dot, #065F46) 24%, transparent)'
                : isServingNow
                  ? `0 0 0 2px color-mix(in srgb, ${primaryColor} 24%, transparent)`
                  : undefined,
            }}
          />
        </StudioTooltip>

        <AccountEmailCopyButton
          displayEmail={displayEmail}
          customNote={account.customNote}
          tooltip={t('accountsEmailTooltip', { email: displayEmail })}
          onCopy={() => actions.onCopyEmail?.()}
          compact
        />
      </div>

      {!isAuthFailed && tier != null && tierStyle && (
        <div className="flex shrink-0 items-center">
          {tierTooltip ? (
            <StudioTooltip text={tierTooltip} position="below">
              <StudioTierBadge
                tier={tier}
                label={tierLabelMap[tier]}
                style={tierStyle}
                size="sm"
                title={tierTooltip}
              />
            </StudioTooltip>
          ) : (
            <StudioTierBadge
              tier={tier}
              label={tierLabelMap[tier]}
              style={tierStyle}
              size="sm"
            />
          )}
        </div>
      )}
    </div>
  );
}

function renderCompactQuota({ onOpenAnomaly, vm }: AccountCompactCardBodyProps) {
  const { t, fiveHour, isGeminiServing, isClaudeServing, weekly, showAnomalyPanel, anomaly, anomalyTone, isDark } = vm;
  if (showAnomalyPanel && anomaly) {
    const isErrorTone = anomalyTone === 'error';
    const containerBg = isErrorTone
      ? `color-mix(in srgb, var(--studio-status-error-container, #FDECEC) ${isDark ? 32 : 55}%, transparent)`
      : `color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) ${isDark ? 32 : 55}%, transparent)`;
    const borderColor = isErrorTone
      ? `color-mix(in srgb, var(--studio-status-error, #B91C1C) ${isDark ? 32 : 20}%, transparent)`
      : `color-mix(in srgb, var(--studio-status-warning, #92400E) ${isDark ? 32 : 20}%, transparent)`;
    const titleColor = isErrorTone
      ? 'var(--studio-text-error, #7F1D1D)'
      : 'var(--studio-text-warning, #78350F)';
    return (
      <div className="flex min-h-[44px] w-full flex-1 items-center py-0.5">
        <button
          type="button"
          data-anomaly-kind={anomaly.kind}
          onClick={onOpenAnomaly}
          className="group/anom flex h-full w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-left transition-colors hover:brightness-[0.98]"
          style={{
            backgroundColor: containerBg,
            borderColor,
          }}
        >
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="flex items-center gap-1 truncate text-[11px] font-semibold leading-[14px]" style={{ color: titleColor }}>
              {renderCompactAnomalyIcon(anomaly, anomalyTone)}
              <span className="truncate">{anomaly.badgeLabel || anomaly.title}</span>
            </span>
            <span
              className="line-clamp-2 text-[10.5px] font-medium leading-[14px]"
              style={{ color: 'var(--studio-text-secondary, #334155)' }}
            >
              {anomaly.summary}
            </span>
          </div>
          <ChevronDown
            size={12}
            className="-rotate-90 shrink-0 opacity-45 transition-transform duration-150 group-hover/anom:translate-x-0.5 group-hover/anom:opacity-85"
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          />
        </button>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-1 py-0.5">
      <CompactQuotaBar
        label={t('accountsQuotaFiveHourShort')}
        percentage={resolveQuotaPercent(fiveHour)}
        resetTimeEpochSeconds={fiveHour?.resetTimeEpochSeconds}
        isExhausted={isQuotaTrulyExhausted(fiveHour)}
        unavailable={!fiveHour}
        activeColor={
          isGeminiServing
            ? 'var(--studio-model-gemini)'
            : isClaudeServing
              ? 'var(--studio-model-claude)'
              : undefined
        }
        activeStatusLabel={
          isGeminiServing
            ? t('accountsServingGroupTooltip', { group: 'Gemini' })
            : isClaudeServing
              ? t('accountsServingGroupTooltip', { group: 'Claude' })
              : undefined
        }
      />
      <CompactQuotaBar
        label={t('accountsQuotaWeeklyShort')}
        percentage={resolveQuotaPercent(weekly)}
        resetTimeEpochSeconds={weekly?.resetTimeEpochSeconds}
        isExhausted={isQuotaTrulyExhausted(weekly)}
        unavailable={!weekly}
      />
    </div>
  );
}

function renderCompactFooter({ actions, menuOpen, setMenuOpen, state, vm }: AccountCompactCardBodyProps) {
  const {
    operationFeedback, t, timeStr, feedbackColor, isRefreshingNow,
    switchFeedback, feedbackIcon, isSwitching, isAnyActive, isSuspended, refreshFeedback, s,
  } = vm;
  const { quotaRefreshState } = state;

  return (
    <div
      className="mt-auto flex h-7 w-full shrink-0 items-center justify-between gap-1.5 border-t pt-1.5"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-1.5">
        {operationFeedback ? (
          <StudioTooltip text={operationFeedback.message} className="min-w-0">
            <span
              className="block truncate font-mono text-[10.5px] font-medium"
              style={{ color: feedbackColor }}
            >
              {operationFeedback.message}
            </span>
          </StudioTooltip>
        ) : (
          <>
            <StudioTooltip text={t('accountsLastSyncTime', { time: timeStr })} className="min-w-0">
              <span
                className="block truncate font-mono text-[10.5px] font-medium tabular-nums"
                style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
              >
                {formatCompactSyncTime(timeStr)}
              </span>
            </StudioTooltip>
            <QuotaRefreshCountdown state={quotaRefreshState} isRefreshing={isRefreshingNow} compact />
          </>
        )}
      </div>

      <div
        className={`flex shrink-0 items-center gap-0.5 transition-opacity duration-150 ${
          menuOpen || isSwitching || isRefreshingNow
            ? 'opacity-100'
            : 'opacity-75 group-hover/card:opacity-100 group-focus-within/card:opacity-100'
        }`}
      >
        <CardActionButton
          size="sm"
          animationSize={13}
          animation={switchFeedback ? undefined : repeat}
          interaction="click-replay"
          icon={switchFeedback ? feedbackIcon(switchFeedback) : <Repeat size={13} />}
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
          size="sm"
          animationSize={13}
          animation={isRefreshingNow || refreshFeedback ? undefined : refresh}
          interaction="click-replay"
          icon={refreshFeedback ? feedbackIcon(refreshFeedback) : <RefreshIcon size={13} />}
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
            size="sm"
            animationSize={13}
            animation={moreVertical}
            interaction="hover"
            icon={<MoreVertIcon size={13} />}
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
            bankedResetCount={vm.bankedResetSummary.activeCount}
          />
        </div>
      </div>
    </div>
  );
}

import React from 'react';
import { Network, TriangleAlert, GitBranch, Ban, LogIn, ShieldAlert, CircleAlert, ChevronDown } from 'lucide-react';
import moreVertical from 'react-useanimations/lib/moreVertical';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioTierBadge } from '../../../components/StudioTierBadge';
import { MoreVertIcon } from '../../../components/icons/StudioIcons';
import {
  isProxyValid,
  isQuotaTrulyExhausted,
  resolveQuotaPercent,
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
      {/* 1. Header: 状态指示点 + 邮箱/备注 + Tier + 右侧更多菜单 */}
      {renderCompactIdentity(props)}

      {/* 2. 紧凑配额条列表 */}
      {renderCompactQuota(props)}

      {/* 3. Footer */}
      {renderCompactStatus(props)}
    </div>
  );
};

function renderCompactIdentity({ actions, state, menuOpen, setMenuOpen, vm }: AccountCompactCardBodyProps) {
  const { dotTooltip, isAnyActive, isServingNow, primaryColor, isAnomaly, anomalyTone, isSuspended, t, displayEmail, account, isAuthFailed, tier, tierStyle, tierTooltip, tierLabelMap, s } = vm;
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

      <div className="flex shrink-0 items-center gap-1">
        {(state.preferredModels?.length ?? 0) > 0 && (
          <button
            type="button"
            onClick={() => actions.onConfigureModelDispatch?.()}
            className="inline-flex h-[18px] shrink-0 cursor-pointer items-center gap-0.5 rounded border px-1 text-[10px] font-semibold leading-none whitespace-nowrap"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-secondary-container, #E0F2FE) 72%, transparent)',
              color: 'var(--md-sys-color-on-secondary-container, #0369A1)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-secondary, #0284C7) 30%, transparent)',
            }}
            title={t('accountsModelRestrictedBadgeTooltip', { models: state.preferredModels!.join(' · ') })}
          >
            <GitBranch size={9} />
            <span>{t('accountsModelRestrictedBadge', { count: state.preferredModels!.length })}</span>
          </button>
        )}

        {!isAuthFailed && tier != null && tierStyle && (
          tierTooltip ? (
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
          )
        )}

        <div className="relative shrink-0">
          <CardActionButton
            animation={moreVertical}
            icon={<MoreVertIcon size={16} />}
            size="sm"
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
            includeActions={true}
            isSuspended={isSuspended}
          />
        </div>
      </div>
    </div>
  );
}

function renderCompactQuota({ state, onOpenAnomaly, vm }: AccountCompactCardBodyProps) {
  const { t, fiveHour, isGeminiServing, isClaudeServing, weekly, argonWeekly, hasIndependentArgon, argon, isArgonServing, showAnomalyPanel, anomaly, anomalyTone, isDark } = vm;
  if (showAnomalyPanel && anomaly) {
    const isErrorTone = anomalyTone === 'error';
    const containerBg = isErrorTone
      ? `color-mix(in srgb, var(--studio-status-error-container, #FDECEC) ${isDark ? 32 : 55}%, transparent)`
      : `color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) ${isDark ? 32 : 55}%, transparent)`;
    const borderColor = isErrorTone
      ? `color-mix(in srgb, var(--studio-status-error, #B91C1C) ${isDark ? 32 : 20}%, transparent)`
      : `color-mix(in srgb, var(--studio-status-warning, #92400E) ${isDark ? 32 : 20}%, transparent)`;
    return (
      <div className={`flex w-full flex-1 items-center py-0.5 ${state.modelTab === 'GEMINI' && hasIndependentArgon ? 'min-h-[60px]' : 'min-h-[40px]'}`}>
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
          <span
            className={`line-clamp-2 text-[11px] font-medium ${state.modelTab === 'GEMINI' && hasIndependentArgon ? 'leading-[16px]' : 'leading-[14px]'}`}
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          >
            {anomaly.summary}
          </span>
          <ChevronDown
            size={12}
            className="-rotate-90 shrink-0 opacity-45 transition-transform duration-150 group-hover/anom:translate-x-0.5 group-hover/anom:opacity-85"
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          />
        </button>
      </div>
    );
  }
  const sharedArgonServing = !hasIndependentArgon && isArgonServing;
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
            : sharedArgonServing
              ? 'var(--studio-model-argon)'
              : isClaudeServing
                ? 'var(--studio-model-claude)'
                : undefined
        }
        activeStatusLabel={
          isGeminiServing
            ? t('accountsServingGroupTooltip', { group: 'Gemini' })
            : sharedArgonServing
              ? t('accountsServingGroupTooltip', { group: t('accountsPoolArgonWeeklyLabel') })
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
      {state.modelTab === 'GEMINI' && hasIndependentArgon && (
        <CompactQuotaBar
          label={t('accountsQuotaArgonShort')}
          percentage={resolveQuotaPercent(argonWeekly)}
          resetTimeEpochSeconds={argonWeekly?.resetTimeEpochSeconds}
          isExhausted={isQuotaTrulyExhausted(argonWeekly)}
          unavailable={!argonWeekly}
          descriptionOverride={argon?.state === 'disabled' ? t('accountsModelDisabled') : undefined}
          activeColor={isArgonServing ? 'var(--studio-model-argon)' : undefined}
          activeStatusLabel={
            isArgonServing
              ? t('accountsServingGroupTooltip', { group: t('accountsPoolArgonWeeklyLabel') })
              : undefined
          }
        />
      )}
    </div>
  );
}

function renderCompactStatus({ onOpenAnomaly, actions, state, vm }: AccountCompactCardBodyProps) {
  const { isServingNow, isGeminiServing, isArgonServing, isClaudeServing, t, anomaly, anomalyTone, proxy, effectiveBoundCount, isRefreshingNow, timeStr } = vm;
  const { isDebugMode, quotaRefreshState } = state;
  const anomalyIcon =
    anomaly?.kind === 'suspended' ? (
      <Ban size={11} className="shrink-0" />
    ) : anomaly?.kind === 'expired' ? (
      <LogIn size={11} className="shrink-0" />
    ) : anomaly?.kind === 'verification' ? (
      <ShieldAlert size={11} className="shrink-0" />
    ) : anomalyTone === 'error' ? (
      <CircleAlert size={11} className="shrink-0" />
    ) : (
      <TriangleAlert size={11} className="shrink-0" />
    );
  return (
    <div className="flex h-4 w-full items-center justify-between text-[10px]">
      <div className="flex min-w-0 items-center gap-1.5 overflow-hidden">
        {isServingNow && (isGeminiServing || isArgonServing || isClaudeServing) && (
          <div className="flex shrink-0 items-center gap-1.5 font-semibold">
            {isGeminiServing && (
              <span className="inline-flex items-center gap-1" style={{ color: 'var(--studio-model-gemini)' }}>
                <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: 'var(--studio-model-gemini)' }} />
                <span>Gemini</span>
              </span>
            )}
            {isArgonServing && (
              <span className="inline-flex items-center gap-1" style={{ color: 'var(--studio-model-argon)' }}>
                <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: 'var(--studio-model-argon)' }} />
                <span>{t('accountsPoolArgonWeeklyLabel')}</span>
              </span>
            )}
            {isClaudeServing && (
              <span className="inline-flex items-center gap-1" style={{ color: 'var(--studio-model-claude)' }}>
                <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: 'var(--studio-model-claude)' }} />
                <span>Claude</span>
              </span>
            )}
          </div>
        )}
        {anomaly != null && (
          <button
            type="button"
            onClick={onOpenAnomaly}
            className="flex items-center gap-1 font-semibold truncate cursor-pointer hover:underline"
            style={{
              color:
                anomalyTone === 'error'
                  ? 'var(--studio-text-error, #7F1D1D)'
                  : 'var(--studio-text-warning, #78350F)',
            }}
          >
            {anomalyIcon}
            <span className="truncate">{anomaly.badgeLabel || anomaly.title}</span>
          </button>
        )}
        {proxy && isProxyValid(proxy) && (
          <button
            type="button"
            onClick={() => actions.onConfigureProxy?.()}
            className="inline-flex cursor-pointer items-center gap-0.5 font-medium text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]"
          >
            <Network size={10} className="shrink-0" />
            <span>{proxy.protocol}:{proxy.port}</span>
          </button>
        )}
        {isServingNow && effectiveBoundCount > 0 && (
          <span className="text-[var(--studio-text-secondary)]">
            {t('accountsBadgeSessionBound', { count: effectiveBoundCount })}
          </span>
        )}
      </div>
      {isDebugMode && <QuotaRefreshCountdown state={quotaRefreshState} isRefreshing={isRefreshingNow} />}
      <span
        className="shrink-0 font-mono text-[10px] text-[var(--studio-text-muted,#4B5B70)]"
        title={t('accountsLastSyncTime', { time: timeStr })}
      >
        {timeStr.split(' ')[1] || timeStr}
      </span>
    </div>
  );
}

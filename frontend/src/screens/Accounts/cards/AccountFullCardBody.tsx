import React from 'react';
import { Repeat, GitBranch } from 'lucide-react';
import repeat from 'react-useanimations/lib/repeat';
import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import { StudioTooltip } from '../../../components/StudioTooltip';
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

export const AccountFullCardBody: React.FC<AccountFullCardBodyProps> = ({
  vm,
  state,
  actions,
  onOpenAnomaly,
  menuOpen,
  setMenuOpen,
}) => {
  const {
    account,
    quotaSnapshot,
    anomaly,
    isDark,
    displayEmail,
    isAnyActive,
    hostTooltip,
    isAuthFailed,
    tier,
    tierStyle,
    tierTooltip,
    tierLabelMap,
    groups,
    isRefreshing,
    geminiAvailability,
    claudeAvailability,
    isRestricted,
    isAnomaly,
    hasRuntimeBadges,
    currentRuntimeBadges,
    proxy,
    argonAvailability,
    relayBadges,
    argonWeekly,
    argon,
    effectiveArgonActive,
    standardGeminiFeatures,
    advancedGeminiFeatures,
    claudeFeatures,
    diagnosis,
    argonDiagnosis,
    operationFeedback,
    timeStr,
    feedbackColor,
    isRefreshingNow,
    switchFeedback,
    isSwitching,
    refreshFeedback,
    feedbackIcon,
    s,
    t,
  } = vm;

  const modelTab = state.modelTab;
  const isDebugMode = state.isDebugMode;
  const quotaRefreshState = state.quotaRefreshState;

  return (
    <div className="flex w-full flex-1 flex-col gap-2 px-4 py-3.5">
      {/* 1. 身份行：邮箱 + 备注（左） + 订阅徽章（右） */}
      <div className="flex h-6 w-full items-center justify-between">
        <div className="flex min-w-0 flex-1 items-center pr-1.5">
          <StudioTooltip text={t('accountsEmailTooltip', { email: displayEmail })} position="below">
            <button
              type="button"
              onClick={() => actions.onCopyEmail?.()}
              className="flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded px-0.5 py-0.5 text-left transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              <span
                className="truncate text-[14px] font-semibold"
                style={{ color: 'var(--studio-text-primary, #0F172A)' }}
              >
                {displayEmail}
              </span>
              {account.customNote && account.customNote.trim() !== '' && (
                <span
                  className="truncate text-[12px] font-medium"
                  style={{ color: 'var(--studio-text-secondary, #334155)' }}
                >
                  ({account.customNote.trim()})
                </span>
              )}
            </button>
          </StudioTooltip>
          {isAnyActive && (
            <StudioTooltip text={hostTooltip} position="below">
              <span
                className="ml-1.5 inline-flex h-5 shrink-0 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide whitespace-nowrap select-none"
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
        </div>

        {((state.preferredModels?.length ?? 0) > 0 || (!isAuthFailed && tier != null && tierStyle)) && (
          <div className="flex shrink-0 items-center gap-1.5">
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
                  <span
                    className="inline-flex h-5 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide"
                    style={{ backgroundColor: tierStyle.bg, color: tierStyle.text, borderColor: tierStyle.border }}
                  >
                    {tierLabelMap[tier]}
                  </span>
                </StudioTooltip>
              ) : (
                <span
                  className="inline-flex h-5 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide"
                  style={{ backgroundColor: tierStyle.bg, color: tierStyle.text, borderColor: tierStyle.border }}
                >
                  {tierLabelMap[tier]}
                </span>
              )
            )}
          </div>
        )}
      </div>

      {/* 2. 环形配额矩阵 + 运行时状态徽章 */}
      <RingQuotaMatrixBlock
        groups={groups}
        isDark={isDark}
        modelTab={modelTab}
        isRefreshing={isRefreshing}
        availability={modelTab === 'GEMINI' ? geminiAvailability : claudeAvailability}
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
                <AccountAnomalyBadge anomaly={anomaly} isDark={isDark} onClick={onOpenAnomaly || (() => {})} />
              )}
            </>
          ) : null
        }
      />

      {modelTab === 'GEMINI' && (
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
      )}

      {/* 分组诊断不跨额度池相加，也不代表实际 SWRR 权重。 */}
      {isDebugMode && diagnosis && (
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
      )}

      {/* 3. 底部元数据与操作栏 */}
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

        <div className="flex shrink-0 items-center gap-1">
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
              (isRefreshingNow ? t('accountsRefreshingTooltip') : t('accountsRefreshThisTooltip'))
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
            />
          </div>
        </div>
      </div>
    </div>
  );
};

import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { AccountCardViewConfig } from '../../../domain/quota/cardViewConfig';
import { QuotaRefreshCountdown } from '../components/QuotaRefreshCountdown';
import { AccountAssetBelt } from './AccountAssetBelt';
import { AccountCardActionsCluster, type AccountCardControlsProps } from './AccountCardActionsCluster';

interface AccountCardFooterProps extends AccountCardControlsProps {
  viewConfig: AccountCardViewConfig;
}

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

export function AccountCardFooter(props: AccountCardFooterProps) {
  const { actions, state, vm, compact, viewConfig } = props;
  const { account, operationFeedback, t, timeStr, feedbackColor, isRefreshingNow } = vm;
  const gapClass = compact ? 'gap-1.5' : 'gap-2';
  const textClass = compact ? 'text-[10.5px]' : 'text-[11px]';

  return (
    <>
      <AccountAssetBelt
        accountId={account.id}
        bankedResetSummary={vm.bankedResetSummary}
        proxy={vm.proxy}
        proxyEgress={state.proxyEgress}
        customNote={account.customNote}
        isDark={vm.isDark}
        compact={compact}
        showBankedReset={viewConfig.showBankedReset}
        showProxy={viewConfig.showProxy}
        noteMode={viewConfig.noteMode}
        onOpenBankedResets={actions.onOpenBankedResets}
        onConfigureProxy={actions.onConfigureProxy}
        onConfigureBrowser={actions.onConfigureBrowser}
        onEditNote={actions.onEditNote}
      />
      <div
        className={compact
          ? 'mt-auto flex h-7 w-full shrink-0 items-center justify-between gap-1.5 border-t pt-1.5'
          : 'mt-auto flex h-[30px] w-full shrink-0 items-center justify-between gap-2 border-t pt-1.5'}
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
        }}
      >
        <div
          className={`flex min-w-0 flex-1 items-center overflow-hidden ${gapClass} ${compact ? '' : 'pr-1'}`}
        >
          <div
            className={`flex items-center ${gapClass} ${operationFeedback ? 'min-w-0' : 'shrink-0'}`}
          >
            {operationFeedback ? (
              <StudioTooltip text={operationFeedback.message} className="min-w-0">
                <span
                  className={`block truncate font-mono font-medium ${textClass}`}
                  style={{ color: feedbackColor }}
                >
                  {operationFeedback.message}
                </span>
              </StudioTooltip>
            ) : viewConfig.showSyncTime ? (
              <>
                <StudioTooltip text={t('accountsLastSyncTime', { time: timeStr })} className="shrink-0">
                  <span
                    className={`block whitespace-nowrap font-mono font-medium tabular-nums ${textClass}`}
                    style={{ color: compact ? 'var(--studio-text-muted)' : feedbackColor }}
                  >
                    {compact ? formatCompactSyncTime(timeStr) : timeStr}
                  </span>
                </StudioTooltip>
                <QuotaRefreshCountdown state={state.quotaRefreshState} isRefreshing={isRefreshingNow} compact={compact} />
              </>
            ) : null}
          </div>
        </div>
        <AccountCardActionsCluster {...props} />
      </div>
    </>
  );
}

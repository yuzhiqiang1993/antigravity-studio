import { Repeat } from 'lucide-react';
import repeat from 'react-useanimations/lib/repeat';
import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import { MoreVertIcon, RefreshIcon } from '../../../components/icons/StudioIcons';
import type { AccountCardActions, AccountCardState } from '../../../domain/quota/types';
import { CardActionButton } from './AccountCardBadges';
import { AccountCardMenu } from './AccountCardMenu';
import type { AccountCardViewModel } from './useAccountCardViewModel';

export interface AccountCardControlsProps {
  actions: AccountCardActions;
  menuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
  state: AccountCardState;
  vm: AccountCardViewModel;
  compact: boolean;
}

/** 账号卡片右侧的切换、刷新和更多操作。紧凑卡用 13px，完整卡用 14px。 */
export function AccountCardActionsCluster({
  actions, menuOpen, setMenuOpen, state, vm, compact,
}: AccountCardControlsProps) {
  const {
    t,
    isRefreshingNow,
    switchFeedback,
    feedbackIcon,
    isSwitching,
    isAnyActive,
    isAuthFailed,
    isSuspended,
    refreshFeedback,
    s,
  } = vm;
  const iconSize = compact ? 13 : 14;

  return (
    <div
      className={`flex shrink-0 items-center gap-0.5 transition-opacity duration-150 ${
        menuOpen || isSwitching || isRefreshingNow
          ? 'opacity-100'
          : 'opacity-75 group-hover/card:opacity-100 group-focus-within/card:opacity-100'
      }`}
    >
      <CardActionButton
        size={compact ? 'sm' : undefined}
        animationSize={compact ? iconSize : undefined}
        animation={switchFeedback ? undefined : repeat}
        interaction="click-replay"
        icon={switchFeedback ? feedbackIcon(switchFeedback) : <Repeat size={iconSize} />}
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
        size={compact ? 'sm' : undefined}
        animationSize={compact ? iconSize : undefined}
        animation={isRefreshingNow || refreshFeedback ? undefined : refresh}
        interaction="click-replay"
        icon={refreshFeedback ? feedbackIcon(refreshFeedback) : <RefreshIcon size={iconSize} />}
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
          size={compact ? 'sm' : undefined}
          animationSize={compact ? iconSize : undefined}
          animation={moreVertical}
          interaction="hover"
          icon={<MoreVertIcon size={iconSize} />}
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
          isAuthFailed={isAuthFailed}
          isSuspended={isSuspended}
          hasNote={Boolean(vm.account.customNote?.trim())}
          bankedResetCount={vm.bankedResetSummary.activeCount}
          ultraTier={vm.tierBadge?.tier === 'ULTRA' ? (vm.tierBadge.ultraTier ?? null) : null}
        />
      </div>
    </div>
  );
}

import { useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { EllipsisVertical, Globe, KeyRound, Power, RefreshCw, Repeat } from 'lucide-react';
import type { AccountCardActions, AccountCardState } from '../../../domain/quota/types';
import { BrowserBrandIcon } from '../../../components/browser/BrowserBrandIcon';
import {
  resolveAccountBindingTarget,
  resolveEffectiveTarget,
  resolveTargetDisplay,
} from '../../../domain/browser/targetDisplay';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { notify } from '../../../stores/useNotificationStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { CardActionButton } from './AccountCardActionButtons';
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

function useAccountBrowserToggle(accountId: string, menuOpen: boolean, s: AccountCardViewModel['s'], t: AccountCardViewModel['t']) {
  const [busy, setBusy] = useState(false);
  const display = useBrowserProfileStore(useShallow(({ snapshot }) => {
    const bound = resolveAccountBindingTarget(snapshot, accountId);
    const target = bound ?? resolveEffectiveTarget(snapshot);
    const info = resolveTargetDisplay(snapshot, target, s.browserSystemDefault);
    return {
      label: info.label,
      shortLabel: info.shortLabel,
      browserId: info.browserId,
      hasBoundBrowser: Boolean(bound && info.browserId),
      runningManagedId: info.isRunning ? info.managedProfileId : undefined,
      // 打开的重新授权菜单还展示浏览器名称，快照更新时同步刷新。
      menuSnapshot: menuOpen ? snapshot : null,
    };
  }));
  const { runningManagedId } = display;

  const toggle = () => {
    if (busy) return;
    setBusy(true);
    const task = runningManagedId
      ? useBrowserProfileStore
          .getState()
          .closeManagedProfile(runningManagedId)
          .then(() => notify.success(t('browserToastClosed', { name: display.shortLabel })))
          .catch((err: unknown) =>
            notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError })),
          )
      : useBrowserProfileStore.getState().launchBrowserSession({ accountId, silentSuccess: true }).then(() => undefined);
    void task.finally(() => setBusy(false));
  };

  const tooltip = runningManagedId
    ? t('browserChipCloseTooltip', { target: display.shortLabel })
    : t('browserChipOpenTooltip', { target: display.label });

  return {
    busy,
    isRunning: Boolean(runningManagedId),
    hasBoundBrowser: display.hasBoundBrowser,
    browserId: display.browserId,
    tooltip,
    toggle,
  };
}

/** 账号卡片右侧的浏览器开关、切换、刷新和更多操作。紧凑卡用 13px，完整卡用 14px。 */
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
  const needsReauth = vm.account.needsAICodeReauth;
  const browser = useAccountBrowserToggle(vm.account.id, menuOpen, s, t);

  return (
    <div
      className={`flex shrink-0 items-center gap-0.5 transition-opacity duration-150 ${
        menuOpen || isSwitching || isRefreshingNow || browser.isRunning
          ? 'opacity-100'
          : 'opacity-75 group-hover/card:opacity-100 group-focus-within/card:opacity-100'
      }`}
    >
      <CardActionButton
        size={compact ? 'sm' : undefined}
        icon={
          browser.isRunning ? (
            <Power size={iconSize} style={{ color: 'var(--studio-status-warning)' }} />
          ) : browser.hasBoundBrowser ? (
            <BrowserBrandIcon browserId={browser.browserId} size={iconSize} />
          ) : (
            <Globe size={iconSize} />
          )
        }
        tooltip={browser.tooltip}
        enabled={!browser.busy}
        onClick={browser.toggle}
      />

      <CardActionButton
        size={compact ? 'sm' : undefined}
        icon={switchFeedback ? feedbackIcon(switchFeedback) : needsReauth
          ? <KeyRound size={iconSize} color="var(--studio-status-warning)" />
          : <Repeat size={iconSize} />}
        rotating={switchFeedback ? switchFeedback.kind == null : isSwitching}
        tooltip={
          switchFeedback?.message ??
          (needsReauth ? t('accountsAICodeRequired') : isAnyActive ? t('accountsSyncToOtherHost') : t('accountsSetAsActiveTooltip'))
        }
        enabled={!isSwitching}
        onClick={actions.onSetActive}
      />

      <CardActionButton
        size={compact ? 'sm' : undefined}
        icon={refreshFeedback ? feedbackIcon(refreshFeedback) : <RefreshCw size={iconSize} />}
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
          icon={<EllipsisVertical size={iconSize} />}
          tooltip={menuOpen ? '' : t('accountsMoreActionsTooltip')}
          onClick={() => setMenuOpen(true)}
        />
        <AccountCardMenu
          accountId={vm.account.id}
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

import React from 'react';
import type { BrowserEnvironmentSnapshot } from '../../../types/ipc';
import type { TranslationContext } from '../../../i18n';
import { ArrowUpRight, ExternalLink, Globe, Key, Link2, Zap, Network, Power, Trash2, Tags, Pin, Braces, Ticket, ShieldCheck, NotebookPen, Sparkles } from 'lucide-react';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider, StudioMenuSectionLabel } from '../../../components/ui/StudioMenu';
import { BrowserBrandIcon } from '../../../components/browser/BrowserBrandIcon';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { notify } from '../../../stores/useNotificationStore';
import { maskTextEmails } from '../../../utils/privacy';
import { readErrorMessage } from '../../../utils/errorMessage';
import { resolveEffectiveTarget, resolveTargetDisplay, type BrowserTargetDisplay } from '../../../domain/browser/targetDisplay';
import type { AccountCardActions, AccountCardState, UltraTier } from '../../../domain/quota/types';

function closeThen(onClose: () => void, action: () => void) {
  return () => {
    onClose();
    action();
  };
}

function AccountMenuGroup({ label, children, wide = false }: {
  label: string;
  children: React.ReactNode;
  wide?: boolean;
}) {
  if (!React.Children.toArray(children).length) return null;
  return (
    <div role="group" aria-label={label} className={wide ? 'col-span-full' : 'min-w-0'}>
      <StudioMenuSectionLabel text={label} />
      <div className={wide ? 'grid gap-x-2 min-[352px]:grid-cols-2' : 'flex flex-col'}>
        {children}
      </div>
    </div>
  );
}

function renderReauthAction(
  snapshot: BrowserEnvironmentSnapshot | null, display: BrowserTargetDisplay,
  s: TranslationContext['s'], privacy: boolean, onClick: () => void,
) {
  const browserName = snapshot?.browsers.find((item) => item.id === display.browserId)?.name;
  const target = snapshot ? maskTextEmails(display.shortLabel, privacy) : s.browserPendingTarget;
  return (
    <StudioDropdownMenuItem
      className="mb-1 min-h-11 shrink-0 bg-[var(--md-sys-color-primary)]/7 hover:bg-[var(--md-sys-color-primary)]/14! focus-visible:bg-[var(--md-sys-color-primary)]/14"
      leadingIcon={<BrowserBrandIcon browserId={display.browserId} size={21} />}
      text={
        <span className="flex items-center justify-between gap-3 whitespace-normal">
          <span className="min-w-0 flex-1 [contain:inline-size] wrap-anywhere">
            <span className="block text-xs font-semibold leading-4">{target}</span>
            {browserName && browserName !== display.shortLabel && (
              <span className="block text-[11px] leading-[15px] text-[var(--studio-text-muted)]">
                {maskTextEmails(browserName, privacy)}
              </span>
            )}
          </span>
          <span className="flex max-w-[48%] items-center gap-1 wrap-anywhere font-semibold text-[var(--studio-text-accent)]">
            {s.accountsBrowserReauth}
            <ArrowUpRight size={14} className="shrink-0" />
          </span>
        </span>
      }
      onClick={onClick}
    />
  );
}

/** 账号卡片下拉菜单（常规与精简模式共享） */
export const AccountCardMenu: React.FC<{
  accountId: string;
  open: boolean;
  onClose: () => void;
  actions: AccountCardActions;
  state: AccountCardState;
  s: TranslationContext['s'];
  t: TranslationContext['t'];
  isAuthFailed?: boolean;
  isSuspended?: boolean;
  hasNote?: boolean;
  bankedResetCount?: number;
  ultraTier?: UltraTier | null;
}> = ({ accountId, open, onClose, actions, state, s, t, isAuthFailed = false, isSuspended = false, hasNote = false, bankedResetCount = 0, ultraTier = null }) => {
  if (!open) return <StudioDropdownMenu open={false} onClose={onClose}>{null}</StudioDropdownMenu>;
  const isRefreshing = state.isRefreshing ?? false;
  const isCheckingAvailability = state.isCheckingAvailability ?? false;

  const snapshot = useBrowserProfileStore.getState().snapshot;
  const target = resolveEffectiveTarget(snapshot, accountId);
  const display = resolveTargetDisplay(snapshot, target, s.browserSystemDefault);

  return (
    <StudioDropdownMenu
      open={open} onClose={onClose} align="right" minWidth={200}
      className="w-max max-w-[min(448px,calc(100vw-16px))] px-1 [&_.truncate]:whitespace-normal"
    >
      {actions.onReauth && renderReauthAction(
        snapshot, display, s, Boolean(state.isPrivacyMode), closeThen(onClose, () => actions.onReauth?.(true)),
      )}
      <div className="grid shrink-0 gap-x-2 gap-y-1 min-w-[min(348px,calc(100vw-26px))] min-[352px]:grid-cols-2 [&_.studio-action-icon]:text-[var(--studio-text-muted)] [&_button]:py-[5px]">
        <AccountMenuGroup label={s.accountsMenuManage}>
          {actions.onTogglePin && (
            <StudioDropdownMenuItem
              text={t(state.isPinned ? 'accountsUnpinAccount' : 'accountsPinAccount')}
              leadingIcon={<Pin fill={state.isPinned ? 'currentColor' : 'none'} size={14} />}
              onClick={closeThen(onClose, actions.onTogglePin)}
            />
          )}
          {actions.onManageTags && (
            <StudioDropdownMenuItem
              text={s.accountsTagManage}
              leadingIcon={<Tags size={14} />}
              onClick={closeThen(onClose, actions.onManageTags)}
            />
          )}
          <StudioDropdownMenuItem
            text={s.accountsCopyToken}
            leadingIcon={<Key size={14} />}
            onClick={closeThen(onClose, actions.onCopyToken)}
          />
          {renderNoteMenuItems({ hasNote, t, onClose, actions })}
        </AccountMenuGroup>
        <AccountMenuGroup label={s.accountsMenuBrowser}>
          {renderBrowserMenuItems({ accountId, s, t, onClose, actions, display })}
          {actions.onConfigureProxy && (
            <StudioDropdownMenuItem
              text={s.accountsProxyConfigTitle}
              leadingIcon={<Network size={14} />}
              onClick={closeThen(onClose, actions.onConfigureProxy)}
            />
          )}
        </AccountMenuGroup>
        <AccountMenuGroup label={s.accountsMenuQuota} wide>
          {renderAvailabilityMenuItem({ isRefreshing, isCheckingAvailability, isAuthFailed, t, onClose, actions })}
          {!isSuspended && actions.onWake && (
            <StudioDropdownMenuItem
              text={s.accountsWakeMenuLabel}
              leadingIcon={<Zap size={14} />}
              onClick={closeThen(onClose, actions.onWake)}
            />
          )}
          {!isSuspended && bankedResetCount > 0 && actions.onOpenBankedResets && (
            <StudioDropdownMenuItem
              text={s.accountsBankedResetAction}
              leadingIcon={<Ticket size={14} />}
              onClick={closeThen(onClose, actions.onOpenBankedResets)}
            />
          )}
          {ultraTier && actions.onSelectUltraTier && (
            <StudioDropdownMenuItem
              text={t(ultraTier === '20x' ? 'accountsUltraTierSwitchTo5xMenu' : 'accountsUltraTierSwitchTo20xMenu')}
              leadingIcon={<Sparkles size={14} />}
              onClick={closeThen(onClose, () => actions.onSelectUltraTier?.(ultraTier === '20x' ? '5x' : '20x'))}
            />
          )}
          {state.isDebugMode && actions.onDebugAPI && (
            <StudioDropdownMenuItem
              text={t('accountsDebugApiMenu')}
              leadingIcon={<Braces size={14} />}
              onClick={closeThen(onClose, actions.onDebugAPI)}
            />
          )}
        </AccountMenuGroup>
      </div>
      <StudioMenuDivider className="shrink-0" />
      <StudioDropdownMenuItem
        text={s.accountsDeleteThisTooltip}
        isDestructive
        leadingIcon={<Trash2 size={14} />}
        onClick={closeThen(onClose, actions.onDelete)}
      />
    </StudioDropdownMenu>
  );
};

function renderBrowserMenuItems(params: {
  accountId: string;
  display: BrowserTargetDisplay;
  s: TranslationContext['s'];
  t: TranslationContext['t'];
  onClose: () => void;
  actions: AccountCardActions;
}) {
  const { accountId, s, t, onClose, actions, display } = params;
  const runningManagedId = display.isRunning ? display.managedProfileId : undefined;

  return (
    <>
      <StudioDropdownMenuItem
        text={s.browserActionOpenBrowser}
        leadingIcon={<ExternalLink size={14} />}
        onClick={closeThen(onClose, () => {
          void useBrowserProfileStore.getState().launchBrowserSession({ accountId, silentSuccess: true });
        })}
      />
      {runningManagedId && (
        <StudioDropdownMenuItem
          text={s.browserActionCloseBrowser}
          leadingIcon={<Power size={14} />}
          onClick={closeThen(onClose, () => {
            void useBrowserProfileStore
              .getState()
              .closeManagedProfile(runningManagedId)
              .then(() => notify.success(t('browserToastClosed', { name: display.shortLabel })))
              .catch((err: unknown) =>
                notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError })),
              );
          })}
        />
      )}
      {actions.onOpenQuickLinks && (
        <StudioDropdownMenuItem
          text={s.browserActionQuickLinks}
          leadingIcon={<Link2 size={14} />}
          onClick={closeThen(onClose, actions.onOpenQuickLinks)}
        />
      )}
      {actions.onConfigureBrowser && (
        <StudioDropdownMenuItem
          text={s.browserAccountMenuLabel}
          leadingIcon={<Globe size={14} />}
          onClick={closeThen(onClose, actions.onConfigureBrowser)}
        />
      )}
    </>
  );
}

function renderNoteMenuItems(params: {
  hasNote: boolean;
  t: TranslationContext['t'];
  onClose: () => void;
  actions: AccountCardActions;
}) {
  const { hasNote, t, onClose, actions } = params;
  if (!actions.onEditNote && !(hasNote && actions.onDeleteNote)) return null;
  return (
    <>
      {actions.onEditNote && (
        <StudioDropdownMenuItem
          text={t(hasNote ? 'accountsNoteEditAction' : 'accountsNoteAddAction')}
          leadingIcon={<NotebookPen size={14} />}
          onClick={closeThen(onClose, () => actions.onEditNote?.(null))}
        />
      )}
      {hasNote && actions.onDeleteNote && (
        <StudioDropdownMenuItem
          text={t('accountsNoteDeleteAction')}
          className="hover:text-[var(--studio-status-error)]! focus-visible:text-[var(--studio-status-error)]!"
          leadingIcon={<Trash2 size={14} />}
          onClick={closeThen(onClose, actions.onDeleteNote)}
        />
      )}
    </>
  );
}

function renderAvailabilityMenuItem(params: {
  isRefreshing: boolean;
  isCheckingAvailability: boolean;
  isAuthFailed: boolean;
  t: TranslationContext['t'];
  onClose: () => void;
  actions: AccountCardActions;
}) {
  const { isRefreshing, isCheckingAvailability, isAuthFailed, t, onClose, actions } = params;
  if (!actions.onCheckAvailability) return null;
  return (
    <StudioDropdownMenuItem
      text={isCheckingAvailability ? t('accountsCheckingAvailabilityMenuLabel') : t('accountsCheckAvailabilityMenuLabel')}
      disabled={isRefreshing || isCheckingAvailability || isAuthFailed}
      leadingIcon={<ShieldCheck size={14} />}
      onClick={closeThen(onClose, actions.onCheckAvailability)}
    />
  );
}

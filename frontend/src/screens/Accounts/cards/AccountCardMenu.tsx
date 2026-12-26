import React from 'react';
import type { TranslationContext } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { Bot, ExternalLink, Globe, Key, Link2, Zap, Network, Power, Trash2, Tags, Pin, Braces, Ticket, ShieldCheck, NotebookPen, Sparkles } from 'lucide-react';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../../../components/ui/StudioMenu';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { notify } from '../../../stores/useNotificationStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { resolveEffectiveTarget, resolveTargetDisplay } from '../../../domain/browser/targetDisplay';
import type { AccountCardActions, AccountCardState, UltraTier } from '../../../domain/quota/types';

function closeThen(onClose: () => void, action: () => void) {
  return () => {
    onClose();
    action();
  };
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
  // 旧版和导入数据的 ID 可能是邮箱，只允许 Studio 生成的本机标识进入提示词。
  const safeId = /^acc_(?:[a-f0-9]{16}|[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12})$/i.test(accountId);
  const isRefreshing = state.isRefreshing ?? false;
  const isCheckingAvailability = state.isCheckingAvailability ?? false;

  return (
    <StudioDropdownMenu open={open} onClose={onClose} align="right" minWidth={200}>
      <StudioDropdownMenuItem
        text={s.assistantCopyCheck}
        leadingIcon={<Bot size={16} />}
        onClick={closeThen(onClose, () => void copyTextToClipboard(
          safeId ? t('assistantAccountCheck', { id: accountId }) : s.assistantAccountChoose, s.assistantCheckCopied,
        ))}
      />
      {actions.onTogglePin && (
        <StudioDropdownMenuItem
          text={t(state.isPinned ? 'accountsUnpinAccount' : 'accountsPinAccount')}
          leadingIcon={<Pin fill={state.isPinned ? 'currentColor' : 'none'} size={16} />}
          onClick={closeThen(onClose, actions.onTogglePin)}
        />
      )}
      {actions.onManageTags && (
        <StudioDropdownMenuItem
          text={s.accountsTagManage}
          leadingIcon={<Tags size={16} />}
          onClick={closeThen(onClose, actions.onManageTags)}
        />
      )}
      {renderNoteMenuItems({ hasNote, t, onClose, actions })}
      {ultraTier && actions.onSelectUltraTier && (
        <StudioDropdownMenuItem
          text={t(ultraTier === '20x' ? 'accountsUltraTierSwitchTo5xMenu' : 'accountsUltraTierSwitchTo20xMenu')}
          leadingIcon={<Sparkles size={16} />}
          onClick={closeThen(onClose, () => actions.onSelectUltraTier?.(ultraTier === '20x' ? '5x' : '20x'))}
        />
      )}
      <StudioDropdownMenuItem
        text={s.accountsCopyToken}
        leadingIcon={<Key size={16} />}
        onClick={closeThen(onClose, actions.onCopyToken)}
      />
      {renderAvailabilityMenuItem({ isRefreshing, isCheckingAvailability, isAuthFailed, t, onClose, actions })}
      {!isSuspended && actions.onWake && (
        <StudioDropdownMenuItem
          text={s.accountsWakeMenuLabel}
          leadingIcon={<Zap size={16} />}
          onClick={closeThen(onClose, actions.onWake)}
        />
      )}
      {!isSuspended && bankedResetCount > 0 && actions.onOpenBankedResets && (
        <StudioDropdownMenuItem
          text={s.accountsBankedResetAction}
          leadingIcon={<Ticket size={16} />}
          onClick={closeThen(onClose, actions.onOpenBankedResets)}
        />
      )}
      {actions.onConfigureProxy && (
        <StudioDropdownMenuItem
          text={s.accountsProxyConfigTitle}
          leadingIcon={<Network size={16} />}
          onClick={closeThen(onClose, actions.onConfigureProxy)}
        />
      )}
      {renderBrowserMenuItems({ accountId, s, t, onClose, actions })}
      {state.isDebugMode && actions.onDebugAPI && (
        <StudioDropdownMenuItem
          text={t('accountsDebugApiMenu')}
          leadingIcon={<Braces size={16} />}
          onClick={closeThen(onClose, actions.onDebugAPI)}
        />
      )}
      <StudioMenuDivider />
      <StudioDropdownMenuItem
        text={s.accountsDeleteThisTooltip}
        isDestructive
        leadingIcon={<Trash2 size={16} />}
        onClick={closeThen(onClose, actions.onDelete)}
      />
    </StudioDropdownMenu>
  );
};

function renderBrowserMenuItems(params: {
  accountId: string;
  s: TranslationContext['s'];
  t: TranslationContext['t'];
  onClose: () => void;
  actions: AccountCardActions;
}) {
  const { accountId, s, t, onClose, actions } = params;
  const snapshot = useBrowserProfileStore.getState().snapshot;
  const effectiveTarget = resolveEffectiveTarget(snapshot, accountId);
  const display = resolveTargetDisplay(snapshot, effectiveTarget, s.browserSystemDefault);
  const runningManagedId = display.isRunning ? display.managedProfileId : undefined;

  return (
    <>
      <StudioDropdownMenuItem
        text={s.browserActionOpenBrowser}
        leadingIcon={<ExternalLink size={16} />}
        onClick={closeThen(onClose, () => {
          void useBrowserProfileStore.getState().launchBrowserSession({ accountId });
        })}
      />
      {runningManagedId && (
        <StudioDropdownMenuItem
          text={s.browserActionCloseBrowser}
          leadingIcon={<Power size={16} />}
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
          leadingIcon={<Link2 size={16} />}
          onClick={closeThen(onClose, actions.onOpenQuickLinks)}
        />
      )}
      {actions.onConfigureBrowser && (
        <StudioDropdownMenuItem
          text={s.browserAccountMenuLabel}
          leadingIcon={<Globe size={16} />}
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
          leadingIcon={<NotebookPen size={16} />}
          onClick={closeThen(onClose, () => actions.onEditNote?.(null))}
        />
      )}
      {hasNote && actions.onDeleteNote && (
        <StudioDropdownMenuItem
          text={t('accountsNoteDeleteAction')}
          isDestructive
          leadingIcon={<Trash2 size={16} />}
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
      leadingIcon={<ShieldCheck size={16} />}
      onClick={closeThen(onClose, actions.onCheckAvailability)}
    />
  );
}

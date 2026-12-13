import React from 'react';
import type { TranslationContext } from '../../../i18n';
import { Key, Zap, Network, Trash2, Tags, Pin, Braces, Ticket, ShieldCheck, NotebookPen, Sparkles } from 'lucide-react';
import bookmark from 'react-useanimations/lib/bookmark';
import tag from 'react-useanimations/lib/tag';
import key from 'react-useanimations/lib/key';
import zap from 'react-useanimations/lib/zap';
import globe from 'react-useanimations/lib/globe';
import trash2 from 'react-useanimations/lib/trash2';
import code from 'react-useanimations/lib/code';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../../../components/ui/StudioMenu';
import type { AccountCardActions, AccountCardState, UltraTier } from '../../../domain/quota/types';

function closeThen(onClose: () => void, action: () => void) {
  return () => {
    onClose();
    action();
  };
}

/** 账号卡片下拉菜单（常规与精简模式共享） */
export const AccountCardMenu: React.FC<{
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
}> = ({ open, onClose, actions, state, s, t, isAuthFailed = false, isSuspended = false, hasNote = false, bankedResetCount = 0, ultraTier = null }) => {
  if (!open) return <StudioDropdownMenu open={false} onClose={onClose}>{null}</StudioDropdownMenu>;
  const isRefreshing = state.isRefreshing ?? false;
  const isCheckingAvailability = state.isCheckingAvailability ?? false;

  return (
    <StudioDropdownMenu open={open} onClose={onClose} align="right" minWidth={200}>
      {actions.onTogglePin && (
        <StudioDropdownMenuItem
          text={t(state.isPinned ? 'accountsUnpinAccount' : 'accountsPinAccount')}
          animation={bookmark}
          interaction="hover"
          active={state.isPinned}
          leadingIcon={<Pin size={16} />}
          onClick={closeThen(onClose, actions.onTogglePin)}
        />
      )}
      {actions.onManageTags && (
        <StudioDropdownMenuItem
          text={s.accountsTagManage}
          animation={tag}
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
        animation={key}
        leadingIcon={<Key size={16} />}
        onClick={closeThen(onClose, actions.onCopyToken)}
      />
      {renderAvailabilityMenuItem({ isRefreshing, isCheckingAvailability, isAuthFailed, t, onClose, actions })}
      {!isSuspended && actions.onWake && (
        <StudioDropdownMenuItem
          text={s.accountsWakeMenuLabel}
          animation={zap}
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
          animation={globe}
          leadingIcon={<Network size={16} />}
          onClick={closeThen(onClose, actions.onConfigureProxy)}
        />
      )}
      {state.isDebugMode && actions.onDebugAPI && (
        <StudioDropdownMenuItem
          text={t('accountsDebugApiMenu')}
          animation={code}
          leadingIcon={<Braces size={16} />}
          onClick={closeThen(onClose, actions.onDebugAPI)}
        />
      )}
      <StudioMenuDivider />
      <StudioDropdownMenuItem
        text={s.accountsDeleteThisTooltip}
        isDestructive
        animation={trash2}
        leadingIcon={<Trash2 size={16} />}
        onClick={closeThen(onClose, actions.onDelete)}
      />
    </StudioDropdownMenu>
  );
};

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

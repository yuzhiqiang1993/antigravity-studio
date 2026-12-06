import React from 'react';
import type { TranslationContext } from '../../../i18n';
import { Key, Zap, Network, Trash2, Tags, Repeat, Pin, Braces, Ticket, ShieldCheck, NotebookPen } from 'lucide-react';
import repeat from 'react-useanimations/lib/repeat';
import refresh from 'react-useanimations/lib/refresh';
import bookmark from 'react-useanimations/lib/bookmark';
import tag from 'react-useanimations/lib/tag';
import key from 'react-useanimations/lib/key';
import zap from 'react-useanimations/lib/zap';
import globe from 'react-useanimations/lib/globe';
import trash2 from 'react-useanimations/lib/trash2';
import code from 'react-useanimations/lib/code';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../../../components/ui/StudioMenu';
import { RefreshIcon } from '../../../components/icons/StudioIcons';
import type { AccountCardActions, AccountCardState } from '../../../domain/quota/types';

/** 账号卡片下拉菜单（常规与精简模式共享） */
export const AccountCardMenu: React.FC<{
  open: boolean;
  onClose: () => void;
  actions: AccountCardActions;
  state: AccountCardState;
  s: TranslationContext['s'];
  t: TranslationContext['t'];
  includeActions?: boolean;
  isAuthFailed?: boolean;
  isSuspended?: boolean;
  hasNote?: boolean;
  bankedResetCount?: number;
}> = ({ open, onClose, actions, state, s, t, includeActions = false, isAuthFailed = false, isSuspended = false, hasNote = false, bankedResetCount = 0 }) => {
  const isIdeActive = state.isIdeActive ?? false;
  const isAppCliActive = state.isAppCliActive ?? false;
  const isAppActive = state.isAppActive ?? false;
  const isAnyActive = isIdeActive || isAppCliActive || isAppActive;
  const isSwitching = state.isSwitching ?? false;
  const isRefreshing = state.isRefreshing ?? false;
  const isCheckingAvailability = state.isCheckingAvailability ?? false;

  return (
    <StudioDropdownMenu open={open} onClose={onClose} align="right" minWidth={200}>
      {includeActions && (
        <>
          <StudioDropdownMenuItem
            text={isAnyActive ? t('accountsSyncToOtherHost') : t('accountsSetAsActiveTooltip')}
            animation={repeat}
            leadingIcon={<Repeat size={16} />}
            disabled={isSwitching}
            onClick={() => {
              onClose();
              actions.onSetActive();
            }}
          />
          {renderRefreshMenuItem(isRefreshing, t, onClose, actions)}
          <StudioMenuDivider />
        </>
      )}
      {actions.onTogglePin && (
        <StudioDropdownMenuItem
          text={t(state.isPinned ? 'accountsUnpinAccount' : 'accountsPinAccount')}
          animation={bookmark}
          interaction="hover"
          active={state.isPinned}
          leadingIcon={<Pin size={16} />}
          onClick={() => {
            onClose();
            actions.onTogglePin?.();
          }}
        />
      )}
      {actions.onManageTags && (
        <StudioDropdownMenuItem
          text={s.accountsTagManage}
          animation={tag}
          leadingIcon={<Tags size={16} />}
          onClick={() => {
            onClose();
            actions.onManageTags?.();
          }}
        />
      )}
      {renderNoteMenuItems({ hasNote, t, onClose, actions })}
      <StudioDropdownMenuItem
        text={s.accountsCopyToken}
        animation={key}
        leadingIcon={<Key size={16} />}
        onClick={() => {
          onClose();
          actions.onCopyToken();
        }}
      />
      {renderAvailabilityMenuItem({ isRefreshing, isCheckingAvailability, isAuthFailed, t, onClose, actions })}
      {!isSuspended && actions.onWake && (
        <StudioDropdownMenuItem
          text={s.accountsWakeMenuLabel}
          animation={zap}
          leadingIcon={<Zap size={16} />}
          onClick={() => {
            onClose();
            actions.onWake?.();
          }}
        />
      )}
      {!isSuspended && bankedResetCount > 0 && actions.onOpenBankedResets && (
        <StudioDropdownMenuItem
          text={s.accountsBankedResetAction}
          leadingIcon={<Ticket size={16} />}
          onClick={() => {
            onClose();
            actions.onOpenBankedResets?.();
          }}
        />
      )}
      {actions.onConfigureProxy && (
        <StudioDropdownMenuItem
          text={s.accountsProxyConfigTitle}
          animation={globe}
          leadingIcon={<Network size={16} />}
          onClick={() => {
            onClose();
            actions.onConfigureProxy?.();
          }}
        />
      )}
      {state.isDebugMode && actions.onDebugAPI && (
        <StudioDropdownMenuItem
          text={t('accountsDebugApiMenu')}
          animation={code}
          leadingIcon={<Braces size={16} />}
          onClick={() => {
            onClose();
            actions.onDebugAPI?.();
          }}
        />
      )}
      <StudioMenuDivider />
      <StudioDropdownMenuItem
        text={s.accountsDeleteThisTooltip}
        isDestructive
        animation={trash2}
        leadingIcon={<Trash2 size={16} />}
        onClick={() => {
          onClose();
          actions.onDelete();
        }}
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
          onClick={() => {
            onClose();
            actions.onEditNote?.(null);
          }}
        />
      )}
      {hasNote && actions.onDeleteNote && (
        <StudioDropdownMenuItem
          text={t('accountsNoteDeleteAction')}
          isDestructive
          leadingIcon={<Trash2 size={16} />}
          onClick={() => {
            onClose();
            actions.onDeleteNote?.();
          }}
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
      onClick={() => {
        onClose();
        actions.onCheckAvailability?.();
      }}
    />
  );
}

function renderRefreshMenuItem(isRefreshing: boolean, t: TranslationContext['t'], onClose: () => void, actions: AccountCardActions) {
  return <StudioDropdownMenuItem
    text={isRefreshing ? t('accountsRefreshingTooltip') : t('accountsRefreshThisTooltip')}
    animation={isRefreshing ? undefined : refresh}
    leadingIcon={<RefreshIcon
      size={16}
      className={isRefreshing ? 'animate-spin' : undefined}
      style={{
        color: isRefreshing ? 'var(--md-sys-color-primary, #0284C7)' : undefined,
      }} />}
    disabled={isRefreshing}
    onClick={() => {
      onClose();
      actions.onRefresh();
    }} />;
}

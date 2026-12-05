import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import {
  Zap,
  Copy,
  FolderOpen, Trash2,
  Tags,
  Link2
} from 'lucide-react';
import {
  RefreshIcon, MoreVertIcon
} from '../../../components/icons/StudioIcons';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuSectionLabel, StudioMenuDivider } from '../../../components/ui/StudioMenu';
import type { I18nDictionary } from '../../../i18n';

export interface AccountMoreMenuProps {
  isWakeRunning: boolean;
  wakeFinishedCount: number;
  wakeTotalCount: number;
  onOpenWakeDialog: () => void;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
  onManageTags: () => void;
  onOpenQuickLinks?: () => void;
  onCleanInvalidAccounts?: () => void;
}

export interface AccountMoreMenuToolbarState {
  moreMenuOpen: boolean;
  setMoreMenuOpen: (open: boolean) => void;
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string;
  validAccountCount: number;
}

export function renderMoreTrigger(
  { isWakeRunning, wakeFinishedCount, wakeTotalCount }: AccountMoreMenuProps,
  { setMoreMenuOpen, t, moreMenuOpen }: AccountMoreMenuToolbarState
) {
  return (
    <StudioIconButton
      variant="text"
      size={36}
      onClick={() => setMoreMenuOpen(true)}
      tooltip={
        isWakeRunning
          ? t('accountsWakeStatusRunning', {
            current: wakeFinishedCount,
            total: wakeTotalCount,
          })
          : t('accountsMoreActionsTooltip')
      }
      animation={isWakeRunning ? refresh : moreVertical}
      interaction={isWakeRunning ? undefined : 'hover-replay'}
      playing={isWakeRunning}
      strokeColor={
        moreMenuOpen || isWakeRunning
          ? 'var(--md-sys-color-primary, #0284C7)'
          : 'var(--studio-icon-base, #334155)'
      }
      icon={
        isWakeRunning ? (
          <RefreshIcon size={16} className="animate-spin" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
        ) : (
          <MoreVertIcon
            size={18}
            style={{
              color: moreMenuOpen
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'var(--studio-icon-base, #334155)',
            }}
          />
        )
      }
    />
  );
}

export function renderMoreMenu(
  { isWakeRunning, wakeFinishedCount, wakeTotalCount, onOpenWakeDialog, onCopyAllAccounts,
    onExportAccountsToFile, onManageTags, onOpenQuickLinks, onCleanInvalidAccounts }: AccountMoreMenuProps,
  { moreMenuOpen, setMoreMenuOpen, t, validAccountCount }: AccountMoreMenuToolbarState
) {
  return (
    <StudioDropdownMenu
      open={moreMenuOpen}
      onClose={() => setMoreMenuOpen(false)}
      align="right"
      minWidth={240}
    >
      <StudioDropdownMenuItem
        text={t('accountsWakeTitle')}
        leadingIcon={<Zap size={16} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
        trailingText={
          isWakeRunning ? `${wakeFinishedCount}/${wakeTotalCount}` : null
        }
        onClick={() => {
          setMoreMenuOpen(false);
          onOpenWakeDialog();
        }}
      />

      <StudioMenuDivider />
      <StudioMenuSectionLabel text={t('accountsExportSectionHeader')} />

      <StudioDropdownMenuItem
        text={t('accountsExportCopyToClipboard')}
        disabled={validAccountCount === 0}
        trailingText={validAccountCount > 0 ? t('accountsExportCountBadge', { count: validAccountCount }) : null}
        leadingIcon={<Copy size={16} />}
        onClick={() => {
          setMoreMenuOpen(false);
          onCopyAllAccounts();
        }}
      />

      <StudioDropdownMenuItem
        text={t('accountsExportSaveJson')}
        disabled={validAccountCount === 0}
        leadingIcon={<FolderOpen size={16} />}
        onClick={() => {
          setMoreMenuOpen(false);
          onExportAccountsToFile();
        }}
      />

      <StudioMenuDivider />

      <StudioDropdownMenuItem
        text={t('accountsTagManage')}
        leadingIcon={<Tags size={16} />}
        onClick={() => {
          setMoreMenuOpen(false);
          onManageTags();
        }}
      />

      <StudioDropdownMenuItem
        text={t('accountsQuickLinksMenu')}
        leadingIcon={<Link2 size={16} />}
        onClick={() => {
          setMoreMenuOpen(false);
          onOpenQuickLinks?.();
        }}
      />

      {onCleanInvalidAccounts && (
        <>
          <StudioMenuDivider />
          <StudioDropdownMenuItem
            text={t('accountsCleanInvalidMenu')}
            isDestructive
            leadingIcon={<Trash2 size={16} />}
            onClick={() => {
              setMoreMenuOpen(false);
              onCleanInvalidAccounts();
            }}
          />
        </>
      )}
    </StudioDropdownMenu>
  );
}

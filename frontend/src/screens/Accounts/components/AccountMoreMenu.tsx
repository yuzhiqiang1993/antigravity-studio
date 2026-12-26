import {
  EllipsisVertical,
  Globe,
  Power,
  Zap,
  Copy,
  FolderOpen, Trash2,
  Tags,
  Link2,
  RefreshCw,
} from 'lucide-react';
import { AccountToolbarButton } from './AccountToolbarButton';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuSectionLabel, StudioMenuDivider } from '../../../components/ui/StudioMenu';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { notify } from '../../../stores/useNotificationStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import type { I18nDictionary } from '../../../i18n';

interface AccountMoreMenuProps {
  isWakeRunning: boolean;
  wakeFinishedCount: number;
  wakeTotalCount: number;
  onOpenWakeDialog: () => void;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
  onManageTags: () => void;
  onOpenBrowserProfiles?: () => void;
  onOpenQuickLinks?: () => void;
  onCleanInvalidAccounts?: () => void;
}

interface AccountMoreMenuToolbarState {
  moreMenuOpen: boolean;
  setMoreMenuOpen: (open: boolean) => void;
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string;
  validAccountCount: number;
}

async function closeAllBrowsersWithToast(
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string,
  unknownErr: string,
) {
  try {
    const closed = await useBrowserProfileStore.getState().closeAllManagedProfiles();
    notify.success(t('browserToastClosedAll', { count: closed }));
  } catch (err: unknown) {
    notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || unknownErr }));
  }
}

export function renderMoreTrigger(
  { isWakeRunning, wakeFinishedCount, wakeTotalCount }: AccountMoreMenuProps,
  { setMoreMenuOpen, t, moreMenuOpen }: AccountMoreMenuToolbarState
) {
  return (
    <AccountToolbarButton
      priority="extra"
      label={t('accountsMoreActionsTooltip')}
      aria-haspopup="menu"
      aria-expanded={moreMenuOpen}
      onClick={() => setMoreMenuOpen(true)}
      tooltip={
        isWakeRunning
          ? t('accountsWakeStatusRunning', {
            current: wakeFinishedCount,
            total: wakeTotalCount,
          })
          : t('accountsMoreActionsTooltip')
      }
      icon={
        isWakeRunning ? (
          <RefreshCw size={15} className="animate-spin" style={{ color: 'var(--md-sys-color-primary)' }} />
        ) : (
          <EllipsisVertical
            size={18}
            style={{
              color: moreMenuOpen
                ? 'var(--md-sys-color-primary)'
                : 'var(--studio-icon-base)',
            }}
          />
        )
      }
    />
  );
}

function renderBrowserMoreMenuItems(
  onOpenBrowserProfiles: (() => void) | undefined,
  setMoreMenuOpen: (open: boolean) => void,
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string,
) {
  const managedProfiles = useBrowserProfileStore.getState().snapshot?.managed_profiles ?? [];
  const runningBrowserCount = managedProfiles.filter((p) => p.is_running).length;
  return (
    <>
      {onOpenBrowserProfiles && (
        <StudioDropdownMenuItem
          text={t('browserTopMenuManage')}
          leadingIcon={<Globe size={16} />}
          onClick={() => {
            setMoreMenuOpen(false);
            onOpenBrowserProfiles();
          }}
        />
      )}
      {managedProfiles.length > 0 && (
        <StudioDropdownMenuItem
          text={t('browserTopMenuCloseAll')}
          disabled={runningBrowserCount === 0}
          trailingText={runningBrowserCount > 0 ? String(runningBrowserCount) : null}
          leadingIcon={<Power size={16} style={runningBrowserCount > 0 ? { color: 'var(--studio-status-warning)' } : undefined} />}
          onClick={() => {
            setMoreMenuOpen(false);
            void closeAllBrowsersWithToast(t, t('commonUnknownError'));
          }}
        />
      )}
    </>
  );
}

export function renderMoreMenu(
  { isWakeRunning, wakeFinishedCount, wakeTotalCount, onOpenWakeDialog, onCopyAllAccounts,
    onExportAccountsToFile, onManageTags, onOpenBrowserProfiles, onOpenQuickLinks, onCleanInvalidAccounts }: AccountMoreMenuProps,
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
        leadingIcon={<Zap size={16} style={{ color: 'var(--md-sys-color-primary)' }} />}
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

      {renderBrowserMoreMenuItems(onOpenBrowserProfiles, setMoreMenuOpen, t)}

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

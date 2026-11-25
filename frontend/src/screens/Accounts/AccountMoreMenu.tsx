import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import {
  Zap,
  Copy,
  FolderOpen, Trash2,
  Tags, GitBranch,
  Gift,
  Globe
} from 'lucide-react';
import {
  RefreshIcon, MoreVertIcon
} from '../../components/icons/StudioIcons';
import { StudioIconButton } from '../../components/StudioIconButton';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuSectionLabel, StudioMenuDivider } from '../../components/StudioMenu';
import { copyTextToClipboard } from '../../utils/clipboard';
import type { I18nDictionary } from '../../i18n';

export interface AccountMoreMenuProps {
  isWakeRunning: boolean;
  wakeFinishedCount: number;
  wakeTotalCount: number;
  onOpenWakeDialog: () => void;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
  onOpenModelDispatch?: () => void;
  onManageTags: () => void;
  onCleanInvalidAccounts?: () => void;
}

export interface AccountMoreMenuToolbarState {
  moreMenuOpen: boolean;
  setMoreMenuOpen: (open: boolean) => void;
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string;
  validAccountCount: number;
}

const ACCOUNT_PUBLIC_LINKS = [
  {
    url: 'https://me.developers.google.com/benefits',
    labelKey: 'accountsClaimProBenefitsMenu',
    copiedKey: 'accountsClaimProBenefitsCopied',
    Icon: Gift,
  },
  {
    url: 'https://policies.google.com/country-association-form',
    labelKey: 'accountsChangeCountryAssociationMenu',
    copiedKey: 'accountsChangeCountryAssociationCopied',
    Icon: Globe,
  },
] as const;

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
    onExportAccountsToFile, onOpenModelDispatch, onManageTags, onCleanInvalidAccounts }: AccountMoreMenuProps,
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

      {onOpenModelDispatch && (
        <StudioDropdownMenuItem
          text={t('accountsConfigureModelDispatch')}
          leadingIcon={<GitBranch size={16} />}
          onClick={() => {
            setMoreMenuOpen(false);
            onOpenModelDispatch();
          }}
        />
      )}

      <StudioDropdownMenuItem
        text={t('accountsTagManage')}
        leadingIcon={<Tags size={16} />}
        onClick={() => {
          setMoreMenuOpen(false);
          onManageTags();
        }}
      />

      {ACCOUNT_PUBLIC_LINKS.map(({ url, labelKey, copiedKey, Icon }) => (
        <StudioDropdownMenuItem
          key={url}
          text={t(labelKey)}
          leadingIcon={<Icon size={16} />}
          onClick={() => {
            setMoreMenuOpen(false);
            void copyTextToClipboard(url, t(copiedKey));
          }}
        />
      ))}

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

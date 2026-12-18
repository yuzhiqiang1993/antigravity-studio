import React from 'react';
import { clsx } from 'clsx';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { useTranslation } from '../../../i18n';
import type { SyncPreviewResult, SyncScopeConfig, SyncTargetStatus } from '../../../types/ipc';
import type { BackupDetailTab } from '../hooks/useBackupWorkspace';

interface BackupScopeCardsProps {
  activeTab: BackupDetailTab;
  onSelectTab: (tab: BackupDetailTab) => void;
  scope: SyncScopeConfig;
  onToggleScope: (patch: Partial<SyncScopeConfig>) => void;
  status: SyncTargetStatus | null;
  preview: SyncPreviewResult | null;
}

export const BackupScopeCards: React.FC<BackupScopeCardsProps> = ({
  activeTab,
  onSelectTab,
  scope,
  onToggleScope,
  status,
  preview,
}) => {
  const { t } = useTranslation();

  const totalAccounts = preview
    ? preview.accounts.length
    : status?.local_account_count ?? 0;
  const accountChanges = preview
    ? preview.accounts_added_local +
      preview.accounts_updated_local +
      preview.accounts_deleted_local +
      preview.accounts_pushed_remote +
      preview.accounts_deleted_remote
    : 0;

  const accountStat = preview && accountChanges > 0
    ? t('backupScopeAccountsStatChanges', { total: totalAccounts, changes: accountChanges })
    : t('backupScopeAccountsStat', { total: totalAccounts });

  const providerCount = status?.local_provider_count ?? 0;
  const routeCount = (status?.local_variant_count ?? 0) || (status?.local_binding_count ?? 0);
  const byokStat = t('backupScopeByokStat', { providers: providerCount, routes: routeCount });

  return (
    <section
      className="grid grid-cols-1 md:grid-cols-2 gap-3 pb-4 border-b shrink-0"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
    >
      <ScopeCard
        title={t('backupScopeAccountsTitle')}
        description={t('backupScopeAccountsDesc')}
        stat={accountStat}
        checked={scope.accounts}
        active={activeTab === 'accounts'}
        onToggleChecked={(checked) => onToggleScope({ accounts: checked })}
        onSelect={() => onSelectTab('accounts')}
      />
      <ScopeCard
        title={t('backupScopeByokTitle')}
        description={t('backupScopeByokDesc')}
        stat={byokStat}
        checked={scope.byok}
        active={activeTab === 'byok'}
        hasWarning={Boolean(preview?.byok.conflict)}
        onToggleChecked={(checked) => onToggleScope({ byok: checked })}
        onSelect={() => onSelectTab('byok')}
      />
    </section>
  );
};

interface ScopeCardProps {
  title: string;
  description: string;
  stat: string;
  checked: boolean;
  active: boolean;
  hasWarning?: boolean;
  onToggleChecked: (checked: boolean) => void;
  onSelect: () => void;
}

const ScopeCard: React.FC<ScopeCardProps> = ({
  title,
  description,
  stat,
  checked,
  active,
  hasWarning = false,
  onToggleChecked,
  onSelect,
}) => (
  <div
    role="tab"
    aria-selected={active}
    tabIndex={0}
    onClick={onSelect}
    onKeyDown={(e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        onSelect();
      }
    }}
    className={clsx(
      'flex items-start gap-3 rounded-xl border px-4 py-3.5 cursor-pointer transition-all duration-150 outline-none',
      !checked && 'opacity-55',
    )}
    style={{
      backgroundColor: active
        ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 38%, var(--md-sys-color-surface))'
        : 'var(--md-sys-color-surface-container-low)',
      borderColor: active
        ? 'var(--md-sys-color-primary)'
        : hasWarning
          ? 'var(--studio-badge-warning-border)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
    }}
  >
    <div className="pt-0.5">
      <StudioCheckbox
        checked={checked}
        onCheckedChange={onToggleChecked}
        aria-label={title}
      />
    </div>
    <div className="min-w-0 flex-1">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-sm font-semibold text-[var(--studio-text-primary)] truncate">
          {title}
        </span>
        <span
          className="text-xs font-semibold tabular-nums shrink-0"
          style={{ color: hasWarning ? 'var(--studio-badge-warning-fg)' : 'var(--studio-text-accent)' }}
        >
          {stat}
        </span>
      </div>
      <p className="mt-1 text-xs text-[var(--studio-text-tertiary)] leading-relaxed">
        {description}
      </p>
    </div>
  </div>
);

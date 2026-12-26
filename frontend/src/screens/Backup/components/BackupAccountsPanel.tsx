import React, { useMemo, useState } from 'react';
import { clsx } from 'clsx';
import { Search, Users, X } from 'lucide-react';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { StudioTierBadge } from '../../../components/ui/StudioTierBadge';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { resolveAccountTierBadge, sortAccountsByTier } from '../../../domain/quota/tierBadgeStyle';
import { maskEmail } from '../../../utils/privacy';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot, SyncPreviewResult } from '../../../types/ipc';
import type { BackupDetailTab } from '../hooks/useBackupWorkspace';
import { getSyncActionBadgeMeta } from '../lib/syncPresets';

type AccountsFilterMode = 'all' | 'changes' | 'up_to_date';

interface BackupAccountsPanelProps {
  preview: SyncPreviewResult | null;
  includeAccountBrowser: boolean;
  includeAccountProxy: boolean;
  activeTab: BackupDetailTab;
  onSelectTab: (tab: BackupDetailTab) => void;
  totalAccounts: number;
  byokBadge: string;
}

interface AccountRowModel {
  key: string;
  email: string;
  sub: string;
  subIsNote: boolean;
  tier?: string;
  ultraTier?: string;
  tags: string[];
  snapshot?: AccountQuotaSnapshot;
  isActive: boolean;
  hasRefreshToken: boolean;
  hasProxy: boolean;
  action: string;
  isChanged: boolean;
  browserAction?: string;
  browserNeedsConfirmation?: boolean;
}

const CHANGED_ACTIONS = new Set([
  'add_local',
  'update_local',
  'delete_local',
  'push_remote',
  'delete_remote',
  'conflict',
]);

function actionSortWeight(action: string): number {
  switch (action) {
    case 'conflict': return 0;
    case 'add_local': return 1;
    case 'update_local': return 2;
    case 'push_remote': return 3;
    case 'delete_local':
    case 'delete_remote': return 4;
    case 'skipped': return 5;
    default: return 6;
  }
}

function rowAction(item: SyncPreviewResult['accounts'][number]) {
  if (item.browser_action === 'conflict') return 'conflict';
  if (item.action !== 'up_to_date' || !item.browser_action) return item.action;
  if (item.browser_action === 'delete_local') return 'update_local';
  if (item.browser_action === 'delete_remote') return 'push_remote';
  return item.browser_action;
}

function buildAccountRows(
  preview: SyncPreviewResult | null,
  localAccounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot | undefined>,
  sourceMachineFormatter: (machine: string) => string,
): AccountRowModel[] {
  if (preview) {
    const byEmail = new Map<string, AccountInfo>();
    for (const acc of localAccounts) {
      const email = (acc.profile.email || '').trim().toLowerCase();
      if (email) byEmail.set(email, acc);
    }
    return [...preview.accounts]
      .sort((a, b) => actionSortWeight(rowAction(a)) - actionSortWeight(rowAction(b)) || a.email.localeCompare(b.email))
      .map((item) => {
        const local = byEmail.get((item.email || '').trim().toLowerCase());
        const showAccountDetail = item.action !== 'up_to_date' || !item.browser_action;
        const detail = item.detail || (item.source_machine ? sourceMachineFormatter(item.source_machine) : (item.name || local?.custom_note || ''));
        return {
          key: item.account_key || item.email,
          email: item.email,
          sub: showAccountDetail ? detail : '',
          subIsNote: !item.detail && !item.source_machine && Boolean(local?.custom_note && !item.name),
          tier: item.tier || local?.profile.tier,
          ultraTier: local?.ultra_tier,
          tags: item.tags?.length ? item.tags : (local?.tags ?? []),
          snapshot: local ? quotas[local.id] : undefined,
          isActive: Boolean(local?.is_active),
          hasRefreshToken: local ? local.has_refresh_token : true,
          hasProxy: Boolean(local?.proxy_config?.enabled),
          action: rowAction(item),
          browserAction: item.browser_action,
          browserNeedsConfirmation: item.browser_needs_confirmation,
          isChanged: CHANGED_ACTIONS.has(rowAction(item)),
        };
      });
  }

  return sortAccountsByTier(localAccounts, quotas).map((acc) => ({
    key: acc.id || acc.profile.email,
    email: acc.profile.email,
    sub: acc.custom_note || acc.profile.name || '',
    subIsNote: Boolean(acc.custom_note),
    tier: acc.profile.tier,
    ultraTier: acc.ultra_tier,
    tags: acc.tags ?? [],
    snapshot: quotas[acc.id],
    isActive: acc.is_active,
    hasRefreshToken: acc.has_refresh_token,
    hasProxy: Boolean(acc.proxy_config?.enabled),
    action: acc.has_refresh_token ? 'local_ready' : 'skipped',
    isChanged: false,
  }));
}

function useBackupAccounts(preview: SyncPreviewResult | null) {
  const { t } = useTranslation();
  const localAccounts = useAccountStore((st) => st.accounts);
  const quotas = useAccountStore((st) => st.quotas);
  const [query, setQuery] = useState('');
  const [filterMode, setFilterMode] = useState<AccountsFilterMode>('all');

  const allRows = useMemo(
    () => buildAccountRows(preview, localAccounts, quotas, (m) => t('backupSourceMachineSub', { machine: m })),
    [localAccounts, preview, quotas, t],
  );
  const changeCount = useMemo(() => allRows.reduce((n, row) => n + Number(row.isChanged), 0), [allRows]);

  const filteredRows = useMemo(() => {
    const keyword = query.trim().toLowerCase();
    if (!keyword && (!preview || filterMode === 'all')) return allRows;
    return allRows.filter((row) => {
      if (preview && filterMode === 'changes' && !row.isChanged) return false;
      if (preview && filterMode === 'up_to_date' && row.isChanged) return false;
      if (!keyword) return true;
      return (
        row.email.toLowerCase().includes(keyword) ||
        row.sub.toLowerCase().includes(keyword) ||
        row.tags.some((tag) => tag.toLowerCase().includes(keyword))
      );
    });
  }, [allRows, filterMode, preview, query]);

  return { allRows, filteredRows, changeCount, query, setQuery, filterMode, setFilterMode };
}

export const BackupAccountsPanel = React.memo(function BackupAccountsPanel({
  preview,
  includeAccountProxy,
  includeAccountBrowser,
  activeTab,
  onSelectTab,
  totalAccounts,
  byokBadge,
}: BackupAccountsPanelProps) {
  const { t, s } = useTranslation();
  const isPrivacyMode = usePrivacyStore((st) => st.isPrivacyMode);
  const isDark = useIsDarkTheme();

  const bindings = useConfigStore((st) => includeAccountBrowser && !preview ? st.config?.external_browser?.account_bindings : undefined);
  const { allRows, filteredRows, changeCount, query, setQuery, filterMode, setFilterMode } = useBackupAccounts(preview);

  return (
    <div className="flex-1 min-h-0 flex flex-col overflow-hidden">
      <LedgerHeaderBar
        activeTab={activeTab}
        onSelectTab={onSelectTab}
        totalAccounts={totalAccounts}
        byokBadge={byokBadge}
        isPreviewMode={Boolean(preview)}
        allCount={allRows.length}
        changeCount={changeCount}
        filterMode={filterMode}
        onFilterModeChange={setFilterMode}
        query={query}
        onQueryChange={setQuery}
      />

      <div className="flex-1 overflow-y-auto">
        {allRows.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-2 py-20 px-6 text-center">
            <Users size={24} className="text-[var(--studio-text-muted)]" />
            <div className="text-sm font-semibold text-[var(--studio-text-primary)]">
              {t('backupAccountsEmptyTitle')}
            </div>
            <p className="max-w-md text-xs text-[var(--studio-text-tertiary)]">
              {t('backupAccountsEmptyDesc')}
            </p>
          </div>
        ) : filteredRows.length === 0 ? (
          <div className="flex items-center justify-center gap-2.5 py-16 px-6 text-xs text-[var(--studio-text-tertiary)]">
            <span>{t('backupAccountsNoMatch')}</span>
            <button
              type="button"
              onClick={() => { setQuery(''); setFilterMode('all'); }}
              className="font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
            >
              {t('backupAccountsClearFilter')}
            </button>
          </div>
        ) : (
          <table className="w-full table-fixed border-collapse text-left">
            <thead>
              <tr
                className="sticky top-0 z-10 border-b text-xs font-semibold text-[var(--studio-text-tertiary)]"
                style={{
                  backgroundColor: 'var(--md-sys-color-surface)',
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
                }}
              >
                <th className="pl-6 pr-3 py-2.5 w-[48%]">{t('backupColAccount')}</th>
                <th className="px-3 py-2.5 w-[31%]">{t('backupColTierTags')}</th>
                <th className="pl-3 pr-6 py-2.5 w-[21%] text-right">
                  {preview ? t('backupColAction') : t('backupColState')}
                </th>
              </tr>
            </thead>
            <tbody>
              {filteredRows.map((row) => (
                <AccountTableRow
                  key={row.key}
                  row={row}
                  isPreviewMode={Boolean(preview)}
                  includeAccountProxy={includeAccountProxy}
                  includeBrowser={row.hasRefreshToken && Boolean(bindings?.[row.key])}
                  isPrivacyMode={isPrivacyMode}
                  isDark={isDark}
                  tierLabels={s}
                />
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
});

export const LedgerTabs: React.FC<{
  activeTab: BackupDetailTab;
  onSelectTab: (tab: BackupDetailTab) => void;
  totalAccounts: number;
  byokBadge: string;
}> = ({ activeTab, onSelectTab, totalAccounts, byokBadge }) => {
  const { t } = useTranslation();
  return (
    <div className="flex h-full items-center gap-5" role="tablist">
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === 'accounts'}
        onClick={() => onSelectTab('accounts')}
        className={clsx(
          'relative h-full inline-flex items-center gap-1.5 text-[13.5px] cursor-pointer transition-colors duration-150',
          activeTab === 'accounts'
            ? 'font-semibold text-[var(--studio-text-primary)]'
            : 'font-medium text-[var(--studio-text-tertiary)] hover:text-[var(--studio-text-primary)]',
        )}
      >
        <span>{t('backupTabAccounts')}</span>
        <span
          className="text-xs tabular-nums"
          style={{ color: activeTab === 'accounts' ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)' }}
        >
          {totalAccounts}
        </span>
        {activeTab === 'accounts' && (
          <span className="absolute inset-x-0 -bottom-px h-0.5 rounded-t bg-[var(--md-sys-color-primary)]" />
        )}
      </button>

      <button
        type="button"
        role="tab"
        aria-selected={activeTab === 'byok'}
        onClick={() => onSelectTab('byok')}
        className={clsx(
          'relative h-full inline-flex items-center gap-1.5 text-[13.5px] cursor-pointer transition-colors duration-150',
          activeTab === 'byok'
            ? 'font-semibold text-[var(--studio-text-primary)]'
            : 'font-medium text-[var(--studio-text-tertiary)] hover:text-[var(--studio-text-primary)]',
        )}
      >
        <span>{t('backupTabByok')}</span>
        <span
          className="text-xs tabular-nums"
          style={{ color: activeTab === 'byok' ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)' }}
        >
          {byokBadge}
        </span>
        {activeTab === 'byok' && (
          <span className="absolute inset-x-0 -bottom-px h-0.5 rounded-t bg-[var(--md-sys-color-primary)]" />
        )}
      </button>
    </div>
  );
};

const LedgerHeaderBar: React.FC<{
  activeTab: BackupDetailTab;
  onSelectTab: (tab: BackupDetailTab) => void;
  totalAccounts: number;
  byokBadge: string;
  isPreviewMode: boolean;
  allCount: number;
  changeCount: number;
  filterMode: AccountsFilterMode;
  onFilterModeChange: (m: AccountsFilterMode) => void;
  query: string;
  onQueryChange: (v: string) => void;
}> = ({
  activeTab,
  onSelectTab,
  totalAccounts,
  byokBadge,
  isPreviewMode,
  allCount,
  changeCount,
  filterMode,
  onFilterModeChange,
  query,
  onQueryChange,
}) => {
  const { t } = useTranslation();
  const filterTabs: Array<{ id: AccountsFilterMode; label: string; count: number }> = [
    { id: 'all', label: t('backupAccountsFilterAll'), count: allCount },
    { id: 'changes', label: t('backupAccountsFilterChanges'), count: changeCount },
    { id: 'up_to_date', label: t('backupAccountsFilterUpToDate'), count: allCount - changeCount },
  ];

  return (
    <div
      className="h-[48px] shrink-0 border-b px-6 flex items-center justify-between gap-3"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
    >
      <LedgerTabs
        activeTab={activeTab}
        onSelectTab={onSelectTab}
        totalAccounts={totalAccounts}
        byokBadge={byokBadge}
      />

      <div className="flex items-center gap-2.5">
        {isPreviewMode && (
          <div
            className="inline-flex items-center rounded-lg border p-0.5 text-xs"
            style={{
              backgroundColor: 'var(--md-sys-color-surface-container-low)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
            }}
          >
            {filterTabs.map((tab) => {
              const active = filterMode === tab.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  onClick={() => onFilterModeChange(tab.id)}
                  className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium cursor-pointer transition-[background-color,color] duration-150"
                  style={{
                    backgroundColor: active ? 'var(--md-sys-color-surface)' : 'transparent',
                    color: active ? 'var(--studio-text-primary)' : 'var(--studio-text-tertiary)',
                  }}
                >
                  <span>{tab.label}</span>
                  <span className="tabular-nums opacity-70">{tab.count}</span>
                </button>
              );
            })}
          </div>
        )}

        {(allCount > 5 || query.length > 0) && (
          <div className="relative flex items-center">
            <Search size={13} className="pointer-events-none absolute left-2.5 text-[var(--studio-text-muted)]" />
            <input
              type="text"
              value={query}
              onChange={(e) => onQueryChange(e.target.value)}
              placeholder={t('backupAccountsSearchPlaceholder')}
              className="h-[30px] w-52 rounded-lg border pl-7 pr-6 text-xs outline-none transition-[border-color,background-color] duration-150 focus:border-[var(--md-sys-color-primary)]"
              style={{
                backgroundColor: 'var(--md-sys-color-surface-container-low)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
                color: 'var(--studio-text-primary)',
              }}
            />
            {query && (
              <button
                type="button"
                onClick={() => onQueryChange('')}
                className="absolute right-1.5 flex h-4 w-4 items-center justify-center rounded text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
                aria-label={t('backupAccountsClearFilter')}
              >
                <X size={11} />
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
};

interface AccountTableRowProps {
  row: AccountRowModel;
  isPreviewMode: boolean;
  includeBrowser: boolean;
  includeAccountProxy: boolean;
  isPrivacyMode: boolean;
  isDark: boolean;
  tierLabels: ReturnType<typeof useTranslation>['s'];
}

const AccountTableRow = React.memo(function AccountTableRow({
  row, isPreviewMode, includeAccountProxy, includeBrowser, isPrivacyMode, isDark, tierLabels,
}: AccountTableRowProps) {
  const { t } = useTranslation();
  const displayEmail = isPrivacyMode ? maskEmail(row.email) : row.email;
  const displaySub = isPrivacyMode && row.subIsNote ? t('backupRowPrivacyNoteHidden') : row.sub;
  const tierBadge = resolveAccountTierBadge(row.snapshot, row.tier, isDark, row.ultraTier);
  const badgeMeta = getSyncActionBadgeMeta(row.action);
  const visibleTags = row.tags.slice(0, 2);
  const extraTagCount = row.tags.length - visibleTags.length;

  return (
    <tr
      className="border-b last:border-b-0 transition-colors duration-100 hover:bg-[var(--md-sys-color-surface-container-low)]/75"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)' }}
    >
      <td className="pl-6 pr-3 py-2.5">
        <div className="flex items-center gap-1.5 min-w-0">
          <span className="text-[13.5px] font-semibold text-[var(--studio-text-primary)] truncate" title={displayEmail}>
            {displayEmail}
          </span>
          {row.isActive && (
            <StudioTooltip text={t('backupRowActiveTooltip')} position="below">
              <span
                className="shrink-0 rounded px-1.5 py-0.5 text-[10.5px] font-semibold leading-none"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary-container)',
                  color: 'var(--md-sys-color-on-primary-container)',
                }}
              >
                {t('backupRowActiveBadge')}
              </span>
            </StudioTooltip>
          )}
        </div>
        {includeBrowser && <div className="mt-0.5 text-[11px] text-[var(--studio-text-accent)]">{t('backupBrowserIncluded')}</div>}
        {row.browserAction && (
          <div className="mt-0.5 text-[11px] text-[var(--studio-text-secondary)]">
            {t('backupBrowserToggle')} · {row.browserAction === 'delete_local' || row.browserAction === 'delete_remote'
              ? t(row.browserAction === 'delete_local' ? 'backupBrowserUnbindLocal' : 'backupBrowserUnbindRemote')
              : t(getSyncActionBadgeMeta(row.browserAction).labelKey)}
            {row.browserNeedsConfirmation && ` · ${t('backupBrowserReview')}`}
          </div>
        )}
        {displaySub && (
          <div className="mt-0.5 text-xs text-[var(--studio-text-tertiary)] truncate" title={displaySub}>
            {displaySub}
          </div>
        )}
      </td>

      <td className="px-3 py-2.5">
        <div className="flex items-center gap-2 min-w-0">
          <StudioTierBadge
            tier={tierBadge.tier}
            label={tierLabels[tierBadge.labelKey]}
            style={tierBadge.style}
            size="sm"
          />
          {visibleTags.length > 0 && (
            <span className="text-xs text-[var(--studio-text-tertiary)] truncate" title={row.tags.join('、')}>
              {visibleTags.join(' · ')}
              {extraTagCount > 0 ? ` +${extraTagCount}` : ''}
            </span>
          )}
        </div>
      </td>

      <td className="pl-3 pr-6 py-2.5 text-right">
        {isPreviewMode ? (
          row.action === 'up_to_date' ? (
            <span className="text-xs text-[var(--studio-text-tertiary)]">{t('backupActionUpToDate')}</span>
          ) : (
            <StatusBadge variant={badgeMeta.variant} label={t(badgeMeta.labelKey)} size="sm" />
          )
        ) : !row.hasRefreshToken ? (
          <span className="text-xs font-medium" style={{ color: 'var(--studio-badge-warning-fg)' }}>
            {t('backupRowStateSkip')}
          </span>
        ) : row.hasProxy ? (
          <span
            className="text-xs font-medium"
            style={{ color: includeAccountProxy ? 'var(--studio-text-accent)' : 'var(--studio-text-tertiary)' }}
          >
            {includeAccountProxy ? t('backupRowProxyWillSync') : t('backupRowProxyLocalOnly')}
          </span>
        ) : (
          <span className="inline-flex items-center justify-end gap-1.5 text-xs text-[var(--studio-text-tertiary)]">
            <span className="h-1.5 w-1.5 rounded-full bg-[var(--studio-status-success,#10b981)]" />
            <span>{t('backupRowStateReady')}</span>
          </span>
        )}
      </td>
    </tr>
  );
});

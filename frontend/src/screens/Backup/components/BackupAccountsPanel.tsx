import React from 'react';
import { ShieldCheck, Users } from 'lucide-react';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, SyncAccountDiffItem, SyncPreviewResult } from '../../../types/ipc';
import { getSyncActionBadgeMeta } from '../lib/syncPresets';

interface BackupAccountsPanelProps {
  preview: SyncPreviewResult | null;
  includeAccountProxy: boolean;
  onToggleIncludeProxy: (next: boolean) => void;
}

export const BackupAccountsPanel: React.FC<BackupAccountsPanelProps> = ({
  preview,
  includeAccountProxy,
  onToggleIncludeProxy,
}) => {
  const { t } = useTranslation();
  const localAccounts = useAccountStore((s) => s.accounts);

  const rows: AccountRowItem[] = preview
    ? preview.accounts.map((item) => ({
        key: item.account_key || item.email,
        email: item.email,
        sub: item.source_machine ? t('backupSourceMachineSub', { machine: item.source_machine }) : item.name || '',
        tierTags: formatTierTags(item.tier, item.tags),
        detail: item.detail || '',
        action: item.action,
      }))
    : localAccounts.map((acc) => mapLocalAccountRow(acc, t('backupLocalAssetNote'), t('backupLocalAssetNoRt')));

  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex flex-wrap items-center justify-between gap-3 rounded-xl border px-4 py-3 text-xs"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
        }}
      >
        <div className="flex items-center gap-2 text-[var(--studio-text-secondary)] min-w-0">
          <ShieldCheck size={15} className="shrink-0 text-[var(--studio-text-accent)]" />
          <span>{t('backupAccountsSecurityNote')}</span>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <span className="text-xs text-[var(--studio-text-secondary)]">{t('backupSyncProxyToggle')}</span>
          <StudioSwitch
            size="sm"
            checked={includeAccountProxy}
            onCheckedChange={onToggleIncludeProxy}
            ariaLabel={t('backupSyncProxyToggle')}
          />
        </div>
      </div>

      {rows.length === 0 ? (
        <div
          className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed py-14 px-6 text-center"
          style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
        >
          <Users size={24} className="text-[var(--studio-text-muted)]" />
          <div className="text-sm font-semibold text-[var(--studio-text-primary)]">
            {t('backupAccountsEmptyTitle')}
          </div>
          <p className="max-w-md text-xs text-[var(--studio-text-tertiary)]">
            {t('backupAccountsEmptyDesc')}
          </p>
        </div>
      ) : (
        <div
          className="overflow-hidden rounded-2xl border"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
          }}
        >
          <table className="w-full border-collapse text-left">
            <thead>
              <tr
                className="border-b text-[11px] font-semibold text-[var(--studio-text-tertiary)]"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 75%, transparent)',
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
                }}
              >
                <th className="px-4 py-2.5 w-[30%]">{t('backupColAccount')}</th>
                <th className="px-3 py-2.5 w-[18%]">{t('backupColTierTags')}</th>
                <th className="px-3 py-2.5 w-[36%]">{t('backupColSyncNote')}</th>
                <th className="px-4 py-2.5 w-[16%] text-right">{t('backupColAction')}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => {
                const badge = getSyncActionBadgeMeta(row.action);
                return (
                  <tr
                    key={row.key}
                    className="border-b last:border-b-0 transition-colors hover:bg-[var(--md-sys-color-surface-container-low)]/70"
                    style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
                  >
                    <td className="px-4 py-3">
                      <div className="text-[13px] font-semibold text-[var(--studio-text-primary)] truncate">
                        {row.email}
                      </div>
                      {row.sub && (
                        <div className="mt-0.5 text-[11px] text-[var(--studio-text-tertiary)] truncate">
                          {row.sub}
                        </div>
                      )}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--studio-text-secondary)]">
                      {row.tierTags || '—'}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--studio-text-secondary)] leading-relaxed">
                      {row.detail}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <StatusBadge variant={badge.variant} label={t(badge.labelKey)} size="sm" />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
};

interface AccountRowItem {
  key: string;
  email: string;
  sub: string;
  tierTags: string;
  detail: string;
  action: string;
}

function mapLocalAccountRow(acc: AccountInfo, readyNote: string, noRtNote: string): AccountRowItem {
  return {
    key: acc.id || acc.profile.email,
    email: acc.profile.email,
    sub: acc.custom_note || acc.profile.name || '',
    tierTags: formatTierTags(acc.profile.tier, acc.tags),
    detail: acc.has_refresh_token ? readyNote : noRtNote,
    action: acc.has_refresh_token ? 'local_ready' : 'skipped',
  };
}

function formatTierTags(tier?: string, tags?: string[]): string {
  const parts: string[] = [];
  if (tier) parts.push(tier);
  if (tags && tags.length > 0) parts.push(tags.slice(0, 2).join('、'));
  return parts.join(' · ');
}

export type { SyncAccountDiffItem };

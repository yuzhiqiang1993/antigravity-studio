import React from 'react';
import { Shield } from 'lucide-react';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useTranslation } from '../../../i18n';
import type { SyncPreviewResult, SyncTargetStatus } from '../../../types/ipc';
import { getSyncActionBadgeMeta } from '../lib/syncPresets';

interface BackupByokPanelProps {
  status: SyncTargetStatus | null;
  preview: SyncPreviewResult | null;
}

export const BackupByokPanel: React.FC<BackupByokPanelProps> = ({ status, preview }) => {
  const { t } = useTranslation();
  const config = useConfigStore((s) => s.config);

  const providerNames = (config?.providers ?? [])
    .map((p) => p.name || p.id)
    .filter(Boolean)
    .slice(0, 5)
    .join('、');

  const byok = preview?.byok;
  const skippedCredFiles = byok?.skipped_credentials_files?.length
    ? byok.skipped_credentials_files
    : status?.local_credentials_file_providers ?? [];

  const actionMeta = getSyncActionBadgeMeta(byok?.action || 'local_ready');
  const providersCountLabel = byok
    ? t('backupByokCountsLocalRemote', { local: byok.providers_local, remote: byok.providers_remote })
    : t('backupByokCountsLocalOnly', { local: status?.local_provider_count ?? 0 });
  const routesCountLabel = byok
    ? t('backupByokCountsLocalRemote', { local: byok.variants_local || byok.bindings_local, remote: byok.variants_remote || byok.bindings_remote })
    : t('backupByokCountsLocalOnly', { local: (status?.local_variant_count ?? 0) || (status?.local_binding_count ?? 0) });

  const strategy = config?.account_pool_relay_config?.strategy || byok?.relay_strategy_local || 'FAILOVER_RELAY';

  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex items-center gap-2 rounded-xl border px-4 py-3 text-xs text-[var(--studio-text-secondary)]"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
        }}
      >
        <Shield size={15} className="shrink-0 text-[var(--studio-text-accent)]" />
        <span>{t('backupByokIsolationNote')}</span>
      </div>

      {byok?.conflict && (
        <StudioInlineAlert variant="warning">
          {t('backupByokConflictBanner')}
        </StudioInlineAlert>
      )}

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
              <th className="px-4 py-2.5 w-[32%]">{t('backupColByokModule')}</th>
              <th className="px-3 py-2.5 w-[48%]">{t('backupColByokContent')}</th>
              <th className="px-4 py-2.5 w-[20%] text-right">{t('backupColByokStatus')}</th>
            </tr>
          </thead>
          <tbody>
            <ByokRow
              title={t('backupByokRowProviders')}
              subtitle={providerNames || t('backupByokNoProviders')}
              content={`${t('backupByokRowProvidersDesc')}（${providersCountLabel}）`}
              badge={<StatusBadge variant={actionMeta.variant} label={t(actionMeta.labelKey)} size="sm" />}
            />
            <ByokRow
              title={t('backupByokRowRoutes')}
              subtitle={routesCountLabel}
              content={t('backupByokRowRoutesDesc')}
              badge={<StatusBadge variant={actionMeta.variant} label={t(actionMeta.labelKey)} size="sm" />}
            />
            <ByokRow
              title={t('backupByokRowRelay')}
              subtitle={t('backupByokStrategyLabel', { strategy })}
              content={t('backupByokRowRelayDesc')}
              badge={<StatusBadge variant={actionMeta.variant} label={t(actionMeta.labelKey)} size="sm" />}
            />
            {skippedCredFiles.length > 0 && (
              <ByokRow
                title={t('backupByokRowVertexPath')}
                subtitle={skippedCredFiles.join('、')}
                content={t('backupByokRowVertexPathDesc')}
                badge={
                  <StatusBadge
                    variant="warning"
                    label={t('backupByokRowVertexSkippedBadge', { count: skippedCredFiles.length })}
                    size="sm"
                  />
                }
              />
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
};

interface ByokRowProps {
  title: string;
  subtitle: string;
  content: string;
  badge: React.ReactNode;
}

const ByokRow: React.FC<ByokRowProps> = ({ title, subtitle, content, badge }) => (
  <tr
    className="border-b last:border-b-0 transition-colors hover:bg-[var(--md-sys-color-surface-container-low)]/70"
    style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
  >
    <td className="px-4 py-3.5">
      <div className="text-[13px] font-semibold text-[var(--studio-text-primary)]">{title}</div>
      <div className="mt-0.5 text-[11px] text-[var(--studio-text-tertiary)] truncate">{subtitle}</div>
    </td>
    <td className="px-3 py-3.5 text-xs text-[var(--studio-text-secondary)] leading-relaxed">{content}</td>
    <td className="px-4 py-3.5 text-right">{badge}</td>
  </tr>
);

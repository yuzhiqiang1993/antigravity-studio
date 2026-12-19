import React, { useMemo } from 'react';
import { Shield } from 'lucide-react';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { useConfigStore } from '../../../stores/useConfigStore';
import { accountPoolStrategyLabel, DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../../domain/quota/accountPoolStrategy';
import { useTranslation } from '../../../i18n';
import type { Provider, SyncPreviewResult, SyncTargetStatus } from '../../../types/ipc';
import type { BackupDetailTab } from '../hooks/useBackupWorkspace';
import { getSyncActionBadgeMeta, localBackupCounts } from '../lib/syncPresets';
import { LedgerTabs } from './BackupAccountsPanel';

interface BackupByokPanelProps {
  status: SyncTargetStatus | null;
  preview: SyncPreviewResult | null;
  activeTab: BackupDetailTab;
  onSelectTab: (tab: BackupDetailTab) => void;
  totalAccounts: number;
  byokBadge: string;
}

function formatProtocolBadge(protocol: string): string {
  const p = protocol.trim().toLowerCase();
  if (p.includes('anthropic')) return 'Anthropic';
  if (p.includes('gemini') || p.includes('vertex') || p.includes('google')) return 'Gemini';
  if (p.includes('openai')) return 'OpenAI';
  return protocol.toUpperCase();
}

function countRoutesByProvider(
  bindings: ReadonlyArray<{ binding_id?: string; provider_config_id?: string }> | undefined,
  variants: ReadonlyArray<{ binding_id?: string }> | undefined,
): Map<string, number> {
  const map = new Map<string, number>();
  if (variants && variants.length > 0) {
    const bindingToProvider = new Map<string, string>();
    for (const b of bindings ?? []) {
      if (b.binding_id && b.provider_config_id) bindingToProvider.set(b.binding_id, b.provider_config_id);
    }
    for (const v of variants) {
      const pid = v.binding_id ? bindingToProvider.get(v.binding_id) : undefined;
      if (pid) map.set(pid, (map.get(pid) ?? 0) + 1);
    }
    return map;
  }
  for (const b of bindings ?? []) {
    if (b.provider_config_id) map.set(b.provider_config_id, (map.get(b.provider_config_id) ?? 0) + 1);
  }
  return map;
}

export const BackupByokPanel = React.memo(function BackupByokPanel({
  status,
  preview,
  activeTab,
  onSelectTab,
  totalAccounts,
  byokBadge,
}: BackupByokPanelProps) {
  const { t } = useTranslation();
  const providers = useConfigStore((s) => s.config?.providers) ?? [];
  const byok = preview?.byok;
  const skippedCredFiles = byok?.skipped_credentials_files?.length
    ? byok.skipped_credentials_files
    : status?.local_credentials_file_providers ?? [];

  const providersCountLabel = byok
    ? t('backupByokCountsLocalRemote', { local: byok.providers_local, remote: byok.providers_remote })
    : t('backupByokCountsLocalOnly', { local: status?.local_provider_count ?? providers.length });
  const routesCountLabel = byok
    ? t('backupByokCountsLocalRemote', {
        local: byok.variants_local || byok.bindings_local,
        remote: byok.variants_remote || byok.bindings_remote,
      })
    : t('backupByokCountsLocalOnly', { local: localBackupCounts(status, preview).routeCount });

  const statusCell = renderByokStatusCell(byok?.action, t);

  return (
    <div className="flex-1 min-h-0 flex flex-col overflow-hidden">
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
      </div>

      <div className="flex-1 overflow-y-auto px-6 py-4 flex flex-col gap-4">
        <div className="flex items-center gap-2 text-xs text-[var(--studio-text-tertiary)]">
          <Shield size={13.5} className="shrink-0 text-[var(--studio-text-accent)]" />
          <span>{t('backupByokIsolationNote')}</span>
        </div>

        {byok?.conflict && (
          <StudioInlineAlert variant="warning">{t('backupByokConflictBanner')}</StudioInlineAlert>
        )}

        <div className="flex flex-col divide-y" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)' }}>
          <ByokLedgerItem
            title={t('backupByokRowProviders')}
            subtitle={providersCountLabel}
            description={t('backupByokRowProvidersDesc')}
            extra={
              providers.length > 0 ? (
                <ProviderListLine providers={providers} />
              ) : (
                <span className="text-xs text-[var(--studio-text-muted)]">{t('backupByokNoProviders')}</span>
              )
            }
            badge={statusCell}
          />
          <ByokLedgerItem
            title={t('backupByokRowRoutes')}
            subtitle={routesCountLabel}
            description={t('backupByokRowRoutesDesc')}
            badge={statusCell}
          />
          <RelayPolicyRow fallbackStrategy={byok?.relay_strategy_local} badge={statusCell} />
          {skippedCredFiles.length > 0 && (
            <ByokLedgerItem
              title={t('backupByokRowVertexPath')}
              subtitle={skippedCredFiles.join('、')}
              description={t('backupByokRowVertexPathDesc')}
              badge={
                <StatusBadge
                  variant="warning"
                  label={t('backupByokRowVertexSkippedBadge', { count: skippedCredFiles.length })}
                  size="sm"
                />
              }
            />
          )}
        </div>
      </div>
    </div>
  );
});

function RelayPolicyRow({ fallbackStrategy, badge }: { fallbackStrategy?: string; badge: React.ReactNode }) {
  const { t, language } = useTranslation();
  const strategy = useConfigStore((s) => s.config?.account_pool_relay_config?.strategy);
  const mode = useConfigStore((s) => s.config?.subagent_model_policy?.mode);
  const strategyDisplay = accountPoolStrategyLabel(strategy || fallbackStrategy || DEFAULT_ACCOUNT_POOL_STRATEGY, t, language);
  const hasSubagentPolicy = mode && mode !== 'default';

  return (
    <ByokLedgerItem
      title={t('backupByokRowRelay')}
      subtitle={`${t('backupByokStrategyLabel', { strategy: strategyDisplay })} · ${
        hasSubagentPolicy ? t('backupByokSubagentConfigured') : t('backupByokPolicyDefault')
      }`}
      description={t('backupByokRowRelayDesc')}
      badge={badge}
    />
  );
}

function renderByokStatusCell(action: string | undefined, t: ReturnType<typeof useTranslation>['t']): React.ReactNode {
  if (!action) {
    return (
      <span className="inline-flex items-center justify-end gap-1.5 text-xs text-[var(--studio-text-tertiary)]">
        <span className="h-1.5 w-1.5 rounded-full bg-[var(--studio-status-success,#10b981)]" />
        <span>{t('backupRowStateReady')}</span>
      </span>
    );
  }
  if (action === 'up_to_date') {
    return <span className="text-xs text-[var(--studio-text-tertiary)]">{t('backupActionUpToDate')}</span>;
  }
  const meta = getSyncActionBadgeMeta(action);
  return <StatusBadge variant={meta.variant} label={t(meta.labelKey)} size="sm" />;
}

const ProviderListLine: React.FC<{
  providers: Provider[];
}> = ({ providers }) => {
  const { t } = useTranslation();
  const bindings = useConfigStore((s) => s.config?.provider_model_bindings);
  const variants = useConfigStore((s) => s.config?.model_route_variants);
  const routeCountByProvider = useMemo(() => countRoutesByProvider(bindings, variants), [bindings, variants]);
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs">
      {providers.map((p) => {
        const routes = routeCountByProvider.get(p.id) ?? 0;
        return (
          <span key={p.id} className="inline-flex items-center gap-1.5" style={{ opacity: p.enabled ? 1 : 0.5 }}>
            <strong className="font-semibold text-[var(--studio-text-primary)]">{p.name || p.id}</strong>
            <span className="text-[var(--studio-text-tertiary)]">{formatProtocolBadge(p.protocol)}</span>
            {routes > 0 && (
              <span className="text-[var(--studio-text-accent)] tabular-nums">
                {t('backupByokProviderRoutesCount', { count: routes })}
              </span>
            )}
            {!p.enabled && <span className="text-[var(--studio-text-muted)]">({t('backupByokProviderDisabled')})</span>}
          </span>
        );
      })}
    </div>
  );
};

const ByokLedgerItem: React.FC<{
  title: string;
  subtitle: string;
  description: string;
  extra?: React.ReactNode;
  badge: React.ReactNode;
}> = ({ title, subtitle, description, extra, badge }) => (
  <div
    className="flex items-start justify-between gap-6 py-4 first:pt-1"
    style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)' }}
  >
    <div className="min-w-0 flex-1">
      <div className="flex items-baseline gap-2.5 flex-wrap">
        <span className="text-[13.5px] font-semibold text-[var(--studio-text-primary)]">{title}</span>
        <span className="text-xs text-[var(--studio-text-tertiary)] tabular-nums">{subtitle}</span>
      </div>
      <p className="mt-1 text-xs text-[var(--studio-text-secondary)] leading-relaxed">{description}</p>
      {extra && <div className="mt-2">{extra}</div>}
    </div>
    <div className="shrink-0 pt-0.5">{badge}</div>
  </div>
);

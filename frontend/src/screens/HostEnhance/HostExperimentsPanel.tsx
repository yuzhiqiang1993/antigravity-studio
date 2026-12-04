import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { FlaskConical, RefreshCw, RotateCcw, Sparkles, Monitor, Layers } from 'lucide-react';
import { useTranslation } from '../../i18n';
import type { I18nKey } from '../../i18n/types';
import { StudioApi } from '../../ipc/bindings';
import { useConfigStore } from '../../stores/useConfigStore';
import { notify } from '../../stores/useNotificationStore';
import type { HostExperimentsStatus } from '../../types/ipc';
import { SettingsCard } from '../../components/SettingRow';
import { StatusBadge } from '../../components/StatusBadge';
import { StudioButton } from '../../components/StudioButton';
import { StudioInlineAlert } from '../../components/StudioInlineAlert';
import { StudioSwitch } from '../../components/StudioSwitch';
import { StudioTooltip } from '../../components/StudioTooltip';
import { CustomFlagOverridesCard } from './CustomFlagOverridesCard';
import {
  HOST_EXPERIMENT_GROUPS,
  HOST_EXPERIMENT_PRESETS,
  type HostExperimentGroup,
  type HostExperimentPreset,
  type NormalizedHostExperimentsConfig,
  extractCustomFlagEntries,
  isPresetEnabled,
  normalizeHostExperimentsConfig,
  togglePresetOverride,
} from './hostExperimentCatalog';

function formatTelemetryTime(timestampMs: number): string {
  if (!timestampMs) return '';
  return new Date(timestampMs).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

function groupIcon(group: HostExperimentGroup): React.ReactNode {
  switch (group) {
    case 'workflow':
      return <Layers size={17} />;
    case 'browser_ui':
      return <Monitor size={17} />;
    case 'advanced':
      return <Sparkles size={17} />;
  }
}

function resolveMasterStatusBadge(
  enabled: boolean,
  activeOverrideCount: number,
  t: (key: I18nKey, params?: Record<string, string | number>) => string,
  disabledLabel: string,
): { variant: 'success' | 'info' | 'warning' | 'neutral'; label: string } {
  if (enabled) {
    return {
      variant: activeOverrideCount > 0 ? 'success' : 'info',
      label: t('hostExpBadgeEnabled', { count: activeOverrideCount }),
    };
  }
  if (activeOverrideCount > 0) {
    return { variant: 'warning', label: t('hostExpBadgePaused', { count: activeOverrideCount }) };
  }
  return { variant: 'neutral', label: disabledLabel };
}

function buildTelemetryLine(
  status: HostExperimentsStatus | null,
  t: (key: I18nKey, params?: Record<string, string | number>) => string,
  waitingLabel: string,
): string {
  if (!status || status.intercept_count <= 0) {
    return waitingLabel;
  }
  return t('hostExpTelemetrySynced', {
    time: formatTelemetryTime(status.last_intercepted_at_ms),
    upstream: status.last_upstream_flag_count,
    applied: status.last_applied_count,
    count: status.intercept_count,
  });
}

export const HostExperimentsPanel: React.FC = () => {
  const { t, s } = useTranslation();
  const rawExpConfig = useConfigStore((st) => st.config?.host_experiments);
  const currentConfig = useMemo(
    () => normalizeHostExperimentsConfig(rawExpConfig),
    [rawExpConfig],
  );
  const [status, setStatus] = useState<HostExperimentsStatus | null>(null);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [isSaving, setIsSaving] = useState(false);

  const loadStatus = useCallback(async () => {
    setIsRefreshing(true);
    try {
      setStatus(await StudioApi.getHostExperimentsStatus());
    } catch (err) {
      console.warn('[HostExperimentsPanel] getHostExperimentsStatus error:', err);
    } finally {
      setIsRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  const commitConfig = useCallback(
    async (next: NormalizedHostExperimentsConfig, successText?: string) => {
      if (isSaving) return;
      setIsSaving(true);
      try {
        await StudioApi.saveHostExperimentsConfig(next);
        useConfigStore.getState().patchConfig({ host_experiments: next });
        setStatus(await StudioApi.getHostExperimentsStatus());
        notify.success(successText ?? s.hostExpSavedNotice);
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        notify.error(t('hostExpSaveFailed', { error: message }));
      } finally {
        setIsSaving(false);
      }
    },
    [isSaving, s.hostExpSavedNotice, t],
  );

  const activeOverrideCount = Object.keys(currentConfig.overrides).length;
  const customEntries = useMemo(
    () => extractCustomFlagEntries(currentConfig.overrides),
    [currentConfig.overrides],
  );
  const statusBadge = resolveMasterStatusBadge(currentConfig.enabled, activeOverrideCount, t, s.hostExpBadgeDisabled);
  const telemetryLine = buildTelemetryLine(status, t, s.hostExpTelemetryWaiting);

  return (
    <div className="flex w-full flex-col gap-4">
      <ExperimentMasterCard
        currentConfig={currentConfig}
        activeOverrideCount={activeOverrideCount}
        statusBadge={statusBadge}
        telemetryLine={telemetryLine}
        status={status}
        isRefreshing={isRefreshing}
        isSaving={isSaving}
        s={s}
        onRefresh={() => void loadStatus()}
        onReset={() => void commitConfig({ enabled: false, overrides: {} }, s.hostExpResetDone)}
        onToggleEnabled={(checked) => void commitConfig({ ...currentConfig, enabled: checked })}
      />

      {HOST_EXPERIMENT_GROUPS.map((group) => {
        const items = HOST_EXPERIMENT_PRESETS.filter((item) => item.group === group.id);
        return (
          <ExperimentPresetGroupCard
            key={group.id}
            groupId={group.id}
            title={s[group.titleKey]}
            items={items}
            currentConfig={currentConfig}
            isSaving={isSaving}
            t={t}
            s={s}
            onTogglePreset={(preset, nextOn) => {
              void commitConfig(togglePresetOverride(currentConfig, preset, nextOn));
            }}
          />
        );
      })}

      <CustomFlagOverridesCard
        entries={customEntries}
        disabled={isSaving}
        onUpsert={(key, value) => {
          void commitConfig({
            enabled: true,
            overrides: { ...currentConfig.overrides, [key]: value },
          });
        }}
        onDelete={(key) => {
          const nextOverrides = { ...currentConfig.overrides };
          delete nextOverrides[key];
          void commitConfig({ ...currentConfig, overrides: nextOverrides });
        }}
      />
    </div>
  );
};

interface ExperimentMasterCardProps {
  currentConfig: NormalizedHostExperimentsConfig;
  activeOverrideCount: number;
  statusBadge: { variant: 'success' | 'info' | 'warning' | 'neutral'; label: string };
  telemetryLine: string;
  status: HostExperimentsStatus | null;
  isRefreshing: boolean;
  isSaving: boolean;
  s: Record<I18nKey, string>;
  onRefresh: () => void;
  onReset: () => void;
  onToggleEnabled: (checked: boolean) => void;
}

const ExperimentMasterCard: React.FC<ExperimentMasterCardProps> = ({
  currentConfig,
  activeOverrideCount,
  statusBadge,
  telemetryLine,
  status,
  isRefreshing,
  isSaving,
  s,
  onRefresh,
  onReset,
  onToggleEnabled,
}) => (
  <SettingsCard
    icon={<FlaskConical size={18} />}
    title={
      <div className="flex items-center gap-2.5">
        <span>{s.hostExpMasterTitle}</span>
        <StatusBadge size="sm" variant={statusBadge.variant} label={statusBadge.label} />
      </div>
    }
    trailing={
      <div className="flex items-center gap-2">
        <StudioButton
          size="xs"
          variant="outlined"
          icon={<RefreshCw size={13} />}
          loading={isRefreshing}
          onClick={onRefresh}
        >
          {s.hostExpRefreshStatus}
        </StudioButton>
        {activeOverrideCount > 0 && (
          <StudioButton
            size="xs"
            variant="outlined"
            icon={<RotateCcw size={13} />}
            disabled={isSaving}
            onClick={onReset}
          >
            {s.hostExpResetDefaults}
          </StudioButton>
        )}
        <StudioSwitch
          checked={currentConfig.enabled}
          disabled={isSaving}
          onCheckedChange={onToggleEnabled}
        />
      </div>
    }
  >
    <div className="space-y-3">
      <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {s.hostExpMasterDesc}
      </p>

      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)]/60 px-3.5 py-2 text-[11px]">
        <div className="flex items-center gap-2">
          <StatusBadge
            size="sm"
            variant={status?.relay_proxy_running ? 'success' : 'warning'}
            label={status?.relay_proxy_running ? s.hostExpGatewayOnline : s.hostExpGatewayOffline}
          />
          <span className="text-[var(--md-sys-color-on-surface-variant)]">{telemetryLine}</span>
        </div>
        {status?.last_client_source && (
          <span className="font-mono text-[var(--md-sys-color-on-surface-variant)]">
            {status.last_client_source}
          </span>
        )}
      </div>

      {status?.last_error && (
        <StudioInlineAlert variant="warning" compact>
          {status.last_error}
        </StudioInlineAlert>
      )}

      <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]/90">
        {s.hostExpTimingHint}
      </p>
    </div>
  </SettingsCard>
);

interface ExperimentPresetGroupCardProps {
  groupId: HostExperimentGroup;
  title: string;
  items: readonly HostExperimentPreset[];
  currentConfig: NormalizedHostExperimentsConfig;
  isSaving: boolean;
  t: (key: I18nKey, params?: Record<string, string | number>) => string;
  s: Record<I18nKey, string>;
  onTogglePreset: (preset: HostExperimentPreset, nextOn: boolean) => void;
}

const ExperimentPresetGroupCard: React.FC<ExperimentPresetGroupCardProps> = ({
  groupId,
  title,
  items,
  currentConfig,
  isSaving,
  t,
  s,
  onTogglePreset,
}) => (
  <SettingsCard icon={groupIcon(groupId)} title={title}>
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
      {items.map((preset) => {
        const active = isPresetEnabled(currentConfig.overrides, preset);
        return (
          <div
            key={preset.id}
            className="flex items-start justify-between gap-3 rounded-xl border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)]/45 p-3.5 transition-colors hover:border-[var(--md-sys-color-outline)]"
          >
            <div className="min-w-0 flex-1 space-y-1.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <StudioTooltip text={preset.flags.join(', ')} position="above" delay={300}>
                  <span className="text-[13px] font-semibold leading-snug text-[var(--md-sys-color-on-surface)]">
                    {s[preset.titleKey]}
                  </span>
                </StudioTooltip>
                {preset.flags.length > 1 && (
                  <StatusBadge
                    size="sm"
                    variant="neutral"
                    showDot={false}
                    label={t('hostExpFlagCountSuffix', { count: preset.flags.length })}
                  />
                )}
                {preset.requiresRestart && (
                  <StatusBadge size="sm" variant="warning" showDot={false} label={s.hostExpBadgeRestart} />
                )}
                {preset.macOSOnly && (
                  <StatusBadge size="sm" variant="info" showDot={false} label={s.hostExpBadgeMacOS} />
                )}
                {preset.experimental && (
                  <StatusBadge size="sm" variant="neutral" showDot={false} label={s.hostExpBadgeExperimental} />
                )}
                {preset.developer && (
                  <StatusBadge size="sm" variant="neutral" showDot={false} label={s.hostExpBadgeDeveloper} />
                )}
              </div>
              <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
                {s[preset.descKey]}
              </p>
            </div>
            <div className="pt-0.5 shrink-0">
              <StudioSwitch
                size="sm"
                checked={active}
                disabled={isSaving}
                onCheckedChange={(checked) => onTogglePreset(preset, checked)}
              />
            </div>
          </div>
        );
      })}
    </div>
  </SettingsCard>
);

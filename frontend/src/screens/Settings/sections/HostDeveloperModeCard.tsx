import React, { useCallback, useEffect, useState } from 'react';
import { FlaskConical, RefreshCw } from 'lucide-react';
import type { AppConfig } from '../../../types';
import type { HostExperimentsConfig, HostExperimentsStatus } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useTranslation } from '../../../i18n';
import { SettingRow, SettingsCard } from '../../../components/ui/SettingRow';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { fillTemplate } from '../../../i18n/interpolate';
import { configSaveErrorMessage } from '../../../utils/configSave';
import { createLatestRequestGuard } from '../../../utils/latestRequestGuard';

const HOST_DEV_MODE_FLAG = 'enable-developer-mode';

function isHostDeveloperModeEnabled(config: AppConfig | null): boolean {
  const exp = config?.host_experiments;
  return Boolean(exp?.enabled && exp.overrides?.[HOST_DEV_MODE_FLAG] === true);
}

export interface HostDeveloperModeCardProps {
  config: AppConfig | null;
}

/** 「开启 Antigravity App 原生 Settings -> Developer 面板」卡片。 */
export const HostDeveloperModeCard: React.FC<HostDeveloperModeCardProps> = ({ config }) => {
  const { s } = useTranslation();
  const enabled = isHostDeveloperModeEnabled(config);
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<HostExperimentsStatus | null>(null);

  const [statusReads] = useState(createLatestRequestGuard);
  const refreshStatus = useCallback(async () => {
    const token = statusReads.next();
    try {
      const next = await StudioApi.getHostExperimentsStatus();
      if (statusReads.isCurrent(token)) setStatus(next);
    } catch {
      // 忽略单次遥测查询失败，不影响配置展示。
    }
  }, [statusReads]);

  useEffect(() => {
    void refreshStatus();
    return () => { statusReads.invalidate(); };
  }, [refreshStatus, statusReads, enabled]);

  const handleToggle = async (next: boolean) => {
    if (saving) return;
    setSaving(true);
    const nextConfig: HostExperimentsConfig = next
      ? { enabled: true, overrides: { [HOST_DEV_MODE_FLAG]: true } }
      : { enabled: false, overrides: {} };
    try {
      await StudioApi.saveHostExperimentsConfig(nextConfig);
      const store = useConfigStore.getState();
      const receivedUpdate = (store.config?.config_revision ?? 0) > (config?.config_revision ?? 0);
      if (!receivedUpdate || isHostDeveloperModeEnabled(store.config) !== next) {
        await store.fetchConfig();
      }
      notify.success(next ? s.settingsHostDevModeEnabledNotice : s.settingsHostDevModeDisabledNotice);
    } catch (error) {
      notify.error(fillTemplate(s.settingsHostDevModeSaveFailed, { error: configSaveErrorMessage(error) }));
    } finally {
      setSaving(false);
    }
  };

  const telemetryText = (() => {
    if (!status) return null;
    if (!status.relay_proxy_running) return s.settingsHostDevModeGatewayStopped;
    if (status.last_intercepted_at_ms > 0) {
      const formattedTime = new Date(status.last_intercepted_at_ms).toLocaleTimeString([], {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      });
      return fillTemplate(s.settingsHostDevModeSynced, {
        time: formattedTime,
        count: String(status.intercept_count),
      });
    }
    return enabled ? s.settingsHostDevModeWaitingSync : null;
  })();

  return (
    <SettingsCard title={s.settingsHostDevModeCardTitle} icon={<FlaskConical size={18} />}>
      <div className="py-1">
        <SettingRow
          icon={<FlaskConical size={18} />}
          title={s.settingsHostDevModeTitle}
          description={s.settingsHostDevModeDesc}
        >
          <StudioSwitch
            checked={enabled}
            disabled={saving}
            onCheckedChange={(checked) => void handleToggle(checked)}
          />
        </SettingRow>
      </div>

      {telemetryText && (
        <div
          className="mt-2 flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-[11px]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant)',
          }}
        >
          <span className="truncate">{telemetryText}</span>
          <button
            type="button"
            onClick={() => void refreshStatus()}
            className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)]"
            style={{ color: 'var(--studio-text-accent)' }}
          >
            <RefreshCw size={11} />
            <span>{s.commonRefresh}</span>
          </button>
        </div>
      )}
    </SettingsCard>
  );
};

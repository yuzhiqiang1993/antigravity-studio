import { useCallback, useMemo } from 'react';
import { Sparkles, Activity, LayoutDashboard, Sliders, Radio, Clock, Gauge } from 'lucide-react';
import type { AppConfig } from '../../../types';
import type { TrayTitleConfig } from '../../../types/ipc';
import { StudioBrandMark } from '../../../components/ui/StudioBrandMark';
import { useTranslation } from '../../../i18n';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

interface TrayMetricSwitchesProps {
  trayConfig: TrayTitleConfig;
  handleUpdateTrayConfig: (patch: Partial<TrayTitleConfig>) => void;
}

function TrayMetricSwitches({ trayConfig, handleUpdateTrayConfig }: TrayMetricSwitchesProps) {
  const { t } = useTranslation();

  return (
    <>
      <SettingsDivider />

      {/* 活跃会话数 */}
      <SettingRow
        icon={<Radio size={18} />}
        title={t('settingsTrayActiveSessions')}
        description={t('settingsTrayActiveSessionsDesc')}
      >
        <StudioSwitch
          checked={trayConfig.show_active_sessions !== false}
          onChange={(checked) => handleUpdateTrayConfig({ show_active_sessions: checked })}
        />
      </SettingRow>

      <SettingsDivider />

      {/* 今日平均响应耗时 */}
      <SettingRow
        icon={<Clock size={18} />}
        title={t('settingsTrayAvgDuration')}
        description={t('settingsTrayAvgDurationDesc')}
      >
        <StudioSwitch
          checked={!!trayConfig.show_avg_duration}
          onChange={(checked) => handleUpdateTrayConfig({ show_avg_duration: checked })}
        />
      </SettingRow>

      <SettingsDivider />

      {/* 输出吞吐速率 TPS */}
      <SettingRow
        icon={<Gauge size={18} />}
        title={t('settingsTrayTps')}
        description={t('settingsTrayTpsDesc')}
      >
        <StudioSwitch
          checked={!!trayConfig.show_tps}
          onChange={(checked) => handleUpdateTrayConfig({ show_tps: checked })}
        />
      </SettingRow>

      <SettingsDivider />

      {/* 最新使用模型 */}
      <SettingRow
        icon={<Sparkles size={18} />}
        title={t('settingsTrayLatestModel')}
        description={t('settingsTrayLatestModelDesc')}
      >
        <StudioSwitch
          checked={!!trayConfig.show_latest_model}
          onChange={(checked) => handleUpdateTrayConfig({ show_latest_model: checked })}
        />
      </SettingRow>
    </>
  );
}

interface TraySettingsCardProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  currentModel: string;
}

export function TraySettingsCard({ config, onUpdateConfig, currentModel }: TraySettingsCardProps) {
  const { t } = useTranslation();
  const trayConfig: TrayTitleConfig = useMemo(() => ({
    show_only_icon: false,
    show_active_sessions: true,
    show_avg_duration: false,
    show_tps: false,
    show_latest_model: false,
    style: 'compact',
    ...(config?.tray_config || {}),
  }), [config?.tray_config]);

  const handleUpdateTrayConfig = useCallback((patch: Partial<TrayTitleConfig>) => {
    const next: TrayTitleConfig = { ...trayConfig, ...patch };
    onUpdateConfig({ tray_config: next });
  }, [onUpdateConfig, trayConfig]);

  return (
    <SettingsCard title={t('settingsTrayCardTitle')} icon={<Activity size={18} />}>
      {/* 仅显示图标 */}
      <SettingRow
        icon={<LayoutDashboard size={18} />}
        title={t('settingsTrayOnlyIcon')}
        description={t('settingsTrayOnlyIconDesc')}
      >
        <StudioSwitch
          checked={!!trayConfig.show_only_icon}
          onChange={(checked) => handleUpdateTrayConfig({ show_only_icon: checked })}
        />
      </SettingRow>

      {!trayConfig.show_only_icon && (
        <>
          <SettingsDivider />

          <TrayPreview trayConfig={trayConfig} currentModel={currentModel} />

          <SettingsDivider />

          {/* 排布风格 */}
          <SettingRow
            icon={<Sliders size={18} />}
            title={t('settingsTrayStyle')}
            description={t('settingsTrayStyleDesc')}
          >
            <StudioSegmented<'compact' | 'labeled'>
              size="sm"
              value={trayConfig.style === 'labeled' ? 'labeled' : 'compact'}
              onChange={(style) => handleUpdateTrayConfig({ style })}
              options={[
                { value: 'compact', label: t('settingsTrayStyleCompact') },
                { value: 'labeled', label: t('settingsTrayStyleLabeled') },
              ]}
            />
          </SettingRow>

          <TrayMetricSwitches trayConfig={trayConfig} handleUpdateTrayConfig={handleUpdateTrayConfig} />
        </>
      )}
    </SettingsCard>
  );
}

function TrayPreview({ trayConfig, currentModel }: { trayConfig: TrayTitleConfig; currentModel: string }) {
  const { t, language } = useTranslation();
  const previewText = useMemo(() => {
    const isLabeled = trayConfig.style === 'labeled';
    const isZh = language === 'zh-CN';
    const parts: string[] = [];
    if (trayConfig.show_active_sessions) parts.push(isLabeled ? (isZh ? '会话 1' : 'SES 1') : '1');
    if (trayConfig.show_avg_duration) parts.push(isLabeled ? (isZh ? '耗时 1.25s' : 'LAT 1.25s') : '1.25s');
    if (trayConfig.show_tps) parts.push(isLabeled ? 'TPS 45.2' : '45.2t/s');
    if (trayConfig.show_latest_model) {
      const sampleModel = currentModel || (language === 'zh-CN' ? '自动模型' : 'auto-model');
      parts.push(sampleModel);
    }
    return parts.join(' · ');
  }, [language, trayConfig, currentModel]);

  return (
    <div className="py-2 flex items-center justify-between gap-4">
      <div className="flex flex-col gap-0.5">
        <span className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
          {t('settingsTrayPreviewTitle')}
        </span>
        <span className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
          {t('settingsTrayPreviewDesc')}
        </span>
      </div>
      <div
        className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-mono font-medium shadow-2xs select-none"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
          border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
        }}
      >
        <StudioBrandMark className="w-3.5 h-3.5 shrink-0" />
        <span
          className="w-1.5 h-1.5 rounded-full shrink-0"
          style={{ backgroundColor: 'var(--studio-badge-success-dot)' }}
        />
        <span className="text-[var(--studio-text-primary)]">
          {previewText || t('settingsTrayPreviewEmpty')}
        </span>
      </div>
    </div>
  );
}

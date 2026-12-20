import { useCallback, useMemo } from 'react';
import { Sparkles, Activity, LayoutDashboard, Sliders, Radio, Clock, Gauge } from 'lucide-react';
import type { AppConfig } from '../../../types';
import type { TrayTitleConfig } from '../../../types/ipc';
import { StudioBrandMark } from '../../../components/ui/StudioBrandMark';
import { useTranslation } from '../../../i18n';
import { SettingsDivider, SettingsPanel, SettingTile } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

interface TrayMetricSwitchesProps {
  trayConfig: TrayTitleConfig;
  disabled: boolean;
  handleUpdateTrayConfig: (patch: Partial<TrayTitleConfig>) => void;
}

function TrayMetricSwitches({ trayConfig, disabled, handleUpdateTrayConfig }: TrayMetricSwitchesProps) {
  const { t } = useTranslation();
  const metrics = [
    {
      key: 'active_sessions',
      icon: <Radio size={15} />,
      title: t('settingsTrayActiveSessions'),
      description: t('settingsTrayActiveSessionsDesc'),
      checked: trayConfig.show_active_sessions !== false,
      onChange: (checked: boolean) => handleUpdateTrayConfig({ show_active_sessions: checked }),
    },
    {
      key: 'avg_duration',
      icon: <Clock size={15} />,
      title: t('settingsTrayAvgDuration'),
      description: t('settingsTrayAvgDurationDesc'),
      checked: Boolean(trayConfig.show_avg_duration),
      onChange: (checked: boolean) => handleUpdateTrayConfig({ show_avg_duration: checked }),
    },
    {
      key: 'tps',
      icon: <Gauge size={15} />,
      title: t('settingsTrayTps'),
      description: t('settingsTrayTpsDesc'),
      checked: Boolean(trayConfig.show_tps),
      onChange: (checked: boolean) => handleUpdateTrayConfig({ show_tps: checked }),
    },
    {
      key: 'latest_model',
      icon: <Sparkles size={15} />,
      title: t('settingsTrayLatestModel'),
      description: t('settingsTrayLatestModelDesc'),
      checked: Boolean(trayConfig.show_latest_model),
      onChange: (checked: boolean) => handleUpdateTrayConfig({ show_latest_model: checked }),
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-3 @[620px]:grid-cols-2 @[1140px]:grid-cols-4">
      {metrics.map((item) => (
        <SettingTile
          key={item.key}
          layout="stacked"
          icon={item.icon}
          title={item.title}
          description={item.description}
          active={!disabled && item.checked}
          disabled={disabled}
        >
          <StudioSwitch
            checked={item.checked}
            disabled={disabled}
            onChange={item.onChange}
          />
        </SettingTile>
      ))}
    </div>
  );
}

interface TraySettingsCardProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  currentModel: string;
}

/** 菜单栏状态显示全宽面板：顶栏右侧嵌拟真菜单栏预览条，下方主控 2 列 + 4 列流式指标格。 */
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

  const iconOnly = Boolean(trayConfig.show_only_icon);

  return (
    <SettingsPanel
      title={t('settingsTrayCardTitle')}
      subtitle={t('settingsTrayPreviewDesc')}
      icon={<Activity size={15} />}
      trailing={<TrayPreview trayConfig={trayConfig} currentModel={currentModel} />}
      bodyClassName="gap-3.5 p-4"
    >
      <div className="grid grid-cols-1 gap-3 @[940px]:grid-cols-2">
        <SettingTile
          icon={<LayoutDashboard size={16} />}
          title={t('settingsTrayOnlyIcon')}
          description={t('settingsTrayOnlyIconDesc')}
          active={iconOnly}
        >
          <StudioSwitch
            checked={iconOnly}
            onChange={(checked) => handleUpdateTrayConfig({ show_only_icon: checked })}
          />
        </SettingTile>

        <SettingTile
          icon={<Sliders size={16} />}
          title={t('settingsTrayStyle')}
          description={t('settingsTrayStyleDesc')}
          disabled={iconOnly}
        >
          <StudioSegmented<'compact' | 'labeled'>
            size="sm"
            value={trayConfig.style === 'labeled' ? 'labeled' : 'compact'}
            onChange={(style) => handleUpdateTrayConfig({ style })}
            options={[
              { value: 'compact', label: t('settingsTrayStyleCompact'), disabled: iconOnly },
              { value: 'labeled', label: t('settingsTrayStyleLabeled'), disabled: iconOnly },
            ]}
          />
        </SettingTile>
      </div>

      <SettingsDivider />

      <TrayMetricSwitches
        trayConfig={trayConfig}
        disabled={iconOnly}
        handleUpdateTrayConfig={handleUpdateTrayConfig}
      />
    </SettingsPanel>
  );
}

function TrayPreview({ trayConfig, currentModel }: { trayConfig: TrayTitleConfig; currentModel: string }) {
  const { t, language } = useTranslation();
  const iconOnly = Boolean(trayConfig.show_only_icon);
  const previewText = useMemo(() => {
    if (iconOnly) return '';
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
  }, [iconOnly, language, trayConfig, currentModel]);

  return (
    <div className="flex items-center gap-2 select-none">
      <span className="hidden text-[12px] text-[var(--md-sys-color-on-surface-variant)] @[640px]:inline">
        {t('settingsTrayPreviewTitle')}
      </span>
      <div
        className="inline-flex max-w-[320px] items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[12px] font-medium tabular-nums"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 68%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
        }}
      >
        <StudioBrandMark className="h-3.5 w-3.5 shrink-0" />
        {!iconOnly && (
          <>
            <span
              className="h-1.5 w-1.5 shrink-0 rounded-full"
              style={{ backgroundColor: 'var(--studio-badge-success-dot)' }}
            />
            <span className="truncate text-[var(--studio-text-primary)]">
              {previewText || t('settingsTrayPreviewEmpty')}
            </span>
          </>
        )}
      </div>
    </div>
  );
}

import React from 'react';
import { clsx } from 'clsx';
import { FolderCog, Monitor } from 'lucide-react';
import type { AppConfig } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useConfigStore } from '../../../stores/useConfigStore';
import { SettingRow, SettingsCard } from '../../../components/ui/SettingRow';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { HostComposerCdpPanel } from '../../../components/host/HostComposerCdpPanel';
import { HostDeveloperModeCard } from './HostDeveloperModeCard';

/** 宿主路径键。 */
export const HOST_PATH_KEYS = ['ide', 'app', 'extension', 'cli'] as const;

export type HostPathKey = (typeof HOST_PATH_KEYS)[number];

export interface HostSettingsSectionProps {
  config: AppConfig | null;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}

/**
 * 宿主增强分区。
 *
 * 集中管理面向外部宿主客户端的增强配置：
 * 1. 宿主开发者面板（向已接管代理的 Antigravity App 注入 enable-developer-mode）；
 * 2. 客户端界面增强（Composer HUD）；
 * 3. 宿主安装路径与启动参数。
 */
export const HostSettingsSection: React.FC<HostSettingsSectionProps> = ({
  config,
  onConfigureHostPath,
}) => {
  return (
    <div className="flex w-full flex-col gap-4">
      <HostDeveloperModeCard config={config} />
      <HostComposerCdpPanel
        variant="settings"
        onConfigSaved={(cfg) => useConfigStore.getState().patchConfig({ composer_hud: cfg })}
      />
      <HostPathSettingsCard config={config} onConfigureHostPath={onConfigureHostPath} />
    </div>
  );
};

interface HostPathSettingsCardProps {
  config: AppConfig | null;
  onConfigureHostPath: ((key: HostPathKey, dialogTitle: string) => void) | undefined;
}

function HostPathSettingsCard({ config, onConfigureHostPath }: HostPathSettingsCardProps) {
  const { t, s } = useTranslation();
  const customHostPaths = (config?.custom_host_paths ?? {}) as Record<string, string | undefined>;
  const customHostLaunchArgs = (config?.custom_host_launch_args ?? {}) as Record<string, string | undefined>;

  return (
    <SettingsCard title={s.settingsAccountAndAppCardTitle} icon={<FolderCog size={18} />}>
      {onConfigureHostPath && (
        <div className="py-1">
          <SettingRow
            icon={<Monitor size={18} />}
            title={s.settingsHostPathsTitle}
            description={s.settingsHostPathsDesc}
          >
            <div
              className="flex h-7 items-center gap-0.5 rounded-lg border p-0.5"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
              }}
            >
              {HOST_PATH_KEYS.map((key) => {
                const customPath = (customHostPaths[key] || '').trim();
                const customArgs =
                  key === 'cli'
                    ? ''
                    : (customHostLaunchArgs[key] || (key === 'extension' ? customHostLaunchArgs.vscode : '') || '').trim();
                const hasCustom = customPath !== '' || customArgs !== '';
                const shortLabel =
                  key === 'ide'
                    ? 'IDE'
                    : key === 'app'
                      ? 'App'
                      : key === 'extension'
                        ? 'VS Code'
                        : 'CLI';
                const dialogTitle =
                  key === 'extension'
                    ? s.settingsHostPathDialogTitleExtension
                    : key === 'ide'
                      ? s.settingsHostPathDialogTitleIde
                      : key === 'app'
                        ? s.settingsHostPathDialogTitleApp
                        : s.settingsHostPathDialogTitleCli;
                const tooltipParts: string[] = [];
                if (customPath) tooltipParts.push(customPath);
                if (customArgs) tooltipParts.push(`${s.settingsHostLaunchArgsTooltipPrefix}: ${customArgs}`);
                const tooltipText =
                  tooltipParts.length > 0
                    ? tooltipParts.join(' · ')
                    : t('settingsHostPathAuto', { title: shortLabel });
                return (
                  <StudioTooltip
                    key={key}
                    text={tooltipText}
                    position="above"
                  >
                    <button
                      type="button"
                      onClick={() => onConfigureHostPath(key, dialogTitle)}
                      className={clsx(
                        'h-full cursor-pointer rounded-md px-2.5 text-xs transition-colors',
                        hasCustom
                          ? 'border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[var(--md-sys-color-surface)] font-bold text-[var(--studio-text-accent)] shadow-xs'
                          : 'border border-transparent font-medium text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]'
                      )}
                    >
                      {hasCustom
                        ? t('settingsHostPathCustom', { title: shortLabel })
                        : t('settingsHostPathAuto', { title: shortLabel })}
                    </button>
                  </StudioTooltip>
                );
              })}
            </div>
          </SettingRow>
        </div>
      )}
    </SettingsCard>
  );
}

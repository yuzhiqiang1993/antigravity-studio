import React from 'react';
import type { AppConfig } from '../../../types';
import { AppearancePreferenceCard, SystemPreferenceCard } from './GeneralPreferenceCard';
import { TraySettingsCard } from './TraySettingsCard';
import { ExternalBrowserSettingsCard } from './ExternalBrowserSettingsCard';

interface GeneralSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/**
 * 常规偏好分区：外观与界面、状态栏显示、外部链接与浏览器、通知与更新。
 */
export const GeneralSettingsSection: React.FC<GeneralSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const currentModel = ((config?.ai_title_model as string) || '').trim();

  return (
    <div className="flex w-full flex-col gap-4">
      <AppearancePreferenceCard onUpdateConfig={onUpdateConfig} />
      <TraySettingsCard
        config={config}
        onUpdateConfig={onUpdateConfig}
        currentModel={currentModel}
      />
      <ExternalBrowserSettingsCard />
      <SystemPreferenceCard config={config} onUpdateConfig={onUpdateConfig} />
    </div>
  );
};

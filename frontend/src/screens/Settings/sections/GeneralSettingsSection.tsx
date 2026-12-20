import React from 'react';
import type { AppConfig } from '../../../types';
import { AppearancePreferenceCard, SystemPreferenceCard } from './GeneralPreferenceCard';
import { TraySettingsCard } from './TraySettingsCard';

interface GeneralSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/**
 * 常规偏好分区：界面语言、减少动态效果、通知与更新、状态栏显示。
 */
export const GeneralSettingsSection: React.FC<GeneralSettingsSectionProps> = ({
  config,
  onUpdateConfig,
}) => {
  const currentModel = ((config?.ai_title_model as string) || '').trim();

  return (
    <div className="flex w-full flex-col gap-4">
      <AppearancePreferenceCard onUpdateConfig={onUpdateConfig} />
      <SystemPreferenceCard config={config} onUpdateConfig={onUpdateConfig} />
      <TraySettingsCard
        config={config}
        onUpdateConfig={onUpdateConfig}
        currentModel={currentModel}
      />
    </div>
  );
};

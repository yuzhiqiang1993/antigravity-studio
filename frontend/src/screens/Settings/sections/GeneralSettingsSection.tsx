import React from 'react';
import type { AppConfig } from '../../../types';
import { AppearancePreferenceCard, SystemPreferenceCard } from './GeneralPreferenceCard';
import { LocalControlSettingsCard } from './LocalControlSettingsCard';
import { TraySettingsCard } from './TraySettingsCard';

export interface GeneralSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
}

/**
 * 常规偏好分区。
 *
 * 三张纯 Studio 偏好卡片：
 * 1. 外观与界面 —— 界面语言、外观主题、配色方案、减少动态效果；
 * 2. 通知与更新 —— 自动检查更新、桌面通知；
 * 3. 状态栏显示 —— 菜单栏图标与实时指标配置。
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
      <LocalControlSettingsCard />
      <TraySettingsCard
        config={config}
        onUpdateConfig={onUpdateConfig}
        currentModel={currentModel}
      />
    </div>
  );
};

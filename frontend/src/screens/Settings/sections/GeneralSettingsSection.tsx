import React from 'react';
import type { AppConfig } from '../../../types';
import { AppearancePreferenceCard, SystemPreferenceCard } from './GeneralPreferenceCard';
import { TraySettingsCard } from './TraySettingsCard';

interface GeneralSettingsSectionProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  onOpenAppearance?: () => void;
}

/**
 * 常规偏好分区。
 *
 * 三张纯 Studio 偏好卡片：
 * 1. 语言与外观入口 —— 界面语言、减少动态效果，并一键跳转独立的「外观」分区管理主题；
 * 2. 通知与更新 —— 自动检查更新、桌面通知；
 * 3. 状态栏显示 —— 菜单栏图标与实时指标配置。
 */
export const GeneralSettingsSection: React.FC<GeneralSettingsSectionProps> = ({
  config,
  onUpdateConfig,
  onOpenAppearance,
}) => {
  const currentModel = ((config?.ai_title_model as string) || '').trim();

  return (
    <div className="flex w-full flex-col gap-4">
      <AppearancePreferenceCard
        onUpdateConfig={onUpdateConfig}
        onOpenAppearance={onOpenAppearance}
      />
      <SystemPreferenceCard config={config} onUpdateConfig={onUpdateConfig} />
      <TraySettingsCard
        config={config}
        onUpdateConfig={onUpdateConfig}
        currentModel={currentModel}
      />
    </div>
  );
};

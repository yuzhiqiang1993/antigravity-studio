import React from 'react';
import type { AppConfig } from '../../../types';
import { HostComposerCdpPanel } from '../../../components/host/HostComposerCdpPanel';
import type { HostPathKey } from '../../../components/host/HostClientCardsGrid';

export type { HostPathKey };

interface HostSettingsSectionProps {
  config: AppConfig | null;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}

/**
 * 客户端配置分页：统一承载输入框界面增强示例、自动开关/模型条，以及合并后的四客户端状态与启动路径卡片。
 */
export const HostSettingsSection: React.FC<HostSettingsSectionProps> = ({
  config,
  onConfigureHostPath,
}) => (
  <div className="flex w-full flex-col">
    <HostComposerCdpPanel appConfig={config} onConfigureHostPath={onConfigureHostPath} />
  </div>
);

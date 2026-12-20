import React from 'react';
import { Settings, Router, Bot, HardDrive, Gauge, Info } from 'lucide-react';
import type { I18nDictionary } from '../../../i18n';

/**
 * 设置页分区枚举。
 *
 * 外观主题、宿主增强与实验开关已迁入独立主导航「外观与增强」，
 * 此处仅保留系统偏好与基础运维配置（常规 / AI 策略 / 网络代理 / 数据与日志 / 性能监控 / 关于）。
 */
export type SettingsSectionId =
  | 'general'
  | 'subagent'
  | 'network'
  | 'data'
  | 'performance'
  | 'about';

export const SETTINGS_SECTION_ORDER: SettingsSectionId[] = [
  'general',
  'subagent',
  'network',
  'data',
  'performance',
  'about',
];

/** 分区图标。 */
export const settingsSectionIcon = (section: SettingsSectionId, size = 15): React.ReactNode => {
  switch (section) {
    case 'general':
      return <Settings size={size} />;
    case 'subagent':
      return <Bot size={size} />;
    case 'network':
      return <Router size={size} />;
    case 'data':
      return <HardDrive size={size} />;
    case 'performance':
      return <Gauge size={size} />;
    case 'about':
      return <Info size={size} />;
  }
};

/** 分区标题。 */
export const settingsSectionTitle = (section: SettingsSectionId, s: I18nDictionary): string => {
  switch (section) {
    case 'general':
      return s.settingsGeneral;
    case 'subagent':
      return s.settingsAiPolicyTab;
    case 'network':
      return s.settingsNetwork;
    case 'data':
      return s.settingsData;
    case 'performance':
      return s.settingsPerformanceTab;
    case 'about':
      return s.settingsAboutTab;
  }
};

/** 性能分区是否对该配置可见。 */
export const isSectionVisible = (section: SettingsSectionId, developerMode: boolean): boolean =>
  section !== 'performance' || developerMode;

/** 当前可见分区列表（顺序稳定，供 Tab 栏与方向动画共用）。 */
export const visibleSections = (developerMode: boolean): SettingsSectionId[] =>
  SETTINGS_SECTION_ORDER.filter((section) => isSectionVisible(section, developerMode));

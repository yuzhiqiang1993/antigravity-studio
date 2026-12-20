import React from 'react';
import { Settings, Palette, Monitor, FlaskConical, Router, Bot, HardDrive, Gauge, Info } from 'lucide-react';
import type { I18nDictionary } from '../../../i18n';

/**
 * 设置页分区枚举。
 *
 * Tab 栏与方向感知动画依赖该声明顺序（用于判定滑动方向）。
 */
export type SettingsSectionId =
  | 'general'
  | 'appearance'
  | 'host'
  | 'experiments'
  | 'subagent'
  | 'network'
  | 'data'
  | 'performance'
  | 'about';

export const SETTINGS_SECTION_ORDER: SettingsSectionId[] = [
  'general',
  'appearance',
  'host',
  'experiments',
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
    case 'appearance':
      return <Palette size={size} />;
    case 'host':
      return <Monitor size={size} />;
    case 'experiments':
      return <FlaskConical size={size} />;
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

/**
 * 分区标题。
 *
 * 性能监控分区仅在开发者模式下可见
 * `sections.filter { it != PERFORMANCE || config.isDebugMode }` 完全一致。
 */
export const settingsSectionTitle = (section: SettingsSectionId, s: I18nDictionary): string => {
  switch (section) {
    case 'general':
      return s.settingsGeneral;
    case 'appearance':
      return s.settingsAppearanceTab;
    case 'host':
      return s.settingsHost;
    case 'experiments':
      return s.settingsExperimentsTab;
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

import React from 'react';
import { Settings, Router, Bot, HardDrive, Gauge, Info } from 'lucide-react';
import type { I18nDictionary } from '../../../i18n';

/**
 * 设置页分区枚举（1:1 对齐 CMP `screens/settings/SettingsSection.kt`）。
 *
 * 顺序即 CMP `SettingsSection.entries` 的声明顺序，Tab 栏与方向感知动画
 * 都依赖该顺序（`ordinal` 用于判定滑动方向）。
 */
export type SettingsSectionId = 'general' | 'network' | 'subagent' | 'data' | 'performance' | 'about';

export const SETTINGS_SECTION_ORDER: SettingsSectionId[] = [
  'general',
  'network',
  'subagent',
  'data',
  'performance',
  'about',
];

/** 分区图标（1:1 对齐 CMP `SettingsSectionExt.kt::icon()`）。 */
export const settingsSectionIcon = (section: SettingsSectionId, size = 15): React.ReactNode => {
  switch (section) {
    case 'general':
      return <Settings size={size} />;
    case 'network':
      return <Router size={size} />;
    case 'subagent':
      return <Bot size={size} />;
    case 'data':
      return <HardDrive size={size} />;
    case 'performance':
      return <Gauge size={size} />;
    case 'about':
      return <Info size={size} />;
  }
};

/**
 * 分区标题（1:1 对齐 CMP `SettingsSectionExt.kt::title(s)`）。
 *
 * 性能监控分区仅在开发者模式下可见，与 CMP `SettingsScreen` 中
 * `sections.filter { it != PERFORMANCE || config.isDebugMode }` 完全一致。
 */
export const settingsSectionTitle = (section: SettingsSectionId, s: I18nDictionary): string => {
  switch (section) {
    case 'general':
      return s.settingsGeneral;
    case 'network':
      return s.settingsNetwork;
    case 'subagent':
      return s.settingsSubagentModel;
    case 'data':
      return s.settingsData;
    case 'performance':
      return s.settingsPerformance;
    case 'about':
      return s.settingsAbout;
  }
};

/** 性能分区是否对该配置可见（CMP `config.isDebugMode` 门控）。 */
export const isSectionVisible = (section: SettingsSectionId, developerMode: boolean): boolean =>
  section !== 'performance' || developerMode;

/** 当前可见分区列表（顺序稳定，供 Tab 栏与方向动画共用）。 */
export const visibleSections = (developerMode: boolean): SettingsSectionId[] =>
  SETTINGS_SECTION_ORDER.filter((section) => isSectionVisible(section, developerMode));

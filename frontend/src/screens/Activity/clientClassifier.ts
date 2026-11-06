/**
 * 客户端来源语义化分类与徽章样式（1:1 对齐 CMP `ActivityLogBadges` 的
 * ClientSourceBadge / SessionSourceType 八类归并）。
 *
 * Go 后端 roster 下 client_source 存的是 DetectClientSource 的可读名
 * （"Antigravity App" / "Antigravity IDE" / "VS Code" / "Cursor" ...），
 * 也有早期数据存的是 "antigravity" / "ide" 之类裸键；这里统一归并。
 */

import { MUTED_BADGE_CLASS } from "../../theme/mutedBadge";

export type ClientSourceKind =
  | 'app'
  | 'ide'
  | 'cli'
  | 'vscode'
  | 'cursor'
  | 'windsurf'
  | 'jetbrains'
  | 'zed'
  | 'xcode'
  | 'unknown';

export interface ClientSourceInfo {
  kind: ClientSourceKind;
  /** 徽章短标签 */
  label: string;
  labelEn: string;
  /** Tailwind 样式 */
  badgeClass: string;
}

const CLIENT_SOURCE_TABLE: Record<ClientSourceKind, Omit<ClientSourceInfo, 'kind'>> = {
  app: {
    label: 'Antigravity App',
    labelEn: 'Antigravity App',
    badgeClass: MUTED_BADGE_CLASS,
  },
  ide: {
    label: 'Antigravity IDE',
    labelEn: 'Antigravity IDE',
    badgeClass: MUTED_BADGE_CLASS,
  },
  cli: {
    label: 'CLI',
    labelEn: 'CLI',
    badgeClass: MUTED_BADGE_CLASS,
  },
  vscode: {
    label: 'VS Code',
    labelEn: 'VS Code',
    badgeClass: MUTED_BADGE_CLASS,
  },
  cursor: {
    label: 'Cursor',
    labelEn: 'Cursor',
    badgeClass: MUTED_BADGE_CLASS,
  },
  windsurf: {
    label: 'Windsurf',
    labelEn: 'Windsurf',
    badgeClass: MUTED_BADGE_CLASS,
  },
  jetbrains: {
    label: 'JetBrains',
    labelEn: 'JetBrains',
    badgeClass: MUTED_BADGE_CLASS,
  },
  zed: {
    label: 'Zed',
    labelEn: 'Zed',
    badgeClass: MUTED_BADGE_CLASS,
  },
  xcode: {
    label: 'Xcode',
    labelEn: 'Xcode',
    badgeClass: MUTED_BADGE_CLASS,
  },
  unknown: {
    label: '未知客户端',
    labelEn: 'Unknown',
    badgeClass: MUTED_BADGE_CLASS,
  },
};

/**
 * 归一化 client_source 字符串（1:1 对齐后端 clientKindAliases 的归并口径）：
 * 先小写去空格，再按别名字典匹配；未命中归入 unknown 或保留原值展示。
 */
export function classifyClientSource(raw?: string | null): ClientSourceInfo {
  const value = (raw ?? '').trim().toLowerCase();
  if (value === '') {
    return { kind: 'unknown', ...CLIENT_SOURCE_TABLE.unknown };
  }
  if (value.includes('cursor')) return { kind: 'cursor', ...CLIENT_SOURCE_TABLE.cursor };
  if (value.includes('windsurf')) return { kind: 'windsurf', ...CLIENT_SOURCE_TABLE.windsurf };
  if (value.includes('jetbrains') || value.includes('intellij'))
    return { kind: 'jetbrains', ...CLIENT_SOURCE_TABLE.jetbrains };
  if (value.includes('zed')) return { kind: 'zed', ...CLIENT_SOURCE_TABLE.zed };
  if (value.includes('xcode')) return { kind: 'xcode', ...CLIENT_SOURCE_TABLE.xcode };
  if (
    value.includes('vscode') ||
    value.includes('vs code') ||
    value.includes('vs_code') ||
    value.includes('codeium')
  )
    return { kind: 'vscode', ...CLIENT_SOURCE_TABLE.vscode };
  if (value.includes('ide')) return { kind: 'ide', ...CLIENT_SOURCE_TABLE.ide };
  if (value.includes('cli') || value === 'agy' || value.includes('antigravity cli'))
    return { kind: 'cli', ...CLIENT_SOURCE_TABLE.cli };
  if (
    value.includes('antigravity') ||
    value === 'app' ||
    value === 'standalone' ||
    value.includes('2.0') ||
    value.includes('desktop') ||
    value.includes('electron')
  )
    return { kind: 'app', ...CLIENT_SOURCE_TABLE.app };
  // 未知来源：保留原值展示，避免把陌生宿主误标成 Antigravity
  return {
    kind: 'unknown',
    label: (raw ?? '').trim() || '未知客户端',
    labelEn: (raw ?? '').trim() || 'Unknown',
    badgeClass: CLIENT_SOURCE_TABLE.unknown.badgeClass,
  };
}

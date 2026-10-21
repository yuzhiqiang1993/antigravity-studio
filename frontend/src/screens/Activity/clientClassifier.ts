/**
 * 客户端来源语义化分类与徽章样式（1:1 对齐 CMP `ActivityLogBadges` 的
 * ClientSourceBadge / SessionSourceType 八类归并）。
 *
 * Go 后端 roster 下 client_source 存的是 DetectClientSource 的可读名
 * （"Antigravity 2.0" / "Antigravity IDE" / "VS Code" / "Cursor" ...），
 * 也有早期数据存的是 "antigravity" / "ide" 之类裸键；这里统一归并。
 */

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
    label: 'Antigravity 2.0',
    labelEn: 'Antigravity 2.0',
    badgeClass: 'bg-sky-50 text-sky-600 border-sky-100',
  },
  ide: {
    label: 'Antigravity IDE',
    labelEn: 'Antigravity IDE',
    badgeClass: 'bg-violet-50 text-violet-600 border-violet-100',
  },
  cli: {
    label: 'CLI',
    labelEn: 'CLI',
    badgeClass: 'bg-teal-50 text-teal-600 border-teal-100',
  },
  vscode: {
    label: 'VS Code',
    labelEn: 'VS Code',
    badgeClass: 'bg-blue-50 text-blue-600 border-blue-100',
  },
  cursor: {
    label: 'Cursor',
    labelEn: 'Cursor',
    badgeClass: 'bg-slate-100 text-slate-700 border-slate-200',
  },
  windsurf: {
    label: 'Windsurf',
    labelEn: 'Windsurf',
    badgeClass: 'bg-cyan-50 text-cyan-600 border-cyan-100',
  },
  jetbrains: {
    label: 'JetBrains',
    labelEn: 'JetBrains',
    badgeClass: 'bg-fuchsia-50 text-fuchsia-600 border-fuchsia-100',
  },
  zed: {
    label: 'Zed',
    labelEn: 'Zed',
    badgeClass: 'bg-indigo-50 text-indigo-600 border-indigo-100',
  },
  xcode: {
    label: 'Xcode',
    labelEn: 'Xcode',
    badgeClass: 'bg-orange-50 text-orange-600 border-orange-100',
  },
  unknown: {
    label: '未知宿主',
    labelEn: 'Unknown',
    badgeClass: 'bg-slate-100 text-slate-500 border-slate-200',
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
    label: (raw ?? '').trim() || '未知宿主',
    labelEn: (raw ?? '').trim() || 'Unknown',
    badgeClass: CLIENT_SOURCE_TABLE.unknown.badgeClass,
  };
}

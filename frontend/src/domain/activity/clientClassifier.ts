/**
 * 客户端来源分类与徽章样式。
 *
 * Go 后端 roster 下 client_source 存的是 DetectClientSource 的可读名
 * （"Antigravity App" / "Antigravity IDE" / "VS Code" / "Cursor" ...），
 * 也有早期数据存的是 "antigravity" / "ide" 之类裸键；这里统一归并。
 */

import { dictionaryFor } from '../../i18n/lookup.ts';
import { MUTED_BADGE_CLASS } from '../../theme/mutedBadge.ts';
import { HOST_DISPLAY_NAME } from '../host/hostIdentity.ts';

type ClientSourceKind = keyof typeof CLIENT_SOURCE_LABELS | 'unknown';

interface ClientSourceInfo {
  kind: ClientSourceKind;
  /** 徽章短标签 */
  label: string;
  /** Tailwind 样式 */
  badgeClass: string;
}

export const CLIENT_SOURCE_LABELS = {
  app: HOST_DISPLAY_NAME.app,
  ide: HOST_DISPLAY_NAME.ide,
  cli: 'CLI',
  vscode: 'VS Code',
  cursor: 'Cursor',
  windsurf: 'Windsurf',
  jetbrains: 'JetBrains',
  zed: 'Zed',
  xcode: 'Xcode',
};

/**
 * 归一化 client_source 字符串（1:1 对齐后端 clientKindAliases 的归并口径）：
 * 先小写去空格，再按别名字典匹配；未命中归入 unknown 或保留原值展示。
 */
function clientSourceKind(value: string): ClientSourceKind {
  if (value.includes('cursor')) return 'cursor';
  if (value.includes('windsurf')) return 'windsurf';
  if (value.includes('jetbrains') || value.includes('intellij'))
    return 'jetbrains';
  if (value.includes('zed')) return 'zed';
  if (value.includes('xcode')) return 'xcode';
  if (
    value.includes('vscode') ||
    value.includes('vs code') ||
    value.includes('vs_code') ||
    value.includes('codeium')
  )
    return 'vscode';
  if (value.includes('ide')) return 'ide';
  if (value.includes('cli') || value === 'agy' || value.includes('antigravity cli'))
    return 'cli';
  if (
    value.includes('antigravity') ||
    value === 'app' ||
    value === 'standalone' ||
    value.includes('2.0') ||
    value.includes('desktop') ||
    value.includes('electron')
  )
    return 'app';
  return 'unknown';
}

export function classifyClientSource(raw?: string | null, language?: string): ClientSourceInfo {
  const source = (raw ?? '').trim();
  const kind = clientSourceKind(source.toLowerCase());
  // 保留陌生宿主原名，避免误标成 Antigravity。
  const label = kind === 'unknown' ? source || dictionaryFor(language).activityDetailUnknownHost : CLIENT_SOURCE_LABELS[kind];
  return { kind, label, badgeClass: MUTED_BADGE_CLASS };
}

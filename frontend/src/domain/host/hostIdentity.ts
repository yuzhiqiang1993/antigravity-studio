import type { HostKey } from '../../types';

/** 宿主官方下载页（1:1 对齐 HostType.officialUrl） */
export const HOST_OFFICIAL_URL: Record<HostKey, string> = {
  app: 'https://antigravity.google/download#antigravity-2',
  extension: 'https://marketplace.visualstudio.com/items?itemName=google.google-antigravity',
  cli: 'https://antigravity.google/download?os=mac#antigravity-cli',
  ide: 'https://antigravity.google/download#antigravity-ide',
};

export const HOST_DOWNLOAD_URL: Record<HostKey, string> = {
  ...HOST_OFFICIAL_URL,
  extension: 'http://antigravity.google/docs/ide/extensions',
};

/** 宿主官方矢量图标（public 资源） */
export const HOST_ICON_SRC: Record<HostKey, string> = {
  app: '/ic_host_antigravity_app.svg',
  extension: '/ic_host_antigravity_extension.svg',
  cli: '/ic_host_antigravity_cli.svg',
  ide: '/ic_host_antigravity_ide.svg',
};

/** CLI 代理启动命令 */
export const CLI_LAUNCH_COMMAND = 'agy-studio --dangerously-skip-permissions';

/**
 * 将后端任意宿主标识归一化为 4 种标准宿主键。
 * 明确拒绝 cursor / windsurf / trae 等非官方宿主，返回 null 交由调用方忽略。
 *
 * 同时兼容客户端展示名（"Antigravity App" / "Antigravity CLI" / "VS Code" / "Cockpit Plugin"…）：
 * 后端 `DetectClientSource` 返回的是展示名，若直接当作 `source_host` 下发，
 * 早期实现会因为匹配不到宿主而丢掉整条光缆。
 */
const THIRD_PARTY_HOST_SUBSTRINGS = [
  'cursor',
  'windsurf',
  'jetbrains',
  'intellij',
  'vscodium',
  'xcode',
  'chrome',
  'browser',
] as const;
const THIRD_PARTY_HOST_WORDS = ['zed', 'trae', 'firefox', 'safari', 'sublime', 'neovim'] as const;

export function normalizeHostKey(raw: unknown): HostKey | null {
  const value = String(raw ?? '')
    .trim()
    .toLowerCase();
  if (!value) return null;
  if (value === 'app' || value === 'extension' || value === 'cli' || value === 'ide') return value;

  if (value === 'vscode') return 'extension';

  const words = value.split(/[^a-z0-9]+/).filter(Boolean);
  const wordSet = new Set(words);
  const hasWord = (word: string) => wordSet.has(word);

  if (
    THIRD_PARTY_HOST_SUBSTRINGS.some((kw) => value.includes(kw)) ||
    THIRD_PARTY_HOST_WORDS.some((word) => wordSet.has(word))
  ) {
    return null;
  }

  // App：Antigravity App 桌面端
  if (
    value === 'antigravity' ||
    value === 'standalone_app' ||
    value.includes('antigravity app') ||
    value.includes('antigravity-2') ||
    value.includes('antigravity 2')
  ) {
    return 'app';
  }
  // Extension：VS Code 插件（含 Cockpit）
  if (
    value.includes('vscode') ||
    value.includes('vs code') ||
    value.includes('vs-code') ||
    value.includes('visual studio code') ||
    value.includes('cockpit') ||
    (hasWord('extension') && hasWord('antigravity'))
  ) {
    return 'extension';
  }

  // CLI
  if (hasWord('cli') || value.startsWith('agy')) return 'cli';
  // IDE：Antigravity IDE（含 codeium UA 特征）
  if (
    value === 'antigravity_ide' ||
    hasWord('ide') ||
    value.includes('codeium')
  ) {
    return 'ide';
  }
  // 兜底：任何包含 antigravity 的未知展示名都归入桌面端
  if (value.includes('antigravity')) return 'app';
  return null;
}

/** 宿主键对应的客户端展示名 */
export const HOST_DISPLAY_NAME: Record<HostKey, string> = {
  app: 'Antigravity App',
  extension: 'Antigravity for VS Code',
  cli: 'Antigravity CLI',
  ide: 'Antigravity IDE',
};

const COMPACT_CLIENT_SOURCE_ALIASES: Record<string, string> = {
  app: HOST_DISPLAY_NAME.app,
  antigravity: HOST_DISPLAY_NAME.app,
  'standalone app': HOST_DISPLAY_NAME.app,
  'antigravity app': HOST_DISPLAY_NAME.app,
  'antigravity 2.0': HOST_DISPLAY_NAME.app,
  'antigravity 2': HOST_DISPLAY_NAME.app,
  extension: 'VS Code',
  vscode: 'VS Code',
  'vs code': 'VS Code',
  'visual studio code': 'VS Code',
  'antigravity for vs code': 'VS Code',
  cockpit: 'VS Code',
  'antigravity cockpit': 'VS Code',
  cli: HOST_DISPLAY_NAME.cli,
  'antigravity cli': HOST_DISPLAY_NAME.cli,
  agy: HOST_DISPLAY_NAME.cli,
  ide: HOST_DISPLAY_NAME.ide,
  'antigravity ide': HOST_DISPLAY_NAME.ide,
};

/** 将同一宿主的多种客户端别名归一化为紧凑卡片展示名，避免聚合时出现重复标签 */
export function canonicalClientSourceName(rawName: unknown): string {
  const trimmed = String(rawName ?? '').trim();
  if (!trimmed) return '';
  const normalized = trimmed.toLowerCase().replace(/[_-]+/g, ' ').replace(/\s+/g, ' ');
  return COMPACT_CLIENT_SOURCE_ALIASES[normalized] ?? trimmed;
}

/** 按规范客户端名去重，保留首次出现顺序 */
export function deduplicateClientSourceNames(names: Iterable<unknown>): string[] {
  const seen = new Set<string>();
  const result: string[] = [];
  for (const raw of names) {
    const canonical = canonicalClientSourceName(raw);
    if (!canonical) continue;
    const key = canonical.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    result.push(canonical);
  }
  return result;
}

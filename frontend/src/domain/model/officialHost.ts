import type { HostDetailedStatus } from '../../types';

export type CanonicalOfficialHost = 'app' | 'cli' | 'extension' | 'ide';
export type OfficialCatalogHostPreference = 'auto' | CanonicalOfficialHost;

export const OFFICIAL_CATALOG_HOST_PRIORITY: readonly CanonicalOfficialHost[] = [
  'app',
  'cli',
  'extension',
  'ide',
];

export interface OfficialCatalogHostOption {
  type: CanonicalOfficialHost;
  version: string;
  isRunning: boolean;
}

export interface OfficialCatalogHostResolution {
  preference: OfficialCatalogHostPreference;
  installedHosts: OfficialCatalogHostOption[];
  effectiveHost: CanonicalOfficialHost;
  isManual: boolean;
  canSwitch: boolean;
}

/** 归一化四核心官方宿主标识（vscode 归并至 extension）。 */
export function normalizeOfficialCatalogHostType(raw?: string | null): CanonicalOfficialHost | '' {
  const key = (raw ?? '').trim().toLowerCase();
  if (key === 'app' || key === 'antigravity app' || key === 'antigravity 2.0') return 'app';
  if (key === 'cli' || key === 'antigravity cli') return 'cli';
  if (key === 'extension' || key === 'vscode' || key === 'vs code' || key === 'antigravity for vs code') {
    return 'extension';
  }
  if (key === 'ide' || key === 'antigravity ide') return 'ide';
  return '';
}

/** 归一化模型配置中的宿主选择偏好，缺省或非法值回退 auto。 */
export function normalizeOfficialCatalogHostPreference(raw?: string | null): OfficialCatalogHostPreference {
  return normalizeOfficialCatalogHostType(raw) || 'auto';
}

/**
 * 按后端同源规则解析当前官方请求应采用的宿主：
 * 1. 仅安装 1 个宿主时直接返回该宿主；
 * 2. 安装多个且用户手动指定已安装宿主时固定使用手动选择；
 * 3. 自动模式优先选用运行中宿主，多开或均未运行时按 App > CLI > VS Code 扩展 > IDE 取最高优先级。
 */
export function resolveOfficialCatalogHostState(
  rawPreference: string | null | undefined,
  hosts: readonly HostDetailedStatus[],
): OfficialCatalogHostResolution {
  const byType = new Map<CanonicalOfficialHost, { isInstalled: boolean; isRunning: boolean; version: string }>();

  for (const h of hosts) {
    const type = normalizeOfficialCatalogHostType(h.type);
    if (!type) continue;
    const prev = byType.get(type);
    byType.set(type, {
      isInstalled: Boolean(prev?.isInstalled || h.is_installed),
      isRunning: Boolean(prev?.isRunning || h.is_running),
      version: prev?.version || h.version || '',
    });
  }

  const installedHosts: OfficialCatalogHostOption[] = [];
  for (const type of OFFICIAL_CATALOG_HOST_PRIORITY) {
    const item = byType.get(type);
    if (item?.isInstalled) {
      installedHosts.push({
        type,
        version: item.version,
        isRunning: item.isRunning,
      });
    }
  }

  const preference = normalizeOfficialCatalogHostPreference(rawPreference);
  if (installedHosts.length === 0) {
    return {
      preference,
      installedHosts,
      effectiveHost: 'app',
      isManual: false,
      canSwitch: false,
    };
  }
  if (installedHosts.length === 1) {
    return {
      preference,
      installedHosts,
      effectiveHost: installedHosts[0].type,
      isManual: false,
      canSwitch: false,
    };
  }

  const manualMatch =
    preference !== 'auto' ? installedHosts.find((item) => item.type === preference) : undefined;
  const effectiveHost =
    manualMatch?.type
    ?? installedHosts.find((item) => item.isRunning)?.type
    ?? installedHosts[0].type;

  return {
    preference,
    installedHosts,
    effectiveHost,
    isManual: Boolean(manualMatch),
    canSwitch: true,
  };
}

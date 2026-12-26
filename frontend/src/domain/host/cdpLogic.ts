import type { ComposerHUDConfig, ComposerHUDSidebarConfig, HostCDPStatus, TitleModelOption } from '../../types/ipc';
import { HOST_DISPLAY_NAME, HOST_ICON_SRC, normalizeHostKey } from './hostIdentity.ts';
import { normalizeOptimizeShortcut } from './optimizeShortcut.ts';

export type CdpHostKey = 'app' | 'ide' | 'extension';
export type CdpHostState = 'not_installed' | 'not_running' | 'debug_disabled' | 'ready' | 'injected';
type ComposerOptimizeStyle = 'concise';

const CDP_HOST_ORDER: readonly CdpHostKey[] = ['app', 'ide', 'extension'];

const CDP_HOST_DEFAULT_NAMES: Record<CdpHostKey, string> = {
  app: HOST_DISPLAY_NAME.app,
  ide: HOST_DISPLAY_NAME.ide,
  extension: 'VS Code',
};

export const CDP_HOST_ICON_SRC: Record<CdpHostKey, string> = {
  app: HOST_ICON_SRC.app,
  ide: HOST_ICON_SRC.ide,
  extension: HOST_ICON_SRC.extension,
};

export const PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES = 1500;

export const DEFAULT_COMPOSER_HUD_CONFIG: ComposerHUDConfig = {
  auto_inject: false,
  optimize_style: 'concise',
  optimize_model: '',
};

/** 将宿主类型（含 vscode/antigravity 等别名）归一化为三端标准 CDP 宿主键。 */
export function normalizeCdpHostKey(raw: string | undefined | null): CdpHostKey | null {
  const key = normalizeHostKey(raw);
  return key === 'app' || key === 'ide' || key === 'extension' ? key : null;
}

/** 归一化提示词优化风格（当前统一收敛为 concise 简洁明了）。 */
function normalizeComposerOptimizeStyle(_raw?: string | null): ComposerOptimizeStyle {
  return 'concise';
}

/** 归一化宠物显示尺寸缩放倍率（75..150；0 或 100 表示默认 100% 跟随主题）。 */
export function normalizePetSizeScale(raw?: number | null): number | undefined {
  const n = Math.round(Number(raw));
  if (!Number.isFinite(n) || n <= 0 || n === 100) return undefined;
  return Math.max(75, Math.min(150, n));
}

/** 归一化宠物行走基准速度倍率（50..200；0 或 100 表示默认 100%）。 */
export function normalizePetSpeedScale(raw?: number | null): number | undefined {
  const n = Math.round(Number(raw));
  if (!Number.isFinite(n) || n <= 0 || n === 100) return undefined;
  return Math.max(50, Math.min(200, n));
}

/** 归一化多阶段宠物上下文百分比阈值覆写（1..99 升序去重，最多 4 阶）。 */
export function normalizePetStageThresholds(raw?: readonly number[] | null): number[] | undefined {
  if (!Array.isArray(raw) || raw.length === 0) return undefined;
  const nums = Array.from(
    new Set(raw.map((n) => Math.round(Number(n))).filter((n) => Number.isFinite(n) && n >= 1 && n <= 99)),
  )
    .sort((a, b) => a - b)
    .slice(0, 4);
  return nums.length > 0 ? nums : undefined;
}

/** 解析用户输入的逗号/空格分隔百分比阈值字符串（留空表示恢复主题默认）。 */
export function parsePetStageThresholdsInput(text: string): number[] | undefined {
  const trimmed = text.trim();
  if (!trimmed) return undefined;
  const parts = trimmed
    .split(/[\s,，、;/]+/)
    .map((s) => Number(s.replace(/%$/, '')))
    .filter((n) => Number.isFinite(n));
  return normalizePetStageThresholds(parts);
}

/** 归一化用户自定义的提示词优化附加指令（统一换行、去首尾空白并按字符上限截断）。 */
export function normalizeOptimizeCustomPrompt(raw?: string | null): string {
  if (typeof raw !== 'string') return '';
  const cleaned = raw.replace(/\r\n?/g, '\n').trim();
  if (!cleaned) return '';
  const chars = Array.from(cleaned);
  if (chars.length <= PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES) return cleaned;
  return chars.slice(0, PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES).join('').trim();
}

/** 判断提示词优化的各项上下文来源是否启用（工作区概况与近期对话摘要默认开启，项目规则摘要默认关闭）。 */
export function isOptimizeWorkspaceEnabled(cfg?: Partial<ComposerHUDConfig> | null): boolean {
  return cfg?.optimize_disable_workspace !== true;
}

export function isOptimizeRulesEnabled(cfg?: Partial<ComposerHUDConfig> | null): boolean {
  return cfg?.optimize_include_rules === true;
}

export function isOptimizeHistoryEnabled(cfg?: Partial<ComposerHUDConfig> | null): boolean {
  return cfg?.optimize_disable_history !== true;
}

/** 统计当前生效的提示词优化上下文来源数量（默认 2 项）。 */
export function countOptimizeContextSources(cfg?: Partial<ComposerHUDConfig> | null): number {
  return Number(isOptimizeWorkspaceEnabled(cfg))
    + Number(isOptimizeRulesEnabled(cfg))
    + Number(isOptimizeHistoryEnabled(cfg));
}

/** 判断提示词优化偏好是否偏离默认策略（含自定义提示词、快捷键或改过任一上下文开关）。 */
export function hasCustomOptimizePreferences(cfg?: Partial<ComposerHUDConfig> | null): boolean {
  if (!cfg) return false;
  return Boolean(normalizeOptimizeCustomPrompt(cfg.optimize_custom_prompt))
    || Boolean(normalizeOptimizeShortcut(cfg.optimize_shortcut))
    || cfg.optimize_disable_workspace === true
    || cfg.optimize_include_rules === true
    || cfg.optimize_disable_history === true;
}

export type PoolQuotaFamilyMode = '' | 'gemini' | 'claude' | 'both';
export type PoolQuotaWindowMode = '' | '5h' | 'weekly';

export const DEFAULT_POOL_SIDEBAR_CONFIG: ComposerHUDSidebarConfig = {
  enabled: true,
  show_pool_quota: true,
  pool_family: 'both',
  show_pool_members: true,
  show_host_account: true,
  show_account_quota: true,
};

function normalizePoolFamily(raw?: string | null): PoolQuotaFamilyMode | undefined {
  return raw === 'gemini' || raw === 'claude' || raw === 'both' ? raw : undefined;
}

function normalizePoolWindow(raw?: string | null): PoolQuotaWindowMode | undefined {
  return raw === '5h' || raw === 'weekly' ? raw : undefined;
}

export function normalizePoolSidebarConfig(raw?: Partial<ComposerHUDSidebarConfig> | null): ComposerHUDSidebarConfig | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const family = normalizePoolFamily(raw.pool_family);
  const window = normalizePoolWindow(raw.pool_window);
  return {
    enabled: Boolean(raw.enabled),
    ...(raw.expanded === true && { expanded: true }),
    ...(raw.show_pool_quota === true && { show_pool_quota: true }),
    ...(family && { pool_family: family }),
    ...(window && { pool_window: window }),
    ...(raw.show_pool_members === true && { show_pool_members: true }),
    ...(raw.show_host_account === true && { show_host_account: true }),
    ...(raw.show_account_quota === true && { show_account_quota: true }),
  };
}

export function resolvePoolSidebarConfig(config?: Partial<ComposerHUDConfig> | null): ComposerHUDSidebarConfig {
  return normalizePoolSidebarConfig(config?.pool_sidebar) ?? { ...DEFAULT_POOL_SIDEBAR_CONFIG };
}

export function hasAnySidebarContent(sidebar: ComposerHUDSidebarConfig): boolean {
  return Boolean(sidebar.show_pool_quota || sidebar.show_host_account || sidebar.show_account_quota);
}

export function isDefaultPoolLayout(sidebar: ComposerHUDSidebarConfig): boolean {
  return sidebar.enabled === true
    && !sidebar.expanded
    && sidebar.show_pool_quota === true
    && sidebar.pool_family === 'both'
    && !sidebar.pool_window
    && sidebar.show_pool_members === true
    && sidebar.show_host_account === true
    && sidebar.show_account_quota === true;
}

/** 归一化 ComposerHUDConfig，保证字段完整且自动忽略已移除的历史槽位字段。 */
export function normalizeComposerConfig(raw?: Partial<ComposerHUDConfig> | null): ComposerHUDConfig {
  const sidebar = normalizePoolSidebarConfig(raw?.pool_sidebar);
  const sizeScale = normalizePetSizeScale(raw?.pet_size_scale);
  const speedScale = normalizePetSpeedScale(raw?.pet_speed_scale);
  const thresholds = normalizePetStageThresholds(raw?.pet_stage_thresholds);
  const customPrompt = normalizeOptimizeCustomPrompt(raw?.optimize_custom_prompt);
  const optimizeShortcut = normalizeOptimizeShortcut(raw?.optimize_shortcut);
  const predictionModel = typeof raw?.prediction_model === 'string' ? raw.prediction_model.trim() : '';
  return {
    auto_inject: Boolean(raw?.auto_inject),
    ...(raw?.hide_octopus === true && { hide_octopus: true }),
    ...(raw?.hide_file_actions === true && { hide_file_actions: true }),
    ...(raw?.disable_prompt_prediction === true && { disable_prompt_prediction: true }),
    ...(predictionModel && { prediction_model: predictionModel }),
    ...(raw?.hide_pool_quota === true && { hide_pool_quota: true }),
    ...(sidebar && { pool_sidebar: sidebar }),
    ...(sizeScale && { pet_size_scale: sizeScale }),
    ...(speedScale && { pet_speed_scale: speedScale }),
    ...(thresholds && { pet_stage_thresholds: thresholds }),
    optimize_style: normalizeComposerOptimizeStyle(raw?.optimize_style),
    optimize_model: typeof raw?.optimize_model === 'string' ? raw.optimize_model.trim() : '',
    ...(customPrompt && { optimize_custom_prompt: customPrompt }),
    ...(optimizeShortcut && { optimize_shortcut: optimizeShortcut }),
    ...(raw?.optimize_disable_workspace === true && { optimize_disable_workspace: true }),
    ...(raw?.optimize_include_rules === true && { optimize_include_rules: true }),
    ...(raw?.optimize_disable_history === true && { optimize_disable_history: true }),
  };
}

export type OptimizeModelChoice = TitleModelOption & { value: string };

export function buildOptimizeModelChoices(options: readonly TitleModelOption[], followLabel?: string): OptimizeModelChoice[] {
  const seen = new Set<string>();
  const choices: OptimizeModelChoice[] = [];
  for (const option of options) {
    const id = option?.id?.trim();
    if (!id) continue;
    const choice = { ...option, id, value: id, display_name: option.display_name?.trim() || id, group_name: option.group_name?.trim() || '' };
    // 默认项保存空串；同一 ID 仍可手选固定，不随接口默认角色变化。
    if (!followLabel && option.is_default === true) choices.unshift({ ...choice, value: '' });
    if (seen.has(id)) continue;
    seen.add(id);
    choices.push(choice);
  }
  // 跟随其他设置与固定模型互斥，不能把接口标记的轻量模型当作跟随目标。
  if (followLabel && choices.length) choices.unshift({ value: '', id: '', display_name: followLabel, group_name: '' });
  return choices;
}

/** 根据后端字段规范推导状态枚举。 */
export function resolveHostCdpState(status: HostCDPStatus): CdpHostState {
  const raw = String(status.state ?? '').trim().toLowerCase();
  if (
    raw === 'not_installed' ||
    raw === 'not_running' ||
    raw === 'debug_disabled' ||
    raw === 'ready' ||
    raw === 'injected'
  ) {
    return raw;
  }
  if (status.is_injected) return 'injected';
  if (!status.is_installed) return 'not_installed';
  if (!status.is_running) return 'not_running';
  if (!status.debug_enabled) return 'debug_disabled';
  return 'ready';
}

function createPlaceholderHostStatus(hostKey: CdpHostKey): HostCDPStatus {
  return {
    host_type: hostKey,
    name: CDP_HOST_DEFAULT_NAMES[hostKey],
    is_installed: false,
    is_running: false,
    debug_enabled: false,
    argv_configured: false,
    needs_restart: false,
    target_count: 0,
    injected_count: 0,
    is_injected: false,
    state: 'not_installed',
  };
}

export type OrderedHostItem = HostCDPStatus & { hostKey: CdpHostKey; resolvedState: CdpHostState };

/**
 * 按固定三端顺序（App -> IDE -> VS Code）规范输出宿主 CDP 状态列表。
 */
export function resolveOrderedHostCdpStatuses(
  rawStatuses: readonly HostCDPStatus[] | null | undefined,
): OrderedHostItem[] {
  const byKey = new Map<CdpHostKey, HostCDPStatus>();
  for (const item of rawStatuses ?? []) {
    if (!item) continue;
    const key = normalizeCdpHostKey(item.host_type);
    if (!key) continue;
    if (!byKey.has(key)) {
      byKey.set(key, item);
    }
  }

  return CDP_HOST_ORDER.map((hostKey) => {
    const raw = byKey.get(hostKey) ?? createPlaceholderHostStatus(hostKey);
    const resolvedState = resolveHostCdpState(raw);
    return {
      ...raw,
      host_type: hostKey,
      name: raw.name?.trim() || CDP_HOST_DEFAULT_NAMES[hostKey],
      state: resolvedState,
      hostKey,
      resolvedState,
    };
  });
}

export interface HostCdpOverviewSummary {
  totalHosts: number;
  installedCount: number;
  runningCount: number;
  readyCount: number;
  debugDisabledCount: number;
  injectedCount: number;
  hasInjected: boolean;
  hasReady: boolean;
  hasDebugDisabled: boolean;
}

/** 汇总三端注入与就绪数量，供总览角标与全局按钮状态联动。 */
export function summarizeHostCdpOverview(
  statuses: readonly HostCDPStatus[] | null | undefined,
): HostCdpOverviewSummary {
  return summarizeOrderedHostCdpStatuses(resolveOrderedHostCdpStatuses(statuses));
}

export function summarizeOrderedHostCdpStatuses(ordered: readonly OrderedHostItem[]): HostCdpOverviewSummary {
  let installedCount = 0;
  let runningCount = 0;
  let readyCount = 0;
  let debugDisabledCount = 0;
  let injectedCount = 0;

  for (const item of ordered) {
    if (item.is_installed) installedCount += 1;
    if (item.is_running) runningCount += 1;
    if (item.resolvedState === 'ready') readyCount += 1;
    if (item.resolvedState === 'debug_disabled') debugDisabledCount += 1;
    if (item.resolvedState === 'injected') injectedCount += 1;
  }

  return {
    totalHosts: ordered.length,
    installedCount,
    runningCount,
    readyCount,
    debugDisabledCount,
    injectedCount,
    hasInjected: injectedCount > 0,
    hasReady: readyCount > 0,
    hasDebugDisabled: debugDisabledCount > 0,
  };
}

/** 判断某端是否支持通过写入 argv.json 一键开启调试（仅 IDE / VS Code）。 */
export function supportsArgvDebugEnable(hostKey: CdpHostKey): hostKey is 'ide' | 'extension' {
  return hostKey === 'ide' || hostKey === 'extension';
}

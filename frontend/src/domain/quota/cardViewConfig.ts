/**
 * 账号卡片灵活显示配置契约与归一化纯函数。
 *
 * 仅描述表现层展示偏好，不影响账号池调度、准入或异常拦截逻辑。
 */

export type AccountCardDensity = 'compact' | 'standard';
export type AccountCardQuotaStyle = 'ring' | 'bar';
export type AccountCardResetTimeMode = 'hidden' | 'countdown' | 'full';
export type AccountCardFeatureModelsMode = 'hidden' | 'summary' | 'all';
export type AccountCardNoteMode = 'hidden' | 'filled' | 'always';

export interface AccountCardViewConfig {
  density: AccountCardDensity;
  quotaStyle: AccountCardQuotaStyle;
  resetTime: AccountCardResetTimeMode;
  featureModels: AccountCardFeatureModelsMode;
  noteMode: AccountCardNoteMode;
  showTierBadge: boolean;
  showRuntimeRow: boolean;
  showCustomTags: boolean;
  showProxy: boolean;
  showBankedReset: boolean;
  showSyncTime: boolean;
  showDiagnostics: boolean;
}

export type AccountCardModuleKey =
  | 'showTierBadge'
  | 'showRuntimeRow'
  | 'showCustomTags'
  | 'showProxy'
  | 'showBankedReset'
  | 'showSyncTime'
  | 'showDiagnostics';

/** 默认出厂配置：标准密度 + 环形配额 + 倒计时 + 模型单行摘要 + 有值备注不占位 */
export const DEFAULT_ACCOUNT_CARD_VIEW_CONFIG: Readonly<AccountCardViewConfig> = Object.freeze({
  density: 'standard',
  quotaStyle: 'ring',
  resetTime: 'countdown',
  featureModels: 'summary',
  noteMode: 'filled',
  showTierBadge: true,
  showRuntimeRow: true,
  showCustomTags: false,
  showProxy: true,
  showBankedReset: true,
  showSyncTime: true,
  showDiagnostics: false,
});

/** 兼容迁移旧版 `isCompactMode: true` 用户的初始配置 */
export const LEGACY_COMPACT_CARD_VIEW_CONFIG: Readonly<AccountCardViewConfig> = Object.freeze({
  density: 'compact',
  quotaStyle: 'bar',
  resetTime: 'hidden',
  featureModels: 'hidden',
  noteMode: 'filled',
  showTierBadge: true,
  showRuntimeRow: false,
  showCustomTags: false,
  showProxy: true,
  showBankedReset: true,
  showSyncTime: true,
  showDiagnostics: false,
});

const DENSITY_VALUES = new Set<AccountCardDensity>(['compact', 'standard']);
const QUOTA_STYLE_VALUES = new Set<AccountCardQuotaStyle>(['ring', 'bar']);
const RESET_TIME_VALUES = new Set<AccountCardResetTimeMode>(['hidden', 'countdown', 'full']);
const FEATURE_MODELS_VALUES = new Set<AccountCardFeatureModelsMode>(['hidden', 'summary', 'all']);
const NOTE_MODE_VALUES = new Set<AccountCardNoteMode>(['hidden', 'filled', 'always']);

const BASE_MODULE_KEYS: readonly AccountCardModuleKey[] = [
  'showTierBadge',
  'showRuntimeRow',
  'showCustomTags',
  'showProxy',
  'showBankedReset',
  'showSyncTime',
];

function pickEnum<T extends string>(raw: unknown, allowed: Set<T>, fallback: T): T {
  return typeof raw === 'string' && allowed.has(raw as T) ? (raw as T) : fallback;
}

function pickBool(raw: unknown, fallback: boolean): boolean {
  return typeof raw === 'boolean' ? raw : fallback;
}

/** 归一化持久化数据，并在老版本仅有 `isCompactMode` 时做无损迁移。 */
export function normalizeAccountCardViewConfig(
  raw: unknown,
  legacyCompactMode = false,
): AccountCardViewConfig {
  const base = legacyCompactMode
    ? LEGACY_COMPACT_CARD_VIEW_CONFIG
    : DEFAULT_ACCOUNT_CARD_VIEW_CONFIG;
  if (!raw || typeof raw !== 'object') {
    return { ...base };
  }
  const obj = raw as Record<string, unknown>;
  return {
    density: pickEnum(obj.density, DENSITY_VALUES, base.density),
    quotaStyle: pickEnum(obj.quotaStyle, QUOTA_STYLE_VALUES, base.quotaStyle),
    resetTime: pickEnum(obj.resetTime, RESET_TIME_VALUES, base.resetTime),
    featureModels: pickEnum(obj.featureModels, FEATURE_MODELS_VALUES, base.featureModels),
    noteMode: pickEnum(obj.noteMode, NOTE_MODE_VALUES, base.noteMode),
    showTierBadge: pickBool(obj.showTierBadge, base.showTierBadge),
    showRuntimeRow: pickBool(obj.showRuntimeRow, base.showRuntimeRow),
    showCustomTags: pickBool(obj.showCustomTags, base.showCustomTags),
    showProxy: pickBool(obj.showProxy, base.showProxy),
    showBankedReset: pickBool(obj.showBankedReset, base.showBankedReset),
    showSyncTime: pickBool(obj.showSyncTime, base.showSyncTime),
    showDiagnostics: pickBool(obj.showDiagnostics, base.showDiagnostics),
  };
}

/** 判断当前配置是否偏离默认出厂配置（非开发者模式下忽略 showDiagnostics）。 */
export function isAccountCardViewModified(
  config: AccountCardViewConfig,
  isDebugMode = false,
): boolean {
  const keys = Object.keys(DEFAULT_ACCOUNT_CARD_VIEW_CONFIG) as Array<keyof AccountCardViewConfig>;
  return keys.some((key) => {
    if (key === 'showDiagnostics' && !isDebugMode) return false;
    return config[key] !== DEFAULT_ACCOUNT_CARD_VIEW_CONFIG[key];
  });
}

/** 统计当前可见独立模块的开启数量与总数。 */
export function countEnabledCardModules(
  config: AccountCardViewConfig,
  isDebugMode = false,
): { enabled: number; total: number } {
  const keys: readonly AccountCardModuleKey[] = isDebugMode
    ? [...BASE_MODULE_KEYS, 'showDiagnostics']
    : BASE_MODULE_KEYS;
  let enabled = 0;
  for (const key of keys) {
    if (config[key]) enabled += 1;
  }
  return { enabled, total: keys.length };
}

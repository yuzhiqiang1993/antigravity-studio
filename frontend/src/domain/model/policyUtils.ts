import type {
  ModelCompressionPolicy,
  OfficialCatalogModel,
  PolicyPresetTab,
  TokenLimitSourceId,
} from './types';

export const OFFICIAL_MIN_COMPRESSION_THRESHOLD = 50_000;
export const RECOMMENDED_COMPRESSION_BUFFER = 128_000;

export interface ThresholdSliderBounds {
  min: number;
  max: number;
  step: number;
  snappedMax: number;
  hasFull128KBuffer: boolean;
}

/**
 * 计算预设模式下「压缩预备线」滑块的可调边界。
 *
 * 主流大窗口锁定在 `[50_000, limit - max(128_000, outputReserve)]`，保证至少留出 128K 缓冲；
 * 当模型自身窗口过小时自动收敛至合法可调范围，防止上下界倒挂。
 */
export function resolveThresholdSliderBounds(
  limit: number,
  outputReserve: number,
): ThresholdSliderBounds {
  const safeLimit = Math.max(Math.floor(limit), 1);
  const minOutputReserve = Math.max(Math.floor(outputReserve), 1);
  const fullBuffer = Math.max(RECOMMENDED_COMPRESSION_BUFFER, minOutputReserve);
  const step = safeLimit >= 200_000 ? 1000 : 500;

  if (safeLimit >= OFFICIAL_MIN_COMPRESSION_THRESHOLD + fullBuffer) {
    const min = OFFICIAL_MIN_COMPRESSION_THRESHOLD;
    const max = safeLimit - fullBuffer;
    const snappedMax = min + Math.floor((max - min) / step) * step;
    return {
      min,
      max,
      step,
      snappedMax: Math.max(min, snappedMax),
      hasFull128KBuffer: true,
    };
  }

  const max = Math.max(safeLimit - minOutputReserve, 1);
  const min = Math.min(OFFICIAL_MIN_COMPRESSION_THRESHOLD, Math.max(1, Math.floor(max * 0.4)));
  const alignStep = max - min >= 5000 ? 500 : 1;
  const snappedMax = min + Math.floor((max - min) / alignStep) * alignStep;
  return {
    min,
    max,
    step: alignStep,
    snappedMax: Math.max(min, snappedMax),
    hasFull128KBuffer: false,
  };
}

/**
 * 默认压缩策略。
 *
 * 规则：
 * 1. 会话容量上限 = 上下文窗口 50%（无上下文时回落 256K），下限 4；
 * 2. 生成空间预留 = min(outputTokenLimit ?? 16K, 16K)，且不超过容量上限的一半；
 * 3. 压缩预备线 = 容量上限 54%，且不超过「容量上限 - 预留」；
 * 4. 若给定上下文窗口，再按 `resolveEffective` 收敛一次。
 */
export function defaultForCustomModel(
  contextWindow?: number | null,
  outputTokenLimit?: number | null,
): ModelCompressionPolicy {
  const rawLimit = contextWindow !== undefined && contextWindow !== null && contextWindow > 0
    ? Math.floor((contextWindow * 50) / 100)
    : 256_000;
  const limit = Math.max(rawLimit, 4);
  const safeOutput = Math.min(outputTokenLimit ?? 16_384, 16_384);
  const boundedOutput = Math.max(Math.min(safeOutput, Math.max(Math.floor(limit / 2), 1)), 1);
  const threshold = Math.max(Math.min(Math.floor((limit * 54) / 100), limit - boundedOutput), 1);

  const base: ModelCompressionPolicy = {
    enabled: true,
    checkpoint_model: '',
    strategy: 'CHECKPOINT_STRATEGY_SAME_MODEL',
    max_overhead_ratio: '0.0',
    moving_window_size: '0.0',
    use_last_planner_model: true,
    is_sync: false,
    max_user_requests: 0,
    include_last_user_message: false,
    include_conversation_log: false,
    include_running_task_snapshots: false,
    include_subagent_snapshots: false,
    include_artifact_snapshots: false,
    retry_config: {
      max_retries: 0,
      initial_sleep_duration_ms: 0,
      exponential_multiplier: 1,
      include_error_feedback: false,
    },
    token_threshold: threshold,
    max_token_limit: limit,
    max_output_tokens: boundedOutput,
  };

  if (contextWindow === undefined || contextWindow === null) return base;
  return resolveEffectivePolicy(base, contextWindow, outputTokenLimit ?? boundedOutput) ?? base;
}

/**
 * 收敛压缩策略至物理上下文边界。
 *
 * 主模型输出从物理窗口扣除，摘要预留只限制压缩预备线。
 * 任一步无法收敛时返回 null，由调用方回落默认策略。
 */
export function resolveEffectivePolicy(
  policy: ModelCompressionPolicy,
  contextWindow: number,
  effectiveOutput: number,
): ModelCompressionPolicy | null {
  if (!Number.isFinite(contextWindow) || contextWindow <= 0) return null;

  if (!Number.isFinite(effectiveOutput) || effectiveOutput <= 0) return null;
  const resolvedLimit = Math.min(policy.max_token_limit, contextWindow - effectiveOutput);
  if (resolvedLimit < 2) return null;

  const resolvedOutput = Math.min(policy.max_output_tokens, effectiveOutput, resolvedLimit - 1);
  if (resolvedOutput <= 0) return null;

  const resolvedThreshold = Math.min(policy.token_threshold, resolvedLimit - resolvedOutput);
  if (resolvedThreshold <= 0) return null;

  return {
    ...policy,
    token_threshold: resolvedThreshold,
    max_token_limit: resolvedLimit,
    max_output_tokens: resolvedOutput,
  };
}

/** 压缩策略相等判定（用于「是否为自定义策略」与脏检查）。 */
export function isSamePolicy(
  a?: ModelCompressionPolicy | null,
  b?: ModelCompressionPolicy | null,
): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.token_threshold === b.token_threshold &&
    a.max_token_limit === b.max_token_limit &&
    a.max_output_tokens === b.max_output_tokens &&
    a.strategy === b.strategy &&
    a.use_last_planner_model === b.use_last_planner_model
  );
}

/** 判定本次保存的上下文窗口配置是否相对已保存状态发生实质变更。 */
export function hasCompressionPolicyChanged(params: {
  nextPolicy: ModelCompressionPolicy | null;
  initialPolicy?: ModelCompressionPolicy | null;
  defaultPolicy?: ModelCompressionPolicy | null;
  isCustomModel: boolean;
  hasDefaultPolicy?: boolean;
}): boolean {
  const hasDefault = params.hasDefaultPolicy ?? (params.isCustomModel || params.defaultPolicy != null);
  const effectiveDefault = hasDefault ? (params.defaultPolicy ?? null) : null;
  const effectiveInitial = params.initialPolicy ?? effectiveDefault;
  const effectiveNext = params.nextPolicy ?? effectiveDefault;
  return !isSamePolicy(effectiveInitial, effectiveNext);
}

/** Token 上限来源归一化。 */
export function normalizeLimitSource(raw?: string | null): TokenLimitSourceId {
  switch ((raw ?? '').toLowerCase()) {
    case 'catalog':
      return 'catalog';
    case 'configured':
      return 'configured';
    case 'estimated':
      return 'estimated';
    default:
      return 'unknown';
  }
}

/** 官方目录的上下文窗口；只有缺失时才使用输入上限或旧版 maxTokens。 */
export function resolveOfficialContextLimit(model: OfficialCatalogModel): number | null {
  for (const value of [model.contextWindow, model.inputTokenLimit, model.maxTokens]) {
    if (typeof value === 'number' && Number.isFinite(value) && value > 0) return value;
  }
  return null;
}

/** 策略快捷预设档定义。 */
export interface PresetTabDefinition {
  tab: PolicyPresetTab;
  limitTokens: number | null;
  thresholdTokens: number | null;
}

export const PRESET_TABS: PresetTabDefinition[] = [
  { tab: 'DEFAULT', limitTokens: null, thresholdTokens: null },
  { tab: 'K256', limitTokens: 256_000, thresholdTokens: 128_000 },
  { tab: 'K384', limitTokens: 384_000, thresholdTokens: 210_000 },
  { tab: 'K512', limitTokens: 512_000, thresholdTokens: 280_000 },
  { tab: 'K640', limitTokens: 640_000, thresholdTokens: 350_000 },
  { tab: 'K768', limitTokens: 768_000, thresholdTokens: 420_000 },
  { tab: 'K896', limitTokens: 896_000, thresholdTokens: 490_000 },
  { tab: 'CUSTOM', limitTokens: null, thresholdTokens: null },
];

/** 单个 Token 上限的绝对上限。 */
export const MAX_TOKEN_VALUE = 4_294_967_295;

/** 解析带 K / M 后缀的 Token 文本。 */
export function parseTokenOrSuffix(text: string): number | null {
  const trimmed = text.trim().replace(/,/g, '');
  if (trimmed === '') return null;
  const lower = trimmed.toLowerCase();
  if (lower.endsWith('k')) {
    const num = Number.parseInt(lower.slice(0, -1), 10);
    return Number.isFinite(num) ? num * 1000 : null;
  }
  if (lower.endsWith('m')) {
    const num = Number.parseInt(lower.slice(0, -1), 10);
    return Number.isFinite(num) ? num * 1_000_000 : null;
  }
  if (!/^\d+$/.test(trimmed)) return null;
  const parsed = Number.parseInt(trimmed, 10);
  return Number.isFinite(parsed) ? parsed : null;
}

/** 清洗模型展示名。 */
export function cleanModelDisplayName(displayName: string | null | undefined, modelId: string): string {
  const raw = displayName?.trim() ? displayName : modelId;
  const cleaned = raw
    .replace(/^p_[0-9a-zA-Z]+-/, '')
    .replace(/^upstream-[0-9a-fA-F-]+-?/, '');
  return cleaned.trim() || raw;
}

/** 依据初始策略反查命中档位：优先匹配滑块安全区间内的预设/默认容量，保留自定义手输。 */
export function detectPresetTab(
  policy: ModelCompressionPolicy | null | undefined,
  defaultPolicy: ModelCompressionPolicy,
): PolicyPresetTab {
  if (!policy) return 'DEFAULT';
  if (
    policy.token_threshold === defaultPolicy.token_threshold &&
    policy.max_token_limit === defaultPolicy.max_token_limit &&
    policy.max_output_tokens === defaultPolicy.max_output_tokens
  ) {
    return 'DEFAULT';
  }
  const outputReserve = policy.max_output_tokens || defaultPolicy.max_output_tokens;
  const presetHit = PRESET_TABS.slice(1, -1).find((tab) => {
    if (tab.limitTokens === null || policy.max_token_limit !== tab.limitTokens) return false;
    const bounds = resolveThresholdSliderBounds(tab.limitTokens, outputReserve);
    return policy.token_threshold >= bounds.min && policy.token_threshold <= bounds.max;
  });
  if (presetHit) return presetHit.tab;

  if (policy.max_token_limit === defaultPolicy.max_token_limit) {
    const defaultBounds = resolveThresholdSliderBounds(defaultPolicy.max_token_limit, outputReserve);
    if (policy.token_threshold >= defaultBounds.min && policy.token_threshold <= defaultBounds.max) {
      return 'DEFAULT';
    }
  }
  return 'CUSTOM';
}

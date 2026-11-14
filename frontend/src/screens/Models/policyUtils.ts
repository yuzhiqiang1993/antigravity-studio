import type {
  ModelCompressionPolicy,
  OfficialCatalogModel,
  TokenLimitSourceId,
} from './types';

/**
 * 默认压缩策略（1:1 对齐 CMP `ModelCompressionPolicy.defaultForCustomModel`）。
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
  return resolveEffectivePolicy(base, contextWindow, boundedOutput) ?? base;
}

/**
 * 收敛压缩策略至物理上下文边界（1:1 对齐 CMP `resolveEffective`）。
 *
 * 依次把容量上限压到「上下文 - 预留」，把输出预留压到容量内，把预备线压到「容量 - 预留」。
 * 任一步无法收敛时返回 null，由调用方回落默认策略。
 */
export function resolveEffectivePolicy(
  policy: ModelCompressionPolicy,
  contextWindow: number,
  effectiveOutput: number,
): ModelCompressionPolicy | null {
  if (!Number.isFinite(contextWindow) || contextWindow <= 0) return null;

  const resolvedLimit = Math.min(policy.max_token_limit, Math.max(contextWindow - effectiveOutput, 1));
  if (resolvedLimit < 2) return null;

  const resolvedOutput = Math.max(
    Math.min(Math.min(policy.max_output_tokens, effectiveOutput), resolvedLimit - 1),
    0,
  );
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

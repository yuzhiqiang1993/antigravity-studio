import type { AppConfig } from '../types';
import type {
  ModelCompressionPolicy,
  ModelTokenLimits,
  OfficialCatalogModel,
  OfficialCatalogSnapshot,
} from '../mygo';
import { resolveEffectivePolicy } from '../screens/Models/policyUtils.ts';
import {
  findOfficialCompressionAssignment,
  stripContextWindowSuffix,
} from '../screens/Models/grouping.ts';

export type ContextLimitKind = 'physical' | 'official_compression' | 'custom_compression';

export interface ModelContextProfile {
  workingLimit: number | null;
  physicalLimit: number | null;
  compressionThreshold: number | null;
  limitKind: ContextLimitKind | null;
}

const EMPTY_PROFILE: ModelContextProfile = {
  workingLimit: null,
  physicalLimit: null,
  compressionThreshold: null,
  limitKind: null,
};

function normalizeModelCandidate(value?: string | null): string {
  const trimmed = value?.trim() ?? '';
  if (!trimmed) return '';
  return trimmed.replace(/^models\//i, '').trim().toLowerCase();
}

function collectModelCandidates(
  modelInput: string | null | undefined | Array<string | null | undefined>,
): string[] {
  const rawList = Array.isArray(modelInput) ? modelInput : [modelInput];
  const out: string[] = [];
  const seen = new Set<string>();
  for (const item of rawList) {
    const normalized = normalizeModelCandidate(item);
    if (!normalized || seen.has(normalized)) continue;
    seen.add(normalized);
    out.push(normalized);
  }
  return out;
}

function tokenLimitsWindow(limits?: ModelTokenLimits | null): number | null {
  if (!limits) return null;
  for (const val of [limits.context_window, limits.input_token_limit]) {
    if (typeof val === 'number' && Number.isFinite(val) && val > 0) return val;
  }
  return null;
}

function catalogModelWindow(m: OfficialCatalogModel): number | null {
  for (const val of [m.context_window, m.input_token_limit, m.max_tokens]) {
    if (typeof val === 'number' && Number.isFinite(val) && val > 0) return val;
  }
  return null;
}

function parseExplicitBracketContextLimit(normalized: string): number | null {
  const match = /\[(\d+(?:\.\d+)?)([mk])\]$/i.exec(normalized);
  if (!match) return null;
  const num = Number.parseFloat(match[1]);
  if (!Number.isFinite(num) || num <= 0) return null;
  const unit = match[2].toLowerCase();
  return unit === 'm' ? Math.round(num * 1_000_000) : Math.round(num * 1_000);
}

function findExactAssignment(
  assignments: AppConfig['compression_policy_assignments'] | undefined,
  targetType: string,
  targetId: string | null | undefined,
): ModelCompressionPolicy | null {
  const cleanId = (targetId ?? '').trim().toLowerCase();
  if (!cleanId || !assignments?.length) return null;
  const hit = assignments.find(
    (a) => a.target_type === targetType && (a.target_id ?? '').trim().toLowerCase() === cleanId,
  );
  return hit ? hit.policy : null;
}

function resolvePolicyBounds(
  policy: ModelCompressionPolicy | null | undefined,
  physicalLimit: number | null,
  outputLimit: number | null | undefined,
  kind: Exclude<ContextLimitKind, 'physical'>,
): ModelContextProfile {
  if (!policy || !policy.enabled) {
    if (physicalLimit && physicalLimit > 0) {
      return {
        workingLimit: physicalLimit,
        physicalLimit,
        compressionThreshold: null,
        limitKind: 'physical',
      };
    }
    return EMPTY_PROFILE;
  }

  if (physicalLimit && physicalLimit > 0) {
    const effectiveOutput =
      outputLimit != null && Number.isFinite(outputLimit) && outputLimit > 0
        ? outputLimit
        : policy.max_output_tokens;
    const eff = resolveEffectivePolicy(policy, physicalLimit, effectiveOutput);
    if (eff && eff.max_token_limit > 0) {
      return {
        workingLimit: eff.max_token_limit,
        physicalLimit,
        compressionThreshold: eff.token_threshold > 0 ? eff.token_threshold : null,
        limitKind: kind,
      };
    }
    return {
      workingLimit: physicalLimit,
      physicalLimit,
      compressionThreshold: null,
      limitKind: 'physical',
    };
  }

  if (policy.max_token_limit > 0) {
    const threshold =
      policy.token_threshold > 0
        ? Math.min(policy.token_threshold, policy.max_token_limit)
        : null;
    return {
      workingLimit: policy.max_token_limit,
      physicalLimit: null,
      compressionThreshold: threshold,
      limitKind: kind,
    };
  }

  return EMPTY_PROFILE;
}

function resolveOfficialProfile(
  config: AppConfig | null | undefined,
  physicalLimit: number,
  outputLimit: number | null | undefined,
  catalogModel: OfficialCatalogModel | null,
  candidates: string[],
): ModelContextProfile {
  const ids: Array<string | null | undefined> = [];
  if (catalogModel) {
    ids.push(
      catalogModel.catalog_model_id,
      catalogModel.runtime_model_id,
      catalogModel.provider_model_id,
      catalogModel.canonical_model_id,
      catalogModel.base_model_id,
    );
  }
  ids.push(...candidates);

  const customAssignment = findOfficialCompressionAssignment(
    ids,
    config?.compression_policy_assignments ?? [],
  );
  if (customAssignment) {
    return resolvePolicyBounds(
      customAssignment.policy,
      physicalLimit,
      outputLimit,
      'custom_compression',
    );
  }

  if (catalogModel?.compression_policy) {
    return resolvePolicyBounds(
      catalogModel.compression_policy,
      physicalLimit,
      outputLimit,
      'official_compression',
    );
  }

  return {
    workingLimit: physicalLimit,
    physicalLimit,
    compressionThreshold: null,
    limitKind: 'physical',
  };
}

/**
 * 动态优先级解析模型上下文工作上限与方案 A 画像（与 Go ResolveModelContextProfile 同构）：
 * 1. BYOK 路由/绑定：自定义压缩策略（受物理窗口约束）> 绑定物理上下文窗口（严禁串读官方）；
 * 2. 官方模型：用户自定义压缩策略（精确 ID → 同模型族基名）> 官方目录 checkpointer 工作上限（如 256K）> 物理上下文窗口（如 1M）；
 * 3. 兜底解析显式容量标签（如 `[1m]`）并叠加同族自定义压缩策略；均缺失时诚实返回 null。
 */
export function resolveModelContextProfile(
  modelInput: string | null | undefined | Array<string | null | undefined>,
  config?: AppConfig | null,
  officialCatalog?: OfficialCatalogSnapshot | null,
): ModelContextProfile {
  const candidates = collectModelCandidates(modelInput);
  if (candidates.length === 0) return EMPTY_PROFILE;

  // Pass 1：查本地配置的 route variants 与 bindings
  let fallbackOfficialBinding: NonNullable<AppConfig['provider_model_bindings']>[number] | null = null;
  if (config) {
    const bindings = config.provider_model_bindings ?? [];
    const bindingById = new Map(
      bindings.filter((b) => b.binding_id).map((b) => [b.binding_id, b]),
    );
    let matchedBYOK = false;

    for (const candidate of candidates) {
      for (const variant of config.model_route_variants ?? []) {
        const variantKeys = [
          variant.variant_id,
          variant.runtime_model_id,
          variant.catalog_model_id,
          variant.display_name,
        ].map(normalizeModelCandidate);
        if (!variantKeys.includes(candidate)) continue;

        const binding = variant.binding_id ? bindingById.get(variant.binding_id) : undefined;
        const isOfficialBinding =
          (variant.variant_id.toLowerCase() === 'official' ||
            binding?.source?.toLowerCase() === 'official') &&
          !variant.variant_id.toLowerCase().startsWith('byok-');

        if (!isOfficialBinding) {
          matchedBYOK = true;
          const physical = tokenLimitsWindow(binding?.token_limits);
          const outputLimit = binding?.token_limits?.output_token_limit ?? null;
          const policy =
            findExactAssignment(config.compression_policy_assignments, 'model_route_variant', variant.variant_id) ??
            findExactAssignment(config.compression_policy_assignments, 'provider_model_binding', binding?.binding_id ?? variant.binding_id) ??
            binding?.compression_policy ??
            null;
          const profile = resolvePolicyBounds(policy, physical, outputLimit, 'custom_compression');
          if (profile.workingLimit && profile.workingLimit > 0) return profile;
        } else if (!fallbackOfficialBinding && binding && tokenLimitsWindow(binding.token_limits)) {
          fallbackOfficialBinding = binding;
        }
      }

      for (const binding of bindings) {
        const bindingKeys = [
          binding.binding_id,
          binding.provider_model_id,
          binding.canonical_model_id,
          binding.display_name,
        ].map(normalizeModelCandidate);
        if (!bindingKeys.includes(candidate)) continue;

        if (binding.source?.toLowerCase() !== 'official') {
          matchedBYOK = true;
          const physical = tokenLimitsWindow(binding.token_limits);
          const outputLimit = binding.token_limits?.output_token_limit ?? null;
          const policy =
            findExactAssignment(config.compression_policy_assignments, 'provider_model_binding', binding.binding_id) ??
            binding.compression_policy ??
            null;
          const profile = resolvePolicyBounds(policy, physical, outputLimit, 'custom_compression');
          if (profile.workingLimit && profile.workingLimit > 0) return profile;
        } else if (!fallbackOfficialBinding && tokenLimitsWindow(binding.token_limits)) {
          fallbackOfficialBinding = binding;
        }
      }
    }

    if (matchedBYOK) {
      return EMPTY_PROFILE;
    }
  }

  // Pass 2：查真实官方模型目录快照（精确匹配优先，无显式容量标签时再尝试剥离后缀匹配）
  const catalogModels = officialCatalog?.models ?? [];
  if (catalogModels.length > 0) {
    const matchModel = (m: OfficialCatalogModel, key: string): boolean => {
      const catalogKeys = [
        m.catalog_model_id,
        m.runtime_model_id,
        m.provider_model_id,
        m.canonical_model_id,
        m.base_model_id,
        m.display_name,
      ].map(normalizeModelCandidate);
      return catalogKeys.includes(key);
    };

    for (const candidate of candidates) {
      for (const m of catalogModels) {
        if (!matchModel(m, candidate)) continue;
        const physical = catalogModelWindow(m);
        if (physical) {
          return resolveOfficialProfile(
            config,
            physical,
            m.output_token_limit ?? null,
            m,
            candidates,
          );
        }
      }
    }

    for (const candidate of candidates) {
      if (parseExplicitBracketContextLimit(candidate)) continue;
      const stripped = normalizeModelCandidate(stripContextWindowSuffix(candidate));
      if (!stripped || stripped === candidate) continue;
      for (const m of catalogModels) {
        if (!matchModel(m, stripped)) continue;
        const physical = catalogModelWindow(m);
        if (physical) {
          return resolveOfficialProfile(
            config,
            physical,
            m.output_token_limit ?? null,
            m,
            candidates,
          );
        }
      }
    }
  }

  // Pass 2.5：若存在官方 source 本地绑定兜底且目录暂缺，应用官方压缩策略解析
  if (fallbackOfficialBinding) {
    const physical = tokenLimitsWindow(fallbackOfficialBinding.token_limits);
    if (physical) {
      return resolveOfficialProfile(
        config,
        physical,
        fallbackOfficialBinding.token_limits?.output_token_limit ?? null,
        null,
        candidates,
      );
    }
  }

  // Pass 3：仅解析模型标识中显式声明的容量标签（如 [1m]），并应用同族自定义压缩策略
  for (const candidate of candidates) {
    const tagged = parseExplicitBracketContextLimit(candidate);
    if (tagged) {
      return resolveOfficialProfile(config, tagged, null, null, candidates);
    }
  }

  return EMPTY_PROFILE;
}

/**
 * 解析模型方案 A 有效工作上限（向后兼容便捷签名）。
 */
export function resolveModelContextWindow(
  modelInput: string | null | undefined | Array<string | null | undefined>,
  config?: AppConfig | null,
  officialCatalog?: OfficialCatalogSnapshot | null,
): number | null {
  return resolveModelContextProfile(modelInput, config, officialCatalog).workingLimit;
}

/**
 * 格式化紧凑 Token 数（如 850 -> "850", 73200 -> "73.2k", 1048576 -> "1.05M"）
 */
export function formatCompactTokens(tokens: number): string {
  if (!Number.isFinite(tokens) || tokens <= 0) return '0';
  if (tokens < 1000) return `${Math.round(tokens)}`;
  if (tokens < 1_000_000) return `${(tokens / 1000).toFixed(1).replace(/\.0$/, '')}k`;
  return `${(tokens / 1_000_000).toFixed(2).replace(/\.00$/, '')}M`;
}

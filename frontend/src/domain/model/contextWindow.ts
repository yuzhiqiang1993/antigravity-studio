import type { AppConfig } from '../../types';
import type {
  EffectiveContextProfile,
  ModelTokenLimits,
  OfficialCatalogModel,
  OfficialCatalogSnapshot,
} from '../../types/ipc';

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

function positiveInt(val?: number | null): number | null {
  return typeof val === 'number' && Number.isFinite(val) && val > 0 ? val : null;
}

function normalizeLimitKind(raw?: string | null): ContextLimitKind | null {
  if (raw === 'physical' || raw === 'official_compression' || raw === 'custom_compression') {
    return raw;
  }
  return null;
}

/** 将 Go 后端权威下发的 `EffectiveContextProfile` 转换为前端 `ModelContextProfile`。 */
export function fromEffectiveContextProfile(
  raw?: EffectiveContextProfile | null,
): ModelContextProfile | null {
  if (!raw) return null;
  const workingLimit = positiveInt(raw.working_limit);
  const physicalLimit = positiveInt(raw.physical_limit);
  const compressionThreshold = positiveInt(raw.compression_threshold);
  if (workingLimit == null && physicalLimit == null && compressionThreshold == null) {
    return null;
  }
  return {
    workingLimit,
    physicalLimit,
    compressionThreshold,
    limitKind: normalizeLimitKind(raw.limit_kind) ?? (workingLimit != null ? 'physical' : null),
  };
}

function tokenLimitsWindow(limits?: ModelTokenLimits | null): number | null {
  if (!limits) return null;
  return positiveInt(limits.context_window) ?? positiveInt(limits.input_token_limit);
}

function catalogModelWindow(m: OfficialCatalogModel): number | null {
  return positiveInt(m.context_window) ?? positiveInt(m.input_token_limit) ?? positiveInt(m.max_tokens);
}

function parseExplicitBracketContextLimit(normalized: string): number | null {
  const match = /\[(\d+(?:\.\d+)?)([mk])\]$/i.exec(normalized);
  if (!match) return null;
  const num = Number.parseFloat(match[1]);
  if (!Number.isFinite(num) || num <= 0) return null;
  const unit = match[2].toLowerCase();
  return unit === 'm' ? Math.round(num * 1_000_000) : Math.round(num * 1_000);
}

function lookupResolvedProfile(
  candidates: string[],
  resolvedProfiles?: Record<string, EffectiveContextProfile> | null,
): ModelContextProfile | null {
  if (!resolvedProfiles) return null;
  const byLower = new Map<string, EffectiveContextProfile>();
  for (const [key, value] of Object.entries(resolvedProfiles)) {
    const norm = normalizeModelCandidate(key);
    if (norm) byLower.set(norm, value);
  }
  for (const candidate of candidates) {
    const hit = fromEffectiveContextProfile(byLower.get(candidate));
    if (hit) return hit;
  }
  return null;
}

function matchesCatalogModel(m: OfficialCatalogModel, candidate: string): boolean {
  const keys = [
    m.catalog_model_id,
    m.runtime_model_id,
    m.provider_model_id,
    m.canonical_model_id,
    m.base_model_id,
  ]
    .map(normalizeModelCandidate)
    .filter(Boolean);
  return keys.includes(candidate);
}

/**
 * 解析模型上下文画像（后端权威结果优先，彻底退役前端 4-Pass 压缩规则镜像算法）：
 * 1. 若有后端 `ResolveModelContextProfiles` 缓存命中，直接返回；
 * 2. 若命中本地 BYOK 路由/绑定：直接读取其绑定物理窗口（未配置时严格返回空，绝不串读官方）；
 * 3. 若命中官方目录模型：直接读取后端 `GetOfficialCatalog()` 注入的 `effective_context_profile`，
 *    离线快照缺失该字段时仅回退至官方模型声明的基础物理窗口；
 * 4. 兜底解析显式容量标签（如 `[1m]` / `[256k]`）；未知模型诚实返回空。
 */
export function resolveModelContextProfile(
  modelInput: string | null | undefined | Array<string | null | undefined>,
  config?: AppConfig | null,
  officialCatalog?: OfficialCatalogSnapshot | null,
  resolvedProfiles?: Record<string, EffectiveContextProfile> | null,
): ModelContextProfile {
  const candidates = collectModelCandidates(modelInput);
  if (candidates.length === 0) return EMPTY_PROFILE;

  // 1. 优先消费后端权威批量解析结果（涵盖 BYOK / 官方自定义压缩 / 官方默认检查点全部 4-Pass 规则）
  const backendResolved = lookupResolvedProfile(candidates, resolvedProfiles);
  if (backendResolved) return backendResolved;

  // 2. 查本地 BYOK 路由与绑定，维护“未配置上限的 BYOK 绝不串读同名官方上限”不变量
  if (config) {
    const bindings = config.provider_model_bindings ?? [];
    const bindingById = new Map(bindings.filter((b) => b.binding_id).map((b) => [b.binding_id, b]));
    let matchedBYOK = false;

    for (const candidate of candidates) {
      for (const variant of config.model_route_variants ?? []) {
        const variantKeys = [
          variant.variant_id,
          variant.runtime_model_id,
          variant.catalog_model_id,
        ]
          .map(normalizeModelCandidate)
          .filter(Boolean);
        if (!variantKeys.includes(candidate)) continue;
        const binding = variant.binding_id ? bindingById.get(variant.binding_id) : undefined;
        if (!binding) continue;
        if (binding.source !== 'official') {
          matchedBYOK = true;
          const physicalLimit = tokenLimitsWindow(binding.token_limits);
          if (physicalLimit != null) {
            return {
              workingLimit: physicalLimit,
              physicalLimit,
              compressionThreshold: null,
              limitKind: 'physical',
            };
          }
        }
      }

      for (const binding of bindings) {
        if (binding.source === 'official') continue;
        const bindingKeys = [
          binding.binding_id,
          binding.provider_model_id,
          binding.canonical_model_id,
        ]
          .map(normalizeModelCandidate)
          .filter(Boolean);
        if (!bindingKeys.includes(candidate)) continue;
        matchedBYOK = true;
        const physicalLimit = tokenLimitsWindow(binding.token_limits);
        if (physicalLimit != null) {
          return {
            workingLimit: physicalLimit,
            physicalLimit,
            compressionThreshold: null,
            limitKind: 'physical',
          };
        }
      }
    }

    if (matchedBYOK) {
      return EMPTY_PROFILE;
    }
  }

  // 3. 官方目录模型：直接消费 Go 后端注入的 `effective_context_profile`，缺省时退回基础物理窗口
  const catalogModels = officialCatalog?.models ?? [];
  if (catalogModels.length > 0) {
    for (const candidate of candidates) {
      const hit = catalogModels.find((m) => matchesCatalogModel(m, candidate));
      if (!hit) continue;
      const fromBackend = fromEffectiveContextProfile(hit.effective_context_profile);
      if (fromBackend) return fromBackend;
      const physicalLimit = catalogModelWindow(hit);
      if (physicalLimit != null) {
        return {
          workingLimit: physicalLimit,
          physicalLimit,
          compressionThreshold: null,
          limitKind: 'physical',
        };
      }
    }
  }

  // 4. 兜底解析显式容量标签（如 custom-model[1m] / [256k]）
  for (const candidate of candidates) {
    const explicit = parseExplicitBracketContextLimit(candidate);
    if (explicit != null) {
      return {
        workingLimit: explicit,
        physicalLimit: explicit,
        compressionThreshold: null,
        limitKind: 'physical',
      };
    }
  }

  return EMPTY_PROFILE;
}

/** 快捷返回模型上下文工作上限（优先后端方案 A 工作上限）。 */
export function resolveModelContextWindow(
  modelInput: string | null | undefined | Array<string | null | undefined>,
  config?: AppConfig | null,
  officialCatalog?: OfficialCatalogSnapshot | null,
  resolvedProfiles?: Record<string, EffectiveContextProfile> | null,
): number | null {
  return resolveModelContextProfile(modelInput, config, officialCatalog, resolvedProfiles).workingLimit;
}

/** 格式化 Token 容量标签（如 1048576 -> "1M" / 256000 -> "256K"）。 */
export function formatCompactTokens(tokens?: number | null): string {
  if (tokens == null || !Number.isFinite(tokens) || tokens <= 0) return '--';
  if (tokens === 1_048_576 || tokens === 1_000_000) return '1M';
  if (tokens === 2_097_152 || tokens === 2_000_000) return '2M';
  if (tokens >= 1_000_000) {
    const m = tokens / 1_000_000;
    return Number.isInteger(m) ? `${m}M` : `${m.toFixed(2).replace(/\.?0+$/, '')}M`;
  }
  if (tokens >= 1_000) {
    const k = Math.round(tokens / 1_000);
    return `${k}K`;
  }
  return String(Math.round(tokens));
}

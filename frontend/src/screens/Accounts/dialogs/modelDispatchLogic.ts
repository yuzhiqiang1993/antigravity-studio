import type {
  AccountQuotaSnapshot,
} from '../../../types';
import type { OfficialCatalogModel } from '../../../mygo';
import {
  MODEL_DISPATCH_BASE_STRATEGIES,
  type ModelDispatchBaseStrategy,
} from '../../../utils/accountPoolStrategy.ts';
import type {
  AccountPoolRelayConfig,
} from '../types.ts';

const REASONING_LEVEL_SUFFIXES = [
  '-extra-low',
  '-adaptive',
  '-x-high',
  '-x_high',
  '-xhigh',
  '-medium',
  '-standard',
  '-minimal',
  '-thinking',
  '-direct',
  '-default',
  '-auto',
  '-high',
  '-max',
  '-low',
  '-off',
] as const;

const CONTEXT_WINDOW_SUFFIX_RE = /\[\s*\d+(?:\.\d+)?[kmgt]?\s*\]/gi;

const DISPLAY_LEVEL_TOKENS = [
  'thinking',
  'adaptive',
  'x-high',
  'x_high',
  'xhigh',
  'medium',
  'auto',
  'custom',
  'default',
  'high',
  'max',
  'low',
  'off',
  'minimal',
] as const;

export interface DispatchModelSeriesOption {
  seriesKey: string;
  displayName: string;
  family: 'claude' | 'gemini' | 'other';
  hasActiveAccountSupport: boolean;
  onlyInDisabledSnapshots: boolean;
  sortOrder?: number;
  aliases: string[];
}

export function normalizeModelId(raw: string): string {
  const trimmed = String(raw ?? '').trim();
  if (!trimmed) return '';
  return trimmed.startsWith('models/') ? trimmed.slice('models/'.length) : trimmed;
}

export function isPlaceholderModelId(raw: string): boolean {
  return normalizeModelId(raw).toUpperCase().startsWith('MODEL_PLACEHOLDER_');
}

export function isInternalOrAuxModelId(raw: string): boolean {
  const lower = normalizeModelId(raw).toLowerCase();
  if (!lower) return true;
  if (
    lower.startsWith('tab_') ||
    lower.startsWith('chat_') ||
    lower.startsWith('internal_') ||
    lower.startsWith('byok-') ||
    lower.startsWith('variant-') ||
    lower.startsWith('binding-') ||
    lower.startsWith('catalog-') ||
    lower.startsWith('runtime-') ||
    lower.startsWith('checkpointer') ||
    lower.startsWith('summarizer')
  ) {
    return true;
  }
  return false;
}

/** 识别仅用于后端路由/ModelGarden 的内部底层别名（如 model_openai_gpt_oss_120b_medium）。 */
export function isRawProviderAliasId(raw: string): boolean {
  const lower = normalizeModelId(raw).toLowerCase();
  return /^model_(?:google|openai|anthropic)_/.test(lower);
}

function isImageGenerationModel(rawId: string, displayName: string): boolean {
  const lowerId = normalizeModelId(rawId).toLowerCase();
  const lowerName = String(displayName ?? '').toLowerCase();
  return (
    lowerId.includes('-image') ||
    lowerId.endsWith('_image') ||
    lowerId.includes('imagen') ||
    /\bimage\b/.test(lowerName)
  );
}

/** 在多候选 ID 中优先挑选面向用户的主规范 ID（跳过占位符与 model_<provider>_* 内部别名）。 */
function pickPreferredModelId(candidates: Array<string | undefined | null>): string {
  let rawAliasFallback = '';
  for (const cand of candidates) {
    const trimmed = String(cand ?? '').trim();
    if (!trimmed || isPlaceholderModelId(trimmed) || isInternalOrAuxModelId(trimmed)) {
      continue;
    }
    if (!isRawProviderAliasId(trimmed)) {
      return trimmed;
    }
    if (!rawAliasFallback) {
      rawAliasFallback = trimmed;
    }
  }
  return rawAliasFallback;
}

/**
 * 1:1 对齐后端 `model.ModelSeriesKey`：
 * 去除 `models/`、`[128k]`、尾部 `@default` 等标签，转小写，并循环剥离 `-disabled`、`-tiered` 与推理档位尾缀。
 */
export function modelSeriesKey(raw: string): string {
  const normalized = normalizeModelId(raw);
  if (!normalized) return '';
  let cur = normalized.replace(CONTEXT_WINDOW_SUFFIX_RE, '').trim().toLowerCase();
  if (!cur) return '';
  const at = cur.lastIndexOf('@');
  if (at > 0 && !cur.slice(at).includes('/')) {
    const beforeAt = cur.slice(0, at).trim();
    if (beforeAt) cur = beforeAt;
  }

  for (;;) {
    let next = cur;
    if (next.endsWith('-disabled') && next.length > '-disabled'.length) {
      next = next.slice(0, -'-disabled'.length);
    }
    if (next.endsWith('-tiered') && next.length > '-tiered'.length) {
      next = next.slice(0, -'-tiered'.length);
    }
    for (const suffix of REASONING_LEVEL_SUFFIXES) {
      if (next.endsWith(suffix) && next.length > suffix.length) {
        next = next.slice(0, -suffix.length);
        break;
      }
    }
    if (next === cur) {
      return cur;
    }
    cur = next;
  }
}

/** 剥离展示名尾随的推理档位标注（如 "Gemini 4 Carbon (High)" -> "Gemini 4 Carbon"）。 */
export function cleanSeriesDisplayName(displayName: string, fallbackKey: string): string {
  let text = String(displayName ?? '').trim();
  if (!text) return fallbackKey;

  for (;;) {
    const lower = text.toLowerCase();
    let changed = false;
    for (const token of DISPLAY_LEVEL_TOKENS) {
      const parenIdx = lower.lastIndexOf(`(${token}`);
      if (parenIdx >= 0 && lower.endsWith(')')) {
        text = text.slice(0, parenIdx).trim();
        changed = true;
        break;
      }
      if (lower.endsWith(` ${token}`)) {
        text = text.slice(0, -(token.length + 1)).trim();
        changed = true;
        break;
      }
    }
    if (!changed) break;
  }
  return text || fallbackKey;
}

export function inferModelFamily(seriesKey: string, providerHint?: string | null): 'claude' | 'gemini' | 'other' {
  const lower = `${seriesKey} ${providerHint ?? ''}`.toLowerCase();
  if (
    lower.includes('claude') ||
    lower.includes('anthropic') ||
    lower.includes('sonnet') ||
    lower.includes('opus') ||
    lower.includes('haiku')
  ) {
    return 'claude';
  }
  if (
    lower.includes('gemini') ||
    lower.includes('gemma') ||
    lower.includes('gecko') ||
    lower.includes('google') ||
    lower.includes('vertex')
  ) {
    return 'gemini';
  }
  return 'other';
}

function normalizeBaseStrategy(raw: unknown): ModelDispatchBaseStrategy | null {
  const normalized = String(raw ?? '').trim().toUpperCase();
  for (const s of MODEL_DISPATCH_BASE_STRATEGIES) {
    if (normalized === s) return s;
  }
  return null;
}

export function resolveEffectiveBaseStrategy(
  cfg: Pick<AccountPoolRelayConfig, 'model_dispatch_fallback_strategy'> | null | undefined,
): ModelDispatchBaseStrategy {
  return normalizeBaseStrategy(cfg?.model_dispatch_fallback_strategy) ?? 'FAILOVER_RELAY';
}

export function resolveCorePoolStrategy(
  cfg:
    | {
        strategy?: string | null;
        model_dispatch_fallback_strategy?: string | null;
      }
    | null
    | undefined,
): ModelDispatchBaseStrategy {
  const direct = normalizeBaseStrategy(cfg?.strategy);
  if (direct) return direct;
  return normalizeBaseStrategy(cfg?.model_dispatch_fallback_strategy) ?? 'FAILOVER_RELAY';
}

export function resolveModelDispatchEnabled(
  cfg:
    | {
        model_dispatch_enabled?: boolean | null;
        strategy?: string | null;
      }
    | null
    | undefined,
): boolean {
  if (Boolean(cfg?.model_dispatch_enabled)) return true;
  return String(cfg?.strategy ?? '').trim().toUpperCase() === 'MODEL_DISPATCH';
}

export function resolveModelPriorityFallback(
  cfg: Pick<AccountPoolRelayConfig, 'model_priority_fallback'> | null | undefined,
): boolean {
  return cfg?.model_priority_fallback !== false;
}

/**
 * 1:1 对齐后端 `AccountPoolRelayConfig.HasModelDispatchRules`：至少为一个模型配置了优先账号即有效。
 */
export function hasModelDispatchRules(
  cfg:
    | Pick<AccountPoolRelayConfig, 'model_preferred_accounts'>
    | null
    | undefined,
): boolean {
  if (!cfg?.model_preferred_accounts) return false;
  for (const [rawModel, list] of Object.entries(cfg.model_preferred_accounts)) {
    if (!modelSeriesKey(rawModel) || !Array.isArray(list)) continue;
    if (list.some((id) => String(id ?? '').trim() !== '')) {
      return true;
    }
  }
  return false;
}

export function normalizeModelPreferredAccountsMap(
  src: Record<string, string[]> | undefined,
): Record<string, string[]> {
  if (!src) return {};
  const merged = new Map<string, Set<string>>();
  for (const [rawModel, rawAccounts] of Object.entries(src)) {
    const key = modelSeriesKey(rawModel);
    if (!key || !Array.isArray(rawAccounts)) continue;
    let seen = merged.get(key);
    for (const rawAccount of rawAccounts) {
      const accId = String(rawAccount ?? '').trim();
      if (!accId) continue;
      if (!seen) {
        seen = new Set<string>();
        merged.set(key, seen);
      }
      seen.add(accId);
    }
  }
  const out: Record<string, string[]> = {};
  for (const [key, set] of merged.entries()) {
    if (set.size > 0) {
      out[key] = Array.from(set);
    }
  }
  return out;
}

/** 将「模型 -> 优先账号列表」反转为「账号 ID -> 优先承担的模型系列列表」，用于账号卡片展示。 */
export function buildPreferredModelsByAccountMap(
  preferredByModel: Record<string, string[]> | undefined,
): Record<string, string[]> {
  const normalized = normalizeModelPreferredAccountsMap(preferredByModel);
  const byAccount = new Map<string, string[]>();
  for (const [seriesKey, accountIds] of Object.entries(normalized)) {
    for (const accId of accountIds) {
      const list = byAccount.get(accId);
      if (list) {
        list.push(seriesKey);
      } else {
        byAccount.set(accId, [seriesKey]);
      }
    }
  }
  const out: Record<string, string[]> = {};
  for (const [accId, list] of byAccount.entries()) {
    out[accId] = list;
  }
  return out;
}

interface AggregatorEntry {
  seriesKey: string;
  displayName: string;
  family: 'claude' | 'gemini' | 'other';
  hasActive: boolean;
  hasDisabled: boolean;
  minSortOrder: number;
  aliases: Set<string>;
}

/** 判断官方目录条目是否属于 Antigravity 主 Agent 可选模型（对齐 `grouping.ts:filterMainAgentModels`）。 */
function isMainCatalogAgentModel(item: OfficialCatalogModel, catalogHasRoles: boolean): boolean {
  if (item.is_deprecated === true || item.is_recommended === false) {
    return false;
  }
  if (catalogHasRoles && !(item.roles ?? []).includes('agent')) {
    return false;
  }
  return true;
}

/**
 * 基于真实账号配额快照中 Antigravity 可选 Agent 模型（辅以官方主目录与已配置保留项），
 * 生成按逻辑模型系列去重后的候选项列表。
 */
export function aggregateDispatchModelSeries(
  catalogModels: OfficialCatalogModel[],
  quotas: Record<string, AccountQuotaSnapshot>,
  existingConfiguredIds: string[] = [],
): DispatchModelSeriesOption[] {
  const byKey = new Map<string, AggregatorEntry>();
  const aliasToSeriesKey = new Map<string, string>();
  const configuredKeys = new Set(existingConfiguredIds.map(modelSeriesKey).filter(Boolean));

  const registerAliases = (entry: AggregatorEntry, ids: Array<string | undefined | null>) => {
    for (const id of ids) {
      if (!id || isPlaceholderModelId(id) || isInternalOrAuxModelId(id)) continue;
      const norm = normalizeModelId(id);
      if (norm) {
        entry.aliases.add(norm);
        aliasToSeriesKey.set(norm.toLowerCase(), entry.seriesKey);
      }
      const key = modelSeriesKey(id);
      if (key) {
        aliasToSeriesKey.set(key, entry.seriesKey);
      }
    }
  };

  const ensureEntry = (
    rawId: string,
    rawDisplayName: string,
    sortOrder?: number | null,
    extraAliases: Array<string | undefined | null> = [],
    providerHint?: string | null,
  ): AggregatorEntry | null => {
    if (!rawId || isPlaceholderModelId(rawId) || isInternalOrAuxModelId(rawId)) {
      return null;
    }
    const normRaw = normalizeModelId(rawId).toLowerCase();
    const mappedKey =
      aliasToSeriesKey.get(normRaw) || aliasToSeriesKey.get(modelSeriesKey(rawId));
    const key = mappedKey || modelSeriesKey(rawId);
    if (!key || isPlaceholderModelId(key) || isInternalOrAuxModelId(key)) {
      return null;
    }
    const cleanedName = cleanSeriesDisplayName(rawDisplayName, key);
    const existing = byKey.get(key);
    if (existing) {
      if (existing.family === 'other') {
        const inferred = inferModelFamily(key, providerHint);
        if (inferred !== 'other') {
          existing.family = inferred;
        }
      }
      if (
        rawDisplayName &&
        (existing.displayName === existing.seriesKey || isRawProviderAliasId(existing.displayName)) &&
        cleanedName !== key
      ) {
        existing.displayName = cleanedName;
      }
      if (typeof sortOrder === 'number' && Number.isFinite(sortOrder) && sortOrder >= 0) {
        existing.minSortOrder = Math.min(existing.minSortOrder, sortOrder);
      }
      registerAliases(existing, [rawId, ...extraAliases]);
      return existing;
    }
    const created: AggregatorEntry = {
      seriesKey: key,
      displayName: cleanedName,
      family: inferModelFamily(key, providerHint),
      hasActive: false,
      hasDisabled: false,
      minSortOrder:
        typeof sortOrder === 'number' && Number.isFinite(sortOrder) && sortOrder >= 0
          ? sortOrder
          : Number.MAX_SAFE_INTEGER,
      aliases: new Set(),
    };
    byKey.set(key, created);
    registerAliases(created, [rawId, ...extraAliases]);
    return created;
  };

  const snapshotList = Object.values(quotas ?? {});
  const hasAnyAccountAgentSort = snapshotList.some((snap) =>
    (snap?.models ?? []).some((m) => m.agentSortOrder != null),
  );
  const filteredCatalog = catalogModels ?? [];
  const catalogHasRoles = filteredCatalog.some((m) => (m.roles?.length ?? 0) > 0);
  const catalogMainKeys = new Set<string>();
  const catalogKnownKeys = new Set<string>();
  for (const item of filteredCatalog) {
    const rawId = pickPreferredModelId([
      item.catalog_model_id,
      item.canonical_model_id,
      item.base_model_id,
      item.runtime_model_id,
    ]);
    const key = rawId ? modelSeriesKey(rawId) : '';
    if (!key) continue;
    catalogKnownKeys.add(key);
    if (isMainCatalogAgentModel(item, catalogHasRoles)) {
      catalogMainKeys.add(key);
    }
  }
  const catalogExcludedKeys = new Set<string>();
  for (const key of catalogKnownKeys) {
    if (!catalogMainKeys.has(key)) {
      catalogExcludedKeys.add(key);
    }
  }

  // 1. 优先从真实账号配额快照提取各账号在 Antigravity 中实际可选的 Agent 模型。
  for (const snap of snapshotList) {
    const models = snap?.models ?? [];
    if (models.length === 0) continue;
    const snapHasAgentSorts = models.some((m) => m.agentSortOrder != null);
    if (hasAnyAccountAgentSort && !snapHasAgentSorts) {
      continue;
    }

    for (const m of models) {
      if (m.isInternal || m.isDeprecated || m.isRecommended === false) {
        continue;
      }
      if (snapHasAgentSorts && m.agentSortOrder == null) {
        continue;
      }
      const primaryId = pickPreferredModelId([m.id, m.runtimeModelId]);
      if (!primaryId) continue;
      // 若旧版磁盘快照尚未存储 isDeprecated/isRecommended，交叉参考官方目录已知废弃/非 Agent 集合过滤。
      if (
        m.isDeprecated == null &&
        m.isRecommended == null &&
        catalogExcludedKeys.has(modelSeriesKey(primaryId))
      ) {
        continue;
      }
      // 跳过纯周/5小时虚拟分桶节点（如 account-weekly / gemini-5h）。
      if (
        (m.window === 'weekly' || m.window === '5h' || m.window === 'daily') &&
        (primaryId.endsWith('-weekly') || primaryId.endsWith('-5h'))
      ) {
        continue;
      }
      if (!snapHasAgentSorts && isImageGenerationModel(primaryId, m.displayName)) {
        continue;
      }
      if (isRawProviderAliasId(primaryId)) {
        continue;
      }

      const entry = ensureEntry(
        primaryId,
        m.displayName,
        m.agentSortOrder,
        [m.id, m.runtimeModelId],
        m.family,
      );
      if (!entry) continue;
      if (m.disabled) {
        entry.hasDisabled = true;
      } else {
        entry.hasActive = true;
      }
    }
  }

  // 2. 官方目录（经与模型管理一致的主 Agent 条件过滤）：
  // - 若真实账号已有完整可选列表（含 agentSortOrder），仅补充别名、排序与可读名称；
  // - 若尚未取得任何带 agentSortOrder 的真实账号快照（或单元测试回退场景），纳入主 Agent 官方目录模型。
  for (const item of filteredCatalog) {
    if (!isMainCatalogAgentModel(item, catalogHasRoles)) {
      continue;
    }
    const rawId = pickPreferredModelId([
      item.catalog_model_id,
      item.canonical_model_id,
      item.base_model_id,
      item.runtime_model_id,
    ]);
    if (!rawId || isRawProviderAliasId(rawId)) {
      continue;
    }
    const allIds = [
      item.catalog_model_id,
      item.canonical_model_id,
      item.base_model_id,
      item.runtime_model_id,
    ];
    const catalogProviderHint = [item.provider_vendor, item.catalog_api_provider]
      .filter(Boolean)
      .join(' ');
    if (hasAnyAccountAgentSort) {
      const matchedSeriesKey =
        allIds
          .map((id) => aliasToSeriesKey.get(normalizeModelId(id ?? '').toLowerCase()) || modelSeriesKey(id ?? ''))
          .find((k) => k && byKey.has(k));
      if (matchedSeriesKey) {
        ensureEntry(
          matchedSeriesKey,
          item.display_name,
          item.agent_sort_order,
          allIds,
          catalogProviderHint,
        );
      }
      continue;
    }
    const entry = ensureEntry(
      rawId,
      item.display_name,
      item.agent_sort_order,
      allIds,
      catalogProviderHint,
    );
    if (entry) {
      entry.hasActive = true;
    }
  }

  // 3. 保留用户此前已保存配置的模型 ID（即使当前快照暂不可用，也允许回显与取消）。
  for (const configured of existingConfiguredIds) {
    ensureEntry(configured, '');
  }

  const familyOrder: Record<DispatchModelSeriesOption['family'], number> = {
    claude: 0,
    gemini: 1,
    other: 2,
  };

  return Array.from(byKey.values())
    .filter((entry) => entry.hasActive || configuredKeys.has(entry.seriesKey))
    .map((entry) => ({
      seriesKey: entry.seriesKey,
      displayName: entry.displayName,
      family: entry.family,
      hasActiveAccountSupport: entry.hasActive,
      onlyInDisabledSnapshots: !entry.hasActive && entry.hasDisabled,
      ...(entry.minSortOrder < Number.MAX_SAFE_INTEGER ? { sortOrder: entry.minSortOrder } : {}),
      aliases: Array.from(entry.aliases).sort(),
    }))
    .sort((a, b) => {
      const oa = a.sortOrder ?? Number.MAX_SAFE_INTEGER;
      const ob = b.sortOrder ?? Number.MAX_SAFE_INTEGER;
      if (oa !== ob) return oa - ob;
      const fa = familyOrder[a.family];
      const fb = familyOrder[b.family];
      if (fa !== fb) return fa - fb;
      return a.displayName.localeCompare(b.displayName);
    });
}

export function accountSupportsSeriesSnapshot(
  snapshot: AccountQuotaSnapshot | undefined,
  seriesKey: string,
  aliases: string[] = [],
): 'supported' | 'disabled' | 'unknown' {
  const target = modelSeriesKey(seriesKey);
  if (!target || !snapshot?.models?.length) return 'unknown';

  const targetKeys = new Set<string>([target]);
  const targetNorms = new Set<string>([normalizeModelId(seriesKey).toLowerCase()]);
  for (const alias of aliases) {
    const k = modelSeriesKey(alias);
    if (k) targetKeys.add(k);
    const n = normalizeModelId(alias).toLowerCase();
    if (n) targetNorms.add(n);
  }

  const snapHasAgentSorts = snapshot.models.some((m) => m.agentSortOrder != null);
  let sawEnabled = false;
  let sawDisabled = false;
  for (const m of snapshot.models) {
    if (m.isInternal || m.isDeprecated || m.isRecommended === false) {
      continue;
    }
    if (snapHasAgentSorts && m.agentSortOrder == null) {
      continue;
    }
    const idNorm = normalizeModelId(m.id).toLowerCase();
    const rtNorm = m.runtimeModelId ? normalizeModelId(m.runtimeModelId).toLowerCase() : '';
    const idMatch = targetKeys.has(modelSeriesKey(m.id)) || targetNorms.has(idNorm);
    const rtMatch = m.runtimeModelId
      ? targetKeys.has(modelSeriesKey(m.runtimeModelId)) || (rtNorm !== '' && targetNorms.has(rtNorm))
      : false;
    if (!idMatch && !rtMatch) continue;
    if (m.disabled) {
      sawDisabled = true;
    } else {
      sawEnabled = true;
    }
  }
  if (sawDisabled && !sawEnabled) return 'disabled';
  if (sawEnabled) return 'supported';
  return 'unknown';
}

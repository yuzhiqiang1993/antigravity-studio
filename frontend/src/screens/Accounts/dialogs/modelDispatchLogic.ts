import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
} from '../../../types';
import type { OfficialCatalogModel } from '../../../mygo';
import {
  MODEL_DISPATCH_BASE_STRATEGIES,
  type ModelDispatchBaseStrategy,
} from '../../../utils/accountPoolStrategy.ts';
import { isQuotaTrulyExhausted } from '../../../utils/quotaFormat.ts';
import { argonQuotaDisplay, isArgonQuota } from '../argonQuota.ts';
import { familyQuotaBuckets, lowestQuota } from '../quotaBuckets.ts';
import {
  isClaudeEligibleAccount,
  isSnapshotCredentialExpired,
  normalizedDisplayGroups,
  type AccountPoolRelayConfig,
} from '../types.ts';
import {
  CONTEXT_WINDOW_SUFFIX_RE,
  REASONING_LEVEL_SUFFIXES,
} from '../../Models/grouping.ts';

export const DISPLAY_LEVEL_TOKENS = [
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

function collectSeriesMatchSets(seriesKey: string, aliases: string[] = []): {
  targetKeys: Set<string>;
  targetNorms: Set<string>;
} {
  const target = modelSeriesKey(seriesKey);
  const targetKeys = new Set<string>(target ? [target] : []);
  const normSeries = normalizeModelId(seriesKey).toLowerCase();
  const targetNorms = new Set<string>(normSeries ? [normSeries] : []);
  for (const alias of aliases) {
    const k = modelSeriesKey(alias);
    if (k) targetKeys.add(k);
    const n = normalizeModelId(alias).toLowerCase();
    if (n) targetNorms.add(n);
  }
  return { targetKeys, targetNorms };
}

function matchesSeriesModel(
  m: Pick<ModelQuotaInfo, 'id' | 'runtimeModelId'>,
  targetKeys: Set<string>,
  targetNorms: Set<string>,
): boolean {
  const idNorm = normalizeModelId(m.id).toLowerCase();
  const rtNorm = m.runtimeModelId ? normalizeModelId(m.runtimeModelId).toLowerCase() : '';
  const idMatch = targetKeys.has(modelSeriesKey(m.id)) || targetNorms.has(idNorm);
  const rtMatch = m.runtimeModelId
    ? targetKeys.has(modelSeriesKey(m.runtimeModelId)) || (rtNorm !== '' && targetNorms.has(rtNorm))
    : false;
  return idMatch || rtMatch;
}

export function accountSupportsSeriesSnapshot(
  snapshot: AccountQuotaSnapshot | undefined,
  seriesKey: string,
  aliases: string[] = [],
): 'supported' | 'disabled' | 'unknown' {
  const target = modelSeriesKey(seriesKey);
  if (!target || !snapshot?.models?.length) return 'unknown';

  const { targetKeys, targetNorms } = collectSeriesMatchSets(seriesKey, aliases);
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
    if (!matchesSeriesModel(m, targetKeys, targetNorms)) continue;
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

export type DispatchAccountUnavailableReason =
  | 'excluded'
  | 'invalid_credential'
  | 'forbidden'
  | 'error'
  | 'rate_limited'
  | 'model_unsupported'
  | 'quota_exhausted';

export interface ResolveDispatchAccountAvailabilityOptions {
  excludedIDs?: Set<string>;
  cooldownScopesByAccount?: Record<string, string[]>;
}

function isArgonSeriesOption(
  modelOpt: Pick<DispatchModelSeriesOption, 'seriesKey' | 'aliases'>,
): boolean {
  if (/\bargon\b/i.test(modelOpt.seriesKey)) return true;
  return modelOpt.aliases.some((alias) => /\bargon\b/i.test(alias));
}

function resolveDispatchSchedulingGroup(
  modelOpt: Pick<DispatchModelSeriesOption, 'seriesKey' | 'family' | 'aliases'>,
): 'gemini' | 'claude' | 'gemini-argon' {
  if (isArgonSeriesOption(modelOpt)) return 'gemini-argon';
  const hay = `${modelOpt.seriesKey} ${modelOpt.aliases.join(' ')}`.toLowerCase();
  if (
    modelOpt.family === 'claude' ||
    hay.includes('claude') ||
    hay.includes('anthropic') ||
    hay.includes('gpt') ||
    hay.includes('openai') ||
    hay.includes('3p') ||
    hay.includes('sonnet') ||
    hay.includes('opus') ||
    hay.includes('haiku')
  ) {
    return 'claude';
  }
  return 'gemini';
}

function isCooldownScopeBlocked(
  scopes: string[],
  group: 'gemini' | 'claude' | 'gemini-argon',
  targetKeys: Set<string>,
  targetNorms: Set<string>,
  snapshot: AccountQuotaSnapshot | undefined,
): boolean {
  const scopeSet = new Set(scopes.map((s) => String(s || '').trim().toLowerCase()).filter(Boolean));
  if (scopeSet.has('*')) return true;

  if (group === 'claude') {
    if (scopeSet.has('claude') || scopeSet.has('quota/claude')) return true;
  } else if (group === 'gemini-argon') {
    if (scopeSet.has('gemini-argon') || scopeSet.has('quota/gemini-argon')) return true;
    if (argonQuotaDisplay(snapshot)?.state !== 'independent' && scopeSet.has('quota/gemini')) {
      return true;
    }
  } else if (scopeSet.has('gemini') || scopeSet.has('quota/gemini')) {
    return true;
  }

  for (const scope of scopeSet) {
    if (!scope.startsWith('model/')) continue;
    const rawModelId = scope.slice('model/'.length);
    const norm = normalizeModelId(rawModelId).toLowerCase();
    const key = modelSeriesKey(rawModelId);
    if ((norm && targetNorms.has(norm)) || (key && targetKeys.has(key))) {
      return true;
    }
  }
  return false;
}

function hasExhaustedFamilySummary(
  snapshot: AccountQuotaSnapshot,
  family: 'gemini' | 'claude',
): boolean {
  const groups = normalizedDisplayGroups(snapshot);
  const weekly = lowestQuota(familyQuotaBuckets(groups, family, 'weekly'));
  if (weekly && isQuotaTrulyExhausted(weekly)) return true;

  const fiveHours = familyQuotaBuckets(groups, family, '5h');
  if (fiveHours.length === 0) return false;
  if ((snapshot.groups || []).length > 0) {
    return fiveHours.some((bucket) => isQuotaTrulyExhausted(bucket));
  }
  return fiveHours.every((bucket) => isQuotaTrulyExhausted(bucket));
}

function hasExhaustedSeriesQuota(
  snapshot: AccountQuotaSnapshot | undefined,
  group: 'gemini' | 'claude' | 'gemini-argon',
  targetKeys: Set<string>,
  targetNorms: Set<string>,
): boolean {
  if (!snapshot) return false;

  const snapHasAgentSorts = (snapshot.models || []).some((m) => m.agentSortOrder != null);
  const matchingActiveModels = (snapshot.models || []).filter((m) => {
    if (m.disabled || m.isInternal || m.isDeprecated || m.isRecommended === false) return false;
    if (snapHasAgentSorts && m.agentSortOrder == null) return false;
    return matchesSeriesModel(m, targetKeys, targetNorms);
  });
  const matchingWindowed = matchingActiveModels.filter(
    (m) => m.window === '5h' || m.window === 'weekly' || m.window === 'daily',
  );
  if (matchingWindowed.length > 0 && matchingWindowed.every((m) => isQuotaTrulyExhausted(m))) {
    return true;
  }

  if (group === 'gemini-argon') {
    const argon = argonQuotaDisplay(snapshot);
    if (argon?.state === 'independent') {
      if (argon.weekly && isQuotaTrulyExhausted(argon.weekly)) return true;
      const argonFiveHour = (snapshot.groups || [])
        .flatMap((g) => (g.id?.toLowerCase() === 'gemini-argon' ? g.buckets || [] : (g.buckets || []).filter(isArgonQuota)))
        .filter((b) => !b.disabled && b.window === '5h');
      return argonFiveHour.some((b) => isQuotaTrulyExhausted(b));
    }
    if (argon?.state === 'shared' || (!snapshot.models?.length && (snapshot.groups?.length ?? 0) > 0)) {
      return hasExhaustedFamilySummary(snapshot, 'gemini');
    }
    return false;
  }

  return hasExhaustedFamilySummary(snapshot, group);
}

/**
 * 判定账号在「模型优先账号」配置中针对指定逻辑模型是否当前不可用，并返回结构化不可用原因；
 * 返回 null 表示当前可用（可展示并勾选）。
 */
export function resolveDispatchAccountUnavailableReason(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  modelOpt: Pick<DispatchModelSeriesOption, 'seriesKey' | 'family' | 'aliases'>,
  options?: ResolveDispatchAccountAvailabilityOptions,
): DispatchAccountUnavailableReason | null {
  if (options?.excludedIDs?.has(account.id)) {
    return 'excluded';
  }

  const status = String(account.status || '').trim().toUpperCase();
  if (status === 'EXPIRED' || account.has_usable_credential !== true || isSnapshotCredentialExpired(snapshot)) {
    return 'invalid_credential';
  }
  if (snapshot?.isForbidden) {
    return 'forbidden';
  }
  if (status === 'ERROR' || snapshot?.isError) {
    return 'error';
  }

  const group = resolveDispatchSchedulingGroup(modelOpt);
  const geminiStatus = String(account.gemini_status || '').trim().toUpperCase();
  const claudeStatus = String(account.claude_status || '').trim().toUpperCase();

  if (group === 'claude') {
    if (claudeStatus === 'RATE_LIMITED') return 'rate_limited';
    if (claudeStatus === 'ERROR') return 'error';
    if (claudeStatus === 'RESTRICTED' || !isClaudeEligibleAccount(account, snapshot)) {
      return 'model_unsupported';
    }
  } else {
    const argonState = group === 'gemini-argon' ? argonQuotaDisplay(snapshot)?.state : null;
    const isSharedArgon = group === 'gemini-argon' && argonState === 'shared';
    if ((group !== 'gemini-argon' || isSharedArgon) && geminiStatus === 'RATE_LIMITED') {
      return 'rate_limited';
    }
    if (geminiStatus === 'ERROR') {
      return 'error';
    }
    if (group !== 'gemini-argon' && geminiStatus === 'RESTRICTED') {
      return 'model_unsupported';
    }
  }

  const support = accountSupportsSeriesSnapshot(snapshot, modelOpt.seriesKey, modelOpt.aliases);
  if (support === 'disabled') {
    return 'model_unsupported';
  }
  if (group === 'gemini-argon' && argonQuotaDisplay(snapshot)?.state === 'disabled') {
    return 'model_unsupported';
  }
  const snapHasAgentSorts = Boolean(snapshot?.models?.some((m) => m.agentSortOrder != null));
  if (snapHasAgentSorts && support !== 'supported') {
    return 'model_unsupported';
  }

  const { targetKeys, targetNorms } = collectSeriesMatchSets(modelOpt.seriesKey, modelOpt.aliases);
  const scopes = options?.cooldownScopesByAccount?.[account.id];
  if (scopes && scopes.length > 0 && isCooldownScopeBlocked(scopes, group, targetKeys, targetNorms, snapshot)) {
    return 'rate_limited';
  }

  if (hasExhaustedSeriesQuota(snapshot, group, targetKeys, targetNorms)) {
    return 'quota_exhausted';
  }

  return null;
}

export function isDispatchAccountAvailable(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  modelOpt: Pick<DispatchModelSeriesOption, 'seriesKey' | 'family' | 'aliases'>,
  options?: ResolveDispatchAccountAvailabilityOptions,
): boolean {
  return resolveDispatchAccountUnavailableReason(account, snapshot, modelOpt, options) === null;
}

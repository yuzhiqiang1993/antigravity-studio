import type { AccountQuotaSnapshot } from '../../types';
import type { OfficialCatalogModel } from '../../types/ipc';
import { normalizeModelId, modelSeriesKey, isPlaceholderModelId, isInternalOrAuxModelId, cleanSeriesDisplayName, inferModelFamily, isRawProviderAliasId, isImageGenerationModel, pickPreferredModelId } from './dispatchModelIdentity.ts';

export interface DispatchModelSeriesOption {
  seriesKey: string;
  displayName: string;
  family: 'claude' | 'gemini' | 'other';
  hasActiveAccountSupport: boolean;
  onlyInDisabledSnapshots: boolean;
  sortOrder?: number;
  aliases: string[];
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

function createSeriesIndex() {
  const byKey = new Map<string, AggregatorEntry>();
  const aliasToSeriesKey = new Map<string, string>();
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

  return { ensureEntry, aliasToSeriesKey, byKey };
}

type SeriesIndex = ReturnType<typeof createSeriesIndex>;

function excludedCatalogKeys(filteredCatalog: OfficialCatalogModel[], catalogHasRoles: boolean) {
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
  return catalogExcludedKeys;
}

function collectSnapshotSeries(snapshotList: AccountQuotaSnapshot[], hasAnyAccountAgentSort: boolean,
  catalogExcludedKeys: Set<string>, { ensureEntry }: SeriesIndex,
) {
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
}

function mergeOfficialSeries(filteredCatalog: OfficialCatalogModel[], catalogHasRoles: boolean,
  hasAnyAccountAgentSort: boolean, { ensureEntry, aliasToSeriesKey, byKey }: SeriesIndex,
) {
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
}

function isEntryConfigured(entry: AggregatorEntry, configuredKeys: Set<string>): boolean {
  if (configuredKeys.has(entry.seriesKey)) return true;
  for (const alias of entry.aliases) {
    const key = modelSeriesKey(alias);
    if (key && configuredKeys.has(key)) return true;
  }
  return false;
}

function mergeEquivalentSeriesEntries(
  byKey: Map<string, AggregatorEntry>,
  configuredKeys: Set<string>,
): AggregatorEntry[] {
  const entries = Array.from(byKey.values()).sort((a, b) => {
    const ca = configuredKeys.has(a.seriesKey);
    const cb = configuredKeys.has(b.seriesKey);
    if (ca !== cb) return ca ? -1 : 1;
    const ga = a.seriesKey.toLowerCase().includes('-g1-');
    const gb = b.seriesKey.toLowerCase().includes('-g1-');
    if (ga !== gb) return ga ? 1 : -1;
    return a.seriesKey.localeCompare(b.seriesKey);
  });

  const merged: AggregatorEntry[] = [];
  const byDisplay = new Map<string, AggregatorEntry>();
  for (const entry of entries) {
    const disp = entry.displayName.trim();
    const canMerge =
      entry.family !== 'other' &&
      disp !== '' &&
      disp.toLowerCase() !== entry.seriesKey.toLowerCase();
    if (!canMerge) {
      merged.push(entry);
      continue;
    }
    const mergeKey = `${entry.family}\0${disp.toLowerCase()}`;
    const primary = byDisplay.get(mergeKey);
    if (!primary) {
      byDisplay.set(mergeKey, entry);
      merged.push(entry);
      continue;
    }
    primary.hasActive = primary.hasActive || entry.hasActive;
    primary.hasDisabled = primary.hasDisabled || entry.hasDisabled;
    primary.minSortOrder = Math.min(primary.minSortOrder, entry.minSortOrder);
    primary.aliases.add(entry.seriesKey);
    for (const alias of entry.aliases) {
      primary.aliases.add(alias);
    }
  }
  return merged;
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
  const index = createSeriesIndex();
  const { byKey, ensureEntry } = index;
  const configuredKeys = new Set(existingConfiguredIds.map(modelSeriesKey).filter(Boolean));
  const snapshotList = Object.values(quotas ?? {});
  const hasAnyAccountAgentSort = snapshotList.some((snap) =>
    (snap?.models ?? []).some((m) => m.agentSortOrder != null),
  );
  const filteredCatalog = catalogModels ?? [];
  const catalogHasRoles = filteredCatalog.some((m) => (m.roles?.length ?? 0) > 0);
  collectSnapshotSeries(snapshotList, hasAnyAccountAgentSort, excludedCatalogKeys(filteredCatalog, catalogHasRoles), index);
  mergeOfficialSeries(filteredCatalog, catalogHasRoles, hasAnyAccountAgentSort, index);
  // 3. 保留用户此前已保存配置的模型 ID（即使当前快照暂不可用，也允许回显与取消）。
  for (const configured of existingConfiguredIds) {
    ensureEntry(configured, '');
  }

  const familyOrder: Record<DispatchModelSeriesOption['family'], number> = {
    claude: 0,
    gemini: 1,
    other: 2,
  };

  return mergeEquivalentSeriesEntries(byKey, configuredKeys)
    .filter((entry) => entry.hasActive || isEntryConfigured(entry, configuredKeys))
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

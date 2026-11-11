import type { GroupedOfficialModel, ModelCompressionPolicy, OfficialCatalogModel, OfficialModelVariant } from './types';
import { defaultForCustomModel, resolveOfficialContextLimit } from './policyUtils.ts';

/**
 * 官方模型分组逻辑（1:1 对齐 CMP `OfficialModelGroupingFunctions.kt`）。
 */

/** 主 Agent 模型筛选（1:1 对齐 CMP `filterMainAgentModels`）。 */
export function filterMainAgentModels(models: OfficialCatalogModel[]): OfficialCatalogModel[] {
  const hasAgentMetadata = models.some((model) => (model.roles ?? []).length > 0);
  const filtered = hasAgentMetadata
    ? models.filter(
        (model) =>
          (model.roles ?? []).includes('agent') && !model.isDeprecated && model.isRecommended,
      )
    : models.filter((model) => !model.isDeprecated);

  return filtered.sort((a, b) => {
    const orderA = a.agentSortOrder ?? Number.MAX_SAFE_INTEGER;
    const orderB = b.agentSortOrder ?? Number.MAX_SAFE_INTEGER;
    if (orderA !== orderB) return orderA - orderB;
    return a.catalogModelId.localeCompare(b.catalogModelId);
  });
}

/** 档位排序权重（1:1 对齐 CMP `levelOrder`）。 */
const LEVEL_ORDER: Record<string, number> = {
  High: 1,
  Medium: 2,
  Low: 3,
  Thinking: 4,
  Max: 5,
  Default: 6,
};

/** 从 `Name (Variant)` 中拆出基础名与档位标签（1:1 对齐 CMP 正则分组）。 */
export function splitModelName(rawName: string): { baseName: string; variantLabel: string | null } {
  const match = /^(.*?)(?:\s*\((.*?)\))?$/.exec(rawName);
  const baseName = (match?.[1] ?? rawName).trim() || rawName;
  const variantLabel = (match?.[2] ?? '').trim();
  return { baseName, variantLabel: variantLabel === '' ? null : variantLabel };
}

/**
 * 官方模型分组（1:1 对齐 CMP `groupOfficialModels` 与 Go 端 `GroupOfficialModels`）：
 * 按剥离档位后的 BaseName 与家族/供应商复合键聚合，防止跨家族同名碰撞。
 * 档位按 High → Medium → Low → Thinking → Max → Default 排序。
 */
export function groupOfficialModels(models: OfficialCatalogModel[]): GroupedOfficialModel[] {
  const mainModels = filterMainAgentModels(models);
  if (mainModels.length === 0) return [];

  const groupOrder: string[] = [];
  const groupMap = new Map<string, OfficialModelVariant[]>();
  const baseItemMap = new Map<string, OfficialCatalogModel>();
  const baseNameMap = new Map<string, string>();

  mainModels.forEach((model) => {
    const rawName = model.displayName?.trim() ? model.displayName : model.catalogModelId;
    const { baseName, variantLabel } = splitModelName(rawName);
    const label = variantLabel ?? (model.supportsReasoning ? 'Thinking' : 'Default');

    const groupKey = `${baseName}\x00${officialModelFamilyKey(model)}`;
    if (!baseItemMap.has(groupKey)) {
      baseItemMap.set(groupKey, model);
      baseNameMap.set(groupKey, baseName);
      groupOrder.push(groupKey);
    }
    const bucket = groupMap.get(groupKey);
    if (bucket) {
      bucket.push({ label, model });
    } else {
      groupMap.set(groupKey, [{ label, model }]);
    }
  });

  return groupOrder.map((groupKey) => {
    const variants = groupMap.get(groupKey) ?? [];
    const sortedVariants = [...variants].sort(
      (a, b) => (LEVEL_ORDER[a.label] ?? 99) - (LEVEL_ORDER[b.label] ?? 99),
    );
    return {
      baseName: baseNameMap.get(groupKey) ?? groupKey,
      baseItem: baseItemMap.get(groupKey) ?? sortedVariants[0]?.model,
      variants: sortedVariants,
    };
  });
}

export function officialModelFamilyKey(model: OfficialCatalogModel): string {
  let vendor = (model.providerVendor ?? '').trim().toLowerCase();
  vendor = vendor.replace(/^model_provider_/, '');
  const family = leadingModelFamilyToken(
    model.canonicalModelId,
    model.providerModelId,
    model.catalogModelId,
    model.runtimeModelId,
  );
  return `${vendor}|${family}`;
}

function leadingModelFamilyToken(...candidates: Array<string | null | undefined>): string {
  for (const raw of candidates) {
    if (!raw) continue;
    let norm = raw.trim().toLowerCase();
    if (norm.startsWith('models/')) norm = norm.slice('models/'.length);
    const bracket = norm.indexOf('[');
    if (bracket >= 0) norm = norm.slice(0, bracket);
    if (!norm || norm.startsWith('model_placeholder_') || isShortPlaceholderId(norm)) continue;
    const modelIdx = norm.indexOf('/models/');
    if (modelIdx >= 0) norm = norm.slice(modelIdx + '/models/'.length);
    const parts = norm.split(/[-_/. ]+/);
    for (const part of parts) {
      if (part) return part;
    }
  }
  return '';
}

function isShortPlaceholderId(norm: string): boolean {
  return /^m\d+$/.test(norm);
}

/** 分组内全部官方模型 id。 */
export function collectGroupCatalogIds(group: GroupedOfficialModel): string[] {
  return group.variants.map((variant) => variant.model.catalogModelId);
}

/** 判定分组是否处于禁用态（1:1 对齐 CMP `OfficialModelCardItem` 的 any 语义）。 */
export function isGroupDisabled(
  group: GroupedOfficialModel,
  disabledCatalogModelIds: string[],
): boolean {
  const disabledSet = new Set(disabledCatalogModelIds);
  return collectGroupCatalogIds(group).some((id) => disabledSet.has(id));
}

/** 取分组命中的压缩策略（1:1 对齐 CMP `OfficialModelCardItem` 的 targetId 匹配）。 */
export function resolveGroupPolicy(
  group: GroupedOfficialModel,
  assignments: { target_type: string; target_id: string; policy: ModelCompressionPolicy }[],
): ModelCompressionPolicy | null {
  const hit = assignments.find(
    (assignment) =>
      assignment.target_type === 'official_catalog_model' &&
      assignment.target_id === group.baseItem.catalogModelId,
  );
  return hit ? hit.policy : null;
}

/** 取分组默认压缩策略（未显式配置时的回落值）。 */
export function resolveGroupDefaultPolicy(group: GroupedOfficialModel): ModelCompressionPolicy {
  const model = group.baseItem;
  const contextLimit = resolveOfficialContextLimit(model);
  return (
    model.compressionPolicy ??
    defaultForCustomModel(contextLimit, model.outputTokenLimit ?? null)
  );
}

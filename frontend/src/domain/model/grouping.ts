import type { ModelCompressionPolicyAssignment } from '../../types/ipc';
import type { GroupedOfficialModel, ModelCompressionPolicy, OfficialCatalogModel, OfficialModelVariant } from './types';

/**
 * 官方模型分组逻辑。
 */

/** 主 Agent 模型筛选。 */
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

/** 受控推理档位括注白名单（仅将真正的思考/档位后缀拆成卡片变体，保留 `(Argon)` / `(Carbon)` / `(Preview)` 等模型身份括注）。 */
const REASONING_EFFORT_LABEL_ORDER: Array<[RegExp, number]> = [
  [/^x-?high$|^extra(?:\s+high)?$/i, 0],
  [/^high$/i, 1],
  [/^medium$|^mid$/i, 2],
  [/^low$/i, 3],
  [/^extra\s+low$|^minimal$/i, 4],
  [/^thinking$/i, 5],
  [/^max$/i, 6],
  [/^tiered$|^standard$|^direct$|^adaptive$|^auto$|^default$/i, 7],
  [/^off$|^disabled$/i, 8],
];

/** 档位排序权重。 */
const LEVEL_ORDER: Record<string, number> = {
  'X-High': 0,
  XHigh: 0,
  Extra: 0,
  High: 1,
  Medium: 2,
  Low: 3,
  Minimal: 4,
  Thinking: 5,
  Max: 6,
  Adaptive: 7,
  Auto: 7,
  Default: 7,
  Off: 8,
};

function isControlledReasoningEffortLabel(candidate: string): boolean {
  const trimmed = candidate.trim();
  return trimmed !== '' && REASONING_EFFORT_LABEL_ORDER.some(([pattern]) => pattern.test(trimmed));
}

function variantSortOrder(label: string): number {
  const trimmed = label.trim();
  if (trimmed in LEVEL_ORDER) return LEVEL_ORDER[trimmed];
  const matched = REASONING_EFFORT_LABEL_ORDER.find(([pattern]) => pattern.test(trimmed));
  return matched ? matched[1] : 99;
}

/** 仅当末尾括号属于受控推理档位标签时才拆分变体，其余身份/版本括号保留在 `baseName` 中。 */
export function splitModelName(rawName: string): { baseName: string; variantLabel: string | null } {
  const match = /^(.*?)\s*\(([^()]+)\)\s*$/.exec(rawName);
  if (match && isControlledReasoningEffortLabel(match[2])) {
    const baseName = match[1].trim() || rawName.trim();
    const variantLabel = match[2].trim();
    return { baseName, variantLabel };
  }
  return { baseName: rawName.trim() || rawName, variantLabel: null };
}

/**
 * 官方模型分组：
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
      (a, b) => variantSortOrder(a.label) - variantSortOrder(b.label),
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

/** 判定分组是否处于禁用态。 */
export function isGroupDisabled(
  group: GroupedOfficialModel,
  disabledCatalogModelIds: ReadonlySet<string> | string[],
): boolean {
  const disabled = Array.isArray(disabledCatalogModelIds) ? new Set(disabledCatalogModelIds) : disabledCatalogModelIds;
  return group.variants.some(({ model }) => disabled.has(model.catalogModelId));
}

export const REASONING_LEVEL_SUFFIXES = [
  '-extra-low', '-adaptive', '-x-high', '-x_high', '-xhigh', '-medium',
  '-standard', '-minimal', '-thinking', '-direct', '-default', '-auto',
  '-high', '-max', '-low', '-off',
] as const;

export const CONTEXT_WINDOW_SUFFIX_RE = /\[\s*\d+(?:\.\d+)?[kmgt]?\s*\]/gi;

export function stripContextWindowSuffix(value: string): string {
  return value.replace(CONTEXT_WINDOW_SUFFIX_RE, '').trim();
}

export function stripReasoningLevelSuffix(value: string): string {
  const normalized = value.trim().toLowerCase();
  for (const suffix of REASONING_LEVEL_SUFFIXES) {
    if (normalized.endsWith(suffix) && normalized.length > suffix.length) {
      return normalized.slice(0, normalized.length - suffix.length);
    }
  }
  return normalized;
}

export function modelFamilyBase(value: string): string {
  const stripped = stripReasoningLevelSuffix(value);
  return stripped.endsWith('-tiered') ? stripped.slice(0, -'-tiered'.length) : stripped;
}

const OFFICIAL_POLICY_KEYS = [
  ['exact', (id: string) => id.trim().toLowerCase()],
  ['family', modelFamilyBase],
  ['withoutWindow', (id: string) => modelFamilyBase(stripContextWindowSuffix(id))],
] as const;

/** 目录批量展示时复用匹配表。同一层有多个指派时，保留配置顺序中的首条。 */
export function indexOfficialCompressionAssignments(assignments: ModelCompressionPolicyAssignment[]) {
  const index = {
    exact: new Map<string, ModelCompressionPolicyAssignment>(),
    family: new Map<string, ModelCompressionPolicyAssignment>(),
    withoutWindow: new Map<string, ModelCompressionPolicyAssignment>(),
  };
  for (const item of assignments) {
    if (item.target_type !== 'official_catalog_model') continue;
    for (const [level, normalize] of OFFICIAL_POLICY_KEYS) {
      const key = normalize(item.target_id);
      if (key && !index[level].has(key)) index[level].set(key, item);
    }
  }
  return index;
}

export type OfficialPolicyIndex = ReturnType<typeof indexOfficialCompressionAssignments>;

/** 先比较所有候选的精确 ID，再比较模型族、去窗口后缀的模型族。单次编辑沿用按需查找。 */
export function findOfficialCompressionAssignment(
  candidateIds: Array<string | null | undefined>,
  assignments: ModelCompressionPolicyAssignment[] | OfficialPolicyIndex,
): ModelCompressionPolicyAssignment | null {
  const cleanIds = candidateIds.map((id) => (id ?? '').trim()).filter(Boolean);
  if (cleanIds.length === 0) return null;
  const official = Array.isArray(assignments)
    ? assignments.filter((a) => a.target_type === 'official_catalog_model')
    : assignments;
  if (Array.isArray(official) ? !official.length : !official.exact.size) return null;

  for (const [level, normalize] of OFFICIAL_POLICY_KEYS) {
    for (const id of cleanIds) {
      const key = normalize(id);
      if (!key) continue;
      const hit = Array.isArray(official)
        ? official.find((a) => normalize(a.target_id) === key)
        : official[level].get(key);
      if (hit) return hit;
    }
  }
  return null;
}

/** 取分组命中的压缩策略（支持同模型族变体共享策略）。 */
export function resolveGroupPolicy(
  group: GroupedOfficialModel,
  assignments: ModelCompressionPolicyAssignment[] | OfficialPolicyIndex,
): ModelCompressionPolicy | null {
  const ids = [group.baseItem.catalogModelId, ...collectGroupCatalogIds(group)];
  return findOfficialCompressionAssignment(ids, assignments)?.policy ?? null;
}

/** 只返回官方目录下发的策略。编辑器按所选模型的容量单独计算缺省值。 */
export function resolveGroupCatalogPolicy(group: GroupedOfficialModel | undefined): ModelCompressionPolicy | null {
  return group?.baseItem.compressionPolicy ??
    group?.variants.find((variant) => variant.model.compressionPolicy)?.model.compressionPolicy ??
    null;
}

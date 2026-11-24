import type { AccountQuotaSnapshot, ModelQuotaInfo, QuotaGroup } from '../../types';
import { lowestQuota } from './quotaBuckets.ts';

export interface ArgonCandidate {
  id?: string | null;
  runtimeModelId?: string | null;
  displayName?: string | null;
  display_name?: string | null;
  modelName?: string | null;
  model_name?: string | null;
  family?: string | null;
  scheduling_group?: string | null;
  schedulingGroup?: string | null;
}

export function normalizeArgonModelKey(raw?: string | null): string {
  return String(raw || '').trim().toLowerCase().replace(/^models\//, '');
}

export function capabilityModelBaseKey(raw?: string | null): string {
  let lower = normalizeArgonModelKey(raw);
  while (/(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)$/i.test(lower)) {
    lower = lower.replace(/(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)$/i, '');
  }
  return lower;
}

/** 通用 Argon 名称匹配（统一单词边界，避免把 jargon 等无关词误判为 Argon）。 */
export function isArgonModelName(modelName?: string | null): boolean {
  const raw = String(modelName || '').trim();
  if (!raw || /^not[-_\s]/i.test(raw)) return false;
  return /\bargon\b/i.test(raw);
}

/** 判定单条额度/模型记录是否属于 Argon 独立或共享模型族。 */
export function isArgonQuota(model: ArgonCandidate): boolean {
  const group = String(model.scheduling_group || model.schedulingGroup || '').toLowerCase();
  const family = String(model.family || '').toLowerCase();
  if (group === 'gemini-argon' || family === 'gemini-argon') return true;
  return (
    isArgonModelName(model.id) ||
    isArgonModelName(model.runtimeModelId) ||
    isArgonModelName(model.displayName) ||
    isArgonModelName(model.display_name)
  );
}

/**
 * 判定账号能力模型候选是否为具体 Argon 推理模型（排除聚合窗口后缀、占位符及否定名前缀）。
 * 全仓唯一 Argon 能力模型真源。
 */
export function isArgonModel(model: ArgonCandidate): boolean {
  const lowerID = String(model.id || '').trim().toLowerCase();
  if (
    !lowerID ||
    /-weekly$|-5h$|-daily$/i.test(lowerID) ||
    /^model_placeholder_m\d+$/i.test(lowerID) ||
    /^not[-_\s]/i.test(lowerID)
  ) {
    return false;
  }
  const group = String(model.scheduling_group || model.schedulingGroup || '').toLowerCase();
  const family = String(model.family || '').toLowerCase();
  if (group === 'gemini-argon' || family === 'gemini-argon') {
    return true;
  }
  if (/^(?:models\/)?(?:gemini|[\w.-]+)-[\w.-]*\bargon\b(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)?$/i.test(lowerID)) {
    return true;
  }
  const normalizedID = lowerID.replace(/^models\//, '');
  const display = String(
    model.displayName || model.display_name || model.modelName || model.model_name || '',
  ).trim().toLowerCase();
  if (!display || display === normalizedID || /^not[-_\s]/i.test(display) || /\bsonar\b/i.test(display)) {
    return false;
  }
  return /\bargon\b/i.test(display);
}

/** 根据快照、模型名与显式调度组判断某次请求/会话是否属于 Argon。 */
export function isAccountModelArgon(
  snapshot: AccountQuotaSnapshot | undefined,
  modelName?: string,
  schedulingGroup?: string | null,
): boolean {
  if (String(schedulingGroup || '').toLowerCase() === 'gemini-argon') return true;
  if (isArgonModelName(modelName)) return true;
  const target = normalizeArgonModelKey(modelName);
  if (!target || !snapshot?.models?.length) return false;
  return snapshot.models.some((m) => {
    const keys = [m.id, m.runtimeModelId, m.displayName].map(normalizeArgonModelKey).filter(Boolean);
    return keys.includes(target) && isArgonQuota(m);
  });
}

/** 识别历史快照中因描述文本命中 "argon" 而被误标为 gemini-argon 的普通 Gemini 共享组。 */
export function isMisclassifiedSharedGeminiGroup(group?: QuotaGroup | null): boolean {
  if (!group || group.id?.toLowerCase() !== 'gemini-argon') return false;
  const displayName = String(group.displayName || '').trim();
  if (!displayName || displayName.toLowerCase().includes('argon')) return false;
  const buckets = group.buckets || [];
  return buckets.length > 0 && buckets.every((bucket) => !isArgonQuota(bucket));
}

/** 判定分组是否为真正的独立 Argon 配额组。 */
export function isIndependentArgonGroup(group?: QuotaGroup | null): boolean {
  return group?.id?.toLowerCase() === 'gemini-argon' && !isMisclassifiedSharedGeminiGroup(group);
}

/** 普通 Gemini/Claude 指标不包含 Argon 独立池或具体档位。 */
export function standardQuotaGroups(groups: QuotaGroup[] = []): QuotaGroup[] {
  return groups
    .filter((group) => !isIndependentArgonGroup(group))
    .map((group) => {
      const normalized = isMisclassifiedSharedGeminiGroup(group)
        ? {
            ...group,
            id: 'gemini',
            family: !group.family || group.family.toLowerCase() === 'gemini-argon' ? 'gemini' : group.family,
            label: !group.label || group.label.toLowerCase() === 'gemini argon' ? 'Gemini' : group.label,
          }
        : group;
      return {
        ...normalized,
        buckets: (normalized.buckets || []).filter((bucket) => !bucket.disabled && !isArgonQuota(bucket)),
      };
    })
    .filter((group) => group.buckets.length > 0);
}

export interface ArgonQuotaDisplay {
  state: 'independent' | 'shared' | 'disabled' | 'unknown';
  weekly?: ModelQuotaInfo;
}

export function argonQuotaDisplay(snapshot?: AccountQuotaSnapshot | null): ArgonQuotaDisplay | null {
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return null;
  const models = (snapshot.models || []).filter(isArgonQuota);
  const disabledBases = new Set(
    models
      .filter((model) => model.disabled && /-disabled$/i.test(model.id))
      .map((model) => capabilityModelBaseKey(model.id)),
  );
  const activeModels = models.filter(
    (model) => !model.disabled && !disabledBases.has(capabilityModelBaseKey(model.id)),
  );
  if (models.length > 0 && activeModels.length === 0) {
    return { state: 'disabled' };
  }
  const groups = snapshot.groups || [];
  const independent = groups.flatMap((group) =>
    isIndependentArgonGroup(group)
      ? group.buckets || []
      : (group.buckets || []).filter(isArgonQuota),
  );
  // 有 summary 时以 summary 为准，不能把旧模型的 weekly 标记当成独立池。
  const buckets = groups.length > 0 ? independent : activeModels;
  const weekly = lowestQuota(buckets.filter((bucket) => bucket.window === 'weekly' && !bucket.disabled));
  if (weekly) return { state: 'independent', weekly };
  if (independent.length > 0) return { state: 'unknown' };
  const hasLegacyMisclassifiedGroup = groups.some(isMisclassifiedSharedGeminiGroup);
  const hasEnabledModel = activeModels.some(
    (model) => model.window === '5h' || (hasLegacyMisclassifiedGroup && model.window === 'weekly'),
  );
  const hasSharedQuota = standardQuotaGroups(groups).some((group) => group.family === 'gemini');
  if (hasEnabledModel && hasSharedQuota) return { state: 'shared' };
  return models.length > 0 ? { state: 'unknown' } : null;
}

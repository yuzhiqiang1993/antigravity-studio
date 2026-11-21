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
  if (/^(?:models\/)?(?:gemini|[\w.-]+)-[\w.-]*\bargon\b(?:-(?:low|minimal|medium|mid|high|tiered|thinking|disabled))?$/i.test(lowerID)) {
    return true;
  }
  const display = String(
    model.displayName || model.display_name || model.modelName || model.model_name || '',
  ).trim().toLowerCase();
  return display !== '' && !/^not[-_\s]/i.test(display) && /\bargon\b/i.test(display);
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

/** 普通 Gemini/Claude 指标不包含 Argon 独立池或具体档位。 */
export function standardQuotaGroups(groups: QuotaGroup[] = []): QuotaGroup[] {
  return groups
    .filter((group) => group.id?.toLowerCase() !== 'gemini-argon')
    .map((group) => ({
      ...group,
      buckets: (group.buckets || []).filter((bucket) => !bucket.disabled && !isArgonQuota(bucket)),
    }))
    .filter((group) => group.buckets.length > 0);
}

export interface ArgonQuotaDisplay {
  state: 'independent' | 'shared' | 'disabled' | 'unknown';
  weekly?: ModelQuotaInfo;
}

export function argonQuotaDisplay(snapshot?: AccountQuotaSnapshot | null): ArgonQuotaDisplay | null {
  if (!snapshot || snapshot.isError || snapshot.isForbidden) return null;
  const models = (snapshot.models || []).filter(isArgonQuota);
  if (
    models.some((model) => model.disabled && /-disabled$/i.test(model.id)) ||
    (models.length > 0 && models.every((model) => model.disabled))
  ) {
    return { state: 'disabled' };
  }
  const groups = snapshot.groups || [];
  const independent = groups.flatMap((group) =>
    group.id?.toLowerCase() === 'gemini-argon'
      ? group.buckets || []
      : (group.buckets || []).filter(isArgonQuota),
  );
  // 有 summary 时以 summary 为准，不能把旧模型的 weekly 标记当成独立池。
  const buckets = groups.length > 0 ? independent : models;
  const weekly = lowestQuota(buckets.filter((bucket) => bucket.window === 'weekly' && !bucket.disabled));
  if (weekly) return { state: 'independent', weekly };
  if (independent.length > 0) return { state: 'unknown' };
  const hasEnabledModel = models.some((model) => !model.disabled && model.window === '5h');
  const hasSharedQuota = standardQuotaGroups(groups).some((group) => group.family === 'gemini');
  if (hasEnabledModel && hasSharedQuota) return { state: 'shared' };
  return models.length > 0 ? { state: 'unknown' } : null;
}

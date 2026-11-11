import type { AccountQuotaSnapshot, ModelQuotaInfo, QuotaGroup } from '../../types';
import { lowestQuota } from './quotaBuckets.ts';

export function isArgonQuota(model: ModelQuotaInfo & { scheduling_group?: string; schedulingGroup?: string }): boolean {
  const group = String(model.scheduling_group || model.schedulingGroup || '').toLowerCase();
  if (group === 'gemini-argon' || model.family?.toLowerCase() === 'gemini-argon') return true;
  return /\bargon\b/i.test(model.id || '') || /\bargon\b/i.test(model.displayName || '');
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
  if (models.some((model) => model.disabled && /-disabled$/i.test(model.id)) ||
      (models.length > 0 && models.every((model) => model.disabled))) {
    return { state: 'disabled' };
  }
  const groups = snapshot.groups || [];
  const independent = groups.flatMap((group) =>
    group.id?.toLowerCase() === 'gemini-argon'
      ? group.buckets || []
      : (group.buckets || []).filter(isArgonQuota));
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

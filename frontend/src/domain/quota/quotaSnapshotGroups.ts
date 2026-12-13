/**
 * 配额快照分组归一化与 Pro 渠道层级派生纯函数
 */
import { isPaidTier, resolveAccountTier } from './tierResolver.ts';
import type { AccountQuotaSnapshot, QuotaGroup } from '../../types';
import type { AccountProChannelTier } from './accountAnomaly.ts';

const DISPLAY_FAMILIES = [['gemini', 'Gemini'], ['claude', 'Claude']] as const;

/** 渠道层级（快照权威优先，1:1 对齐 AccountQuotaSnapshot.effectiveProChannelTier） */
export function effectiveProChannelTier(
  snapshot?: AccountQuotaSnapshot | null,
): AccountProChannelTier | null {
  if (!snapshot) return null;
  const raw = String((snapshot as unknown as { proChannelTier?: string }).proChannelTier || '')
    .toUpperCase();
  if (raw === 'PROMO_GEMINI_ONLY') return 'PROMO_GEMINI_ONLY';
  if (raw === 'COMMERCIAL_PAID' || raw === 'PROMO_EXPIRING') return 'COMMERCIAL_PAID';
  if (!isPaidTier(resolveAccountTier(snapshot))) return 'FREE';
  const groups = snapshot.groups || [];
  if (groups.length > 0 && !groups.some((g) => (g.family || '').toLowerCase() === 'claude')) {
    return 'PROMO_GEMINI_ONLY';
  }
  return 'COMMERCIAL_PAID';
}

/**
 * 卡片与评分共用的模型族分组来源，不合成或改写额度窗口。
 * gemini / claude 按窗口优先使用 groups；缺失时仅从 models 补真实窗口。
 */
export function normalizedDisplayGroups(snapshot?: AccountQuotaSnapshot | null): QuotaGroup[] {
  if (!snapshot) return [];
  const groups = snapshot.groups || [];
  const result: QuotaGroup[] = groups
    .map((group) => ({
      ...group,
      buckets: (group.buckets || []).filter((bucket) => !bucket.disabled),
    }))
    .filter((group) => group.buckets.length > 0);
  const models = snapshot.models;
  if (!models?.length) return result;

  for (const [family, label] of DISPLAY_FAMILIES) {
    const windows = new Set<string>();
    for (const group of result) {
      if ((group.family || '').toLowerCase() !== family) continue;
      for (const bucket of group.buckets) windows.add(bucket.window);
    }
    if (windows.has('5h') && windows.has('weekly')) continue;
    const buckets = models.filter((model) => {
      if (model.disabled) return false;
      if (groups.length > 0 && (windows.has(model.window) || (model.window !== '5h' && model.window !== 'weekly'))) {
        return false;
      }
      return model.family
        ? model.family.toLowerCase() === family
        : (model.id || '').toLowerCase().includes(family);
    });
    if (buckets.length > 0) result.push({ family, label, displayName: label, buckets });
  }
  return result;
}

import type { AccountQuotaSnapshot } from '../../types';
import { accountCapabilities } from '../../domain/quota/modelCapabilities.ts';
import {
  effectiveProChannelTier,
  resolveAccountTier,
  type AccountProChannelTier,
} from '../../domain/quota/types.ts';

export interface TierBadgeStyle {
  bg: string;
  bgImage?: string;
  text: string;
  border: string;
  shadow?: string;
  isUltra?: boolean;
}

export type TierBadgeTooltipKey =
  | 'accountsNewModelsHint'
  | 'accountsNewModelsHistoricalHint'
  | 'accountsTierProGeminiOnlyTooltip';

export type TierBadgeLabelKey =
  | 'accountsTierUltra'
  | 'accountsTierPro'
  | 'accountsTierEnterprise'
  | 'accountsTierFree';

export interface AccountTierBadgeMeta {
  tier: 'ULTRA' | 'PRO' | 'ENTERPRISE' | 'FREE';
  labelKey: TierBadgeLabelKey;
  style: TierBadgeStyle;
  tooltipKey: TierBadgeTooltipKey | null;
}

export function proPaidBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? { bg: 'rgba(79,70,229,0.22)', text: '#C7D2FE', border: 'rgba(129,140,248,0.35)' }
    : { bg: '#EEF2FF', text: '#4338CA', border: 'rgba(129,140,248,0.35)' };
}

export function proNewModelsBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? { bg: 'rgba(174,139,71,0.18)', text: '#E6C889', border: 'rgba(211,176,104,0.40)' }
    : { bg: '#F7F0E0', text: '#806123', border: 'rgba(160,127,61,0.38)' };
}

export function proStandardBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? { bg: 'rgba(255,255,255,0.08)', text: '#CBD5E1', border: 'rgba(255,255,255,0.16)' }
    : { bg: '#F1F5F9', text: '#475569', border: 'rgba(148,163,184,0.48)' };
}

export function tierBadgeStyle(tier: string, isDark: boolean): TierBadgeStyle {
  switch (tier) {
    case 'ULTRA':
      return isDark
        ? {
            bg: '#1A140C',
            bgImage: 'linear-gradient(135deg, #14100B 0%, #2D2111 52%, #473214 100%)',
            text: '#FEF08A',
            border: 'rgba(251,191,36,0.82)',
            shadow: 'inset 0 1px 0 rgba(255,251,235,0.34), 0 0 12px rgba(245,158,11,0.26)',
            isUltra: true,
          }
        : {
            bg: '#1C1712',
            bgImage: 'linear-gradient(135deg, #181411 0%, #2C2113 52%, #422F15 100%)',
            text: '#FDE68A',
            border: 'rgba(217,164,65,0.88)',
            shadow: 'inset 0 1px 0 rgba(255,248,220,0.30), 0 2px 6px -1px rgba(146,92,14,0.28)',
            isUltra: true,
          };
    case 'ENTERPRISE':
      return isDark
        ? { bg: 'rgba(12,74,110,0.42)', text: '#BAE6FD', border: 'rgba(56,189,248,0.36)' }
        : { bg: '#E8F3FA', text: '#0C4A6E', border: 'rgba(7,89,133,0.28)' };
    case 'PRO':
      return proPaidBadgeStyle(isDark);
    default:
      return isDark
        ? { bg: 'rgba(255,255,255,0.08)', text: '#CBD5E1', border: 'rgba(255,255,255,0.16)' }
        : { bg: '#F1F5F9', text: '#475569', border: 'rgba(148,163,184,0.48)' };
  }
}

export function resolveAccountTierStyle(
  tier: string,
  isDark: boolean,
  options?: { cohortEnabled?: boolean; proChannelTier?: AccountProChannelTier | string | null },
): TierBadgeStyle {
  if (tier === 'PRO') {
    if (options?.cohortEnabled) return proNewModelsBadgeStyle(isDark);
    if (options?.proChannelTier === 'PROMO_GEMINI_ONLY') return proStandardBadgeStyle(isDark);
    return proPaidBadgeStyle(isDark);
  }
  return tierBadgeStyle(tier, isDark);
}

/**
 * 仅用于 Pro 徽章视觉区分（金色 vs 普通蓝紫色）：
 * 正常快照严格以实时模型能力为准；封禁或错误快照缺失模型列表时，回退到后端继承的历史标记。
 * 绝不用于调度准入或能力筛选。
 */
export function hasProAdvancedCohortBadge(
  snapshot: AccountQuotaSnapshot | null | undefined,
  capabilities = accountCapabilities(snapshot),
): boolean {
  if (capabilities.cohort === 'enabled') return true;
  if (!snapshot) return false;
  return (snapshot.isForbidden === true || snapshot.isError === true) && snapshot.hasAdvancedModelsCohort === true;
}

function resolveAccountTierClassification(
  snapshot: AccountQuotaSnapshot | undefined | null,
  fallbackTier: string | undefined | null,
) {
  const resolved = resolveAccountTier(snapshot);
  const rawFallback = String(fallbackTier || '').trim().toUpperCase();
  const tier: AccountTierBadgeMeta['tier'] =
    resolved ??
    (rawFallback === 'ULTRA'
      ? 'ULTRA'
      : rawFallback === 'ENTERPRISE'
        ? 'ENTERPRISE'
        : rawFallback === 'PRO' || snapshot?.isPro
          ? 'PRO'
          : 'FREE');

  const capabilities = accountCapabilities(snapshot);
  const channelTier = effectiveProChannelTier(snapshot);
  const liveCohortEnabled = tier === 'PRO' && capabilities.cohort === 'enabled';
  const cohortEnabled = tier === 'PRO' && hasProAdvancedCohortBadge(snapshot, capabilities);
  const isGeminiOnly = tier === 'PRO' && !cohortEnabled && channelTier === 'PROMO_GEMINI_ONLY';

  return { tier, channelTier, cohortEnabled, liveCohortEnabled, isGeminiOnly };
}

/**
 * 返回账号用于选号列表分组排序的等级优先级（数值越小越靠前）：
 * Ultra > Enterprise > 高级 Pro（黑金色，支持新模型）> 普通 Pro（靛紫色）> 仅限 Gemini 的 Pro（浅灰色）> Free。
 */
export function resolveAccountTierSortRank(
  snapshot: AccountQuotaSnapshot | undefined | null,
  fallbackTier?: string | null,
): number {
  const { tier, cohortEnabled, isGeminiOnly } = resolveAccountTierClassification(snapshot, fallbackTier);
  if (tier === 'ULTRA') return 0;
  if (tier === 'ENTERPRISE') return 1;
  if (tier === 'PRO') {
    if (cohortEnabled) return 2;
    if (isGeminiOnly) return 4;
    return 3;
  }
  return 5;
}

/**
 * 按账号订阅等级从高到低排序，同等级内按邮箱字母升序排列（不修改原数组）。
 */
export function sortAccountsByTier<
  T extends { id: string; profile?: { email?: string | null; tier?: string | null } | null },
>(accounts: readonly T[], quotas: Record<string, AccountQuotaSnapshot | undefined>): T[] {
  return [...accounts].sort((a, b) => {
    const rankA = resolveAccountTierSortRank(quotas[a.id], a.profile?.tier);
    const rankB = resolveAccountTierSortRank(quotas[b.id], b.profile?.tier);
    if (rankA !== rankB) return rankA - rankB;
    const emailA = (a.profile?.email || a.id).toLowerCase();
    const emailB = (b.profile?.email || b.id).toLowerCase();
    const cmp = emailA.localeCompare(emailB);
    if (cmp !== 0) return cmp;
    return a.id.localeCompare(b.id);
  });
}

/**
 * 解析与账号卡片一致的 Tier 文案键、配色与提示：
 * 高级 Pro (cohort === 'enabled') 使用黑金色，仅限 Gemini 的普通 Pro 使用浅灰色，其余商用 Pro 使用靛紫色。
 */
export function resolveAccountTierBadge(
  snapshot: AccountQuotaSnapshot | undefined | null,
  fallbackTier: string | undefined | null,
  isDark: boolean,
): AccountTierBadgeMeta {
  const { tier, channelTier, cohortEnabled, liveCohortEnabled, isGeminiOnly } = resolveAccountTierClassification(
    snapshot,
    fallbackTier,
  );

  const labelKey: TierBadgeLabelKey =
    tier === 'ULTRA'
      ? 'accountsTierUltra'
      : tier === 'ENTERPRISE'
        ? 'accountsTierEnterprise'
        : tier === 'PRO'
          ? 'accountsTierPro'
          : 'accountsTierFree';

  const tooltipKey: TierBadgeTooltipKey | null = liveCohortEnabled
    ? 'accountsNewModelsHint'
    : cohortEnabled
      ? 'accountsNewModelsHistoricalHint'
      : isGeminiOnly
        ? 'accountsTierProGeminiOnlyTooltip'
        : null;

  return {
    tier,
    labelKey,
    style: resolveAccountTierStyle(tier, isDark, {
      cohortEnabled,
      proChannelTier: channelTier,
    }),
    tooltipKey,
  };
}

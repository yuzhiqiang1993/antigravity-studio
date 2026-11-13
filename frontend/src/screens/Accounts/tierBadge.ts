import type { AccountQuotaSnapshot } from '../../types';
import { accountCapabilities } from './modelCapabilities.ts';
import {
  effectiveProChannelTier,
  resolveAccountTier,
  type AccountProChannelTier,
} from './types.ts';

export interface TierBadgeStyle {
  bg: string;
  text: string;
  border: string;
}

export type TierBadgeTooltipKey =
  | 'accountsNewModelsHint'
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
    ? { bg: 'rgba(255,255,255,0.06)', text: '#94A3B8', border: 'rgba(255,255,255,0.12)' }
    : { bg: '#F1F5F9', text: '#475569', border: 'rgba(203,213,225,0.60)' };
}

export function tierBadgeStyle(tier: string, isDark: boolean): TierBadgeStyle {
  switch (tier) {
    case 'ULTRA':
      return isDark
        ? { bg: 'rgba(180,83,9,0.22)', text: '#FDE68A', border: 'rgba(251,191,36,0.40)' }
        : { bg: '#FEF3C7', text: '#92400E', border: 'rgba(245,158,11,0.40)' };
    case 'ENTERPRISE':
      return isDark
        ? { bg: 'rgba(8,145,178,0.22)', text: '#A5F3FC', border: 'rgba(34,211,238,0.35)' }
        : { bg: '#ECFEFF', text: '#0E7490', border: 'rgba(6,182,212,0.35)' };
    case 'PRO':
      return proPaidBadgeStyle(isDark);
    default:
      return isDark
        ? { bg: 'rgba(255,255,255,0.06)', text: '#94A3B8', border: 'rgba(255,255,255,0.12)' }
        : { bg: '#F1F5F9', text: '#64748B', border: 'rgba(203,213,225,0.60)' };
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
 * 解析与账号卡片一致的 Tier 文案键、配色与提示：
 * 高级 Pro (cohort === 'enabled') 使用黑金色，仅限 Gemini 的普通 Pro 使用浅灰色，其余商用 Pro 使用靛紫色。
 */
export function resolveAccountTierBadge(
  snapshot: AccountQuotaSnapshot | undefined | null,
  fallbackTier: string | undefined | null,
  isDark: boolean,
): AccountTierBadgeMeta {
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
  const cohortEnabled = tier === 'PRO' && capabilities.cohort === 'enabled';
  const isGeminiOnly = tier === 'PRO' && !cohortEnabled && channelTier === 'PROMO_GEMINI_ONLY';

  const labelKey: TierBadgeLabelKey =
    tier === 'ULTRA'
      ? 'accountsTierUltra'
      : tier === 'ENTERPRISE'
        ? 'accountsTierEnterprise'
        : tier === 'PRO'
          ? 'accountsTierPro'
          : 'accountsTierFree';

  const tooltipKey: TierBadgeTooltipKey | null = cohortEnabled
    ? 'accountsNewModelsHint'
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

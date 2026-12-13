import type { AccountQuotaSnapshot } from '../../types';
import { accountCapabilities } from './modelCapabilities.ts';
import {
  effectiveProChannelTier,
  resolveAccountTier,
  resolveUltraTier,
  type AccountProChannelTier,
  type UltraTier,
  type UltraTierSource,
} from './types.ts';

export type TierBadgeVariant =
  | 'ultra-20x'
  | 'ultra-5x'
  | 'ultra'
  | 'pro-advanced'
  | 'enterprise'
  | 'pro-standard'
  | 'pro-gemini'
  | 'free';

export interface TierBadgeStyle {
  bg: string;
  bgImage?: string;
  text: string;
  border: string;
  shadow?: string;
  variant?: TierBadgeVariant;
  isUltra?: boolean;
}

export type TierBadgeTooltipKey =
  | 'accountsNewModelsHint'
  | 'accountsNewModelsHistoricalHint'
  | 'accountsTierProGeminiOnlyTooltip'
  | 'accountsTierUltra5xAutoTooltip'
  | 'accountsTierUltra5xManualTooltip'
  | 'accountsTierUltra20xAutoTooltip'
  | 'accountsTierUltra20xManualTooltip';

export type TierBadgeLabelKey =
  | 'accountsTierUltra'
  | 'accountsTierUltra5x'
  | 'accountsTierUltra20x'
  | 'accountsTierPro'
  | 'accountsTierEnterprise'
  | 'accountsTierFree';

export interface AccountTierBadgeMeta {
  tier: 'ULTRA' | 'PRO' | 'ENTERPRISE' | 'FREE';
  labelKey: TierBadgeLabelKey;
  style: TierBadgeStyle;
  tooltipKey: TierBadgeTooltipKey | null;
  ultraTier?: UltraTier | null;
  ultraTierSource?: UltraTierSource | null;
}

/**
 * 标准商业版 Pro（不具备高级模型，支持 Gemini + Claude）：
 * 皇家蓝宝石珐琅微渐变 + 顶部镜面内高光。
 */
export function proPaidBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? {
        bg: 'rgba(79, 70, 229, 0.24)',
        bgImage:
          'linear-gradient(135deg, rgba(129, 140, 248, 0.34) 0%, rgba(79, 70, 229, 0.20) 55%, rgba(49, 46, 129, 0.30) 100%)',
        text: '#C7D2FE',
        border: 'rgba(129, 140, 248, 0.52)',
        shadow: 'inset 0 1px 0 rgba(224, 231, 255, 0.24), 0 1px 2.5px rgba(0, 0, 0, 0.26)',
        variant: 'pro-standard',
      }
    : {
        bg: '#E6ECFF',
        bgImage: 'linear-gradient(135deg, #F6F8FF 0%, #E2EAFF 48%, #CED9FF 100%)',
        text: '#3730A3',
        border: 'rgba(99, 102, 241, 0.52)',
        shadow:
          'inset 0 1px 0 rgba(255, 255, 255, 0.94), inset 0 -1px 0 rgba(67, 56, 202, 0.12), 0 1px 2px rgba(67, 56, 202, 0.12)',
        variant: 'pro-standard',
      };
}

/**
 * 具备新一代高阶模型队列（Gemini 4+ / Opus 5.5+）的高阶 Pro：
 * 18K 拉丝暖香槟金金属斜渐变 + 顶部受光倒角。
 */
export function proNewModelsBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? {
        bg: 'rgba(180, 130, 38, 0.22)',
        bgImage:
          'linear-gradient(135deg, rgba(251, 191, 36, 0.30) 0%, rgba(180, 120, 24, 0.20) 52%, rgba(120, 74, 12, 0.30) 100%)',
        text: '#FDE08D',
        border: 'rgba(245, 188, 76, 0.56)',
        shadow: 'inset 0 1px 0 rgba(255, 248, 220, 0.26), 0 1px 3px rgba(0, 0, 0, 0.28)',
        variant: 'pro-advanced',
      }
    : {
        bg: '#FAECC4',
        bgImage: 'linear-gradient(135deg, #FFFDF5 0%, #FAE8B4 48%, #ECC978 100%)',
        text: '#714708',
        border: 'rgba(180, 124, 28, 0.62)',
        shadow:
          'inset 0 1px 0 rgba(255, 255, 255, 0.94), inset 0 -1px 0 rgba(161, 102, 12, 0.18), 0 1px 2.5px rgba(146, 92, 14, 0.16)',
        variant: 'pro-advanced',
      };
}

/**
 * 仅限普通 Gemini 的促销渠道 Pro（PROMO_GEMINI_ONLY）：
 * 冷冽拉丝钛银钢凸起铭牌（无宝石/星钻徽记，高于微凹压印的 Free，但明确低于标准蓝宝石 Pro）。
 */
export function proStandardBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? {
        bg: 'rgba(148, 163, 184, 0.18)',
        bgImage:
          'linear-gradient(135deg, rgba(203, 213, 225, 0.24) 0%, rgba(100, 116, 139, 0.14) 55%, rgba(51, 65, 85, 0.24) 100%)',
        text: '#E2E8F0',
        border: 'rgba(148, 163, 184, 0.42)',
        shadow: 'inset 0 1px 0 rgba(248, 250, 252, 0.20), 0 1px 2px rgba(0, 0, 0, 0.24)',
        variant: 'pro-gemini',
      }
    : {
        bg: '#E6ECF2',
        bgImage: 'linear-gradient(135deg, #F8FAFC 0%, #E6EEF5 50%, #D5E0EB 100%)',
        text: '#243B53',
        border: 'rgba(100, 125, 152, 0.50)',
        shadow:
          'inset 0 1px 0 rgba(255, 255, 255, 0.95), inset 0 -1px 0 rgba(36, 59, 83, 0.10), 0 1px 2px rgba(15, 23, 42, 0.08)',
        variant: 'pro-gemini',
      };
}

/**
 * Free 基础免费版：
 * 采用与付费版“凸起釉面”相反的「微内凹石英压印蚀刻（Debossed Quartz Etch）」光学质感，
 * 干净克制且在物理层次上自然退居所有凸起付费铭牌之后。
 */
export function freeBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? {
        bg: 'rgba(15, 23, 42, 0.45)',
        bgImage:
          'linear-gradient(180deg, rgba(9, 14, 26, 0.52) 0%, rgba(30, 41, 59, 0.28) 100%)',
        text: '#94A3B8',
        border: 'rgba(148, 163, 184, 0.26)',
        shadow: 'inset 0 1px 2px rgba(0, 0, 0, 0.42), 0 1px 0 rgba(255, 255, 255, 0.05)',
        variant: 'free',
      }
    : {
        bg: '#EEF2F6',
        bgImage: 'linear-gradient(180deg, #EAEEF4 0%, #F8FAFC 100%)',
        text: '#526071',
        border: 'rgba(148, 163, 184, 0.46)',
        shadow:
          'inset 0 1px 1.5px rgba(15, 23, 42, 0.065), 0 1px 0 rgba(255, 255, 255, 0.95)',
        variant: 'free',
      };
}

/**
 * Ultra 5x（$99 · 5 倍 Pro 额度）：
 * 经典黑曜鎏金深底实心铭牌 + 暖金倒角高光。
 */
export function ultra5xBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? {
        bg: '#1A140C',
        bgImage: 'linear-gradient(135deg, #14100B 0%, #2D2111 52%, #473214 100%)',
        text: '#FEF08A',
        border: 'rgba(251,191,36,0.82)',
        shadow: 'inset 0 1px 0 rgba(255,251,235,0.34), 0 0 12px rgba(245,158,11,0.26)',
        variant: 'ultra-5x',
        isUltra: true,
      }
    : {
        bg: '#1C1712',
        bgImage: 'linear-gradient(135deg, #181411 0%, #2C2113 52%, #422F15 100%)',
        text: '#FDE68A',
        border: 'rgba(217,164,65,0.88)',
        shadow: 'inset 0 1px 0 rgba(255,248,220,0.30), 0 2px 6px -1px rgba(146,92,14,0.28)',
        variant: 'ultra-5x',
        isUltra: true,
      };
}

/**
 * Ultra 20x（$199 · 20 倍 Pro 额度）：
 * 顶阶曜黑铂紫鎏光实心铭牌 + 紫晶高光倒角与柔和紫辉，与 5x 黑曜鎏金形成直观区分。
 */
export function ultra20xBadgeStyle(isDark: boolean): TierBadgeStyle {
  return isDark
    ? {
        bg: '#160E28',
        bgImage: 'linear-gradient(135deg, #10091E 0%, #2B1456 50%, #581C87 84%, #7C3AED 100%)',
        text: '#FAE8FF',
        border: 'rgba(216,180,254,0.85)',
        shadow: 'inset 0 1px 0 rgba(250,232,255,0.42), 0 0 14px rgba(168,85,247,0.34)',
        variant: 'ultra-20x',
        isUltra: true,
      }
    : {
        bg: '#1A102E',
        bgImage: 'linear-gradient(135deg, #130B24 0%, #2D1659 50%, #521E7D 84%, #6D28D9 100%)',
        text: '#F5D0FE',
        border: 'rgba(192,132,252,0.88)',
        shadow: 'inset 0 1px 0 rgba(250,232,255,0.36), 0 2px 8px -1px rgba(109,40,217,0.34)',
        variant: 'ultra-20x',
        isUltra: true,
      };
}

export function tierBadgeStyle(tier: string, isDark: boolean): TierBadgeStyle {
  switch (tier) {
    case 'ULTRA':
      return ultra5xBadgeStyle(isDark);
    case 'ENTERPRISE':
      return isDark
        ? {
            bg: 'rgba(12, 74, 110, 0.36)',
            bgImage:
              'linear-gradient(135deg, rgba(14, 116, 144, 0.36) 0%, rgba(12, 74, 110, 0.22) 100%)',
            text: '#BAE6FD',
            border: 'rgba(56, 189, 248, 0.44)',
            shadow: 'inset 0 1px 0 rgba(224, 242, 254, 0.18), 0 1px 2.5px rgba(0, 0, 0, 0.24)',
            variant: 'enterprise',
          }
        : {
            bg: '#E6F4FC',
            bgImage: 'linear-gradient(135deg, #F2FAFF 0%, #DCF1FD 58%, #CBE8FA 100%)',
            text: '#075985',
            border: 'rgba(2, 132, 199, 0.42)',
            shadow:
              'inset 0 1px 0 rgba(255, 255, 255, 0.92), inset 0 -1px 0 rgba(7, 89, 133, 0.08), 0 1px 2px rgba(7, 89, 133, 0.10)',
            variant: 'enterprise',
          };
    case 'PRO':
      return proPaidBadgeStyle(isDark);
    default:
      return freeBadgeStyle(isDark);
  }
}

export function resolveAccountTierStyle(
  tier: string,
  isDark: boolean,
  options?: {
    cohortEnabled?: boolean;
    proChannelTier?: AccountProChannelTier | string | null;
    ultraTier?: UltraTier | null;
  },
): TierBadgeStyle {
  if (tier === 'ULTRA') {
    return options?.ultraTier === '20x' ? ultra20xBadgeStyle(isDark) : ultra5xBadgeStyle(isDark);
  }
  if (tier === 'PRO') {
    if (options?.cohortEnabled) return proNewModelsBadgeStyle(isDark);
    if (options?.proChannelTier === 'PROMO_GEMINI_ONLY') return proStandardBadgeStyle(isDark);
    return proPaidBadgeStyle(isDark);
  }
  return tierBadgeStyle(tier, isDark);
}

/**
 * 仅用于 Pro 徽章视觉区分（拉丝香槟金星钻 vs 皇家蓝宝石）：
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

  const capabilities = tier === 'PRO' ? accountCapabilities(snapshot) : null;
  const channelTier = tier === 'PRO' ? effectiveProChannelTier(snapshot) : null;
  const liveCohortEnabled = capabilities?.cohort === 'enabled';
  const cohortEnabled = capabilities !== null && hasProAdvancedCohortBadge(snapshot, capabilities);
  const isGeminiOnly = !cohortEnabled && channelTier === 'PROMO_GEMINI_ONLY';

  return { tier, channelTier, cohortEnabled, liveCohortEnabled, isGeminiOnly };
}

/**
 * 返回账号用于选号列表分组排序的等级优先级（数值越小越靠前）：
 * Ultra 20x > Ultra 5x > Enterprise > 高级 Pro（香槟金星钻，支持新模型）> 普通商业 Pro（蓝宝石）> 仅限 Gemini 的 Pro（青钛钢）> Free。
 */
export function resolveAccountTierSortRank(
  snapshot: AccountQuotaSnapshot | undefined | null,
  fallbackTier?: string | null,
  manualUltraTier?: string | null,
): number {
  const { tier, cohortEnabled, isGeminiOnly } = resolveAccountTierClassification(snapshot, fallbackTier);
  if (tier === 'ULTRA') {
    return resolveUltraTier(snapshot, manualUltraTier).tier === '20x' ? 0 : 0.5;
  }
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
  T extends { id: string; ultra_tier?: string | null; profile?: { email?: string | null; tier?: string | null } | null },
>(accounts: readonly T[], quotas: Record<string, AccountQuotaSnapshot | undefined>): T[] {
  if (accounts.length < 2) return [...accounts];
  // Pro 等级需要扫描模型权限，按条目预先计算，避免在每次比较时重复扫描。
  const ranked = accounts.map((account) => ({
    account,
    rank: resolveAccountTierSortRank(quotas[account.id], account.profile?.tier, account.ultra_tier),
    email: (account.profile?.email || account.id).toLowerCase(),
  }));
  ranked.sort((a, b) =>
    a.rank - b.rank || a.email.localeCompare(b.email) || a.account.id.localeCompare(b.account.id));
  return ranked.map(({ account }) => account);
}

/**
 * 解析与账号卡片一致的 Tier 文案键、配色变体与悬浮提示。
 */
export function resolveAccountTierBadge(
  snapshot: AccountQuotaSnapshot | undefined | null,
  fallbackTier: string | undefined | null,
  isDark: boolean,
  manualUltraTier?: string | null,
): AccountTierBadgeMeta {
  const { tier, channelTier, cohortEnabled, liveCohortEnabled, isGeminiOnly } = resolveAccountTierClassification(
    snapshot,
    fallbackTier,
  );

  const resolvedUltra = tier === 'ULTRA' ? resolveUltraTier(snapshot, manualUltraTier) : null;

  const labelKey: TierBadgeLabelKey =
    tier === 'ULTRA'
      ? resolvedUltra?.tier === '20x'
        ? 'accountsTierUltra20x'
        : 'accountsTierUltra5x'
      : tier === 'ENTERPRISE'
        ? 'accountsTierEnterprise'
        : tier === 'PRO'
          ? 'accountsTierPro'
          : 'accountsTierFree';

  const tooltipKey: TierBadgeTooltipKey | null =
    resolvedUltra != null
      ? resolvedUltra.tier === '20x'
        ? resolvedUltra.source === 'manual'
          ? 'accountsTierUltra20xManualTooltip'
          : 'accountsTierUltra20xAutoTooltip'
        : resolvedUltra.source === 'manual'
          ? 'accountsTierUltra5xManualTooltip'
          : 'accountsTierUltra5xAutoTooltip'
      : liveCohortEnabled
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
      ultraTier: resolvedUltra?.tier ?? null,
    }),
    tooltipKey,
    ultraTier: resolvedUltra?.tier ?? null,
    ultraTierSource: resolvedUltra?.source ?? null,
  };
}

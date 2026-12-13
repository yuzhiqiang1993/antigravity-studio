import React from 'react';
import type { TierBadgeStyle, TierBadgeVariant } from '../../domain/quota/tierBadgeStyle';

interface StudioTierBadgeProps {
  tier: string;
  label: string;
  style: TierBadgeStyle;
  size?: 'xs' | 'sm' | 'md';
  title?: string;
  className?: string;
}

function isUltraVariant(variant: TierBadgeVariant): boolean {
  return variant === 'ultra' || variant === 'ultra-5x' || variant === 'ultra-20x';
}

function resolveBadgeVariant(tier: string, style: TierBadgeStyle): TierBadgeVariant {
  if (style.variant) return style.variant;
  if (tier === 'ULTRA' || style.isUltra) return 'ultra-5x';
  if (tier === 'ENTERPRISE') return 'enterprise';
  if (tier === 'PRO') return 'pro-standard';
  return 'free';
}

function resolveBadgeSizeClasses(variant: TierBadgeVariant, size: 'xs' | 'sm' | 'md'): string {
  const isUltra = isUltraVariant(variant);
  if (size === 'xs') {
    return 'h-[17px] rounded-[4.5px] px-1.5 text-[9.5px]';
  }
  if (size === 'md') {
    return isUltra
      ? 'h-[21px] rounded-[5.5px] px-2 text-[10.5px]'
      : 'h-[20px] rounded-[5px] px-[7px] text-[11px]';
  }
  return isUltra
    ? 'h-[19px] rounded-[5px] px-[7px] text-[10px]'
    : 'h-[18.5px] rounded-[5px] px-[6.5px] text-[10.5px]';
}

/**
 * 全站统一订阅层级纯文字铭牌组件（无冗余前置图标，纯靠表面材质、光影倒角、色温与字重精准分层）：
 * 1. ULTRA 20x：曜黑铂紫鎏光深底实心铭牌 + 800 大写宽字距 + 悬停紫铂斜切流光；
 * 2. ULTRA 5x：黑曜鎏金深底实心铭牌 + 800 大写宽字距 + 悬停暖金斜切流光；
 * 3. PRO（含高级模型）：18K 拉丝暖香槟金凸起金属铭牌 + 700 粗体 + 柔和悬停珠光；
 * 4. PRO（标准商业）：皇家蓝宝石凸起珐琅铭牌 + 700 粗体；
 * 5. PRO（仅限 Gemini）：冷冽拉丝钛银钢凸起铭牌 + 700 粗体；
 * 6. ENTERPRISE：深海青金石凸起釉面铭牌 + 700 粗体；
 * 7. FREE：微内凹石英亚光压印铭牌 + 600 半粗体。
 */
export const StudioTierBadge: React.FC<StudioTierBadgeProps> = ({
  tier,
  label,
  style,
  size = 'sm',
  title,
  className = '',
}) => {
  const variant = resolveBadgeVariant(tier, style);
  const isUltra = isUltraVariant(variant);
  const isUltra20x = variant === 'ultra-20x';
  const isProAdvanced = variant === 'pro-advanced';
  const isFree = variant === 'free';

  const sizeClass = resolveBadgeSizeClasses(variant, size);
  const weightClass = isUltra
    ? 'font-extrabold uppercase tracking-[0.06em]'
    : isFree
      ? 'font-semibold tracking-[0.02em]'
      : 'font-bold tracking-[0.015em]';

  const sheenClass = isUltra20x
    ? 'via-fuchsia-200/35'
    : isUltra
      ? 'via-tier-sheen/28'
      : 'via-white/50 dark:via-tier-sheen/18';

  return (
    <span
      title={title}
      data-tier={tier}
      data-tier-variant={variant}
      className={`group/tier relative inline-flex shrink-0 items-center justify-center overflow-hidden border leading-none whitespace-nowrap select-none ${weightClass} ${sizeClass} ${className}`}
      style={{
        backgroundColor: style.bg,
        backgroundImage: style.bgImage,
        color: style.text,
        borderColor: style.border,
        boxShadow: style.shadow,
      }}
    >
      {(isUltra || isProAdvanced) ? (
        <>
          <span
            aria-hidden="true"
            className={`pointer-events-none absolute inset-y-0 -left-full w-[140%] -skew-x-24 bg-gradient-to-r from-transparent ${sheenClass} to-transparent transition-transform duration-700 ease-out group-hover/card:translate-x-[175%] group-hover/tier:translate-x-[175%] motion-reduce:hidden`}
          />
          <span className="relative z-10">{label}</span>
        </>
      ) : (
        label
      )}
    </span>
  );
};

import React from 'react';

export interface TierBadgeVisualStyle {
  bg: string;
  bgImage?: string;
  text: string;
  border: string;
  shadow?: string;
  isUltra?: boolean;
}

/**
 * 定制精工几何切面「皇家星冕」图标（专为 10–13px 徽章光学尺寸调校）。
 * 冠身采用实心多边形底座保证小字号锐度，中央主峰托起四芒星钻。
 */
export const UltraCrownIcon: React.FC<{
  size?: number;
  className?: string;
  style?: React.CSSProperties;
}> = ({ size = 11, className, style }) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 16 16"
    fill="none"
    aria-hidden="true"
    className={`shrink-0 ${className || ''}`}
    style={style}
  >
    {/* 悬浮于冠顶的四芒星钻（留足负空间间隙，小字号下清晰分明） */}
    <path
      d="M8 0.6L8.7 2.25L10.35 2.95L8.7 3.65L8 5.3L7.3 3.65L5.65 2.95L7.3 2.25L8 0.6Z"
      fill="currentColor"
    />
    {/* 凌厉三峰几何皇冠主体 */}
    <path
      d="M1.85 6.35L5.05 9.1L8 6.55L10.95 9.1L14.15 6.35L12.9 12.05H3.1L1.85 6.35Z"
      fill="currentColor"
    />
    {/* 冠冕底座切面金条 */}
    <rect x="3.1" y="13.1" width="9.8" height="1.55" rx="0.75" fill="currentColor" fillOpacity="0.92" />
  </svg>
);

export interface StudioTierBadgeProps {
  tier: string;
  label: string;
  style: TierBadgeVisualStyle;
  size?: 'xs' | 'sm' | 'md';
  title?: string;
  className?: string;
}

/**
 * 统一订阅层级徽章：
 * - ULTRA 采用「黑曜鎏金实心铭牌 + 定制皇家星冕图标 + 悬停斜切流光」顶配视觉；
 * - PRO / ENTERPRISE / FREE 保持克制的浅底深字标签，形成清晰的视觉主次层级。
 */
export const StudioTierBadge: React.FC<StudioTierBadgeProps> = ({
  tier,
  label,
  style,
  size = 'sm',
  title,
  className = '',
}) => {
  const isUltra = tier === 'ULTRA' || style.isUltra === true;

  const sizeClass =
    size === 'xs'
      ? isUltra
        ? 'h-[18px] gap-1 rounded-[5px] px-1.5 text-[9.5px]'
        : 'h-4 rounded px-1 text-[9px]'
      : size === 'md'
        ? isUltra
          ? 'h-[22px] gap-1 rounded-[6px] px-2 text-[11px]'
          : 'h-5 rounded px-1.5 text-[11px]'
        : isUltra
          ? 'h-[19px] gap-1 rounded-[5px] px-[7px] text-[10.5px]'
          : 'h-[18px] rounded px-1.5 text-[10px]';

  const iconSize = size === 'xs' ? 10 : size === 'md' ? 12 : 11;

  return (
    <span
      title={title}
      data-tier={tier}
      className={`group/tier relative inline-flex shrink-0 items-center overflow-hidden border leading-none whitespace-nowrap select-none ${
        isUltra
          ? 'font-extrabold uppercase tracking-[0.055em]'
          : 'font-bold tracking-wide'
      } ${sizeClass} ${className}`}
      style={{
        backgroundColor: style.bg,
        backgroundImage: style.bgImage,
        color: style.text,
        borderColor: style.border,
        boxShadow: style.shadow,
      }}
    >
      {isUltra ? (
        <>
          {/* 仅在卡片或徽章悬停时优雅掠过一次的 45° 香槟金镜面高光，静态零开销 */}
          <span
            aria-hidden="true"
            className="pointer-events-none absolute inset-y-0 -left-full w-[140%] -skew-x-24 bg-gradient-to-r from-transparent via-[#FFFBEB]/28 to-transparent transition-transform duration-700 ease-out group-hover/card:translate-x-[175%] group-hover/tier:translate-x-[175%] motion-reduce:hidden"
          />
          <UltraCrownIcon size={iconSize} className="relative z-10 -mt-[0.5px]" />
          <span className="relative z-10">{label}</span>
        </>
      ) : (
        label
      )}
    </span>
  );
};

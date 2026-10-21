import React, { useEffect, useRef, useState } from 'react';
import { Loader2 } from 'lucide-react';

/**
 * 环形配额仪表盘（1:1 对齐 CMP `animation/StudioCircularGauge.kt`）
 *
 * - SVG 双环：底层轨道 + 前景进度弧；
 * - 从 12 点方向顺时针绘制；
 * - 百分比变化时以 400ms 缓动平滑过渡（对齐 CMP Spring 弹性动画）；
 * - 尊重 `prefers-reduced-motion`。
 */
export interface StudioCircularGaugeProps {
  /** 0~100 */
  percentage: number;
  /** 前景弧颜色（CSS 颜色值） */
  barColor: string;
  /** 直径（px），默认 26（对齐 StudioDesignTokens.Sizes 与 CMP 卡片用量） */
  size?: number;
  /** 线宽（px），默认 4.5 */
  strokeWidth?: number;
  /** 轨道颜色，默认取 surface-container-highest */
  trackColor?: string;
  className?: string;
}

export const StudioCircularGauge: React.FC<StudioCircularGaugeProps> = ({
  percentage,
  barColor,
  size = 26,
  strokeWidth = 4.5,
  trackColor = 'var(--md-sys-color-surface-container-highest, #E2E8F0)',
  className,
}) => {
  const clamped = Math.min(Math.max(percentage, 0), 100);
  const radius = (size - strokeWidth) / 2;
  const circumference = 2 * Math.PI * radius;
  const [offset, setOffset] = useState(circumference * (1 - clamped / 100));
  const rafRef = useRef<number | null>(null);

  useEffect(() => {
    const target = circumference * (1 - clamped / 100);
    if (
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    ) {
      setOffset(target);
      return;
    }
    const start = performance.now();
    const from = offset;
    const duration = 400;
    const step = (now: number) => {
      const t = Math.min((now - start) / duration, 1);
      // easeOutCubic
      const eased = 1 - Math.pow(1 - t, 3);
      setOffset(from + (target - from) * eased);
      if (t < 1) rafRef.current = requestAnimationFrame(step);
    };
    rafRef.current = requestAnimationFrame(step);
    return () => {
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [clamped, circumference]);

  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${size} ${size}`}
      className={className}
      style={{ flexShrink: 0 }}
      aria-hidden="true"
    >
      <circle
        cx={size / 2}
        cy={size / 2}
        r={radius}
        fill="none"
        stroke={trackColor}
        strokeWidth={strokeWidth}
      />
      <circle
        cx={size / 2}
        cy={size / 2}
        r={radius}
        fill="none"
        stroke={barColor}
        strokeWidth={strokeWidth}
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={offset}
        transform={`rotate(-90 ${size / 2} ${size / 2})`}
        style={{ transition: 'stroke 200ms ease-out' }}
      />
    </svg>
  );
};

/** 账号首字母圆形头像（1:1 对齐 CMP `AccountPoolRelayDialogComponents.kt::AccountAvatar`） */
export const AccountAvatar: React.FC<{
  letter: string;
  size?: number;
  className?: string;
}> = ({ letter, size = 26, className }) => (
  <div
    className={`flex shrink-0 items-center justify-center rounded-full ${className ?? ''}`}
    style={{
      width: size,
      height: size,
      backgroundColor:
        'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 16%, transparent)',
      color: 'var(--md-sys-color-primary, #0284C7)',
      fontSize: Math.max(10, Math.round(size * 0.46)),
      fontWeight: 700,
    }}
  >
    {(letter || '?').slice(0, 1).toUpperCase()}
  </div>
);

/** 旋转加载指示器（1:1 对齐 CMP `studioRotating` 规范动效） */
export const StudioSpinner: React.FC<{ size?: number; className?: string; color?: string }> = ({
  size = 14,
  className,
  color,
}) => (
  <Loader2
    size={size}
    className={`animate-spin ${className ?? ''}`}
    style={color ? { color } : undefined}
  />
);

/**
 * 平滑记忆数字动画（1:1 对齐 CMP `rememberAnimatedQuotaPercentage`）
 */
export function useAnimatedQuotaPercentage(target: number, duration: number = 400): number {
  const [val, setVal] = useState(target);
  const fromRef = useRef(target);
  const rafRef = useRef<number | null>(null);

  useEffect(() => {
    if (fromRef.current === target) return;
    const start = performance.now();
    const from = fromRef.current;
    const diff = target - from;

    const step = (now: number) => {
      const t = Math.min((now - start) / duration, 1);
      const eased = 1 - Math.pow(1 - t, 3);
      setVal(Math.round(from + diff * eased));
      if (t < 1) {
        rafRef.current = requestAnimationFrame(step);
      } else {
        fromRef.current = target;
      }
    };

    rafRef.current = requestAnimationFrame(step);
    return () => {
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
    };
  }, [target, duration]);

  return val;
}

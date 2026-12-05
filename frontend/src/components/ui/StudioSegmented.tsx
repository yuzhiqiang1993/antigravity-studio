import React, { useCallback, useLayoutEffect, useMemo, useRef } from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { webMotion } from '../../utils/webMotion';
import { MOTION } from '../motion/motionPrimitives';
import { prefersReducedMotion, useReducedMotion } from '../../hooks/useReducedMotion';

export interface StudioSegmentedOption<T extends string | number | boolean = string> {
  value: T;
  label: React.ReactNode;
  icon?: React.ReactNode;
  trailingIcon?: React.ReactNode;
  count?: number;
  badge?: React.ReactNode;
  /** 激活时的特定强调色（例如 Claude: #C2410C、Tier 层级色） */
  activeColor?: string;
  disabled?: boolean;
  title?: string;
}

export interface StudioSegmentedProps<T extends string | number | boolean = string> {
  options: StudioSegmentedOption<T>[];
  value?: T | null;
  onChange?: (value: T) => void;
  size?: 'xs' | 'sm' | 'md';
  variant?: 'track' | 'ghost';
  height?: number;
  equalWidth?: boolean;
  className?: string;
  style?: React.CSSProperties;
  'data-app-region'?: string;
  role?: string;
  'aria-label'?: string;
}

/**
 * 全局统一圆角矩形滑动指示器分段控件 (StudioSegmented)
 *
 * 视觉与动效规范 (Visual & Motion Contract):
 * 1. 外层容器：rounded-xl (12px), p-1 / p-0.5, 微透表面底色 (color-mix 85%), 1px outline-variant 边框。
 * 2. 滑动指示卡片 (滑块)：浮动白卡 rounded-lg (8px), 细微 outline-variant 边框与微阴影，
 *    通过 GSAP MOTION.structural (0.32s power3.out) 平滑过渡位置 (x, y) 与尺寸 (width, height)。
 * 3. 几何自适应：ResizeObserver 监听外层与子按钮尺寸变化，在窗口缩放与重排时 0ms 瞬间归位，彻底消除抖动。
 * 4. 激活态与未激活态：选中项字体加粗 (font-semibold)，默认 primary 蓝或单项 activeColor；
 *    未选中项 secondary 灰字，hover 提升至 on-surface。
 * 5. 计数与角标：数字徽标保留 rounded-full 胶囊药丸几何，文字角标采用 rounded-sm 微标牌。
 */
export function StudioSegmented<T extends string | number | boolean = string>({
  options,
  value,
  onChange,
  size = 'md',
  variant = 'track',
  height,
  equalWidth = false,
  className,
  style,
  'data-app-region': dataAppRegion = 'no-drag',
  role = 'tablist',
  'aria-label': ariaLabel,
}: StudioSegmentedProps<T>) {
  const { containerRef, pillRef, buttonRef } = useSegmentPill(options, value);

  const sizeTrackClasses = variant === 'ghost'
    ? {
        xs: 'h-6.5 p-0.5 gap-0.5 rounded-lg text-[11px]',
        sm: 'h-7 p-0.5 gap-0.5 rounded-lg text-xs',
        md: 'h-8 p-0.5 gap-1 rounded-lg text-xs',
      }[size]
    : {
        xs: 'h-7 p-0.5 rounded-xl text-[11px]',
        sm: 'h-8 p-1 rounded-xl text-xs',
        md: 'h-9 p-1 rounded-xl text-xs',
      }[size];

  const itemSizeClasses = {
    xs: 'px-2 py-0.5 gap-1 h-full text-[11px]',
    sm: 'px-2.5 py-1 gap-1.5 h-full text-xs',
    md: 'px-3 py-1 gap-2 h-full text-xs',
  }[size];

  const activeOption = options.find(
    (opt) => value !== null && value !== undefined && opt.value === value
  );
  const activeColorVar = activeOption?.activeColor || 'var(--md-sys-color-primary, #0284C7)';

  return (
    <div
      ref={containerRef}
      role={role}
      aria-label={ariaLabel}
      data-app-region={dataAppRegion}
      style={{
        ['--segmented-active-color' as string]: activeColorVar,
        ...(height ? { height: `${height}px` } : {}),
        ...style,
      }}
      className={twMerge(
        clsx(
          variant === 'ghost'
            ? 'relative items-center select-none transition-colors overflow-hidden'
            : 'studio-segmented-track relative items-center border select-none transition-colors overflow-hidden',
          equalWidth ? 'flex w-full' : 'inline-flex',
          sizeTrackClasses,
          className
        )
      )}
    >
      {/* 浮动白卡滑动指示器 */}
      <span
        ref={pillRef}
        aria-hidden="true"
        className="studio-segmented-pill opacity-0 pointer-events-none absolute left-0 top-0 rounded-lg z-0"
      />

      {options.map(opt => (
        <SegmentOption key={String(opt.value)} opt={opt} isSelected={opt.value === value}
          elementRef={buttonRef(String(opt.value))} onChange={onChange} equalWidth={equalWidth}
          itemSizeClasses={itemSizeClasses} size={size} />
      ))}
    </div>
  );
}

function useSegmentPill<T extends string | number | boolean>(options: StudioSegmentedOption<T>[], value?: T | null) {
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const pillRef = useRef<HTMLSpanElement | null>(null);
  const buttonsRef = useRef<Map<string, HTMLButtonElement>>(new Map());
  const sizesRef = useRef<Map<HTMLElement, { w: number; h: number }>>(new Map());


  const buttonRef = useMemo(() => {
    const cache = new Map<string, (element: HTMLButtonElement | null) => void>();
    return (key: string) => {
      const cached = cache.get(key);
      if (cached) return cached;
      const callback = (element: HTMLButtonElement | null) => {
        if (element) buttonsRef.current.set(key, element);
        else buttonsRef.current.delete(key);
      };
      cache.set(key, callback);
      return callback;
    };
  }, []);

  const optionsLayoutKey = useMemo(
    () =>
      options
        .map((opt) => {
          const labelText =
            typeof opt.label === 'string' || typeof opt.label === 'number' ? String(opt.label) : '';
          const badgeText =
            typeof opt.badge === 'string' || typeof opt.badge === 'number' ? String(opt.badge) : '';
          return `${String(opt.value)}:${labelText}:${opt.count ?? ''}:${badgeText}:${opt.disabled ? 1 : 0}`;
        })
        .join('|'),
    [options]
  );

  const recordCurrentSizes = useCallback(() => {
    const container = containerRef.current;
    const sizes = sizesRef.current;
    sizes.clear();
    if (container) {
      sizes.set(container, { w: container.offsetWidth, h: container.offsetHeight });
    }
    for (const btn of buttonsRef.current.values()) {
      if (btn) {
        sizes.set(btn, { w: btn.offsetWidth, h: btn.offsetHeight });
      }
    }
  }, []);
  const syncPill = usePillMotion(containerRef, pillRef, buttonsRef, value);

  const syncPillRef = useRef(syncPill);
  syncPillRef.current = syncPill;

  useLayoutEffect(() => {
    syncPill(true);
    recordCurrentSizes();
    const pill = pillRef.current;
    return () => { if (pill) webMotion.killTweensOf(pill); };
  }, [syncPill, optionsLayoutKey, recordCurrentSizes]);

  useLayoutEffect(() => {
    if (reducedMotion) syncPillRef.current(false);
  }, [reducedMotion]);

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container || typeof ResizeObserver === 'undefined') return;

    recordCurrentSizes();

    const observer = new ResizeObserver(() => {
      const sizes = sizesRef.current;
      let changed = false;
      for (const [el, prev] of sizes.entries()) {
        if (el.offsetWidth !== prev.w || el.offsetHeight !== prev.h) {
          sizes.set(el, { w: el.offsetWidth, h: el.offsetHeight });
          changed = true;
        }
      }
      if (changed) {
        const pill = pillRef.current;
        syncPillRef.current(Boolean(pill && webMotion.isTweening(pill)));
      }
    });

    observer.observe(container);
    for (const btn of buttonsRef.current.values()) {
      if (btn) {
        observer.observe(btn);
      }
    }

    return () => observer.disconnect();
  }, [optionsLayoutKey, recordCurrentSizes]);

  useLayoutEffect(() => {
    if (
      typeof document !== 'undefined' &&
      document.fonts &&
      document.fonts.status !== 'loaded' &&
      document.fonts.ready
    ) {
      let active = true;
      document.fonts.ready.then(() => {
        const pill = pillRef.current;
        if (active && (!pill || !webMotion.isTweening(pill))) {
          syncPillRef.current(false);
          recordCurrentSizes();
        }
      });
      return () => {
        active = false;
      };
    }
  }, [recordCurrentSizes]);
  return { containerRef, pillRef, buttonRef };
}


function usePillMotion(
  containerRef: React.RefObject<HTMLDivElement | null>, pillRef: React.RefObject<HTMLSpanElement | null>,
  buttonsRef: React.RefObject<Map<string, HTMLButtonElement>>, value?: string | number | boolean | null,
) {
  const hasEverPositioned = useRef(false);
  const syncPill = useCallback(
    (animate: boolean) => {
      const container = containerRef.current;
      const pill = pillRef.current;
      if (!container || !pill) return;
      webMotion.killTweensOf(pill);
      const shouldAnimate = animate && !prefersReducedMotion();

      if (value === null || value === undefined) {
        if (shouldAnimate) webMotion.to(pill, { autoAlpha: 0, duration: 0.15, overwrite: 'auto' });
        else webMotion.set(pill, { autoAlpha: 0 });
        return;
      }

      const activeKey = String(value);
      const target = buttonsRef.current.get(activeKey);
      if (!target) {
        if (shouldAnimate) webMotion.to(pill, { autoAlpha: 0, duration: 0.15, overwrite: 'auto' });
        else webMotion.set(pill, { autoAlpha: 0 });
        return;
      }

      const width = target.offsetWidth;
      const height = target.offsetHeight;

      if (width === 0 || height === 0) {
        return;
      }

      // 按钮与指示器共用 relative 容器；offset 布局坐标不受祖先入场 scale 影响。
      const vars = {
        x: target.offsetLeft,
        y: target.offsetTop,
        width,
        height,
        autoAlpha: 1,
      };

      const isHidden = webMotion.getProperty(pill, 'autoAlpha') === 0;

      if (!hasEverPositioned.current || isHidden || !shouldAnimate) {
        webMotion.set(pill, vars);
        hasEverPositioned.current = true;
        return;
      }

      webMotion.to(pill, {
        ...vars,
        duration: MOTION.structural.duration,
        ease: MOTION.structural.ease,
        overwrite: 'auto',
      });
    },
    [value]
  );
  return syncPill;
}


function SegmentOption<T extends string | number | boolean>({ opt, isSelected, elementRef, onChange, equalWidth, itemSizeClasses, size }: {
  opt: StudioSegmentedOption<T>; isSelected: boolean; elementRef: React.Ref<HTMLButtonElement>;
  onChange?: (value: T) => void; equalWidth: boolean; itemSizeClasses: string; size: StudioSegmentedProps<T>['size'];
}) {
  const effectiveActiveColor = opt.activeColor || 'var(--studio-text-accent, #075985)';

  return (
    <button
      ref={elementRef}
      type="button"
      role="tab"
      aria-selected={isSelected}
      title={opt.title}
      disabled={opt.disabled}
      onClick={() => {
        if (!opt.disabled && onChange) {
          onChange(opt.value);
        }
      }}
      style={{
        color: isSelected ? effectiveActiveColor : undefined,
      }}
      className={clsx(
        'relative z-10 flex items-center justify-center rounded-lg cursor-pointer outline-none transition-colors duration-150',
        equalWidth && 'flex-1',
        itemSizeClasses,
        opt.disabled && 'opacity-40 cursor-not-allowed',
        isSelected
          ? 'font-semibold'
          : 'font-medium text-[var(--studio-text-secondary,#334155)] hover:text-[var(--md-sys-color-on-surface,#0F172A)]'
      )}
    >
      {opt.icon && <span className="shrink-0 flex items-center">{opt.icon}</span>}
      <span className="truncate leading-none">{opt.label}</span>
      {opt.trailingIcon && (
        <span className="shrink-0 flex items-center">{opt.trailingIcon}</span>
      )}

      {opt.count !== undefined && (
        <span
          className={clsx(
            'ml-1 font-mono rounded-full font-semibold leading-none shrink-0 transition-colors',
            size === 'xs' ? 'px-1 py-0.5 text-[9px]' : 'px-1.5 py-0.5 text-[10px]'
          )}
          style={{
            backgroundColor: isSelected
              ? `color-mix(in srgb, ${effectiveActiveColor} 14%, transparent)`
              : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 75%, transparent)',
            color: isSelected ? effectiveActiveColor : 'var(--studio-text-muted, #4B5B70)',
          }}
        >
          {opt.count}
        </span>
      )}

      {opt.badge !== undefined && opt.badge !== null && (
        typeof opt.badge === 'string' || typeof opt.badge === 'number' ? (
          <span
            className="ml-1 rounded-sm px-1 py-px text-[10px] font-bold leading-none shrink-0 transition-colors"
            style={{
              backgroundColor: isSelected
                ? `color-mix(in srgb, ${effectiveActiveColor} 14%, transparent)`
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 75%, transparent)',
              color: isSelected
                ? effectiveActiveColor
                : 'var(--studio-text-secondary, #475569)',
            }}
          >
            {opt.badge}
          </span>
        ) : (
          <span className="ml-1 shrink-0">{opt.badge}</span>
        )
      )}
    </button>
  );
}

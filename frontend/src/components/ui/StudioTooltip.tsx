import React, { useState, useRef, useCallback, useEffect, useLayoutEffect } from 'react';
import { createPortal } from 'react-dom';
import { dialogRoot } from '../lib/dialogRoot';
import { webMotion, type MotionHandle } from '../../utils/webMotion';
import { prefersReducedMotion, useReducedMotion } from '../../hooks/useReducedMotion';

export type TooltipPosition = 'above' | 'below' | 'left' | 'right';

interface StudioTooltipProps {
  /** 提示文案。为空/空串时不渲染浮层 */
  text?: string | null;
  children: React.ReactNode;
  /** 是否启用 */
  enabled?: boolean;
  /** 定位方向，默认 above */
  position?: TooltipPosition;
  /** 最大宽度，默认 380px */
  maxWidth?: number;
  /** 悬停延迟（ms），默认 240（桌面端舒适防误触） */
  delay?: number;
  className?: string;
}

/**
 * 计算浮层入场与出场的方向性微位移与变换原点
 */
function getPlacementMotionConfig(placement: TooltipPosition): {
  fromX: number;
  fromY: number;
  transformOrigin: string;
} {
  switch (placement) {
    case 'above':
      return { fromX: 0, fromY: 5, transformOrigin: '50% 100%' };
    case 'below':
      return { fromX: 0, fromY: -5, transformOrigin: '50% 0%' };
    case 'left':
      return { fromX: 5, fromY: 0, transformOrigin: '100% 50%' };
    case 'right':
      return { fromX: -5, fromY: 0, transformOrigin: '0% 50%' };
  }
}

/**
 * 统一桌面端 Tooltip 浮层
 *
 * 核心升级：
 * 1. 采用原生 Web Animations API，入场 `power2.out` 自然升浮，出场 `power1.in` 丝滑消散；
 * 2. 彻底解决“鼠标移出后未及时消失”：
 *    - 增加全局 PointerMove 视口边界追踪，即使按钮因点击进入 disabled 状态导致浏览器丢失 onMouseLeave，也能毫秒级感知移出并平滑退场；
 *    - 增加点击立即淡出机制，点击按钮动作时不遮挡操作反馈；
 *    - 页面滚动或窗口失焦时即刻退场；
 * 3. 完美适配无障碍与减弱动态设置。
 */
export const StudioTooltip: React.FC<StudioTooltipProps> = ({
  text,
  children,
  enabled = true,
  position = 'above',
  maxWidth = 380,
  delay = 240,
  className,
}) => {
  const active = enabled && Boolean(text && String(text).trim());
  const { anchorRef, tooltipRef, coords, mounted, handleEnter, handleLeave, handleClick } =
    useTooltipTrigger(position, delay, active);
  const portal = active && mounted && coords ? dialogRoot() : null;
  const isFullWidth = Boolean(className && className.trim().split(/\s+/).includes('w-full'));

  return (
    <>
      <span
        ref={anchorRef}
        className={className}
        style={{
          display: isFullWidth ? 'flex' : 'inline-flex',
          minWidth: 0,
          width: isFullWidth ? '100%' : undefined,
        }}
        onPointerEnter={handleEnter}
        onPointerLeave={handleLeave}
        onClick={handleClick}
        onFocus={handleEnter}
        onBlur={handleLeave}
      >
        {children}
      </span>

      {portal && coords &&
        createPortal(
          <div
            ref={tooltipRef}
            className="pointer-events-none fixed z-[9997] rounded-lg border px-2.5 py-1.5 text-[12px] font-medium leading-relaxed shadow-md whitespace-pre-line"
            style={{
              top: coords.top,
              left: coords.left,
              maxWidth,
              backgroundColor: 'var(--md-sys-color-inverse-surface)',
              color: 'var(--md-sys-color-inverse-on-surface)',
              borderColor: 'rgba(248, 250, 252, 0.14)',
              willChange: 'transform, opacity',
            }}
            role="tooltip"
          >
            {text}
          </div>,
          portal,
        )}
    </>
  );
};

function useTooltipTrigger(position: TooltipPosition, delay: number, enabled: boolean) {
  const [mounted, setMounted] = useState(false);
  const reducedMotion = useReducedMotion(mounted);
  const { coords, anchorRef, tooltipRef, computePosition, resetPosition } = useTooltipPosition(position, mounted);
  const timerRef = useRef<number | null>(null);

  const clearTimer = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  const dismiss = useCallback(() => { setMounted(false); resetPosition(); }, [resetPosition]);
  const { playEntranceAnimation, playExitAnimation } = useTooltipMotion(
    tooltipRef, coords?.placement ?? position, mounted, reducedMotion, dismiss, coords,
  );

  const handleEnter = useCallback(() => {
    if (!enabled) return;
    clearTimer();

    // 如果已经在退场动画中，立即复活并反转淡回
    if (mounted && tooltipRef.current) {
      playEntranceAnimation();
      return;
    }

    timerRef.current = window.setTimeout(() => {
      computePosition();
      setMounted(true);
    }, delay);
  }, [enabled, delay, clearTimer, mounted, computePosition, playEntranceAnimation, tooltipRef]);

  const handleLeave = useCallback(() => {
    clearTimer();
    playExitAnimation(false);
  }, [clearTimer, playExitAnimation]);

  const handleClick = useCallback(() => {
    // 桌面端规范：点击动作触发后立即自然消失提示，避免遮挡操作后的视觉变化
    clearTimer();
    playExitAnimation(true);
  }, [clearTimer, playExitAnimation]);

  useTooltipDismissListeners(mounted, anchorRef, playExitAnimation);

  useEffect(() => clearTimer, [clearTimer]);

  return { anchorRef, tooltipRef, coords, mounted, handleEnter, handleLeave, handleClick };
}

function useTooltipPosition(position: TooltipPosition, mounted: boolean) {
  const [coords, setCoords] = useState<{
    top: number;
    left: number;
    placement: TooltipPosition;
  } | null>(null);

  const anchorRef = useRef<HTMLSpanElement | null>(null);
  const tooltipRef = useRef<HTMLDivElement | null>(null);
  const computePosition = useCallback(() => {
    const anchor = anchorRef.current;
    if (!anchor) return;
    const rect = anchor.getBoundingClientRect();
    const tipEl = tooltipRef.current;
    const tipW = tipEl?.offsetWidth ?? 200;
    const tipH = tipEl?.offsetHeight ?? 34;
    const GAP = 8;
    const EDGE = 8;

    let placement = position;
    let top = 0;
    let left = 0;

    const fits = {
      above: rect.top - tipH - GAP >= EDGE,
      below: rect.bottom + tipH + GAP <= window.innerHeight - EDGE,
      left: rect.left - tipW - GAP >= EDGE,
      right: rect.right + tipW + GAP <= window.innerWidth - EDGE,
    };

    // 视口边界自动避让：首选方向放不下时按 上→下→右→左 顺序回退
    if (!fits[placement]) {
      const order: TooltipPosition[] = ['above', 'below', 'right', 'left'];
      placement = order.find((p) => fits[p]) ?? placement;
    }

    switch (placement) {
      case 'above':
        top = rect.top - tipH - GAP;
        left = rect.left + rect.width / 2 - tipW / 2;
        break;
      case 'below':
        top = rect.bottom + GAP;
        left = rect.left + rect.width / 2 - tipW / 2;
        break;
      case 'left':
        top = rect.top + rect.height / 2 - tipH / 2;
        left = rect.left - tipW - GAP;
        break;
      case 'right':
        top = rect.top + rect.height / 2 - tipH / 2;
        left = rect.right + GAP;
        break;
    }

    left = Math.max(EDGE, Math.min(left, window.innerWidth - tipW - EDGE));
    top = Math.max(EDGE, Math.min(top, window.innerHeight - tipH - EDGE));

    setCoords({ top, left, placement });
  }, [position]);
  // 浮层挂载后精准重测一次，修正文字折行或渲染尺寸导致的位置偏移
  useEffect(() => {
    if (mounted && coords && tooltipRef.current) {
      const id = requestAnimationFrame(() => computePosition());
      return () => cancelAnimationFrame(id);
    }
  }, [mounted, computePosition]);
  const resetPosition = useCallback(() => setCoords(null), []);
  return { coords, anchorRef, tooltipRef, computePosition, resetPosition };
}

function animateTooltipIn(element: HTMLDivElement, placement: TooltipPosition) {
  const motion = getPlacementMotionConfig(placement);
  return webMotion.fromTo(
    element,
    {
      autoAlpha: 0, scale: 0.92, x: motion.fromX, y: motion.fromY,
      transformOrigin: motion.transformOrigin,
    },
    { autoAlpha: 1, scale: 1, x: 0, y: 0, duration: 0.18, ease: 'power2.out', overwrite: 'auto' },
  );
}

function useTooltipMotion(tooltipRef: React.RefObject<HTMLDivElement | null>, placement: TooltipPosition,
  mounted: boolean, reducedMotion: boolean, dismiss: () => void, coords: { top: number; left: number } | null) {
  const activeTweenRef = useRef<MotionHandle | null>(null);
  const isLeavingRef = useRef(false);
  // 自然顺滑入场动画
  const playEntranceAnimation = useCallback(() => {
    const tipEl = tooltipRef.current;
    if (!tipEl) return;

    isLeavingRef.current = false;
    activeTweenRef.current?.kill();

    if (prefersReducedMotion()) {
      webMotion.set(tipEl, { autoAlpha: 1, scale: 1, x: 0, y: 0 });
      return;
    }
    activeTweenRef.current = animateTooltipIn(tipEl, placement);
  }, [placement, tooltipRef]);

  // 快速退场动画
  const playExitAnimation = useCallback(
    (immediate = false) => {
      const tipEl = tooltipRef.current;
      if (!tipEl || !mounted || isLeavingRef.current) {
        if (!tipEl) {
          dismiss();
        }
        return;
      }

      isLeavingRef.current = true;
      activeTweenRef.current?.kill();

      const motion = getPlacementMotionConfig(placement);

      if (immediate || prefersReducedMotion()) {
        webMotion.set(tipEl, { autoAlpha: 0 });
        dismiss();
        isLeavingRef.current = false;
        return;
      }

      activeTweenRef.current = webMotion.to(tipEl, {
        autoAlpha: 0,
        scale: 0.94,
        x: motion.fromX * 0.5,
        y: motion.fromY * 0.5,
        duration: 0.12,
        ease: 'power1.in',
        overwrite: 'auto',
        onComplete: () => {
          dismiss();
          isLeavingRef.current = false;
        },
      });
    },
    [mounted, placement, dismiss, tooltipRef]
  );
  // 偏好切换只完成当前过渡，不重新触发入场或恢复已取消的退场。
  useLayoutEffect(() => {
    if (!reducedMotion) return;
    activeTweenRef.current?.kill();
    activeTweenRef.current = null;
    const tipEl = tooltipRef.current;
    if (isLeavingRef.current) {
      if (tipEl) webMotion.set(tipEl, { autoAlpha: 0 });
      dismiss();
      isLeavingRef.current = false;
    } else if (tipEl) {
      webMotion.set(tipEl, { autoAlpha: 1, scale: 1, x: 0, y: 0 });
    }
  }, [reducedMotion]);

  // 当 Portal 节点挂载或坐标就绪时，执行入场补间
  useEffect(() => {
    if (mounted && coords && tooltipRef.current && !isLeavingRef.current) {
      playEntranceAnimation();
    }
  }, [mounted, coords, playEntranceAnimation]);
  useEffect(() => () => { activeTweenRef.current?.kill(); }, []);
  return { playEntranceAnimation, playExitAnimation };
}

function useTooltipDismissListeners(mounted: boolean, anchorRef: React.RefObject<HTMLSpanElement | null>,
  playExitAnimation: (immediate?: boolean) => void) {
  // 【核心防御】：监听全局 pointermove
  // 彻底解决“鼠标移出后未及时消失”：
  // 当按钮点击后进入 disabled（例如刷新配额）时，浏览器原生事件流会切断子节点的 onMouseLeave。
  // 通过全局视口边界检测，一旦光标离开目标元素包围盒，立即平滑退场！
  useEffect(() => {
    if (!mounted) return;

    const handleGlobalPointerMove = (e: PointerEvent) => {
      const anchor = anchorRef.current;
      if (!anchor) return;
      const rect = anchor.getBoundingClientRect();
      const PAD = 2; // 2px 微弱容差防止移动抖动
      const inside =
        e.clientX >= rect.left - PAD &&
        e.clientX <= rect.right + PAD &&
        e.clientY >= rect.top - PAD &&
        e.clientY <= rect.bottom + PAD;

      if (!inside) {
        playExitAnimation(false);
      }
    };

    window.addEventListener('pointermove', handleGlobalPointerMove, { passive: true });
    return () => {
      window.removeEventListener('pointermove', handleGlobalPointerMove);
    };
  }, [mounted, playExitAnimation]);

  // 滚动与失焦时立即收起浮层
  useEffect(() => {
    if (!mounted) return;
    const handleScrollOrBlur = () => {
      playExitAnimation(true);
    };
    window.addEventListener('scroll', handleScrollOrBlur, { capture: true, passive: true });
    window.addEventListener('blur', handleScrollOrBlur);
    return () => {
      window.removeEventListener('scroll', handleScrollOrBlur, { capture: true });
      window.removeEventListener('blur', handleScrollOrBlur);
    };
  }, [mounted, playExitAnimation]);
}

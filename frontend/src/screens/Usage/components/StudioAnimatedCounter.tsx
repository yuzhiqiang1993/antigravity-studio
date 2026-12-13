import React, { useEffect, useRef, useState } from 'react';
import { useReducedMotion } from '../../../hooks/useReducedMotion';

type FrameTick = (now: number) => boolean;

const activeTicks = new Set<FrameTick>();
let sharedRafId: number | null = null;

function flushSharedFrame(now: number) {
  sharedRafId = null;
  for (const tick of [...activeTicks]) {
    if (!tick(now)) activeTicks.delete(tick);
  }
  if (activeTicks.size > 0 && typeof requestAnimationFrame === 'function') {
    sharedRafId = requestAnimationFrame(flushSharedFrame);
  }
}

function subscribeFrame(tick: FrameTick): () => void {
  activeTicks.add(tick);
  if (sharedRafId === null && typeof requestAnimationFrame === 'function') {
    sharedRafId = requestAnimationFrame(flushSharedFrame);
  }
  return () => {
    activeTicks.delete(tick);
    if (activeTicks.size === 0 && sharedRafId !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(sharedRafId);
      sharedRafId = null;
    }
  };
}

/**
 * 统一数字过渡组件（共享单 RAF 调度器，支持整数与高精度金额/百分比小数）。
 *
 * 多个计数器同屏变化时合并在同一帧提交，避免多 RAF 掉帧；
 * 遵循减少动态偏好（reduced motion）时直接落位。
 */
export interface StudioAnimatedCounterProps {
  value: number;
  format: (v: number) => string;
  round?: boolean;
  duration?: number;
  className?: string;
}

export const StudioAnimatedCounter: React.FC<StudioAnimatedCounterProps> = ({
  value,
  format,
  round = true,
  duration = 420,
  className,
}) => {
  const reducedMotion = useReducedMotion();
  const target = Number.isFinite(value) ? Math.max(0, value) : 0;
  const [display, setDisplay] = useState(target);
  const displayRef = useRef(target);

  useEffect(() => {
    if (reducedMotion || typeof requestAnimationFrame !== 'function') {
      displayRef.current = target;
      setDisplay(target);
      return;
    }

    const from = displayRef.current;
    if (Math.abs(target - from) < 1e-9) {
      if (displayRef.current !== target) {
        displayRef.current = target;
        setDisplay(target);
      }
      return;
    }

    const start = performance.now();
    const safeDuration = Math.max(120, duration);

    return subscribeFrame((now) => {
      const progress = Math.min(1, (now - start) / safeDuration);
      // ease-out cubic：起步明快，收尾柔和，避免拖尾
      const eased = 1 - Math.pow(1 - progress, 3);
      if (progress >= 1) {
        displayRef.current = target;
        setDisplay(target);
        return false;
      }
      const next = from + (target - from) * eased;
      displayRef.current = next;
      setDisplay(next);
      return true;
    });
  }, [target, reducedMotion, duration]);

  const shown = reducedMotion ? target : display;
  return <span className={className}>{format(round ? Math.round(shown) : shown)}</span>;
};

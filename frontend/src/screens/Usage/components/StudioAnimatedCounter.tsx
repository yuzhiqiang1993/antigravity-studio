import React, { useEffect, useRef, useState } from 'react';
import { useDisplayClocks } from '../../../hooks/useDisplayClocks';
import { useReducedMotion } from '../../../hooks/useReducedMotion';

/**
 * 统一数字过渡组件（共享单 RAF 调度器，支持整数与高精度金额/百分比小数）。
 *
 * 多个计数器同屏变化时合并在同一帧提交，避免多 RAF 掉帧；
 * 遵循减少动态偏好（reduced motion）时直接落位。
 */
interface StudioAnimatedCounterProps {
  value: number;
  format: (v: number) => string;
  round?: boolean;
  duration?: number;
  className?: string;
  bare?: boolean;
}

export const StudioAnimatedCounter: React.FC<StudioAnimatedCounterProps> = ({
  value,
  format,
  round = true,
  duration = 420,
  className,
  bare = false,
}) => {
  const { counter: subscribeFrame } = useDisplayClocks();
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
  }, [target, reducedMotion, duration, subscribeFrame]);

  const shown = reducedMotion ? target : display;
  const text = format(round ? Math.round(shown) : shown);
  return bare ? <>{text}</> : <span className={className}>{text}</span>;
};

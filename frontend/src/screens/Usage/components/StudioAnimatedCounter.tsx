import React, { useEffect, useRef, useState } from 'react';

/**
 * 数字滚动动画文本。
 *
 * 1:1 对齐 Kotlin `StudioAnimatedCounterText`：数值变化时以弹簧曲线过渡，
 * 尊重系统的减少动态偏好（reduce motion）时直接落位。
 */

interface StudioAnimatedCounterProps {
  value: number;
  format: (v: number) => string;
  className?: string;
}

const REDUCE_MOTION_QUERY = '(prefers-reduced-motion: reduce)';

export const StudioAnimatedCounter: React.FC<StudioAnimatedCounterProps> = ({ value, format, className }) => {
  const target = Number.isFinite(value) ? Math.max(0, value) : 0;
  const [display, setDisplay] = useState(target);
  const rafRef = useRef<number | null>(null);

  useEffect(() => {
    // 尊重减少动态偏好：直接落位，不做补间
    if (typeof window !== 'undefined' && window.matchMedia?.(REDUCE_MOTION_QUERY)?.matches) {
      setDisplay(target);
      return;
    }

    const from = display;
    if (from === target) return;

    const duration = 520; // ms，与 CMP spring(StiffnessMediumLow) 的视觉时长对齐
    const start = performance.now();

    const tick = (now: number) => {
      const t = Math.min(1, (now - start) / duration);
      // ease-out cubic：先快后慢，贴近 Compose 弹簧的收敛观感
      const eased = 1 - Math.pow(1 - t, 3);
      setDisplay(from + (target - from) * eased);
      if (t < 1) {
        rafRef.current = requestAnimationFrame(tick);
      } else {
        setDisplay(target);
      }
    };

    rafRef.current = requestAnimationFrame(tick);
    return () => {
      if (rafRef.current != null) cancelAnimationFrame(rafRef.current);
    };
    // display 不应作为依赖，否则会形成循环
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target]);

  return <span className={className}>{format(Math.round(display))}</span>;
};

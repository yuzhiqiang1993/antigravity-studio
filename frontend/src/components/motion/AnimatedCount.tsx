import React, { useLayoutEffect, useRef } from 'react';
import { popElement } from './gsapMotion';

export interface AnimatedCountProps {
  value: number | string;
  className?: string;
  title?: string;
}

/**
 * 计数徽标：数值变化时做一次轻微弹跳。
 *
 * 纯展示组件，不改变排版；减弱动态效果时直接静态呈现。
 */
export const AnimatedCount: React.FC<AnimatedCountProps> = ({ value, className, title }) => {
  const ref = useRef<HTMLSpanElement | null>(null);
  const previousValue = useRef(value);

  useLayoutEffect(() => {
    if (previousValue.current === value) return;
    previousValue.current = value;
    popElement(ref.current);
  }, [value]);

  return (
    <span ref={ref} className={className} title={title}>
      {value}
    </span>
  );
};

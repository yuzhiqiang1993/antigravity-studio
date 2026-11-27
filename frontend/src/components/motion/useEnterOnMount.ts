import { useLayoutEffect, type RefObject } from 'react';
import { webMotion } from '../../utils/webMotion';
import { MOTION } from './motionPrimitives';
import { prefersReducedMotion, subscribeReducedMotion } from '../../hooks/useReducedMotion';

export interface EnterOnMountOptions {
  /** 入场起始位移（px），负数从上方落下，正数从下方升起。 */
  y?: number;
  delay?: number;
}

/**
 * 元素挂载时的入场补间（对应既有 css 的 fadeIn / cardEnter）。
 *
 * 用于条件渲染的横条类元素（批量操作栏、清理提示横幅），
 * 只是位移+透明度，收尾清掉内联样式，不干扰后续 hover 与布局。
 */
export function useEnterOnMount<T extends HTMLElement>(
  ref: RefObject<T | null>,
  options: EnterOnMountOptions = {}
): void {
  const { y = -8, delay = 0 } = options;

  useLayoutEffect(() => {
    const element = ref.current;
    if (!element || prefersReducedMotion()) return;

    const tween = webMotion.fromTo(
      element,
      { y, autoAlpha: 0 },
      {
        y: 0,
        autoAlpha: 1,
        duration: MOTION.entrance.duration,
        ease: MOTION.entrance.ease,
        delay,
        clearProps: 'transform,opacity,visibility',
      }
    );

    const finish = () => {
      tween.kill();
      webMotion.set(element, { clearProps: 'transform,opacity,visibility' });
    };
    const unsubscribe = subscribeReducedMotion(() => {
      if (prefersReducedMotion()) finish();
    });

    return () => {
      unsubscribe();
      finish();
    };
  }, [ref, y, delay]);
}

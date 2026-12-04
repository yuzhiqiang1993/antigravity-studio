import { useLayoutEffect, useRef, type RefObject } from 'react';
import { webMotion, type MotionHandle } from '../../utils/webMotion';
import { prefersReducedMotion, useReducedMotion } from '../../hooks/useReducedMotion';

export { prefersReducedMotion } from '../../hooks/useReducedMotion';

/**
 * 与 App 现有动效语言对齐的参数（见 index.css 的 navigationEnter / cardEnter / containerEnter）。
 *
 * 入场：240ms cubic-bezier(0.2, 0, 0, 1) → power2.out ≈ 0.26s
 * 结构：280ms cubic-bezier(0.4, 0, 0.2, 1) → power3.out ≈ 0.32s
 */
export const MOTION = {
  entrance: { duration: 0.26, ease: 'power2.out' },
  structural: { duration: 0.32, ease: 'power3.out' },
  pop: { duration: 0.36, ease: 'back.out(1.8)' },
} as const;

export const CLEARED_MOTION_PROPS = 'transform,opacity,visibility';

/** 结束补间并清掉内联 transform / opacity，避免残留样式影响后续布局。 */
export function releaseClearedMotion(tween: MotionHandle, target: Element): void {
  tween.kill();
  webMotion.set(target, { clearProps: CLEARED_MOTION_PROPS });
}

/**
 * 数字变化时的轻量弹跳。
 *
 * 只动 transform，收尾清掉内联样式，避免和 hover / 选中态这些 CSS 规则打架。
 */
export function popElement(element: Element | null | undefined, scale = 1.16): MotionHandle | undefined {
  if (!element) return;
  if (prefersReducedMotion()) return;
  return webMotion.fromTo(
    element,
    { scale },
    {
      scale: 1,
      duration: MOTION.pop.duration,
      ease: MOTION.pop.ease,
      overwrite: 'auto',
      clearProps: 'transform',
    },
  );
}

/**
 * Tab 内容面板方向感知切换过渡。
 *
 * 根据新旧 Tab 在有序列表中的下标决定水平位移方向，使用 transform `x` 与 `autoAlpha`
 * 执行平滑过渡，并在结束时通过 `clearProps` 清除内联样式以免影响内部层叠上下文。
 */
export function useTabContentTransition<T extends HTMLElement = HTMLDivElement>(
  activeKey: string,
  orderedKeys?: readonly string[],
): RefObject<T | null> {
  const reducedMotion = useReducedMotion();
  const panelRef = useRef<T | null>(null);
  const prevKeyRef = useRef<string>(activeKey);

  useLayoutEffect(() => {
    const prevKey = prevKeyRef.current;
    prevKeyRef.current = activeKey;
    if (prevKey === activeKey) return;

    const el = panelRef.current;
    if (!el || reducedMotion) return;

    let direction = 1;
    if (orderedKeys && orderedKeys.length > 1) {
      const prevIdx = orderedKeys.indexOf(prevKey);
      const nextIdx = orderedKeys.indexOf(activeKey);
      if (prevIdx !== -1 && nextIdx !== -1 && nextIdx < prevIdx) {
        direction = -1;
      }
    }

    const tween = webMotion.fromTo(
      el,
      { x: direction * 14, autoAlpha: 0 },
      {
        x: 0,
        autoAlpha: 1,
        duration: MOTION.entrance.duration,
        ease: MOTION.entrance.ease,
        overwrite: 'auto',
        clearProps: CLEARED_MOTION_PROPS,
      },
    );

    return () => {
      releaseClearedMotion(tween, el);
    };
  }, [activeKey, orderedKeys, reducedMotion]);

  return panelRef;
}

import gsap from 'gsap';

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

/** 系统是否要求减弱动态效果。 */
export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/**
 * 数字变化时的轻量弹跳。
 *
 * 只动 transform，收尾清掉内联样式，避免和 hover / 选中态这些 CSS 规则打架。
 */
export function popElement(element: Element | null | undefined, scale = 1.16): void {
  if (!element) return;
  if (prefersReducedMotion()) return;
  gsap.fromTo(
    element,
    { scale },
    {
      scale: 1,
      duration: MOTION.pop.duration,
      ease: MOTION.pop.ease,
      overwrite: 'auto',
      clearProps: 'transform',
    }
  );
}

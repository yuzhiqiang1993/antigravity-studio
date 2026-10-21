import { useCallback, useLayoutEffect, useMemo, useRef } from 'react';
import gsap from 'gsap';
import { MOTION, prefersReducedMotion } from '../../../components/motion/gsapMotion';

/**
 * 分段控件的滑动指示胶囊。
 *
 * 用一个绝对定位的胶囊承载激活态，切换分段时用 GSAP 补间 x/y/width/height，
 * 比逐个按钮切换背景色更能表达「同一维度内的位移」。胶囊是装饰层，不影响排版流。
 *
 * @param activeKey 当前激活段的稳定键
 * @param layoutKey 分段集合的布局指纹（数量文案变化时重新量一次）
 */
export function useFacetPill(activeKey: string, layoutKey: string) {
  const rowRef = useRef<HTMLDivElement | null>(null);
  const pillRef = useRef<HTMLSpanElement | null>(null);
  const buttonsRef = useRef(new Map<string, HTMLButtonElement>());

  /**
   * 按 key 缓存的 ref 回调。
   *
   * 每次渲染都新建回调会让 React 卸载再挂载 ref，量测时机跟着抖动，这里做成稳定的。
   */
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

  const syncPill = useCallback(
    (animate: boolean) => {
      const row = rowRef.current;
      const pill = pillRef.current;
      if (!row || !pill) return;

      const target = buttonsRef.current.get(activeKey);
      if (!target) {
        gsap.to(pill, { autoAlpha: 0, duration: 0.12, overwrite: 'auto' });
        return;
      }

      const rowRect = row.getBoundingClientRect();
      const targetRect = target.getBoundingClientRect();
      const vars = {
        x: targetRect.left - rowRect.left,
        y: targetRect.top - rowRect.top,
        width: targetRect.width,
        height: targetRect.height,
        autoAlpha: 1,
      };

      if (!animate || prefersReducedMotion()) {
        gsap.set(pill, vars);
        return;
      }
      gsap.to(pill, {
        ...vars,
        duration: MOTION.structural.duration,
        ease: MOTION.structural.ease,
        overwrite: 'auto',
      });
    },
    [activeKey]
  );

  useLayoutEffect(() => {
    syncPill(true);
  }, [syncPill, layoutKey]);

  // 窗口缩放、字体回流都会改变按钮几何，量到就立刻归位，不做补间。
  useLayoutEffect(() => {
    const row = rowRef.current;
    if (!row || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => syncPill(false));
    observer.observe(row);
    for (const button of buttonsRef.current.values()) observer.observe(button);
    return () => observer.disconnect();
  }, [syncPill, layoutKey]);

  return { rowRef, pillRef, buttonRef };
}

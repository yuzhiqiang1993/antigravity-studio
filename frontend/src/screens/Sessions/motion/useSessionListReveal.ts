import { useLayoutEffect, useRef, type RefObject } from 'react';
import { webMotion } from '../../../utils/webMotion';
import { MOTION } from '../../../components/motion/motionPrimitives';
import { useReducedMotion } from '../../../hooks/useReducedMotion';

/** 单次入场最多处理的条目数，避免一次给上百个节点开合成层。 */
const MAX_REVEAL_ITEMS = 14;

/** 视口上下各留一点余量，滚动临界位置也能拿到完整入场。 */
const VIEWPORT_BUFFER_PX = 48;

/**
 * 会话列表的入场编排。
 *
 * 性能约束（这是会话模块最容易卡的地方）：
 * 1. 只给**当前视口内**的前若干条做入场，视口外的条目直接呈现；
 * 2. 只动 `transform` 与 `opacity`，不用 autoAlpha（避免逐个切 visibility 触发样式重算）；
 * 3. 只在观察视角变化时重放，60 秒自动刷新这类同视角更新不重播。
 *
 * 参数 signature 由调用方拼出，变化即代表用户换了观察视角。
 */
export function useSessionListReveal(
  containerRef: RefObject<HTMLElement | null>,
  signature: string
): void {
  const lastSignature = useRef('');
  const reducedMotion = useReducedMotion();

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    if (lastSignature.current === signature) return;
    if (reducedMotion) {
      lastSignature.current = signature;
      return;
    }

    const items = Array.from(container.children).filter(
      (child): child is HTMLElement => child instanceof HTMLElement
    );
    // 列表尚在异步加载为空时先不消耗首次入场标记，等真实条目落地后再播一次入场。
    if (items.length === 0) return;

    // 只在首次呈现真实条目时播放入场；切换分面/排序时直接换内容，
    // 否则已经画出来的卡片会先瞬灭再淡入，看起来就是一闪。
    const isFirstReveal = lastSignature.current === '';
    lastSignature.current = signature;
    if (!isFirstReveal) return;

    // 一次性读取几何（读在前、写在后的批处理），找到真正的滚动容器并只挑视口内的条目。
    const scrollHost =
      (container.closest('.overflow-y-auto') as HTMLElement | null) ?? container.parentElement;
    const scrollerRect = scrollHost?.getBoundingClientRect();
    const targets = items
      .filter((element) => {
        if (!scrollerRect) return true;
        const rect = element.getBoundingClientRect();
        return (
          rect.bottom > scrollerRect.top - VIEWPORT_BUFFER_PX &&
          rect.top < scrollerRect.bottom + VIEWPORT_BUFFER_PX
        );
      })
      .slice(0, MAX_REVEAL_ITEMS);

    if (targets.length === 0) return;

    const tween = webMotion.fromTo(
      targets,
      { y: 8, opacity: 0 },
      {
        y: 0,
        opacity: 1,
        duration: MOTION.entrance.duration,
        ease: MOTION.entrance.ease,
        stagger: { amount: 0.1 },
        overwrite: 'auto',
        clearProps: 'transform,opacity',
      }
    );

    return () => {
      tween.kill();
      webMotion.set(targets, { clearProps: 'transform,opacity' });
    };
  }, [containerRef, signature, reducedMotion]);
}

import { useLayoutEffect, useRef, type RefObject } from 'react';
import { webMotion, type MotionVars } from '../../../utils/webMotion';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { CLEARED_MOTION_PROPS, MOTION, releaseClearedMotion } from '../../../components/motion/motionPrimitives';
import type { AccountModelTab } from '../../../domain/quota/types';
import type { TierFilterValue } from '../../../domain/quota/tierResolver';

export interface UseAccountsTransitionOptions {
  modelTab: AccountModelTab;
  isCompactMode: boolean;
  tierFilter?: TierFilterValue;
}

const MODEL_TAB_ORDER: readonly AccountModelTab[] = ['GEMINI', 'CLAUDE'];

/**
 * 账号界面卡片列表多维过渡动画 Hook：
 * 1. Gemini <-> Claude 模型 Tab 切换：根据有序列表执行方向感知水平微滑入与淡入
 * 2. 精简模式 <-> 标准模式切换：根据展开/收拢执行微弹性缩放与位移淡入
 * 3. 订阅层级筛选切换：执行轻量垂直微位移淡入
 *
 * 使用 webMotion：
 * - 优先使用 transform (x, y, scale) 与 autoAlpha 别名
 * - 动画结束时 clearProps 清理内联样式，杜绝样式残留
 * - 尊重 useReducedMotion 减弱动态设置
 * - overwrite: 'auto' 保证高频快速切换时不抖动、不撕裂
 */
export function useAccountsTransition<T extends HTMLElement = HTMLDivElement>(
  options: UseAccountsTransitionOptions
): RefObject<T | null> {
  const { modelTab, isCompactMode, tierFilter = 'ALL' } = options;
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<T | null>(null);

  const previous = useRef<UseAccountsTransitionOptions | null>(null);

  useLayoutEffect(() => {
    const prev = previous.current;
    previous.current = { modelTab, isCompactMode, tierFilter };

    const el = containerRef.current;
    if (!prev || !el || reducedMotion) return;

    // 同时变化时，模型族优先于视图模式，视图模式优先于订阅筛选。
    let from: MotionVars;
    let to: MotionVars;
    if (prev.modelTab !== modelTab) {
      const prevIdx = MODEL_TAB_ORDER.indexOf(prev.modelTab);
      const nextIdx = MODEL_TAB_ORDER.indexOf(modelTab);
      const direction = prevIdx !== -1 && nextIdx !== -1 && nextIdx < prevIdx ? -1 : 1;
      from = { x: direction * 16, autoAlpha: 0.2 };
      to = { x: 0, ...MOTION.entrance };
    } else if (prev.isCompactMode !== isCompactMode) {
      from = { y: isCompactMode ? -8 : 8, scale: 0.985, autoAlpha: 0.35 };
      to = { y: 0, scale: 1, duration: MOTION.structural.duration, ease: 'power2.out' };
    } else if (prev.tierFilter !== tierFilter) {
      from = { y: 8, autoAlpha: 0.35 };
      to = { y: 0, ...MOTION.entrance };
    } else {
      return;
    }

    const tween = webMotion.fromTo(el, from, {
      ...to,
      autoAlpha: 1,
      overwrite: 'auto',
      clearProps: CLEARED_MOTION_PROPS,
    });
    return () => releaseClearedMotion(tween, el);
  }, [modelTab, isCompactMode, tierFilter, reducedMotion]);

  return containerRef;
}


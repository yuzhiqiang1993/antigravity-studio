import { useLayoutEffect, useRef, type RefObject } from 'react';
import { webMotion } from '../../utils/webMotion';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { MOTION } from '../../components/motion/motionPrimitives';
import type { AccountModelTab } from '../../domain/quota/types';
import type { TierFilterValue } from '../../domain/quota/tierResolver';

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
 * 遵循 GSAP 规范：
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

  const prevModelTabRef = useRef<AccountModelTab>(modelTab);
  const prevCompactModeRef = useRef<boolean>(isCompactMode);
  const prevTierFilterRef = useRef<TierFilterValue>(tierFilter);
  const isInitialMount = useRef(true);

  useLayoutEffect(() => {
    // 首次挂载时不触发过渡动画，保持初始加载秒开与稳定
    if (isInitialMount.current) {
      isInitialMount.current = false;
      prevModelTabRef.current = modelTab;
      prevCompactModeRef.current = isCompactMode;
      prevTierFilterRef.current = tierFilter;
      return;
    }

    const prevModelTab = prevModelTabRef.current;
    const prevCompactMode = prevCompactModeRef.current;
    const prevTierFilter = prevTierFilterRef.current;

    prevModelTabRef.current = modelTab;
    prevCompactModeRef.current = isCompactMode;
    prevTierFilterRef.current = tierFilter;

    const el = containerRef.current;
    if (!el || reducedMotion) return;

    // 1. 优先级最高：模型族 Tab 切换（Gemini <-> Claude）
    if (prevModelTab !== modelTab) {
      const prevIdx = MODEL_TAB_ORDER.indexOf(prevModelTab);
      const nextIdx = MODEL_TAB_ORDER.indexOf(modelTab);
      const direction = prevIdx !== -1 && nextIdx !== -1 && nextIdx < prevIdx ? -1 : 1;

      const tween = webMotion.fromTo(
        el,
        { x: direction * 16, autoAlpha: 0.2 },
        {
          x: 0,
          autoAlpha: 1,
          duration: MOTION.entrance.duration,
          ease: MOTION.entrance.ease,
          overwrite: 'auto',
          clearProps: 'transform,opacity,visibility',
        }
      );

      return () => {
        tween.kill();
        webMotion.set(el, { clearProps: 'transform,opacity,visibility' });
      };
    }

    // 2. 视图模式切换（精简模式 <-> 标准模式）
    if (prevCompactMode !== isCompactMode) {
      // isCompactMode 为 true 代表切换到精简模式（向上微收拢）；false 代表切回标准模式（向下微展开）
      const yOffset = isCompactMode ? -8 : 8;

      const tween = webMotion.fromTo(
        el,
        { y: yOffset, scale: 0.985, autoAlpha: 0.35 },
        {
          y: 0,
          scale: 1,
          autoAlpha: 1,
          duration: MOTION.structural.duration,
          ease: 'power2.out',
          overwrite: 'auto',
          clearProps: 'transform,opacity,visibility',
        }
      );

      return () => {
        tween.kill();
        webMotion.set(el, { clearProps: 'transform,opacity,visibility' });
      };
    }

    // 3. 层级筛选切换（ALL <-> PRO <-> FREE 等）
    if (prevTierFilter !== tierFilter) {
      const tween = webMotion.fromTo(
        el,
        { y: 8, autoAlpha: 0.35 },
        {
          y: 0,
          autoAlpha: 1,
          duration: MOTION.entrance.duration,
          ease: MOTION.entrance.ease,
          overwrite: 'auto',
          clearProps: 'transform,opacity,visibility',
        }
      );

      return () => {
        tween.kill();
        webMotion.set(el, { clearProps: 'transform,opacity,visibility' });
      };
    }
  }, [modelTab, isCompactMode, tierFilter, reducedMotion]);

  return containerRef;
}


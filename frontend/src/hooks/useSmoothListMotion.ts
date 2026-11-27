import { useLayoutEffect, useRef } from 'react';
import type React from 'react';
import { webMotion } from '../utils/webMotion';

export type ListMotionDecision =
  | { kind: 'none' }
  | { kind: 'container-fade'; fromOpacity: number; duration: number }
  | { kind: 'enter-new'; keys: string[] };

export interface ListMotionTracker {
  initialized: boolean;
  wasEnabled: boolean;
  wasEmpty: boolean;
  lastViewKey: string;
  pendingViewFade: boolean;
  seenKeys: Set<string>;
}

export interface ListMotionStepInput {
  itemKeys: readonly string[];
  viewKey: string;
  isLoading?: boolean;
  enabled?: boolean;
  reducedMotion?: boolean;
}

export function createListMotionTracker(initialViewKey = ''): ListMotionTracker {
  return {
    initialized: false,
    wasEnabled: false,
    wasEmpty: true,
    lastViewKey: initialViewKey,
    pendingViewFade: false,
    seenKeys: new Set<string>(),
  };
}

/**
 * 纯状态机计算列表在本次提交应执行的动效类型：
 * - 实时新增/就地更新绝不重置或闪烁已有行，仅允许头部新出现的小批量条目（<= 4 条）轻滑入场；
 * - 仅在视图上下文变化（切页/筛选/视图模式）或首次从空载入数据时做单次柔顺容器淡入；
 * - 从异步查询等待期切换时，延迟到新数据到达（!isLoading）后再兑现一次过渡，避免两次闪烁。
 */
export function resolveListMotionStep(
  tracker: ListMotionTracker,
  input: ListMotionStepInput,
): ListMotionDecision {
  const {
    itemKeys,
    viewKey,
    isLoading = false,
    enabled = true,
    reducedMotion = false,
  } = input;

  if (!enabled || reducedMotion) {
    tracker.initialized = true;
    tracker.wasEnabled = enabled;
    tracker.wasEmpty = itemKeys.length === 0;
    tracker.lastViewKey = viewKey;
    tracker.pendingViewFade = false;
    tracker.seenKeys = new Set(itemKeys);
    return { kind: 'none' };
  }

  if (!tracker.initialized) {
    tracker.initialized = true;
    tracker.wasEnabled = true;
    tracker.wasEmpty = itemKeys.length === 0;
    tracker.lastViewKey = viewKey;
    tracker.pendingViewFade = false;
    tracker.seenKeys = new Set(itemKeys);
    return { kind: 'none' };
  }

  // 折叠容器重新展开时，由外层手风琴动画负责显示，避免叠加二次闪入。
  if (!tracker.wasEnabled && enabled) {
    tracker.wasEnabled = true;
    tracker.wasEmpty = itemKeys.length === 0;
    tracker.lastViewKey = viewKey;
    tracker.pendingViewFade = false;
    tracker.seenKeys = new Set(itemKeys);
    return { kind: 'none' };
  }

  tracker.wasEnabled = true;

  if (tracker.lastViewKey !== viewKey) {
    tracker.lastViewKey = viewKey;
    if (isLoading) {
      tracker.pendingViewFade = true;
      tracker.seenKeys = new Set();
      return { kind: 'none' };
    }
    tracker.pendingViewFade = false;
    tracker.wasEmpty = itemKeys.length === 0;
    tracker.seenKeys = new Set(itemKeys);
    return itemKeys.length > 0
      ? { kind: 'container-fade', fromOpacity: 0.78, duration: 0.16 }
      : { kind: 'none' };
  }

  if (tracker.pendingViewFade) {
    if (isLoading) {
      return { kind: 'none' };
    }
    tracker.pendingViewFade = false;
    tracker.wasEmpty = itemKeys.length === 0;
    tracker.seenKeys = new Set(itemKeys);
    return itemKeys.length > 0
      ? { kind: 'container-fade', fromOpacity: 0.78, duration: 0.16 }
      : { kind: 'none' };
  }

  if (tracker.wasEmpty && !isLoading && itemKeys.length > 0) {
    tracker.wasEmpty = false;
    tracker.seenKeys = new Set(itemKeys);
    return { kind: 'container-fade', fromOpacity: 0.68, duration: 0.18 };
  }

  tracker.wasEmpty = itemKeys.length === 0;
  if (itemKeys.length === 0) {
    tracker.seenKeys.clear();
    return { kind: 'none' };
  }

  const addedHeadKeys: string[] = [];
  let totalAdded = 0;
  for (let i = 0; i < itemKeys.length; i += 1) {
    const key = itemKeys[i];
    if (!tracker.seenKeys.has(key)) {
      totalAdded += 1;
      if (i < 4) {
        addedHeadKeys.push(key);
      }
    }
  }

  tracker.seenKeys = new Set(itemKeys);

  // 仅对顶部新插入的小批量新条做轻量入场；历史行更新或尾部补位行保持绝对静止，消除闪动。
  if (totalAdded > 0 && totalAdded <= 4 && addedHeadKeys.length === totalAdded) {
    return { kind: 'enter-new', keys: addedHeadKeys };
  }

  return { kind: 'none' };
}

export interface UseSmoothListMotionOptions extends ListMotionStepInput {
  containerRef: React.RefObject<HTMLElement | null>;
}

/**
 * 统一的日志/调度记录列表动效 Hook（由中枢最近调度记录与调用日志列表共享）。
 */
export function useSmoothListMotion({
  containerRef,
  itemKeys,
  viewKey,
  isLoading = false,
  enabled = true,
  reducedMotion = false,
}: UseSmoothListMotionOptions): void {
  const trackerRef = useRef<ListMotionTracker | null>(null);
  if (!trackerRef.current) {
    trackerRef.current = createListMotionTracker(viewKey);
  }

  useLayoutEffect(() => {
    const container = containerRef.current;
    const decision = resolveListMotionStep(trackerRef.current!, {
      itemKeys,
      viewKey,
      isLoading,
      enabled,
      reducedMotion,
    });

    if (!container || decision.kind === 'none') {
      return;
    }

    if (decision.kind === 'container-fade') {
      webMotion.killTweensOf(container);
      const tween = webMotion.fromTo(
        container,
        { opacity: decision.fromOpacity },
        {
          opacity: 1,
          duration: decision.duration,
          ease: 'power2.out',
          overwrite: 'auto',
          clearProps: 'opacity',
        },
      );
      return () => {
        tween.kill();
        webMotion.set(container, { clearProps: 'opacity' });
      };
    }

    const keySet = new Set(decision.keys);
    const targets: HTMLElement[] = [];
    for (const node of container.querySelectorAll<HTMLElement>('[data-motion-key]')) {
      const k = node.dataset.motionKey;
      if (k && keySet.has(k)) {
        targets.push(node);
      }
    }
    if (targets.length === 0) return;

    webMotion.killTweensOf(targets);
    const tween = webMotion.fromTo(
      targets,
      { opacity: 0.2, y: -4 },
      {
        opacity: 1,
        y: 0,
        duration: 0.18,
        stagger: targets.length > 1 ? 0.02 : 0,
        ease: 'power2.out',
        overwrite: 'auto',
        clearProps: 'opacity,transform',
      },
    );
    return () => {
      tween.kill();
      webMotion.set(targets, { clearProps: 'opacity,transform' });
    };
  }, [containerRef, itemKeys, viewKey, isLoading, enabled, reducedMotion]);
}

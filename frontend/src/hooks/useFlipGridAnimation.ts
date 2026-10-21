import { useLayoutEffect, useRef, useMemo } from 'react';

export interface UseFlipGridAnimationOptions {
  /** 是否允许动画，默认 true */
  animate?: boolean;
  /** 是否跳过位移动画（如搜索有关键字时，对齐 CMP `searchQuery.isBlank()`） */
  skipPlacement?: boolean;
  /** 动画时长（毫秒），对齐 CMP Spring.StiffnessMedium 约为 380ms */
  durationMs?: number;
}

/**
 * 1:1 对齐 Compose `Modifier.animateItem(placementSpec = motion.spatial())` 的 FLIP 网格位移动画 Hook。
 *
 * 核心稳定性强化（彻底根治流式会话高频更新时的疯狂闪烁与白屏崩溃）：
 * 1. 严格基于卡片 ID 顺序指纹（itemsOrderKey）：仅当卡片排序真正改变或增删时才触发 FLIP，
 *    会话进度、token 增长等引起的组件重渲染绝对不误触发动画；
 * 2. 测量前取消前序动画，保证测量到的是纯净真实的 CSS 布局盒坐标，杜绝带残留 transform 的坐标正反馈振荡；
 * 3. 忽略 < 1px 的亚像素抖动，保证动画丝滑平稳、零空转消耗。
 */
export function useFlipGridAnimation<T extends { id: string }>(
  items: T[],
  options: UseFlipGridAnimationOptions = {}
) {
  const { animate = true, skipPlacement = false, durationMs = 380 } = options;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const prevRectsRef = useRef<Map<string, DOMRect>>(new Map());
  const prevOrderKeyRef = useRef<string>('');
  const isFirstRender = useRef(true);

  // 账号卡片唯一顺序指纹
  const itemsOrderKey = useMemo(() => items.map((it) => it.id).join('|'), [items]);

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    // 首次挂载时不播放位移动画，仅记录初始屏幕坐标
    if (isFirstRender.current) {
      isFirstRender.current = false;
      prevOrderKeyRef.current = itemsOrderKey;
      const elements = container.querySelectorAll<HTMLElement>('[data-flip-id]');
      const currentRects = new Map<string, DOMRect>();
      elements.forEach((el) => {
        const id = el.getAttribute('data-flip-id');
        if (id) currentRects.set(id, el.getBoundingClientRect());
      });
      prevRectsRef.current = currentRects;
      return;
    }

    const isOrderChanged = prevOrderKeyRef.current !== itemsOrderKey;
    prevOrderKeyRef.current = itemsOrderKey;

    // 核心防御：若卡片顺序和数量均未改变（纯粹由于流式会话或配额更新触发的普通渲染），
    // 绝对不触发任何 FLIP 动画，仅静默更新基准位置，彻底终结疯狂闪烁与白屏崩溃！
    if (!isOrderChanged || !animate || skipPlacement) {
      const elements = container.querySelectorAll<HTMLElement>('[data-flip-id]');
      const currentRects = new Map<string, DOMRect>();
      elements.forEach((el) => {
        const id = el.getAttribute('data-flip-id');
        if (id) currentRects.set(id, el.getBoundingClientRect());
      });
      prevRectsRef.current = currentRects;
      return;
    }

    // 顺序真正改变，先清除所有卡片可能残留的旧动画，获取纯净目标布局坐标
    const elements = container.querySelectorAll<HTMLElement>('[data-flip-id]');
    elements.forEach((el) => {
      el.getAnimations?.().forEach((anim) => {
        if ((anim as any).id === 'flip-placement') anim.cancel();
      });
    });

    const currentRects = new Map<string, DOMRect>();
    elements.forEach((el) => {
      const id = el.getAttribute('data-flip-id');
      if (id) {
        currentRects.set(id, el.getBoundingClientRect());
      }
    });

    // 对比新旧位置，执行临界阻尼 FLIP 位移动画
    elements.forEach((el) => {
      const id = el.getAttribute('data-flip-id');
      if (!id) return;

      const oldRect = prevRectsRef.current.get(id);
      const newRect = currentRects.get(id);

      if (oldRect && newRect) {
        const dx = oldRect.left - newRect.left;
        const dy = oldRect.top - newRect.top;

        // 仅在真实发生超过 1px 的宏观网格位移时才播放动画
        if (Math.abs(dx) > 1 || Math.abs(dy) > 1) {
          const anim = el.animate(
            [
              {
                transform: `translate(${dx}px, ${dy}px)`,
                willChange: 'transform',
              },
              {
                transform: 'none',
                willChange: 'auto',
              },
            ],
            {
              duration: durationMs,
              easing: 'cubic-bezier(0.2, 0, 0, 1)', // 临界阻尼平滑曲线
              fill: 'none',
            }
          );
          (anim as any).id = 'flip-placement';
        }
      }
    });

    // 更新最新位置快照供下次重排对比
    prevRectsRef.current = currentRects;
  }, [itemsOrderKey, animate, skipPlacement, durationMs]);

  return containerRef;
}

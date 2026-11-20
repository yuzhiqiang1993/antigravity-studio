import { useLayoutEffect, useRef, useState } from 'react';

import { useReducedMotion } from './useReducedMotion';

type GridOrder = { ids: string[]; key: string; resetKey: string };
type PendingOrder = {
  order: GridOrder;
  trailing: ReturnType<typeof setTimeout>;
  maximum: ReturnType<typeof setTimeout>;
};

function clearPendingOrder(pending: { current: PendingOrder | null }) {
  if (!pending.current) return;
  clearTimeout(pending.current.trailing);
  clearTimeout(pending.current.maximum);
  pending.current = null;
}

/**
 * Coalesce only DOM order (120ms trailing / 300ms maximum wait), never item data.
 * resetKey must include search, tab and filter inputs, even if membership is unchanged.
 * Membership changes and reduced motion bypass the delay on the very first render.
 * When `frozen` is true (e.g. pointer hovering the grid), automatic reorder commits are
 * paused until unfrozen while item data continues updating live; immediate user-driven
 * changes (resetKey / membership / reduced motion) still apply right away.
 */
export function useCoalescedGridOrder<T extends { id: string }>(
  items: T[],
  resetKey: string,
  frozen: boolean = false
): T[] {
  const ids = items.map((item) => item.id);
  const key = JSON.stringify(ids);
  const [committed, setCommitted] = useState<GridOrder>(() => ({ ids, key, resetKey }));
  const pending = useRef<PendingOrder | null>(null);
  const reduced = useReducedMotion();
  const byId = new Map(items.map((item) => [item.id, item]));
  const immediate = reduced || resetKey !== committed.resetKey ||
    ids.length !== committed.ids.length || committed.ids.some((id) => !byId.has(id));

  useLayoutEffect(() => () => clearPendingOrder(pending), []);
  useLayoutEffect(() => {
    const order = { ids, key, resetKey };
    if (immediate || key === committed.key) {
      clearPendingOrder(pending);
      if (key !== committed.key || resetKey !== committed.resetKey) setCommitted(order);
      return;
    }
    if (frozen) {
      clearPendingOrder(pending);
      return;
    }
    const flush = () => {
      const latest = pending.current?.order;
      clearPendingOrder(pending);
      if (latest) setCommitted(latest);
    };
    if (pending.current) {
      clearTimeout(pending.current.trailing);
      pending.current.order = order;
      pending.current.trailing = setTimeout(flush, 120);
    } else {
      pending.current = { order, trailing: setTimeout(flush, 120), maximum: setTimeout(flush, 300) };
    }
    // Contents are intentionally excluded: a same-order data update must not reset the deadline.
  }, [key, resetKey, immediate, committed, frozen]);

  return immediate || key === committed.key ? items : committed.ids.map((id) => byId.get(id)!);
}

export interface UseFlipGridAnimationOptions {
  /** 是否允许动画，默认 true */
  animate?: boolean;
  /** 搜索等场景可跳过位移 */
  skipPlacement?: boolean;
  /** 动画时长（毫秒），默认 380ms */
  durationMs?: number;
  /** 与合并排序共用的显示上下文；变化时取消位移并重建基线 */
  resetKey?: string;
}

type Placement = { element: HTMLElement; animation: Animation; dx: number; dy: number };
type Box = { element: HTMLElement; x: number; y: number; width: number; height: number };

// offset coordinates exclude scrolling and transforms, so ancestor scale does not
// accidentally get applied twice to a CSS translate. Subtract the grid's origin
// even when the grid itself is not the children's offsetParent.
function layoutOrigin(element: HTMLElement): { x: number; y: number } {
  let x = 0;
  let y = 0;
  for (let node: HTMLElement | null = element; node; node = node.offsetParent as HTMLElement | null) {
    x += node.offsetLeft;
    y += node.offsetTop;
  }
  return { x, y };
}

function measure(container: HTMLElement): Map<string, Box> {
  const origin = layoutOrigin(container);
  const boxes = new Map<string, Box>();
  container.querySelectorAll<HTMLElement>('[data-flip-id]').forEach((element) => {
    const id = element.getAttribute('data-flip-id');
    if (id === null) return;
    const point = layoutOrigin(element);
    boxes.set(id, { element, x: point.x - origin.x, y: point.y - origin.y,
      width: element.offsetWidth, height: element.offsetHeight });
  });
  return boxes;
}

// A pure permutation keeps the same layout slots. A changed card height, grid
// gap or responsive column layout must not be mistaken for an ID-order delta,
// including synchronous reflow before ResizeObserver has had a chance to run.
function sameSlots(before: Map<string, Box>, after: Map<string, Box>): boolean {
  if (before.size !== after.size) return false;
  const slots = (boxes: Map<string, Box>) => [...boxes.values()]
    .map(({ x, y, width, height }) => JSON.stringify([x, y, width, height])).sort();
  const oldSlots = slots(before);
  return slots(after).every((slot, index) => slot === oldSlots[index]) &&
    [...after].every(([id, box]) => {
      const old = before.get(id);
      return old?.element === box.element && old.width === box.width && old.height === box.height &&
        box.width > 0 && box.height > 0;
    });
}

/** Native WAAPI placement only; data-only renders do not measure the grid. */
export function useFlipGridAnimation<T extends { id: string }>(
  items: T[],
  options: UseFlipGridAnimationOptions = {}
) {
  const { animate = true, skipPlacement = false, durationMs = 380, resetKey = '' } = options;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const baseline = useRef(new Map<string, Box>());
  const placements = useRef(new Map<string, Placement>());
  const previous = useRef<{
    order: string; resetKey: string; animate: boolean; skipPlacement: boolean; durationMs: number; reduced: boolean;
  } | null>(null);
  const binding = useRef<{
    container: HTMLDivElement; observer: ResizeObserver | null; onResize: () => void;
  } | null>(null);
  // 容器首次绑定后的宽限期，跳过异步数据回填引起的排序动画（挂载 → 空态 → 真实值）
  const bindingCreatedAt = useRef(0);
  const reduced = useReducedMotion();
  const order = JSON.stringify(items.map((item) => item.id));

  const cancelPlacements = () => {
    placements.current.forEach(({ animation }) => {
      animation.onfinish = null;
      animation.cancel();
    });
    placements.current.clear();
  };

  const releaseBinding = () => {
    const current = binding.current;
    binding.current = null;
    current?.observer?.disconnect();
    if (current) window.removeEventListener('resize', current.onResize);
    cancelPlacements();
    baseline.current.clear();
    previous.current = null;
  };

  // Always register unmount cleanup, including an initial render with no grid.
  useLayoutEffect(() => () => releaseBinding(), []);

  useLayoutEffect(() => {
    const container = containerRef.current;
    if ((binding.current?.container ?? null) !== container) {
      releaseBinding();
      if (container) {
        const isCurrent = () => binding.current === current && containerRef.current === container;
        const rebase = () => {
          if (!isCurrent()) return;
          const next = measure(container);
          if (!sameSlots(baseline.current, next)) cancelPlacements();
          baseline.current = next;
        };
        const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(rebase);
        const onResize = () => {
          if (!isCurrent()) return;
          cancelPlacements();
          rebase();
        };
        const current = { container, observer, onResize };
        binding.current = current;
        window.addEventListener('resize', onResize);
        bindingCreatedAt.current = performance.now();
      }
    }
    if (!container) return;
    const last = previous.current;
    if (last && last.order === order && last.resetKey === resetKey && last.animate === animate &&
      last.skipPlacement === skipPlacement && last.durationMs === durationMs && last.reduced === reduced) return;
    previous.current = { order, resetKey, animate, skipPlacement, durationMs, reduced };
    const next = measure(container);
    const mayAnimate = last && last.order !== order && last.resetKey === resetKey &&
      animate && !skipPlacement && !reduced && durationMs > 0 &&
      performance.now() - bindingCreatedAt.current > 500 && sameSlots(baseline.current, next);
    const offsets = new Map<string, { dx: number; dy: number }>();
    if (mayAnimate) {
      next.forEach((box, id) => {
        const old = baseline.current.get(id)!;
        const running = placements.current.get(id);
        // getComputedTiming().progress is eased progress of our own KeyframeEffect.
        // Sample BEFORE cancellation: old layout + remaining translate is the
        // current visible origin, not the old destination or new DOM position.
        const progress = running?.animation.effect?.getComputedTiming().progress;
        const remaining = typeof progress === 'number' ? 1 - progress :
          running && running.animation.playState !== 'finished' && running.animation.playState !== 'idle' ? 1 : 0;
        offsets.set(id, { dx: old.x - box.x + (running?.dx ?? 0) * remaining,
          dy: old.y - box.y + (running?.dy ?? 0) * remaining });
      });
    }
    cancelPlacements();
    baseline.current = next;
    const observer = binding.current?.observer;
    observer?.disconnect();
    observer?.observe(container);
    next.forEach(({ element }) => observer?.observe(element));
    offsets.forEach(({ dx, dy }, id) => {
      if (Math.abs(dx) <= 1 && Math.abs(dy) <= 1) return;
      const element = next.get(id)!.element;
      const animation = element.animate([
        { transform: `translate(${dx}px, ${dy}px)` },
        { transform: 'none' },
      ], { duration: durationMs, easing: 'cubic-bezier(0.2, 0, 0, 1)', fill: 'none' });
      animation.id = 'flip-placement';
      placements.current.set(id, { element, animation, dx, dy });
      animation.onfinish = () => {
        if (placements.current.get(id)?.animation === animation) placements.current.delete(id);
      };
    });
    // Check ref identity after every commit: a conditional grid can attach,
    // detach or be replaced without changing the order/options dependencies.
  });

  return containerRef;
}

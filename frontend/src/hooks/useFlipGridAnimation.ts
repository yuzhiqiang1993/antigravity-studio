import { useLayoutEffect, useRef, useState } from 'react';

import { useReducedMotion } from './useReducedMotion';

const REORDER_TRAILING_MS = 120;
const REORDER_MAX_WAIT_MS = 300;
const INITIAL_LAYOUT_GRACE_MS = 500;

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
  const canDefer = !reduced && resetKey === committed.resetKey && ids.length === committed.ids.length;
  // 相同顺序下只更新卡片数据，无需重建逐项查找表。
  const byId = canDefer && key !== committed.key ? new Map(items.map((item) => [item.id, item])) : null;
  const immediate = !canDefer || (byId !== null && committed.ids.some((id) => !byId.has(id)));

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
      pending.current.trailing = setTimeout(flush, REORDER_TRAILING_MS);
    } else {
      pending.current = { order, trailing: setTimeout(flush, REORDER_TRAILING_MS), maximum: setTimeout(flush, REORDER_MAX_WAIT_MS) };
    }
    // Contents are intentionally excluded: a same-order data update must not reset the deadline.
  }, [key, resetKey, immediate, committed, frozen]);

  return immediate || !byId ? items : committed.ids.map((id) => byId.get(id)!);
}

interface UseFlipGridAnimationOptions {
  /** 是否允许动画，默认 true */
  animate?: boolean;
  /** 搜索等场景可跳过位移 */
  skipPlacement?: boolean;
  /** 动画时长（毫秒），默认 380ms */
  durationMs?: number;
  /** 与合并排序共用的显示上下文；变化时取消位移并重建基线 */
  resetKey?: string;
}

type Placement = { animation: Animation; dx: number; dy: number };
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
  const slotKey = ({ x, y, width, height }: Box) => `${x},${y},${width},${height}`;
  const slots = new Map<string, number>();
  for (const box of before.values()) {
    const slot = slotKey(box);
    slots.set(slot, (slots.get(slot) ?? 0) + 1);
  }
  for (const [id, box] of after) {
    const old = before.get(id);
    if (old?.element !== box.element || old.width !== box.width || old.height !== box.height ||
      box.width <= 0 || box.height <= 0) return false;
    const slot = slotKey(box);
    const count = slots.get(slot);
    if (!count) return false;
    slots.set(slot, count - 1);
  }
  return true;
}

// 取消原动画之前采样已缓动的进度，保留正在移动的卡片在屏幕上的实际起点。
function sampleDisplacements(before: Map<string, Box>, after: Map<string, Box>, placements: Map<string, Placement>) {
  const offsets = [];
  for (const [id, box] of after) {
    const old = before.get(id)!;
    const running = placements.get(id);
    const progress = running?.animation.effect?.getComputedTiming().progress;
    const remaining = typeof progress === 'number' ? 1 - progress :
      running && running.animation.playState !== 'finished' && running.animation.playState !== 'idle' ? 1 : 0;
    const dx = old.x - box.x + (running?.dx ?? 0) * remaining;
    const dy = old.y - box.y + (running?.dy ?? 0) * remaining;
    if (Math.abs(dx) > 1 || Math.abs(dy) > 1) offsets.push({ id, element: box.element, dx, dy });
  }
  return offsets;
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
      performance.now() - bindingCreatedAt.current > INITIAL_LAYOUT_GRACE_MS && sameSlots(baseline.current, next);
    const offsets = mayAnimate ? sampleDisplacements(baseline.current, next, placements.current) : [];
    cancelPlacements();
    baseline.current = next;
    const observer = binding.current?.observer;
    observer?.disconnect();
    observer?.observe(container);
    next.forEach(({ element }) => observer?.observe(element));
    for (const { id, dx, dy, element } of offsets) {
      const animation = element.animate([
        { transform: `translate(${dx}px, ${dy}px)` },
        { transform: 'none' },
      ], { duration: durationMs, easing: 'cubic-bezier(0.2, 0, 0, 1)', fill: 'none' });
      animation.id = 'flip-placement';
      placements.current.set(id, { animation, dx, dy });
      animation.onfinish = () => {
        if (placements.current.get(id)?.animation === animation) placements.current.delete(id);
      };
    }
    // Check ref identity after every commit: a conditional grid can attach,
    // detach or be replaced without changing the order/options dependencies.
  });

  return containerRef;
}

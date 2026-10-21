import { useLayoutEffect, useRef, useState } from 'react';
import type React from 'react';
import gsap from 'gsap';
import {
  retainTopologyItems,
  TOPOLOGY_CARD_EXIT_MS,
  TOPOLOGY_FADE_IN_MS,
  TOPOLOGY_FADE_OUT_MS,
  TOPOLOGY_LAYOUT_MS,
} from './TopologyMotionLifecycle';

/** 入场时卡片的上浮位移（px）。只做纵向位移：横向尺寸不变，锚点不会错位。 */
const ENTRY_OFFSET_PX = 12;

/** 轮询下发的是阶梯式 exit_alpha；用一段短补间把台阶抹平。 */
const ALPHA_STEP_MS = 160;

/** 通知外层「动画进行中」：调用方需在 durationMs 内逐帧重测锚点，光缆才能贴着卡片滑动。 */
export type TopologyMotionScheduler = (durationMs: number) => void;

/** 跟随系统「减少动态效果」偏好；所有拓扑动效都必须尊重该开关。 */
export function useTopologyReducedMotion(): boolean {
  const [reducedMotion, setReducedMotion] = useState(() =>
    typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
  useLayoutEffect(() => {
    const query = window.matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => setReducedMotion(query.matches);
    query.addEventListener('change', update);
    update();
    return () => query.removeEventListener('change', update);
  }, []);
  return reducedMotion;
}

/** Retire by key, not array identity: polling updates data without extending exits. */
export function useTopologyPresence<T>(items: T[], keyOf: (item: T) => string) {
  const reducedMotion = useTopologyReducedMotion();
  const [snapshot, setSnapshot] = useState(() => ({
    items,
    reducedMotion,
    entries: retainTopologyItems([], items, keyOf, 0, !reducedMotion),
  }));
  let current = snapshot;
  if (snapshot.items !== items || snapshot.reducedMotion !== reducedMotion) {
    current = {
      items,
      reducedMotion,
      entries: retainTopologyItems(snapshot.entries, items, keyOf, performance.now(), !reducedMotion),
    };
    setSnapshot(current);
  }

  const entries = current.entries;
  useLayoutEffect(() => {
    const deadlines = entries.flatMap((entry) => entry.removedAtMs === null ? [] : [entry.removedAtMs + TOPOLOGY_FADE_OUT_MS]);
    if (deadlines.length === 0) return;
    const id = window.setTimeout(() => {
      const nowMs = performance.now();
      setSnapshot((previous) => ({
        ...previous,
        entries: previous.entries.filter((entry) => entry.removedAtMs === null || nowMs < entry.removedAtMs + TOPOLOGY_FADE_OUT_MS),
      }));
    }, Math.max(0, Math.min(...deadlines) - performance.now()));
    return () => window.clearTimeout(id);
  }, [entries]);
  return entries;
}

interface TopologyCardMotionOptions {
  /** 卡片当前是否存续；false 表示已置入退场占位。 */
  present: boolean;
  /** 后端驱动的退场透明度（0~1），与本地退场合并为单一 opacity 目标，避免两处写同一属性打架。 */
  dataAlpha?: number;
  onMotion?: TopologyMotionScheduler;
}

/**
 * 卡片显隐动效：淡入 + 上浮入场，淡出退场。
 *
 * 1. 入场（`y` + `autoAlpha` 一次补间）与后续透明度更新分成两个 effect，
 *    各自只写自己的属性：轮询不会重播入场，透明度台阶也不会把让位位移打断；
 * 2. opacity 由 GSAP 独占（React 不再声明 opacity/transition），避免 React 重渲染覆盖补间中的值；
 * 3. 位移只作用于纵向（y），横向尺寸不变，锚点边缘始终贴合卡片。
 */
export function useTopologyCardMotion<T extends HTMLElement>(
  ref: React.RefObject<T | null>,
  { present, dataAlpha = 1, onMotion }: TopologyCardMotionOptions
): void {
  const reducedMotion = useTopologyReducedMotion();
  const targetAlpha = present ? Math.max(0, Math.min(1, dataAlpha)) : 0;
  const appearedRef = useRef(false);

  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;
    if (reducedMotion) {
      gsap.set(element, { y: 0 });
      return;
    }
    // fromTo 同步写入起始态：首帧不会闪出一张完整卡片。
    gsap.fromTo(
      element,
      { y: ENTRY_OFFSET_PX },
      { y: 0, duration: TOPOLOGY_FADE_IN_MS / 1000, ease: 'power3.out' }
    );
    onMotion?.(TOPOLOGY_FADE_IN_MS);
  }, [ref, reducedMotion, onMotion]);

  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;

    if (!appearedRef.current) {
      appearedRef.current = true;
      if (reducedMotion) {
        gsap.set(element, { autoAlpha: targetAlpha });
        return;
      }
      gsap.fromTo(
        element,
        { autoAlpha: 0 },
        { autoAlpha: targetAlpha, duration: TOPOLOGY_FADE_IN_MS / 1000, ease: 'power3.out' }
      );
      return;
    }

    gsap.to(element, {
      autoAlpha: targetAlpha,
      duration: (present ? ALPHA_STEP_MS : TOPOLOGY_CARD_EXIT_MS) / 1000,
      ease: present ? 'sine.out' : 'power2.in',
      overwrite: 'auto',
    });
    if (!present) onMotion?.(TOPOLOGY_CARD_EXIT_MS);
  }, [ref, present, targetAlpha, reducedMotion, onMotion]);

  // 卸载即清理：退场占位被回收时，残留补间不应继续写已脱离文档的元素。
  useLayoutEffect(() => {
    return () => {
      const element = ref.current;
      if (element) gsap.killTweensOf(element);
    };
  }, [ref]);
}

/**
 * 列表让位/归位（FLIP）。
 *
 * 卡片增删会立刻改变两处布局：
 * 1. 列表总高变化 → flex 垂直居中让**整列**瞬时跳半格；
 * 2. 槽位重排 → 其余卡片各自的相对位置变化。
 *
 * 这里对比前后两次提交的**布局**位置（`offsetTop`，不受 transform 影响），
 * 把差值反转成 `y` 再补间回 0，两处位移就能各自平滑归位，而不是当场跳一下。
 */
export function useTopologyListFlip<T extends HTMLElement>(
  listRef: React.RefObject<T | null>,
  layoutKey: string,
  onMotion?: TopologyMotionScheduler
): void {
  const reducedMotion = useTopologyReducedMotion();
  const positionsRef = useRef<Map<string, number>>(new Map());
  const elementRef = useRef<HTMLElement | null>(null);
  const listTopRef = useRef<number | null>(null);

  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;

    // 占位卡片与列表互斥渲染：节点换过一次就必须丢弃旧坐标，否则会从陈旧位置飞入。
    if (elementRef.current !== list) {
      elementRef.current = list;
      positionsRef.current = new Map();
      listTopRef.current = null;
    }

    const currentY = (element: HTMLElement) => Number(gsap.getProperty(element, 'y')) || 0;
    let shifted = false;

    // 1. 整列重定心：卡片数量变化会改变列表总高，flex 居中会让整列瞬间跳半格。
    const listTop = list.offsetTop;
    const previousListTop = listTopRef.current;
    listTopRef.current = listTop;
    if (previousListTop !== null && Math.abs(previousListTop - listTop) >= 0.5 && !reducedMotion) {
      gsap.fromTo(
        list,
        { y: currentY(list) + (previousListTop - listTop) },
        { y: 0, duration: TOPOLOGY_LAYOUT_MS / 1000, ease: 'power3.out', overwrite: 'auto' }
      );
      shifted = true;
    }

    // 2. 兄弟卡片槽位让位/归位
    const previous = positionsRef.current;
    const next = new Map<string, number>();
    for (const element of Array.from(list.children) as HTMLElement[]) {
      const key = element.dataset.topoMotionKey;
      if (!key) continue;
      const top = element.offsetTop - listTop;
      next.set(key, top);
      const before = previous.get(key);
      if (before === undefined) continue;
      const delta = before - top;
      if (Math.abs(delta) < 0.5) continue;
      if (reducedMotion) continue;
      // 叠加当前位移，连续增删时接力补间也不会瞬移。
      gsap.fromTo(
        element,
        { y: currentY(element) + delta },
        { y: 0, duration: TOPOLOGY_LAYOUT_MS / 1000, ease: 'power3.out', overwrite: 'auto' }
      );
      shifted = true;
    }

    positionsRef.current = next;
    if (shifted) onMotion?.(TOPOLOGY_LAYOUT_MS);
  }, [listRef, layoutKey, reducedMotion, onMotion]);
}

/** 空态占位（待命卡片 / 未接入宿主）的挂载淡入。 */
export function useTopologyAppear<T extends HTMLElement>(
  ref: React.RefObject<T | null>,
  onMotion?: TopologyMotionScheduler
): void {
  const reducedMotion = useTopologyReducedMotion();

  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;
    if (reducedMotion) {
      gsap.set(element, { autoAlpha: 1 });
      return;
    }
    gsap.fromTo(
      element,
      { autoAlpha: 0 },
      { autoAlpha: 1, duration: TOPOLOGY_FADE_IN_MS / 1000, ease: 'power2.out' }
    );
    onMotion?.(TOPOLOGY_FADE_IN_MS);
  }, [ref, reducedMotion, onMotion]);
}

/**
 * Shared wall-time durations; polling must never restart an entrance or retirement.
 *
 * 卡片（DOM）与光缆（Canvas）共用同一组时长，两者才能同步收尾，
 * 不会出现「卡片已消失、光缆还挂在空处」或反之。
 */

/** 卡片入场补间（淡入 + 上浮）；光缆淡入沿用同一时长。 */
export const TOPOLOGY_FADE_IN_MS = 340;

/** 卡片自身退场淡出；必须短于占位保留时长，保证占位回收前卡片已不可见。 */
export const TOPOLOGY_CARD_EXIT_MS = 200;

/** 退场占位保留 + 光缆淡出；略长于卡片淡出，留出收尾余量。 */
export const TOPOLOGY_FADE_OUT_MS = 260;

/** 兄弟卡片让位/归位（FLIP）补间：卡片增删后其余卡片平滑滑入新槽位。 */
export const TOPOLOGY_LAYOUT_MS = 320;

export interface RetainedTopologyItem<T> {
  key: string;
  item: T;
  removedAtMs: number | null;
}

/** Keep removed DOM nodes in their old slots until their exit tween has finished. */
export function retainTopologyItems<T>(
  previous: RetainedTopologyItem<T>[],
  items: T[],
  keyOf: (item: T) => string,
  nowMs: number,
  animate = true
): RetainedTopologyItem<T>[] {
  const next: RetainedTopologyItem<T>[] = items.map((item) => ({ key: keyOf(item), item, removedAtMs: null }));
  if (!animate) return next;
  const keys = new Set(next.map((entry) => entry.key));
  previous.forEach((entry, index) => {
    if (keys.has(entry.key)) return;
    const removedAtMs = entry.removedAtMs ?? nowMs;
    if (nowMs < removedAtMs + TOPOLOGY_FADE_OUT_MS) {
      next.splice(Math.min(index, next.length), 0, { ...entry, removedAtMs });
    }
  });
  return next;
}

interface LinearEntry<T> {
  item: T;
  from: number;
  to: number;
  changedAtMs: number;
}

function sample<T>(entry: LinearEntry<T>, nowMs: number): number {
  const duration = entry.to > entry.from ? TOPOLOGY_FADE_IN_MS : TOPOLOGY_FADE_OUT_MS;
  const progress = Math.max(0, Math.min(1, (nowMs - entry.changedAtMs) / duration));
  return entry.from + (entry.to - entry.from) * progress;
}

/** Canvas equivalent of CSS linear transitions, including interruptible exits. */
export class TopologyLinearPresence<T> {
  private readonly entries = new Map<string, LinearEntry<T>>();
  private transitioning = false;

  isTransitioning(): boolean {
    return this.transitioning;
  }

  update(
    items: T[],
    keyOf: (item: T) => string,
    alphaOf: (item: T) => number,
    nowMs: number,
    animate = true
  ): Array<{ item: T; alpha: number }> {
    const live = new Set<string>();
    for (const item of items) {
      const key = keyOf(item);
      live.add(key);
      const target = Math.max(0, Math.min(1, alphaOf(item)));
      let entry = this.entries.get(key);
      if (!entry) {
        entry = { item, from: animate ? 0 : target, to: target, changedAtMs: nowMs };
        this.entries.set(key, entry);
      } else {
        const alpha = sample(entry, nowMs);
        entry.item = item;
        if (entry.to !== target || !animate) {
          entry.from = animate ? alpha : target;
          entry.to = target;
          entry.changedAtMs = nowMs;
        }
      }
    }

    const visible: Array<{ item: T; alpha: number }> = [];
    this.transitioning = false;
    for (const [key, entry] of this.entries) {
      if (!live.has(key) && entry.to !== 0) {
        entry.from = sample(entry, nowMs);
        entry.to = 0;
        entry.changedAtMs = nowMs;
      }
      const alpha = sample(entry, nowMs);
      if (!live.has(key) && (!animate || alpha <= 0)) {
        this.entries.delete(key);
      } else {
        if (animate && alpha !== entry.to) this.transitioning = true;
        visible.push({ item: entry.item, alpha });
      }
    }
    return visible;
  }
}

import { useEffect, useRef, useState } from "react";
import type { TickerQueueItem } from "../../../domain/topology/types";

export type { TickerQueueItem };

/** 新信息切入或进入终态后的最小停留时长（含 ~450ms GSAP 过渡，确保静止可读时间 ≥ 1 秒）。 */
export const TICKER_MIN_DWELL_MS = 1450;
/** 队列为空时，终态结果回落到空闲提示前的余韵停留时长，避免连续请求间闪回空闲态。 */
export const TICKER_IDLE_HOLD_MS = 2400;

const MAX_QUEUE_SIZE = 8;
const MAX_SEEN_IDS = 100;

export interface TickerQueueOptions {
  /** 仅锁定当前展示项不自动切走（如鼠标悬停阅读时），空态来新请求仍立即展示。 */
  pauseAdvance?: boolean;
  minDwellMs?: number;
  idleHoldMs?: number;
}

export interface TickerQueueState<T extends TickerQueueItem> {
  current: T | null;
  currentActive: boolean;
  queue: T[];
  seen: Set<string>;
  elapsed: number;
  holdUntil: number;
  idleHoldUntil: number;
  updatedAt: number | null;
  paused: boolean;
}

export function createTickerQueueState<T extends TickerQueueItem>(paused = false): TickerQueueState<T> {
  return {
    current: null,
    currentActive: false,
    queue: [],
    seen: new Set(),
    elapsed: 0,
    holdUntil: 0,
    idleHoldUntil: 0,
    updatedAt: null,
    paused,
  };
}

function rememberId(seen: Set<string>, id: string) {
  seen.delete(id);
  seen.add(id);
  const oldest = seen.values().next().value;
  if (seen.size > MAX_SEEN_IDS && oldest !== undefined) seen.delete(oldest);
}

function buildLatestSnapshots<T extends TickerQueueItem>(items: readonly T[]): Map<string, T> {
  // Retirement can leave a stale pending copy alongside the terminal snapshot.
  const snapshots = new Map<string, T>();
  for (const item of items) {
    const previous = snapshots.get(item.id);
    if (
      !previous ||
      (previous.isPending && !item.isPending) ||
      (previous.isPending === item.isPending && item.timestamp >= previous.timestamp)
    ) {
      snapshots.set(item.id, item);
    }
  }
  return snapshots;
}

function refreshSnapshot<T extends TickerQueueItem>(item: T, snapshots: Map<string, T>): T {
  const latest = snapshots.get(item.id);
  return latest && (item.isPending || !latest.isPending) ? latest : item;
}

function enqueueBounded<T extends TickerQueueItem>(
  queue: T[],
  item: T,
  liveIds: ReadonlySet<string>,
) {
  if (queue.length >= MAX_QUEUE_SIZE) {
    const settledIdx = queue.findIndex((queued) => !queued.isPending || !liveIds.has(queued.id));
    queue.splice(settledIdx >= 0 ? settledIdx : 0, 1);
  }
  queue.push(item);
}

export interface TickerStepResult<T extends TickerQueueItem> {
  currentItem: T | null;
  queuedCount: number;
  nextDelayMs: number;
}

/** 推进一次调度播报队列状态机（纯时间驱动，便于单元测试与精确控制停留节奏）。 */
export function advanceTickerQueue<T extends TickerQueueItem>(
  state: TickerQueueState<T>,
  items: readonly T[],
  liveIds: ReadonlySet<string>,
  collapsed: boolean,
  nowMs: number,
  options: TickerQueueOptions = {},
): TickerStepResult<T> {
  const minDwellMs = options.minDwellMs ?? TICKER_MIN_DWELL_MS;
  const idleHoldMs = Math.max(minDwellMs, options.idleHoldMs ?? TICKER_IDLE_HOLD_MS);
  const pauseAdvance = Boolean(options.pauseAdvance);

  if (state.current && state.updatedAt !== null && !state.paused) {
    state.elapsed += Math.max(0, nowMs - state.updatedAt);
  }
  state.updatedAt = nowMs;

  const show = (item: T | null) => {
    state.current = item;
    state.currentActive = Boolean(item && item.isPending && liveIds.has(item.id));
    state.elapsed = 0;
    state.holdUntil = item ? minDwellMs : 0;
    state.idleHoldUntil = item ? (state.currentActive ? minDwellMs : idleHoldMs) : 0;
    state.updatedAt = nowMs;
    if (item) rememberId(state.seen, item.id);
  };

  const snapshots = buildLatestSnapshots(items);
  if (state.current) {
    const wasActive = state.currentActive;
    const wasPending = state.current.isPending;
    const previousModel = state.current.responseModel;
    state.current = refreshSnapshot(state.current, snapshots);
    const isNowActive = state.current.isPending && liveIds.has(state.current.id);
    state.currentActive = isNowActive;

    if ((wasActive && !isNowActive) || (wasPending && !state.current.isPending)) {
      state.holdUntil = Math.max(state.holdUntil, state.elapsed + minDwellMs);
      state.idleHoldUntil = Math.max(state.idleHoldUntil, state.elapsed + idleHoldMs);
    } else if (state.current.responseModel && state.current.responseModel !== previousModel) {
      state.holdUntil = Math.max(state.holdUntil, state.elapsed + minDwellMs);
      state.idleHoldUntil = Math.max(state.idleHoldUntil, state.elapsed + minDwellMs);
    }
  }

  state.queue = state.queue.map((queued) => refreshSnapshot(queued, snapshots));

  const liveItems = [...snapshots.values()]
    .filter((item) => liveIds.has(item.id))
    .sort((a, b) => a.timestamp - b.timestamp);

  for (const item of liveItems) {
    if (
      state.seen.has(item.id) ||
      state.current?.id === item.id ||
      state.queue.some((queued) => queued.id === item.id)
    ) {
      continue;
    }
    rememberId(state.seen, item.id);
    if (!state.current && !state.queue.length && !collapsed) {
      show(item);
    } else {
      enqueueBounded(state.queue, item, liveIds);
    }
  }

  const effectivePaused = collapsed || (pauseAdvance && state.current !== null);
  state.paused = effectivePaused;

  let nextDelayMs = Infinity;
  if (!effectivePaused) {
    const fallback = liveItems.find((item) => item.isPending && item.id !== state.current?.id) ?? null;
    if (!state.current) {
      if (!collapsed) {
        const next = state.queue.shift() ?? fallback;
        if (next) show(next);
      }
    } else if (state.queue.length > 0) {
      const remain = state.holdUntil - state.elapsed;
      if (remain <= 0) show(state.queue.shift()!);
      else nextDelayMs = remain;
    } else if (!state.currentActive) {
      if (fallback) {
        const remain = state.holdUntil - state.elapsed;
        if (remain <= 0) show(fallback);
        else nextDelayMs = remain;
      } else {
        const remain = state.idleHoldUntil - state.elapsed;
        if (remain <= 0) show(null);
        else nextDelayMs = remain;
      }
    }
  }

  // 刚切到新项后如果后面还有队列或该项本身已终态，立即计算下一次切换定时
  if (!effectivePaused && state.current && !Number.isFinite(nextDelayMs)) {
    if (state.queue.length > 0) {
      nextDelayMs = Math.max(0, state.holdUntil - state.elapsed);
    } else if (!state.currentActive) {
      nextDelayMs = Math.max(0, state.idleHoldUntil - state.elapsed);
    }
  }

  return {
    currentItem: state.current,
    queuedCount: state.queue.length,
    nextDelayMs,
  };
}

/** Inputs should be memoized; collapsed or hover-paused time does not count toward dwell. */
export function useTickerQueue<T extends TickerQueueItem>(
  items: T[],
  liveIds: ReadonlySet<string>,
  collapsed: boolean,
  options?: TickerQueueOptions,
): { currentItem: T | null; queuedCount: number } {
  const pauseAdvance = Boolean(options?.pauseAdvance);
  const minDwellMs = options?.minDwellMs ?? TICKER_MIN_DWELL_MS;
  const idleHoldMs = options?.idleHoldMs ?? TICKER_IDLE_HOLD_MS;

  const stateRef = useRef<TickerQueueState<T>>(createTickerQueueState(collapsed));
  const [view, setView] = useState<{ currentItem: T | null; queuedCount: number }>({
    currentItem: null,
    queuedCount: 0,
  });

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const run = () => {
      const step = advanceTickerQueue(stateRef.current, items, liveIds, collapsed, performance.now(), {
        pauseAdvance,
        minDwellMs,
        idleHoldMs,
      });
      setView((previous) =>
        previous.currentItem === step.currentItem && previous.queuedCount === step.queuedCount
          ? previous
          : { currentItem: step.currentItem, queuedCount: step.queuedCount },
      );
      if (Number.isFinite(step.nextDelayMs)) {
        timer = setTimeout(run, Math.max(0, Math.ceil(step.nextDelayMs)));
      }
    };
    run();
    return () => {
      if (timer !== undefined) clearTimeout(timer);
    };
  }, [items, liveIds, collapsed, pauseAdvance, minDwellMs, idleHoldMs]);

  return view;
}

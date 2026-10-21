import { useEffect, useRef, useState } from "react";

export interface TickerQueueItem {
  id: string;
  isPending: boolean;
  timestamp: number;
  responseModel: string;
}

const MIN_DWELL_MS = 1000;
const PENDING_DEBOUNCE_MS = 300;
const MAX_QUEUE_SIZE = 30;
const MAX_SEEN_IDS = 100;

interface QueueState<T> {
  current: T | null;
  pending: T | null;
  queue: T[];
  seen: Set<string>;
  elapsed: number;
  modelVisibleAt: number | null;
  updatedAt: number | null;
  paused: boolean;
}

/** Inputs should be memoized; collapsed time does not count toward dwell. */
export function useTickerQueue<T extends TickerQueueItem>(
  items: T[],
  liveIds: ReadonlySet<string>,
  collapsed: boolean,
): { currentItem: T | null; queuedCount: number } {
  const stateRef = useRef<QueueState<T>>({
    current: null, pending: null, queue: [], seen: new Set(),
    elapsed: 0, modelVisibleAt: null, updatedAt: null, paused: collapsed,
  });
  const [view, setView] = useState<{ currentItem: T | null; queuedCount: number }>({
    currentItem: null, queuedCount: 0,
  });

  useEffect(() => {
    const state = stateRef.current;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const accountTime = () => {
      const now = performance.now();
      if (state.current && state.updatedAt !== null && !state.paused) {
        state.elapsed += Math.max(0, now - state.updatedAt);
      }
      state.updatedAt = now;
    };
    const remember = (id: string) => {
      state.seen.delete(id);
      state.seen.add(id);
      const oldest = state.seen.values().next().value;
      if (state.seen.size > MAX_SEEN_IDS && oldest !== undefined) state.seen.delete(oldest);
    };
    const show = (item: T | null) => {
      state.current = item;
      state.pending = item?.isPending ? item : null;
      state.elapsed = 0;
      state.modelVisibleAt = item?.responseModel ? 0 : null;
      state.updatedAt = performance.now();
      if (item) remember(item.id);
    };
    accountTime();
    state.paused = collapsed;

    // Retirement can leave a stale pending copy alongside the terminal snapshot.
    const snapshots = new Map<string, T>();
    for (const item of items) {
      const previous = snapshots.get(item.id);
      if (!previous || (previous.isPending && !item.isPending)
        || (previous.isPending === item.isPending && item.timestamp >= previous.timestamp)) {
        snapshots.set(item.id, item);
      }
    }
    const refresh = (item: T): T => {
      const latest = snapshots.get(item.id);
      return latest && (item.isPending || !latest.isPending) ? latest : item;
    };
    if (state.current) {
      const previousModel = state.current.responseModel;
      state.current = refresh(state.current);
      if (state.current.responseModel !== previousModel) {
        state.modelVisibleAt = state.current.responseModel ? state.elapsed : null;
      }
      if (state.current.isPending) state.pending = state.current;
      else if (state.pending) {
        // Completion debounce must not hide metadata already reported for this request.
        state.pending = { ...state.pending, ...state.current };
      }
    }
    state.queue = liveIds.size ? state.queue.map(refresh) : [];
    const liveItems = [...snapshots.values()]
      .filter((item) => liveIds.has(item.id))
      .sort((a, b) => a.timestamp - b.timestamp);
    for (const item of liveItems) {
      if (state.seen.has(item.id) || state.current?.id === item.id
        || state.queue.some((queued) => queued.id === item.id)) continue;
      remember(item.id);
      if (!state.current && !state.queue.length && !collapsed) show(item);
      else if (state.queue.length < MAX_QUEUE_SIZE) state.queue.push(item);
    }

    const needsTransition = () => state.queue.length > 0 || (state.current !== null
      && (!liveIds.has(state.current.id) || !state.current.isPending));
    // A late upstream receipt gets its own dwell, without replaying the request transition.
    const remainingDwell = () => Math.max(
      MIN_DWELL_MS - state.elapsed,
      state.modelVisibleAt === null ? 0 : MIN_DWELL_MS - (state.elapsed - state.modelVisibleAt),
    );
    const tick = () => {
      accountTime();
      if (!collapsed && (!state.current
        || (remainingDwell() <= 0 && needsTransition()))) {
        const fallback = liveItems.find((item) => item.isPending && item.id !== state.current?.id);
        show(state.queue.shift() ?? fallback ?? null);
      }
      const current = state.current;
      const debouncing = current !== null && !current.isPending && state.pending !== null
        && state.elapsed < PENDING_DEBOUNCE_MS;
      const currentItem = debouncing ? state.pending : current;
      const queuedCount = state.queue.length;
      setView((previous) => previous.currentItem === currentItem && previous.queuedCount === queuedCount
        ? previous : { currentItem, queuedCount });
      if (collapsed || !current) return;

      let delay = debouncing ? PENDING_DEBOUNCE_MS - state.elapsed : Infinity;
      if (needsTransition() && remainingDwell() > 0) {
        delay = Math.min(delay, remainingDwell());
      }
      if (Number.isFinite(delay)) timer = setTimeout(tick, delay);
    };
    tick();
    return () => {
      if (timer !== undefined) clearTimeout(timer);
    };
  }, [items, liveIds, collapsed]);

  return view;
}

import { BYTES_PER_MIB } from '../../utils/format.ts';
import type { CustomDateRange, UsageFilter, UsageStats } from '../../types/ipc';

export const USAGE_REFRESH_DEFAULT_SECONDS = 60;

export function allUsageValues(values: readonly string[]) {
  return !values.length || values.includes('all');
}

export function usageFilterFor(selectedSources: string[], selectedModels: string[]): UsageFilter | null {
  const sourcesAll = allUsageValues(selectedSources);
  const modelsAll = allUsageValues(selectedModels);
  return sourcesAll && modelsAll
    ? null
    : { sources: sourcesAll ? [] : selectedSources, models: modelsAll ? [] : selectedModels };
}

interface UsageQuery {
  timeRange: string;
  custom: CustomDateRange | null;
  filter: UsageFilter | null;
}

function normalizeUsageFilterValues(
  items?: readonly string[] | null,
  single?: string | null
): string[] {
  const merged: string[] = [];
  if (single) merged.push(single);
  if (items) merged.push(...items);
  const cleaned: string[] = [];
  for (const raw of merged) {
    const trimmed = raw.trim();
    if (!trimmed) continue;
    if (trimmed.toLowerCase() === 'all') return [];
    cleaned.push(trimmed.toLowerCase());
  }
  return [...new Set(cleaned)].sort();
}

export function toggleMultiFilterItem(prev: readonly string[], key: string): string[] {
  if (key === 'all') return ['all'];
  const withoutAll = prev.filter((k) => k !== 'all');
  if (withoutAll.includes(key)) {
    const next = withoutAll.filter((k) => k !== key);
    return next.length === 0 ? ['all'] : next;
  }
  return [...withoutAll, key];
}

export function toggleMultiFilterBatch(prev: readonly string[], keys: readonly string[]): string[] {
  const validKeys = keys.filter((k) => k && k !== 'all');
  if (validKeys.length === 0) return [...prev];
  const withoutAll = prev.filter((k) => k !== 'all');
  const selected = new Set(withoutAll);
  const allSelected = validKeys.every((k) => selected.has(k));
  if (allSelected) {
    const removeSet = new Set(validKeys);
    const next = withoutAll.filter((k) => !removeSet.has(k));
    return next.length === 0 ? ['all'] : next;
  }
  for (const key of validKeys) selected.add(key);
  return [...selected];
}

export function usageQueryKey(query: UsageQuery, now = new Date()): string {
  const { timeRange, custom, filter } = query;
  const dayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const dayEnd = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  return JSON.stringify([
    timeRange,
    custom && [custom.start_date, custom.end_date, custom.start_time, custom.end_time, custom.follow_now],
    normalizeUsageFilterValues(filter?.sources),
    normalizeUsageFilterValues(filter?.models, filter?.model),
    Intl.DateTimeFormat().resolvedOptions().timeZone, now.getTimezoneOffset(),
    dayStart.getTime(), dayEnd.getTime(),
  ]);
}

interface UsageView {
  key: string | null;
  stats: UsageStats | null;
  error: string | null;
  loading: boolean;
}

const emptyUsageView = (): UsageView => ({ key: null, stats: null, error: null, loading: false });

export interface UsageDisplaySnapshot {
  stats: UsageStats;
  timeRange: string;
}

export function resolveUsageDisplayState(
  queryKey: string,
  timeRange: string,
  usageView: UsageView,
  cachedStats: UsageStats | null,
  isPageVisible: boolean,
  previousDisplay: UsageDisplaySnapshot | null
): {
  stats: UsageStats | null;
  chartTimeRange: string;
  loadError: string | null;
  isLoading: boolean;
  nextDisplay: UsageDisplaySnapshot | null;
} {
  const matchesQuery = usageView.key === queryKey;
  const exactStats = matchesQuery ? usageView.stats : cachedStats;
  const isLoading = !matchesQuery || usageView.loading;
  const loadError = matchesQuery ? usageView.error : null;

  let nextDisplay = previousDisplay;
  if (exactStats) {
    nextDisplay = { stats: exactStats, timeRange };
  } else if (
    (!isPageVisible && !usageView.loading && !usageView.key) ||
    (matchesQuery && !usageView.loading)
  ) {
    nextDisplay = null;
  }

  const stats = exactStats ?? (isLoading ? nextDisplay?.stats : null) ?? null;
  const chartTimeRange = exactStats || !isLoading ? timeRange : (nextDisplay?.timeRange ?? timeRange);
  return { stats, chartTimeRange, loadError, isLoading, nextDisplay };
}

interface Request {
  query: UsageQuery;
  key: string;
  force: boolean;
  generation: number;
  done: Promise<void>;
  settle: () => void;
}

const MAX_CACHE_ENTRIES = 3;
const MAX_CACHE_BYTES = BYTES_PER_MIB;
const HIDDEN_RELEASE_MS = 30_000;
const detachedUsageListener = () => {};

/** Only summaries live here; the backend owns scan throttling and freshness. */
export class UsageStatsController {
  private load: (query: UsageQuery, force: boolean) => Promise<UsageStats | null>;
  private listener: ((view: UsageView) => void) | null = null;
  private view = emptyUsageView();
  private cache = new Map<string, { stats: UsageStats; bytes: number }>();
  private cacheBytes = 0;
  private revision: string | undefined;
  private generation = 0;
  private running: Request | null = null;
  private pending: Request | null = null;
  private visible = true;
  private releaseTimer: ReturnType<typeof setTimeout> | undefined;

  constructor(load: (query: UsageQuery, force: boolean) => Promise<UsageStats | null>) {
    this.load = load;
  }

  // Reconnecting also supports React's effect cleanup/setup replay without a second in-flight RPC.
  connect(listener: (view: UsageView) => void): void {
    this.listener = listener;
    if (this.visible) {
      clearTimeout(this.releaseTimer);
      this.releaseTimer = undefined;
    } else {
      this.scheduleRelease();
    }
    this.publish(this.view);
  }

  disconnect(listener?: (view: UsageView) => void): void {
    if (!listener || this.listener === listener) {
      this.listener = detachedUsageListener;
      this.scheduleRelease();
    }
  }

  getView(): UsageView {
    return this.view;
  }

  isBusy(): boolean {
    return this.running !== null || this.pending !== null;
  }

  preload(query: UsageQuery): Promise<void> {
    if (!this.visible) return Promise.resolve();
    if (!this.listener) this.listener = detachedUsageListener;
    if (this.listener === detachedUsageListener) this.scheduleRelease();
    const key = usageQueryKey(query);
    if (this.cache.has(key)) return Promise.resolve();
    return this.request(query, false);
  }

  private publish(view: UsageView): void {
    this.view = view;
    this.listener?.(view);
  }

  private clearCache(): void {
    this.cache.clear();
    this.cacheBytes = 0;
    this.revision = undefined;
  }

  private remember(key: string, stats: UsageStats): void {
    if (this.revision !== stats.pricing_revision) this.clearCache();
    this.revision = stats.pricing_revision;
    const previous = this.cache.get(key);
    if (previous) {
      this.cache.delete(key);
      this.cacheBytes -= previous.bytes;
    }
    // Estimate UTF-16 storage conservatively, once per insertion, never during rendering.
    const bytes = (JSON.stringify(stats).length + key.length) * 2 + 1024;
    if (bytes > MAX_CACHE_BYTES) return;
    while (this.cache.size >= MAX_CACHE_ENTRIES || this.cacheBytes + bytes > MAX_CACHE_BYTES) {
      const oldest = this.cache.keys().next().value!;
      this.cacheBytes -= this.cache.get(oldest)!.bytes;
      this.cache.delete(oldest);
    }
    this.cache.set(key, { stats, bytes });
    this.cacheBytes += bytes;
  }

  // Read-only render lookup avoids a skeleton/unmount before the selection effect runs.
  peek(key: string): UsageStats | null {
    return this.cache.get(key)?.stats ?? null;
  }

  request(query: UsageQuery, force = false): Promise<void> {
    if (!this.listener || !this.visible) return Promise.resolve();
    const key = usageQueryKey(query);
    if (!force) {
      if (this.pending?.key === key) return this.pending.done;
      if (!this.pending && this.running?.key === key && this.running.generation === this.generation) {
        return this.running.done;
      }
    }

    // Superseded callers settle immediately; there is no growing list of promise waiters.
    force ||= this.pending?.force ?? false;
    this.pending?.settle();
    this.pending = null;
    if (force) this.clearCache();
    const cached = this.cache.get(key);
    if (cached) {
      this.cache.delete(key);
      this.cache.set(key, cached);
    }
    const sameQuery = this.view.key === key;
    this.publish({
      key,
      stats: sameQuery ? this.view.stats : cached?.stats ?? null,
      error: sameQuery ? this.view.error : null,
      loading: true,
    });
    let settle!: () => void;
    const done = new Promise<void>((resolve) => { settle = resolve; });
    const request: Request = { query, key, force, generation: ++this.generation, done, settle };
    if (this.running) this.pending = request;
    else void this.run(request);
    return done;
  }

  private isCurrent(request: Request): boolean {
    return !!this.listener && this.visible && request.generation === this.generation;
  }

  private async run(request: Request): Promise<void> {
    this.running = request;
    try {
      const stats = await this.load(request.query, request.force);
      if (!this.isCurrent(request)) return;
      if (stats) {
        this.remember(request.key, stats);
        this.publish({ key: request.key, stats, error: null, loading: false });
      } else {
        this.publish({ ...this.view, error: '', loading: false });
      }
    } catch (error) {
      if (this.isCurrent(request)) {
        this.publish({
          ...this.view,
          error: error instanceof Error ? error.message : typeof error === 'string' ? error : '',
          loading: false,
        });
      }
    } finally {
      request.settle();
      this.running = null;
      const next = this.pending;
      this.pending = null;
      if (next && this.listener && this.visible) void this.run(next);
      else next?.settle();
    }
  }

  private invalidate(): void {
    this.generation++;
    this.pending?.settle();
    this.pending = null;
    this.running?.settle();
  }

  setVisible(visible: boolean): void {
    if (this.visible === visible) return;
    this.visible = visible;
    if (visible) {
      if (this.listener !== detachedUsageListener) {
        clearTimeout(this.releaseTimer);
        this.releaseTimer = undefined;
      }
      return;
    }
    if (!this.listener) return;
    this.invalidate();
    this.publish({ ...this.view, loading: false });
    this.scheduleRelease();
  }

  private scheduleRelease(): void {
    if (this.releaseTimer !== undefined) return;
    this.releaseTimer = setTimeout(() => {
      this.releaseTimer = undefined;
      // End the grace period without freeing the in-flight slot or accepting its late result.
      this.invalidate();
      if (this.listener === detachedUsageListener) this.listener = null;
      this.clearCache();
      this.publish(emptyUsageView());
    }, HIDDEN_RELEASE_MS);
  }

  dispose(): void {
    this.listener = null;
    clearTimeout(this.releaseTimer);
    this.releaseTimer = undefined;
    this.invalidate();
    this.clearCache();
    this.view = emptyUsageView();
    // Keep the in-flight slot until IPC settles, but never publish its obsolete response.
  }
}

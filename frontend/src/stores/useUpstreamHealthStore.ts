import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { UpstreamHealthStatus } from '../types/ipc';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { useModelStore } from './useModelStore';

const AUTO_FOCUS_RETRY_COOLDOWN_MS = 10_000;

function checkedAt(status: UpstreamHealthStatus | null): number {
  return status?.last_checked_at ?? 0;
}

interface UpstreamHealthState {
  status: UpstreamHealthStatus | null;
  isRetrying: boolean;
  lastAutoRetryAt: number;
  fetchStatus: () => Promise<UpstreamHealthStatus>;
  applyStatus: (status: UpstreamHealthStatus) => void;
  retrySync: () => Promise<UpstreamHealthStatus | null>;
  maybeAutoRetryOnFocus: () => Promise<boolean>;
}

export function isUpstreamHealthIssue(status: UpstreamHealthStatus | null | undefined): boolean {
  return Boolean(status && status.status && status.status !== 'healthy' && status.kind !== 'healthy');
}

export const useUpstreamHealthStore = create<UpstreamHealthState>()((set, get) => {
  const healthReads = createLatestRequestGuard();

  return {
    status: null,
    isRetrying: false,
    lastAutoRetryAt: 0,

    fetchStatus: async () => {
      const request = healthReads.next();
      const next = await StudioApi.getUpstreamHealth();
      if (healthReads.isCurrent(request)) get().applyStatus(next);
      return get().status ?? next;
    },

    applyStatus: (next) => {
      if (!next || !next.status || typeof next.status !== 'string' || checkedAt(next) < checkedAt(get().status)) return;
      // 切换目录账号时健康检查时间可能不变，事件仍须使之前的读取失效。
      healthReads.invalidate();
      set({ status: next });
    },

    retrySync: async () => {
      if (get().isRetrying) return null;
      const previous = get().status;
      set({ isRetrying: true });
      try {
        const next = await StudioApi.retryUpstreamSync();
        const current = get().status;
        if (checkedAt(next) < checkedAt(current)) return null;
        if (current === previous || checkedAt(next) > checkedAt(current)) get().applyStatus(next);
        const status = get().status;
        if (status && !isUpstreamHealthIssue(status)) {
          void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
        }
        return status;
      } finally {
        set({ isRetrying: false });
      }
    },

    maybeAutoRetryOnFocus: async () => {
      const state = get();
      if (!isUpstreamHealthIssue(state.status) || state.isRetrying) {
        return false;
      }
      const now = Date.now();
      if (now - state.lastAutoRetryAt < AUTO_FOCUS_RETRY_COOLDOWN_MS) {
        return false;
      }
      set({ lastAutoRetryAt: now });
      const next = await get().retrySync();
      return Boolean(next && !isUpstreamHealthIssue(next));
    },
  };
});

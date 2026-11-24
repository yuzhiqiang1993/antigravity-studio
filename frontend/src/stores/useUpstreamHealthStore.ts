import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { UpstreamHealthStatus } from '../types/ipc';
import { useModelStore } from './useModelStore';

const AUTO_FOCUS_RETRY_COOLDOWN_MS = 10_000;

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

export const useUpstreamHealthStore = create<UpstreamHealthState>()((set, get) => ({
  status: null,
  isRetrying: false,
  lastAutoRetryAt: 0,

  fetchStatus: async () => {
    const next = await StudioApi.getUpstreamHealth();
    set({ status: next });
    return next;
  },

  applyStatus: (next) => {
    if (!next || typeof next.status !== 'string') return;
    set({ status: next });
  },

  retrySync: async () => {
    if (get().isRetrying) return get().status;
    set({ isRetrying: true });
    try {
      const next = await StudioApi.retryUpstreamSync();
      set({ status: next });
      if (!isUpstreamHealthIssue(next)) {
        void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
      }
      return next;
    } catch (err) {
      console.warn('[UpstreamHealth] retrySync failed:', err);
      return get().status;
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
}));

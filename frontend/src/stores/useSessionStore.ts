import { create } from 'zustand';
import type { SessionItem } from '../types';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { useThemeStore } from './useThemeStore';
import { translateMessage } from '../i18n/lookup';

interface SessionState {
  sessions: SessionItem[];
  sourceDetectionIncomplete: boolean;
  sessionsError: string | null;
  loading: boolean;
  lastFinishedAt: number | null;
  searchQuery: string;

  fetchSessions: () => Promise<void>;
  fetchSessionsAfterMutation: () => Promise<void>;

  setSearchQuery: (query: string) => void;
}

export const useSessionStore = create<SessionState>()((set, get) => {
  let sessionsInFlight: Promise<void> | null = null;
  let sessionsAfterMutation: Promise<void> | null = null;

  return {
    sessions: [],
    sourceDetectionIncomplete: false,
    sessionsError: null,
    loading: false,
    lastFinishedAt: null,
    searchQuery: '',

    fetchSessions: () => {
      if (sessionsInFlight) return sessionsInFlight;
      sessionsInFlight = Promise.resolve()
        .then(() => StudioApi.getSessionsWithStatus())
        .then(({ items, source_detection_incomplete }) => {
          set({ sessions: items, sourceDetectionIncomplete: source_detection_incomplete, sessionsError: null });
        })
        .catch((err) => {
          console.error('[useSessionStore] fetchSessions error:', err);
          const message =
            err?.message ||
            translateMessage(useThemeStore.getState().language, 'storeFetchSessionsFailed');
          set({ sessionsError: message });
          notify.error(message);
        })
        .finally(() => {
          sessionsInFlight = null;
          // 失败也从完成时刻等待下一周期，避免过期状态触发紧循环重试。
          set({ loading: false, lastFinishedAt: Date.now() });
        });
      set({ loading: true });
      return sessionsInFlight;
    },

    fetchSessionsAfterMutation: () => {
      if (sessionsAfterMutation) return sessionsAfterMutation;
      if (!sessionsInFlight) return get().fetchSessions();
      sessionsAfterMutation = sessionsInFlight.then(() => {
        // 等待期间的 mutation 合并为一次补读；补读开始后发生的 mutation 必须再排一轮。
        sessionsAfterMutation = null;
        return get().fetchSessions();
      });
      return sessionsAfterMutation;
    },

    setSearchQuery: (searchQuery) => set({ searchQuery }),
  };
});

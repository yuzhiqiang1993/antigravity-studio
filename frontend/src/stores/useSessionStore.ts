import { create } from 'zustand';
import type { SessionDeleteProgress, SessionItem } from '../types';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { useThemeStore } from './useThemeStore';
import { translateMessage } from '../i18n/lookup';
import {
  normalizeSessionDeletePhase,
  shouldApplySessionDeleteProgress,
  type SessionDeleteTask,
} from '../domain/session/deleteProgress';

interface StartSessionDeleteParams {
  targetIds: string[];
  batch: boolean;
  targetTitle?: string;
}

interface SessionState {
  sessions: SessionItem[];
  sourceDetectionIncomplete: boolean;
  sessionsError: string | null;
  loading: boolean;
  lastFinishedAt: number | null;
  searchQuery: string;
  deleteTask: SessionDeleteTask | null;

  fetchSessions: () => Promise<void>;
  fetchSessionsAfterMutation: () => Promise<void>;

  setSearchQuery: (query: string) => void;
  startDeleteTask: (params: StartSessionDeleteParams) => boolean;
  applyDeleteProgress: (progress: SessionDeleteProgress) => void;
  setDeleteRefreshing: () => void;
  finishDeleteTask: () => void;
}

function createInitialDeleteTask({ targetIds, batch, targetTitle }: StartSessionDeleteParams): SessionDeleteTask {
  const uniqueIds = Array.from(new Set(targetIds));
  return {
    active: true,
    batch,
    targetIds: new Set(uniqueIds),
    targetTitle,
    phase: 'preparing',
    completed: 0,
    total: uniqueIds.length,
  };
}

function nextDeleteTaskFromProgress(
  current: SessionDeleteTask | null,
  progress: SessionDeleteProgress,
): SessionDeleteTask | null {
  if (!current?.active || current.phase === 'refreshing') return null;
  const nextPhase = normalizeSessionDeletePhase(progress.phase);
  if (!nextPhase || nextPhase === 'done' || nextPhase === 'refreshing') return null;
  const nextTotal = progress.total > 0 ? progress.total : current.total;
  const nextCompleted = Math.min(nextTotal, Math.max(0, progress.completed));
  if (!shouldApplySessionDeleteProgress(current, nextPhase, nextCompleted)) return null;
  if (current.phase === nextPhase && current.completed === nextCompleted && current.total === nextTotal) {
    return null;
  }
  return { ...current, phase: nextPhase, completed: nextCompleted, total: nextTotal };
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
    deleteTask: null,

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

    startDeleteTask: (params) => {
      if (get().deleteTask?.active) return false;
      set({ deleteTask: createInitialDeleteTask(params) });
      return true;
    },

    applyDeleteProgress: (progress) => {
      const next = nextDeleteTaskFromProgress(get().deleteTask, progress);
      if (next) set({ deleteTask: next });
    },

    setDeleteRefreshing: () => {
      const current = get().deleteTask;
      if (!current?.active) return;
      set({ deleteTask: { ...current, phase: 'refreshing', completed: current.total } });
    },

    finishDeleteTask: () => {
      if (get().deleteTask) set({ deleteTask: null });
    },
  };
});

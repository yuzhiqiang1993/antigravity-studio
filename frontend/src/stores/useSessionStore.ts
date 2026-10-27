import { create } from 'zustand';
import type { SessionItem } from '../types';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';

export interface SessionState {
  sessions: SessionItem[];
  sourceDetectionIncomplete: boolean;
  sessionsError: string | null;
  loading: boolean;
  lastFinishedAt: number | null;
  activeHostFilter: string;
  selectedWorkspace: string;
  searchQuery: string;
  suggestedTitles: string[];
  isGeneratingAiTitles: boolean;
  isRenameModalOpen: boolean;
  currentEditingSession: SessionItem | null;

  fetchSessions: () => Promise<void>;
  fetchSessionsAfterMutation: () => Promise<void>;
  renameSession: (id: string, newTitle: string) => Promise<void>;
  generateAiTitles: (id: string, rejectedTitles?: string[]) => Promise<string[]>;
  deleteSession: (id: string) => Promise<void>;

  setActiveHostFilter: (filter: string) => void;
  setSelectedWorkspace: (workspace: string) => void;
  setSearchQuery: (query: string) => void;
  setRenameModalOpen: (open: boolean) => void;
  setCurrentEditingSession: (session: SessionItem | null) => void;
}

let sessionsInFlight: Promise<void> | null = null;
let sessionsAfterMutation: Promise<void> | null = null;

export const useSessionStore = create<SessionState>()((set, get) => ({
  sessions: [],
  sourceDetectionIncomplete: false,
  sessionsError: null,
  loading: false,
  lastFinishedAt: null,
  activeHostFilter: 'all',
  selectedWorkspace: 'all',
  searchQuery: '',
  suggestedTitles: [],
  isGeneratingAiTitles: false,
  isRenameModalOpen: false,
  currentEditingSession: null,

  fetchSessions: () => {
    if (sessionsInFlight) return sessionsInFlight;
    sessionsInFlight = Promise.resolve()
      .then(() => StudioApi.getSessionsWithStatus())
      .then(({ items, source_detection_incomplete }) => {
        set({ sessions: items, sourceDetectionIncomplete: source_detection_incomplete, sessionsError: null });
      })
      .catch((err) => {
        console.error('[useSessionStore] fetchSessions error:', err);
        const message = err?.message || '获取会话列表失败';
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

  renameSession: async (id: string, newTitle: string) => {
    set((state) => ({
      sessions: state.sessions.map((s) =>
        s.id === id ? { ...s, title: newTitle } : s
      ),
      isRenameModalOpen: false,
      currentEditingSession: null,
    }));
  },

  generateAiTitles: async (id: string, rejectedTitles: string[] = []) => {
    set({ isGeneratingAiTitles: true });
    try {
      const candidates = await StudioApi.generateSessionTitles(id, rejectedTitles);
      set({ suggestedTitles: candidates, isGeneratingAiTitles: false });
      return candidates;
    } catch (e) {
      set({ isGeneratingAiTitles: false });
      return [];
    }
  },

  deleteSession: async (id: string) => {
    set((state) => ({
      sessions: state.sessions.filter((s) => s.id !== id),
    }));
  },

  setActiveHostFilter: (activeHostFilter) => set({ activeHostFilter }),
  setSelectedWorkspace: (selectedWorkspace) => set({ selectedWorkspace }),
  setSearchQuery: (searchQuery) => set({ searchQuery }),
  setRenameModalOpen: (isRenameModalOpen) => set({ isRenameModalOpen }),
  setCurrentEditingSession: (currentEditingSession) => set({ currentEditingSession }),
}));

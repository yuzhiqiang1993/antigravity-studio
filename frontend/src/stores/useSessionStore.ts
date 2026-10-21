import { create } from 'zustand';
import type { SessionItem } from '../types';
import { StudioApi } from '../ipc/bindings';

export interface SessionState {
  sessions: SessionItem[];
  activeHostFilter: string;
  selectedWorkspace: string;
  searchQuery: string;
  suggestedTitles: string[];
  isGeneratingAiTitles: boolean;
  isRenameModalOpen: boolean;
  currentEditingSession: SessionItem | null;

  fetchSessions: () => Promise<void>;
  renameSession: (id: string, newTitle: string) => Promise<void>;
  generateAiTitles: (id: string, rejectedTitles?: string[]) => Promise<string[]>;
  deleteSession: (id: string) => Promise<void>;

  setActiveHostFilter: (filter: string) => void;
  setSelectedWorkspace: (workspace: string) => void;
  setSearchQuery: (query: string) => void;
  setRenameModalOpen: (open: boolean) => void;
  setCurrentEditingSession: (session: SessionItem | null) => void;
}

export const useSessionStore = create<SessionState>()((set, _get) => ({
  sessions: [],
  activeHostFilter: 'all',
  selectedWorkspace: 'all',
  searchQuery: '',
  suggestedTitles: [],
  isGeneratingAiTitles: false,
  isRenameModalOpen: false,
  currentEditingSession: null,

  fetchSessions: async () => {
    try {
      const list = await StudioApi.getSessions();
      set({ sessions: list });
    } catch (e) {
      console.error('[useSessionStore] fetchSessions error:', e);
    }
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

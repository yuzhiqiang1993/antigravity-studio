import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import type { StudioAnnouncement, StudioAnnouncementPayload } from '../types/ipc';
import { announcementReadToken } from '../domain/announcements/announcementLogic';

const READ_STORAGE_KEY = 'studio:read_announcements:v2';
const LEGACY_DISMISSED_KEY = 'studio:dismissed_announcements:v1';
const QUIET_SIDEBAR_KEY = 'studio:quiet_announcement_sidebar:v1';

function readStoredTokens(): string[] {
  try {
    const tokens = new Set<string>();
    for (const key of [LEGACY_DISMISSED_KEY, READ_STORAGE_KEY]) {
      const raw = window.localStorage.getItem(key);
      if (!raw) continue;
      const parsed: unknown = JSON.parse(raw);
      if (Array.isArray(parsed)) {
        for (const item of parsed) {
          if (typeof item === 'string' && item) tokens.add(item);
        }
      }
    }
    return Array.from(tokens).slice(-80);
  } catch {
    return [];
  }
}

function persistReadTokens(tokens: readonly string[]) {
  try {
    window.localStorage.setItem(READ_STORAGE_KEY, JSON.stringify(tokens.slice(-80)));
  } catch {
    // 受限环境下忽略持久化失败
  }
}

function readQuietSidebar(): boolean {
  try {
    return window.localStorage.getItem(QUIET_SIDEBAR_KEY) === '1';
  } catch {
    return false;
  }
}

function persistQuietSidebar(value: boolean) {
  try {
    window.localStorage.setItem(QUIET_SIDEBAR_KEY, value ? '1' : '0');
  } catch {
    // 受限环境下忽略持久化失败
  }
}

interface AnnouncementState {
  items: StudioAnnouncement[];
  resetSummary: StudioAnnouncementPayload | undefined;
  loading: boolean;
  loaded: boolean;
  dialogOpen: boolean;
  readTokens: string[];
  quietSidebar: boolean;
  loadFeed: (force?: boolean) => Promise<void>;
  openDialog: () => void;
  closeDialog: () => void;
  markAllRead: () => void;
  markItemRead: (item: StudioAnnouncement) => void;
  setQuietSidebar: (quiet: boolean) => void;
}

let inFlightLoad: Promise<void> | null = null;

export const useAnnouncementStore = create<AnnouncementState>((set, get) => ({
  items: [],
  resetSummary: undefined,
  loading: false,
  loaded: false,
  dialogOpen: false,
  readTokens: readStoredTokens(),
  quietSidebar: readQuietSidebar(),

  loadFeed: async (force = false) => {
    if (inFlightLoad && !force) return inFlightLoad;
    set({ loading: true });
    const task = StudioApi.getStudioAnnouncementFeed(force)
      .then((feed) => {
        set({
          items: Array.isArray(feed.items) ? feed.items : [],
          resetSummary: feed.reset_summary,
          loaded: true,
        });
      })
      .finally(() => {
        set({ loading: false });
        if (inFlightLoad === task) inFlightLoad = null;
      });
    inFlightLoad = task;
    return task;
  },

  openDialog: () => {
    set({ dialogOpen: true });
    if (!get().loaded) {
      void get().loadFeed(false);
    }
  },

  closeDialog: () => set({ dialogOpen: false }),

  markAllRead: () => {
    const { items, readTokens } = get();
    if (items.length === 0) return;
    const next = new Set(readTokens);
    for (const item of items) {
      next.add(announcementReadToken(item));
    }
    const merged = Array.from(next).slice(-80);
    persistReadTokens(merged);
    set({ readTokens: merged });
  },

  markItemRead: (item) => {
    const token = announcementReadToken(item);
    const current = get().readTokens;
    if (current.includes(token)) return;
    const merged = [...current, token].slice(-80);
    persistReadTokens(merged);
    set({ readTokens: merged });
  },

  setQuietSidebar: (quiet) => {
    persistQuietSidebar(quiet);
    set({ quietSidebar: quiet });
  },
}));

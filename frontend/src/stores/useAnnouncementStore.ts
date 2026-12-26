import { create } from 'zustand';
import { useThemeStore } from './useThemeStore';
import { StudioApi } from '../ipc/bindings';
import type { StudioAnnouncement, StudioAnnouncementPayload } from '../types/ipc';
import { announcementReadToken } from '../domain/announcements/announcementLogic';

const READ_STORAGE_KEY = 'studio:read_announcements:v2';
const LEGACY_DISMISSED_KEY = 'studio:dismissed_announcements:v1';
const AUTO_POPUP_STORAGE_KEY = 'studio:auto_popup_announcements:v1';
const QUIET_SIDEBAR_KEY = 'studio:quiet_announcement_sidebar:v1';

function readTokenList(keys: readonly string[]): string[] {
  try {
    const tokens = new Set<string>();
    for (const key of keys) {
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

function persistTokenList(storageKey: string, tokens: readonly string[]) {
  try {
    window.localStorage.setItem(storageKey, JSON.stringify(tokens.slice(-80)));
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
  autoPopupTokens: string[];
  quietSidebar: boolean;
  loadFeed: (force?: boolean) => Promise<void>;
  openDialog: () => void;
  openForImportantAutoPopup: (tokens: readonly string[]) => void;
  closeDialog: () => void;
  markAllRead: () => void;
  markItemRead: (item: StudioAnnouncement) => void;
  setQuietSidebar: (quiet: boolean) => void;
}

let inFlightLoad: Promise<void> | null = null;
let feedLanguage: string | undefined;

export const useAnnouncementStore = create<AnnouncementState>((set, get) => ({
  items: [],
  resetSummary: undefined,
  loading: false,
  loaded: false,
  dialogOpen: false,
  readTokens: readTokenList([LEGACY_DISMISSED_KEY, READ_STORAGE_KEY]),
  autoPopupTokens: readTokenList([AUTO_POPUP_STORAGE_KEY]),
  quietSidebar: readQuietSidebar(),

  loadFeed: async (force = false) => {
    const language = useThemeStore.getState().language;
    const changed = language !== feedLanguage;
    if (!changed && inFlightLoad && !force) return inFlightLoad;
    feedLanguage = language;
    set(changed ? { loading: true, loaded: false, items: [], resetSummary: undefined } : { loading: true });
    const task = StudioApi.getStudioAnnouncementFeed(force)
      .then((feed) => {
        // 切换语言或手动刷新时，旧请求晚到不能覆盖当前列表。
        if (inFlightLoad !== task || useThemeStore.getState().language !== language) return;
        set({
          items: Array.isArray(feed.items) ? feed.items : [],
          resetSummary: feed.reset_summary,
          loaded: true,
        });
      })
      .finally(() => {
        if (inFlightLoad !== task) return;
        inFlightLoad = null;
        set({ loading: false });
      });
    inFlightLoad = task;
    return task;
  },

  openDialog: () => {
    set({ dialogOpen: true });
    void get().loadFeed(false);
  },

  openForImportantAutoPopup: (tokens) => {
    if (tokens.length === 0) return;
    const next = new Set(get().autoPopupTokens);
    for (const token of tokens) {
      if (token) next.add(token);
    }
    const merged = Array.from(next).slice(-80);
    persistTokenList(AUTO_POPUP_STORAGE_KEY, merged);
    set({ autoPopupTokens: merged, dialogOpen: true });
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
    persistTokenList(READ_STORAGE_KEY, merged);
    set({ readTokens: merged });
  },

  markItemRead: (item) => {
    const token = announcementReadToken(item);
    const current = get().readTokens;
    if (current.includes(token)) return;
    const merged = [...current, token].slice(-80);
    persistTokenList(READ_STORAGE_KEY, merged);
    set({ readTokens: merged });
  },

  setQuietSidebar: (quiet) => {
    persistQuietSidebar(quiet);
    set({ quietSidebar: quiet });
  },
}));

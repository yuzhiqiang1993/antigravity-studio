import { create } from 'zustand';
import type { AppConfig, SystemSummary } from '../types';
import { StudioApi } from '../ipc/bindings';

export interface SettingsState {
  activeTab: 'general' | 'network' | 'data' | 'about';
  config: AppConfig | null;
  summary: SystemSummary | null;
  dataRetentionDays: number;
  isCheckingUpdate: boolean;
  easterEggUnlocked: boolean;
  eggClickCount: number;
  isEggModalOpen: boolean;

  setActiveTab: (tab: 'general' | 'network' | 'data' | 'about') => void;
  fetchConfig: () => Promise<void>;
  saveConfig: (cfg: AppConfig) => Promise<void>;
  checkForUpdates: () => Promise<void>;
  registerEggClick: () => void;
  unlockEasterEgg: (code: string) => boolean;
  setEggModalOpen: (open: boolean) => void;
  setDataRetentionDays: (days: number) => void;
  triggerGC: () => Promise<void>;
}

export const useSettingsStore = create<SettingsState>()((set, get) => ({
  activeTab: 'general',
  config: null,
  summary: null,
  dataRetentionDays: 30,
  isCheckingUpdate: false,
  easterEggUnlocked: false,
  eggClickCount: 0,
  isEggModalOpen: false,

  setActiveTab: (activeTab) => set({ activeTab }),

  fetchConfig: async () => {
    try {
      const [config, summary] = await Promise.all([
        StudioApi.getConfig(),
        StudioApi.getSummary(),
      ]);
      set({ config, summary });
    } catch (e) {
      console.error('[useSettingsStore] fetchConfig error:', e);
    }
  },

  saveConfig: async (cfg: AppConfig) => {
    await StudioApi.saveConfig(cfg);
    set({ config: cfg });
  },

  checkForUpdates: async () => {
    set({ isCheckingUpdate: true });
    try {
      await new Promise((res) => setTimeout(res, 800));
      set({ isCheckingUpdate: false });
    } catch (e) {
      set({ isCheckingUpdate: false });
    }
  },

  registerEggClick: () => {
    const nextCount = get().eggClickCount + 1;
    if (nextCount >= 5) {
      set({ eggClickCount: 0, isEggModalOpen: true });
    } else {
      set({ eggClickCount: nextCount });
    }
  },

  unlockEasterEgg: (code: string) => {
    if (code.trim().toLowerCase() === 'antigravity' || code.trim() === '42') {
      set({ easterEggUnlocked: true, isEggModalOpen: false });
      return true;
    }
    return false;
  },

  setEggModalOpen: (isEggModalOpen) => set({ isEggModalOpen }),
  setDataRetentionDays: (dataRetentionDays) => set({ dataRetentionDays }),

  triggerGC: async () => {
    // Invoke clear logs or cleanup maintenance
    await StudioApi.clearLogs();
    const summary = await StudioApi.getSummary();
    set({ summary });
  },
}));

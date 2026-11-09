import { create } from 'zustand';
import type { CustomDateRange, UsageModelFilterOption } from '../mygo';
import {
  toggleMultiFilterItem,
  toggleMultiFilterBatch,
} from '../screens/Usage/lib/usageStatsController';

export interface UsageState {
  timeRange: string;
  customRange: CustomDateRange | null;
  selectedModels: string[];
  selectedSources: string[];
  knownModelNames: Record<string, string>;
  autoRefreshInterval: number;
  lastFinishedAt: number | null;

  setTimeRange: (timeRange: string) => void;
  setCustomRange: (customRange: CustomDateRange | null) => void;
  setSelectedModels: (selectedModels: string[]) => void;
  toggleModel: (modelId: string) => void;
  toggleModelsBatch: (modelIds: string[]) => void;
  setSelectedSources: (selectedSources: string[]) => void;
  toggleSource: (sourceKey: string) => void;
  rememberModels: (models: readonly UsageModelFilterOption[]) => void;
  setAutoRefreshInterval: (interval: number) => void;
  setLastFinishedAt: (ts: number | null) => void;
}

export const useUsageStore = create<UsageState>()((set) => ({
  timeRange: 'today',
  customRange: null,
  selectedModels: ['all'],
  selectedSources: ['all'],
  knownModelNames: {},
  autoRefreshInterval: 60,
  lastFinishedAt: null,

  setTimeRange: (timeRange) => set({ timeRange }),
  setCustomRange: (customRange) => set({ customRange }),
  setSelectedModels: (selectedModels) =>
    set({ selectedModels: selectedModels.length > 0 ? selectedModels : ['all'] }),
  toggleModel: (modelId) =>
    set((st) => ({ selectedModels: toggleMultiFilterItem(st.selectedModels, modelId) })),
  toggleModelsBatch: (modelIds) =>
    set((st) => ({ selectedModels: toggleMultiFilterBatch(st.selectedModels, modelIds) })),
  setSelectedSources: (selectedSources) =>
    set({ selectedSources: selectedSources.length > 0 ? selectedSources : ['all'] }),
  toggleSource: (sourceKey) =>
    set((st) => ({ selectedSources: toggleMultiFilterItem(st.selectedSources, sourceKey) })),
  rememberModels: (models) =>
    set((st) => {
      if (!models || models.length === 0) return st;
      let changed = false;
      const next = { ...st.knownModelNames };
      for (const m of models) {
        if (m.id && m.display_name && next[m.id] !== m.display_name) {
          next[m.id] = m.display_name;
          changed = true;
        }
      }
      return changed ? { knownModelNames: next } : st;
    }),
  setAutoRefreshInterval: (autoRefreshInterval) => set({ autoRefreshInterval }),
  setLastFinishedAt: (lastFinishedAt) => set({ lastFinishedAt }),
}));

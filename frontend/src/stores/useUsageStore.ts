import { create } from 'zustand';
import type { CustomDateRange, UsageModelFilterOption } from '../types/ipc';
import {
  USAGE_REFRESH_DEFAULT_SECONDS,
  toggleMultiFilterItem,
  toggleMultiFilterBatch,
} from '../domain/usage/usageStatsController';
import type {
  UsageCurrency,
  UsageLedgerDimension,
  UsageModelSortKey,
  UsageTrendMetric,
} from '../domain/usage/usageWorkbench';

interface UsageState {
  timeRange: string;
  customRange: CustomDateRange | null;
  selectedModels: string[];
  selectedSources: string[];
  knownModelNames: Record<string, string>;
  autoRefreshInterval: number;
  lastFinishedAt: number | null;
  displayCurrency: UsageCurrency | null;
  trendMetric: UsageTrendMetric;
  modelSortBy: UsageModelSortKey;
  ledgerDimension: UsageLedgerDimension;
  collapseIdleGaps: boolean;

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
  setDisplayCurrency: (currency: UsageCurrency | null) => void;
  setTrendMetric: (metric: UsageTrendMetric) => void;
  setModelSortBy: (sortBy: UsageModelSortKey) => void;
  setLedgerDimension: (dimension: UsageLedgerDimension) => void;
  setCollapseIdleGaps: (collapse: boolean) => void;
}

export const useUsageStore = create<UsageState>()((set) => ({
  timeRange: 'today',
  customRange: null,
  selectedModels: ['all'],
  selectedSources: ['all'],
  // 模型 ID 是原始数据，不能与 Object.prototype 的成员混用。
  knownModelNames: Object.create(null),
  autoRefreshInterval: USAGE_REFRESH_DEFAULT_SECONDS,
  lastFinishedAt: null,
  displayCurrency: null,
  trendMetric: 'cost',
  modelSortBy: 'cost',
  ledgerDimension: 'model',
  collapseIdleGaps: true,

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
      let next = st.knownModelNames;
      for (const { id, display_name } of models) {
        if (!id || !display_name || next[id] === display_name) continue;
        if (next === st.knownModelNames) next = Object.assign(Object.create(null), next);
        next[id] = display_name;
      }
      return next === st.knownModelNames ? st : { knownModelNames: next };
    }),
  setAutoRefreshInterval: (autoRefreshInterval) => set({ autoRefreshInterval }),
  setLastFinishedAt: (lastFinishedAt) => set({ lastFinishedAt }),
  setDisplayCurrency: (displayCurrency) => set({ displayCurrency }),
  setTrendMetric: (trendMetric) => set({ trendMetric }),
  setModelSortBy: (modelSortBy) => set({ modelSortBy }),
  setLedgerDimension: (ledgerDimension) => set({ ledgerDimension }),
  setCollapseIdleGaps: (collapseIdleGaps) => set({ collapseIdleGaps }),
}));

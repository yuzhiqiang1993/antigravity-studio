import { currentMessage } from '../i18n/index.ts';
import { create } from 'zustand';
import type {
  CustomDateRange,
  QuotaValueEstimateReport,
  UsageModelFilterOption,
} from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { readErrorMessage } from '../utils/errorMessage';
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
import type {
  QuotaValueFamilyKey,
  QuotaValueTierKey,
  QuotaValueWindowKey,
} from '../domain/usage/quotaValueLogic';

export type UsageSubView = 'overview' | 'quotaValue';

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

  usageSubView: UsageSubView;
  quotaValueReport: QuotaValueEstimateReport | null;
  quotaValueLoading: boolean;
  quotaValueError: string | null;
  quotaValueFamily: QuotaValueFamilyKey;
  quotaValueWindow: QuotaValueWindowKey;
  quotaValueFocusTier: QuotaValueTierKey | null;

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

  setUsageSubView: (view: UsageSubView) => void;
  setQuotaValueFamily: (family: QuotaValueFamilyKey) => void;
  setQuotaValueWindow: (win: QuotaValueWindowKey) => void;
  setQuotaValueFocusTier: (tier: QuotaValueTierKey | null) => void;
  openQuotaValueView: (opts?: { family?: QuotaValueFamilyKey; tier?: QuotaValueTierKey }) => void;
  loadQuotaValueEstimates: (forceRefresh?: boolean) => Promise<QuotaValueEstimateReport | null>;
}

function createQuotaValueLoader(
  set: (partial: Partial<UsageState>) => void,
  get: () => UsageState,
) {
  const guard = createLatestRequestGuard();
  let pendingNonForce: Promise<QuotaValueEstimateReport | null> | null = null;

  return async (forceRefresh = false): Promise<QuotaValueEstimateReport | null> => {
    if (!forceRefresh && pendingNonForce) return pendingNonForce;
    const token = guard.next();
    set({ quotaValueLoading: true, quotaValueError: null });
    const req = (async () => {
      try {
        const report = await StudioApi.getQuotaValueEstimates(forceRefresh);
        if (!guard.isCurrent(token)) return get().quotaValueReport;
        set({ quotaValueReport: report, quotaValueError: null });
        return report;
      } catch (err: unknown) {
        if (guard.isCurrent(token)) {
          set({ quotaValueError: readErrorMessage(err) || currentMessage('quotaValueLoadFailed') });
        }
        return get().quotaValueReport;
      } finally {
        if (guard.isCurrent(token)) set({ quotaValueLoading: false });
      }
    })();
    if (!forceRefresh) {
      pendingNonForce = req;
      void req.finally(() => {
        if (pendingNonForce === req) pendingNonForce = null;
      });
    }
    return req;
  };
}

function mergeKnownModelNames(
  prev: Record<string, string>,
  models: readonly UsageModelFilterOption[],
): Record<string, string> {
  let next = prev;
  for (const { id, display_name } of models) {
    if (!id || !display_name || next[id] === display_name) continue;
    if (next === prev) next = Object.assign(Object.create(null), next);
    next[id] = display_name;
  }
  return next;
}

export const useUsageStore = create<UsageState>()((set, get) => ({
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

  usageSubView: 'overview',
  quotaValueReport: null,
  quotaValueLoading: false,
  quotaValueError: null,
  quotaValueFamily: 'gemini',
  quotaValueWindow: 'five_hour',
  quotaValueFocusTier: null,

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
      const next = mergeKnownModelNames(st.knownModelNames, models);
      return next === st.knownModelNames ? st : { knownModelNames: next };
    }),
  setAutoRefreshInterval: (autoRefreshInterval) => set({ autoRefreshInterval }),
  setLastFinishedAt: (lastFinishedAt) => set({ lastFinishedAt }),
  setDisplayCurrency: (displayCurrency) => set({ displayCurrency }),
  setTrendMetric: (trendMetric) => set({ trendMetric }),
  setModelSortBy: (modelSortBy) => set({ modelSortBy }),
  setLedgerDimension: (ledgerDimension) => set({ ledgerDimension }),
  setCollapseIdleGaps: (collapseIdleGaps) => set({ collapseIdleGaps }),

  setUsageSubView: (usageSubView) => set({ usageSubView }),
  setQuotaValueFamily: (quotaValueFamily) => set({ quotaValueFamily }),
  setQuotaValueWindow: (quotaValueWindow) => set({ quotaValueWindow }),
  setQuotaValueFocusTier: (quotaValueFocusTier) => set({ quotaValueFocusTier }),
  openQuotaValueView: (opts) =>
    set((st) => ({
      usageSubView: 'quotaValue',
      quotaValueFamily: opts?.family ?? st.quotaValueFamily,
      quotaValueFocusTier: opts?.tier ?? null,
    })),
  loadQuotaValueEstimates: createQuotaValueLoader(set, get),
}));

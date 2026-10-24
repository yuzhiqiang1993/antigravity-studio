import { create } from 'zustand';
import type { UsageMetricsSummary, UsageDailyPoint, UsageTopModelItem } from '../types';
import { StudioApi } from '../ipc/bindings';

export interface UsageState {
  timeRange: 'today' | '1d' | '7d' | '14d' | '30d' | 'custom';
  customStartDate: string | null;
  customEndDate: string | null;
  selectedSource: string;
  selectedModel: string;
  autoRefreshInterval: number;
  lastFinishedAt: number | null;
  metrics: UsageMetricsSummary | null;
  dailyTrend: UsageDailyPoint[];
  topModels: UsageTopModelItem[];
  loading: boolean;

  fetchUsageMetrics: () => Promise<void>;
  setTimeRange: (range: 'today' | '1d' | '7d' | '14d' | '30d' | 'custom') => void;
  setCustomDates: (start: string | null, end: string | null) => void;
  setSelectedSource: (source: string) => void;
  setSelectedModel: (model: string) => void;
  setAutoRefreshInterval: (interval: number) => void;
  setLastFinishedAt: (ts: number | null) => void;
}

export const useUsageStore = create<UsageState>()((set, get) => ({
  timeRange: '7d',
  customStartDate: null,
  customEndDate: null,
  selectedSource: 'all',
  selectedModel: 'all',
  autoRefreshInterval: 60,
  lastFinishedAt: null,
  metrics: null,
  dailyTrend: [],
  topModels: [],
  loading: false,

  fetchUsageMetrics: async () => {
    set({ loading: true });
    try {
      const timeRange = get().timeRange;
      const stats = await StudioApi.getUsageStats(timeRange);

      if (stats) {
        const metrics: UsageMetricsSummary = {
          totalTokens: stats.total_tokens || 0,
          inputTokens: stats.total_input || 0,
          outputTokens: stats.total_output || 0,
          cachedTokens: stats.total_cache_read || 0,
          estimatedCostUsd: Number((stats.estimated_cost_usd || 0).toFixed(4)),
          totalCalls: stats.total_calls || 0,
        };

        const dailyTrend: UsageDailyPoint[] = (stats.daily_buckets || []).map((b) => ({
          date: b.date,
          totalTokens: b.total_tokens || 0,
          inputTokens: b.input_tokens || 0,
          outputTokens: b.output_tokens || 0,
          cachedTokens: b.cache_tokens || 0,
          costUsd: Number((b.cost_usd || 0).toFixed(4)),
        }));

        set({ metrics, dailyTrend, topModels: [] });
      } else {
        set({
          metrics: {
            totalTokens: 0,
            inputTokens: 0,
            outputTokens: 0,
            cachedTokens: 0,
            estimatedCostUsd: 0,
            totalCalls: 0,
          },
          dailyTrend: [],
          topModels: [],
        });
      }
    } catch (e) {
      console.error('[useUsageStore] fetchUsageMetrics error:', e);
    } finally {
      set({ loading: false });
    }
  },

  setTimeRange: (timeRange) => {
    set({ timeRange });
    get().fetchUsageMetrics();
  },

  setCustomDates: (customStartDate, customEndDate) => {
    set({ customStartDate, customEndDate });
    get().fetchUsageMetrics();
  },

  setSelectedSource: (selectedSource) => {
    set({ selectedSource });
    get().fetchUsageMetrics();
  },

  setSelectedModel: (selectedModel) => {
    set({ selectedModel });
    get().fetchUsageMetrics();
  },

  setAutoRefreshInterval: (autoRefreshInterval) => set({ autoRefreshInterval }),
  setLastFinishedAt: (lastFinishedAt) => set({ lastFinishedAt }),
}));

import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { AccountModelTab, AccountsSortDirection, AccountsSortMode } from '../domain/quota/types';
import type { TierFilterValue } from '../domain/quota/tierResolver';

interface AccountViewState {
  isCompactMode: boolean;
  /** 批量刷新确认弹窗：是否记住「同时检测反重力 TOS 服务可用性」 */
  refreshBatchCheckAvailability: boolean;
  /** 单账号刷新确认弹窗（非封禁号）：是否记住「同时检测反重力 TOS 服务可用性」 */
  refreshSingleCheckAvailability: boolean;
  /** 账号页面：模型族分段 (Gemini / Claude)，切页后保留（内存态） */
  modelTab: AccountModelTab;
  /** 账号页面：搜索关键词，切页后保留（内存态） */
  searchQuery: string;
  /** 账号页面：标签筛选，切页后保留（内存态） */
  selectedTag: string | null;
  /** 账号页面：层级筛选，切页后保留（内存态） */
  tierFilter: TierFilterValue;
  /** 账号页面：排序模式，切页后保留（内存态） */
  sortMode: AccountsSortMode;
  /** 账号页面：排序方向，切页后保留（内存态） */
  sortDirection: AccountsSortDirection;

  toggleCompactMode: () => void;
  setRefreshBatchCheckAvailability: (enabled: boolean) => void;
  setRefreshSingleCheckAvailability: (enabled: boolean) => void;
  setModelTab: (tab: AccountModelTab) => void;
  setSearchQuery: (query: string) => void;
  setSelectedTag: (tag: string | null) => void;
  setTierFilter: (value: TierFilterValue) => void;
  setSortMode: (mode: AccountsSortMode) => void;
  setSortDirection: (direction: AccountsSortDirection) => void;
}

/**
 * 账号列表页面视图与筛选状态管理。
 * `isCompactMode` 与配额刷新可用性检测勾选偏好持久化到 LocalStorage；
 * 其余页面筛选与排序条件仅保留内存切页态，彻底从领域数据 `useAccountStore` 解耦。
 */
export const useAccountViewStore = create<AccountViewState>()(
  persist(
    (set) => ({
      isCompactMode: false,
      refreshBatchCheckAvailability: false,
      refreshSingleCheckAvailability: false,
      modelTab: 'GEMINI',
      searchQuery: '',
      selectedTag: null,
      tierFilter: 'ALL',
      sortMode: 'DEFAULT',
      sortDirection: 'DESC',

      toggleCompactMode: () => set((state) => ({ isCompactMode: !state.isCompactMode })),
      setRefreshBatchCheckAvailability: (refreshBatchCheckAvailability) =>
        set({ refreshBatchCheckAvailability }),
      setRefreshSingleCheckAvailability: (refreshSingleCheckAvailability) =>
        set({ refreshSingleCheckAvailability }),
      setModelTab: (modelTab) => set({ modelTab }),
      setSearchQuery: (searchQuery) => set({ searchQuery }),
      setSelectedTag: (selectedTag) => set({ selectedTag }),
      setTierFilter: (tierFilter) => set({ tierFilter }),
      setSortMode: (sortMode) => set({ sortMode }),
      setSortDirection: (sortDirection) => set({ sortDirection }),
    }),
    {
      name: 'antigravity-accounts-view',
      partialize: (state) => ({
        isCompactMode: state.isCompactMode,
        refreshBatchCheckAvailability: state.refreshBatchCheckAvailability,
        refreshSingleCheckAvailability: state.refreshSingleCheckAvailability,
      }),
    },
  ),
);

import { create } from 'zustand';
import { persist } from 'zustand/middleware';

interface AccountViewState {
  isCompactMode: boolean;
  toggleCompactMode: () => void;
  setCompactMode: (enabled: boolean) => void;
}

/**
 * 账号列表视图状态管理（持久化到 LocalStorage）
 * 允许用户在常规详细卡片与高密度精简模式之间快速无缝切换。
 */
export const useAccountViewStore = create<AccountViewState>()(
  persist(
    (set) => ({
      isCompactMode: false,
      toggleCompactMode: () => set((state) => ({ isCompactMode: !state.isCompactMode })),
      setCompactMode: (isCompactMode) => set({ isCompactMode }),
    }),
    {
      name: 'antigravity-accounts-view',
    }
  )
);


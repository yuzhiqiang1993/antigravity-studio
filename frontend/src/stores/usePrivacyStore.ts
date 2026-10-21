import { create } from 'zustand';

interface PrivacyState {
  isPrivacyMode: boolean;
  togglePrivacyMode: () => void;
  setPrivacyMode: (enabled: boolean) => void;
}

/**
 * 全局隐私脱敏状态，对齐 CMP ActivityRepository.isPrivacyMode。
 * 账号、概览、活动列表与详情共享同一份内存状态，页面切换不重置。
 */
export const usePrivacyStore = create<PrivacyState>()((set) => ({
  isPrivacyMode: false,
  togglePrivacyMode: () => set((state) => ({ isPrivacyMode: !state.isPrivacyMode })),
  setPrivacyMode: (isPrivacyMode) => set({ isPrivacyMode }),
}));

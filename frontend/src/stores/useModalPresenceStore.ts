import { create } from 'zustand';

interface ModalPresenceState {
  openCount: number;
  enter: () => void;
  leave: () => void;
}

/**
 * 全局模态遮罩存在计数：由 `StudioModalBackdrop` 自动维护，
 * 供非阻塞轻提示（如更新轻羽浮笺）避让任意打开中的模态对话框。
 */
export const useModalPresenceStore = create<ModalPresenceState>()((set) => ({
  openCount: 0,
  enter: () => set((state) => ({ openCount: state.openCount + 1 })),
  leave: () => set((state) => ({ openCount: Math.max(0, state.openCount - 1) })),
}));

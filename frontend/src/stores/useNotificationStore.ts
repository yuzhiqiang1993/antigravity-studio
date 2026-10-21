import { create } from 'zustand';

/**
 * 全局通知类型（1:1 对齐 CMP `NoticeKind`）
 */
export type NoticeKind = 'SUCCESS' | 'ERROR' | 'WARNING' | 'INFO';

export interface NoticeState {
  message: string;
  kind: NoticeKind;
  id: number;
}

/**
 * 全局确认对话框状态（1:1 对齐 CMP `UiNotificationCenter.ConfirmDialogState`）
 */
export interface ConfirmDialogState {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  isDestructive?: boolean;
  onConfirm: () => void;
  onDismiss?: () => void;
}

interface NotificationStore {
  notice: NoticeState | null;
  confirmDialog: ConfirmDialogState | null;
  globalRefreshTick: number;

  showNotice: (message: string, kind?: NoticeKind) => void;
  dismissNotice: () => void;
  showConfirm: (state: ConfirmDialogState) => void;
  dismissConfirm: () => void;
  triggerGlobalRefresh: () => void;
  reset: () => void;
}

/** 防抖窗口：1 秒内相同文案不重复弹（1:1 对齐 CMP `debounceWindowMs = 1000L`） */
const DEBOUNCE_WINDOW_MS = 1000;
let lastNoticeMessage: string | null = null;
let lastNoticeTime = 0;

/**
 * 全局通知中心（1:1 对齐 CMP `UiNotificationCenter`）
 *
 * - `showNotice` 带 1s 相同文案防抖；
 * - `confirmDialog` 承载所有破坏性操作确认（CMP `UiEventBus.showConfirmDialog`）；
 * - `triggerGlobalRefresh` 广播全局刷新（CMP `globalRefreshEvents`）。
 */
export const useNotificationStore = create<NotificationStore>()((set) => ({
  notice: null,
  confirmDialog: null,
  globalRefreshTick: 0,

  showNotice: (message, kind = 'SUCCESS') => {
    const now = Date.now();
    if (message === lastNoticeMessage && now - lastNoticeTime < DEBOUNCE_WINDOW_MS) {
      return;
    }
    lastNoticeMessage = message;
    lastNoticeTime = now;
    set({ notice: { message, kind, id: now } });
  },

  dismissNotice: () => {
    lastNoticeMessage = null;
    set({ notice: null });
  },

  showConfirm: (state) => set({ confirmDialog: state }),

  dismissConfirm: () => {
    const current = useNotificationStore.getState().confirmDialog;
    set({ confirmDialog: null });
    current?.onDismiss?.();
  },

  triggerGlobalRefresh: () => set((s) => ({ globalRefreshTick: s.globalRefreshTick + 1 })),

  reset: () => {
    lastNoticeMessage = null;
    set({ notice: null, confirmDialog: null });
  },
}));

/**
 * 命令式快捷入口（供非 React 上下文 / store action 直接调用，1:1 对齐 CMP `UiEventBus`）
 */
export const notify = {
  success: (message: string) => useNotificationStore.getState().showNotice(message, 'SUCCESS'),
  error: (message: string) => useNotificationStore.getState().showNotice(message, 'ERROR'),
  warning: (message: string) => useNotificationStore.getState().showNotice(message, 'WARNING'),
  info: (message: string) => useNotificationStore.getState().showNotice(message, 'INFO'),
  confirm: (state: ConfirmDialogState) => useNotificationStore.getState().showConfirm(state),
};

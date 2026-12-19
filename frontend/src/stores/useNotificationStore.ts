import type React from 'react';
import { create } from 'zustand';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

/**
 * 全局通知类型
 */
export type NoticeKind = 'SUCCESS' | 'ERROR' | 'WARNING' | 'INFO';

interface NoticeAction {
  label: string;
  onClick: () => void | Promise<void>;
}

interface NoticeState {
  message: string;
  kind: NoticeKind;
  id: number;
  durationMs?: number;
  action?: NoticeAction;
}

/**
 * 全局确认对话框状态
 */
interface ConfirmDialogState {
  title: React.ReactNode;
  message: React.ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  isDestructive?: boolean;
  onConfirm: () => void;
  onDismiss?: () => void;
}

interface NotificationStore {
  notice: NoticeState | null;
  confirmDialog: ConfirmDialogState | null;

  beginClipboardWrite: () => () => boolean;
  showNotice: (message: string, kind?: NoticeKind, durationMs?: number, action?: NoticeAction) => void;
  dismissNotice: () => void;
  showConfirm: (state: ConfirmDialogState) => void;
  dismissConfirm: () => void;
  reset: () => void;
}

/** 防抖窗口：1 秒内相同文案不重复弹 */
const DEBOUNCE_WINDOW_MS = 1000;

/**
 * 全局通知中心
 *
 * - `showNotice` 带 1s 相同文案防抖；
 * - `confirmDialog` 承载所有破坏性操作确认。
 */
export const useNotificationStore = create<NotificationStore>()((set, get) => {
  const clipboardWrites = createLatestRequestGuard();
  let lastNoticeMessage: string | null = null;
  let lastNoticeTime = 0;

  return {
    notice: null,
    confirmDialog: null,

    // 剪贴板由本窗口各按钮共享。旧写入晚到时，不再覆盖新选区或显示旧提示。
    beginClipboardWrite: () => {
      const request = clipboardWrites.next();
      return () => clipboardWrites.isCurrent(request);
    },

    showNotice: (message, kind = 'SUCCESS', durationMs, action) => {
      const now = Date.now();
      if (!action && message === lastNoticeMessage && now - lastNoticeTime < DEBOUNCE_WINDOW_MS) {
        return;
      }
      lastNoticeMessage = message;
      lastNoticeTime = now;
      set({
        notice: {
          message,
          kind,
          id: now,
          ...(durationMs ? { durationMs } : {}),
          ...(action ? { action } : {}),
        },
      });
    },

    dismissNotice: () => {
      lastNoticeMessage = null;
      set({ notice: null });
    },

    showConfirm: (state) => set({ confirmDialog: state }),

    dismissConfirm: () => {
      const current = get().confirmDialog;
      set({ confirmDialog: null });
      current?.onDismiss?.();
    },

    reset: () => {
      lastNoticeMessage = null;
      set({ notice: null, confirmDialog: null });
    },
  };
});

/**
 * 命令式快捷入口（供非 React 上下文 / store action 直接调用）
 */
export const notify = {
  success: (message: string, durationMs?: number, action?: NoticeAction) =>
    useNotificationStore.getState().showNotice(message, 'SUCCESS', durationMs, action),
  error: (message: string, durationMs?: number, action?: NoticeAction) =>
    useNotificationStore.getState().showNotice(message, 'ERROR', durationMs, action),
  warning: (message: string, durationMs?: number, action?: NoticeAction) =>
    useNotificationStore.getState().showNotice(message, 'WARNING', durationMs, action),
  info: (message: string, durationMs?: number, action?: NoticeAction) =>
    useNotificationStore.getState().showNotice(message, 'INFO', durationMs, action),
  confirm: (state: ConfirmDialogState) => useNotificationStore.getState().showConfirm(state),
};

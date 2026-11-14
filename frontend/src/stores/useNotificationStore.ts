import type React from 'react';
import { create } from 'zustand';

/**
 * 全局通知类型（1:1 对齐 CMP `NoticeKind`）
 */
export type NoticeKind = 'SUCCESS' | 'ERROR' | 'WARNING' | 'INFO';

export interface NoticeState {
  message: string;
  kind: NoticeKind;
  id: number;
  durationMs?: number;
}

/**
 * 全局确认对话框状态（1:1 对齐 CMP `UiNotificationCenter.ConfirmDialogState`）
 */
export interface ConfirmDialogState {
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

  showNotice: (message: string, kind?: NoticeKind, durationMs?: number) => void;
  dismissNotice: () => void;
  showConfirm: (state: ConfirmDialogState) => void;
  dismissConfirm: () => void;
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
 * - `confirmDialog` 承载所有破坏性操作确认（CMP `UiEventBus.showConfirmDialog`）。
 */
export const useNotificationStore = create<NotificationStore>()((set) => ({
  notice: null,
  confirmDialog: null,

  showNotice: (message, kind = 'SUCCESS', durationMs) => {
    const now = Date.now();
    if (message === lastNoticeMessage && now - lastNoticeTime < DEBOUNCE_WINDOW_MS) {
      return;
    }
    lastNoticeMessage = message;
    lastNoticeTime = now;
    set({ notice: { message, kind, id: now, ...(durationMs ? { durationMs } : {}) } });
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

  reset: () => {
    lastNoticeMessage = null;
    set({ notice: null, confirmDialog: null });
  },
}));

/**
 * 命令式快捷入口（供非 React 上下文 / store action 直接调用，1:1 对齐 CMP `UiEventBus`）
 */
export const notify = {
  success: (message: string, durationMs?: number) =>
    useNotificationStore.getState().showNotice(message, 'SUCCESS', durationMs),
  error: (message: string, durationMs?: number) =>
    useNotificationStore.getState().showNotice(message, 'ERROR', durationMs),
  warning: (message: string, durationMs?: number) =>
    useNotificationStore.getState().showNotice(message, 'WARNING', durationMs),
  info: (message: string, durationMs?: number) =>
    useNotificationStore.getState().showNotice(message, 'INFO', durationMs),
  confirm: (state: ConfirmDialogState) => useNotificationStore.getState().showConfirm(state),
};

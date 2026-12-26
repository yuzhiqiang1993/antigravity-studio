import React, { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { dialogRoot } from '../lib/dialogRoot';
import { CheckCircle2, XCircle, AlertTriangle, Info, X } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { useNotificationStore, type NoticeKind } from '../../stores/useNotificationStore';

/** 自动消失时长 */
const AUTO_DISMISS_MS = 4_000;
const EXIT_DURATION_MS = 200;
const AUTO_EXIT_GRACE_MS = 20;

/** 各通知类型的图标与配色 */
const KIND_STYLE: Record<NoticeKind, { icon: React.ReactNode; bg: string; fg: string; border?: string }> = {
  SUCCESS: {
    icon: <CheckCircle2 size={20} />,
    bg: 'var(--studio-status-success)',
    fg: 'var(--studio-status-on-success)',
  },
  ERROR: {
    icon: <XCircle size={20} />,
    bg: 'var(--studio-status-destructive)',
    fg: 'var(--studio-status-on-destructive)',
  },
  WARNING: {
    icon: <AlertTriangle size={20} />,
    bg: 'var(--studio-toast-warning-bg)',
    fg: 'var(--studio-toast-warning-fg)',
    border: 'var(--studio-toast-warning-border)',
  },
  INFO: {
    icon: <Info size={20} />,
    bg: 'var(--md-sys-color-inverse-surface)',
    fg: 'var(--md-sys-color-inverse-on-surface)',
  },
};

function useSnackbar() {
  const notice = useNotificationStore((s) => s.notice);
  const dismissNotice = useNotificationStore((s) => s.dismissNotice);
  const [visible, setVisible] = useState(false);
  const dismissTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const clearDismissTimer = useCallback(() => {
    if (dismissTimerRef.current !== null) {
      clearTimeout(dismissTimerRef.current);
      dismissTimerRef.current = null;
    }
  }, []);

  const hide = useCallback((delay: number) => {
    setVisible(false);
    clearDismissTimer();
    dismissTimerRef.current = setTimeout(() => {
      dismissTimerRef.current = null;
      dismissNotice();
    }, delay);
  }, [clearDismissTimer, dismissNotice]);

  useEffect(() => {
    if (!notice) {
      setVisible(false);
      return;
    }
    const showTimer = requestAnimationFrame(() => setVisible(true));
    const hideTimer = setTimeout(
      () => hide(EXIT_DURATION_MS + AUTO_EXIT_GRACE_MS),
      notice.durationMs ?? AUTO_DISMISS_MS,
    );
    return () => {
      cancelAnimationFrame(showTimer);
      clearTimeout(hideTimer);
      clearDismissTimer();
    };
  }, [notice, hide, clearDismissTimer]);

  function runAction() {
    clearDismissTimer();
    setVisible(false);
    dismissNotice();
    void notice?.action?.onClick();
  }

  return { notice, visible, runAction, close: () => hide(EXIT_DURATION_MS) };
}

/**
 * 全局浮动 Snackbar 提示宿主。
 *
 * - 底部居中浮动；
 * - 进入/退出为「向上滑入 1/2 距离 + 淡入」；
 * - 4 秒自动消失；
 * - 右上角可手动关闭。
 *
 * 挂载于 App 根节点，全局唯一。
 */
export const AppSnackbarHost: React.FC = () => {
  const { s } = useTranslation();
  const { notice, visible, runAction, close } = useSnackbar();
  const portal = notice && dialogRoot();
  if (!notice || !portal) return null;

  const style = KIND_STYLE[notice.kind] ?? KIND_STYLE.INFO;

  return createPortal(
    <div className="pointer-events-none fixed inset-x-0 bottom-0 z-[9999] flex justify-center px-6 pb-4">
      <div
        className="pointer-events-auto flex max-h-[40vh] max-w-[min(560px,90vw)] items-start gap-2 rounded-xl border px-4 py-3 shadow-lg transition-all duration-200 ease-out"
        style={{
          backgroundColor: style.bg,
          color: style.fg,
          borderColor: style.border ?? 'transparent',
          transform: visible ? 'translateY(0)' : 'translateY(50%)',
          opacity: visible ? 1 : 0,
        }}
        role="status"
        aria-live="polite"
      >
        <span className="shrink-0">{style.icon}</span>
        <span className="min-w-0 max-h-[calc(40vh-24px)] flex-1 overflow-y-auto whitespace-pre-wrap break-words [overflow-wrap:anywhere] text-[14px] font-medium leading-snug">
          {notice.message}
        </span>
        {notice.action && (
          <button
            type="button"
            onClick={runAction}
            className="shrink-0 cursor-pointer rounded-md border px-2.5 py-1 text-[12px] font-bold leading-none transition-opacity hover:opacity-90"
            style={{
              backgroundColor: 'color-mix(in srgb, currentColor 16%, transparent)',
              borderColor: 'color-mix(in srgb, currentColor 34%, transparent)',
              color: style.fg,
            }}
          >
            {notice.action.label}
          </button>
        )}
        <button
          type="button"
          onClick={close}
          className="shrink-0 rounded-md p-0.5 opacity-80 transition-opacity hover:opacity-100"
          style={{ color: style.fg }}
          aria-label={s.commonClose}
        >
          <X size={18} />
        </button>
      </div>
    </div>,
    portal,
  );
};

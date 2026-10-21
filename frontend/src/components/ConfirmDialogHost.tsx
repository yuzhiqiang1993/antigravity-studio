import React, { useEffect, useState } from 'react';
import { X, AlertTriangle } from 'lucide-react';
import { useNotificationStore } from '../stores/useNotificationStore';
import { useTranslation } from '../i18n';
import { StudioModalBackdrop } from './StudioModalBackdrop';

/**
 * 通用确认对话框（1:1 对齐 CMP `dialogs/ConfirmDialog.kt` + `StudioDialogScaffold`）
 *
 * - 420px 固定宽度；
 * - Enter 键直接确认（非破坏性操作时）；
 * - Esc 关闭；
 * - 破坏性操作确认按钮走 destructive 红色；
 * - 全局唯一实例，由 `useNotificationStore.confirmDialog` 驱动；
 * - 接入 `StudioModalBackdrop`，享受 100% 物理全屏覆盖与高质量毛玻璃遮罩。
 */
export const ConfirmDialogHost: React.FC = () => {
  const dialog = useNotificationStore((s) => s.confirmDialog);
  const dismissConfirm = useNotificationStore((s) => s.dismissConfirm);
  const { s } = useTranslation();
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (!dialog) {
      setVisible(false);
      return;
    }
    const timer = requestAnimationFrame(() => setVisible(true));
    return () => cancelAnimationFrame(timer);
  }, [dialog]);

  useEffect(() => {
    if (!dialog) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.key === 'Enter' || e.key === 'NumpadEnter') && !dialog.isDestructive) {
        e.preventDefault();
        dialog.onConfirm();
        dismissConfirm();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [dialog, dismissConfirm]);

  if (!dialog) return null;

  const isDestructive = dialog.isDestructive === true;
  const confirmLabel = dialog.confirmLabel ?? s.commonConfirm ?? '确认';
  const cancelLabel = dialog.cancelLabel ?? s.commonCancel ?? '取消';

  return (
    <StudioModalBackdrop onDismiss={dismissConfirm} zIndex={9998}>
      <div
        className="w-[420px] max-w-[90vw] rounded-3xl border p-6 shadow-2xl transition-all duration-180 ease-out outline-none"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--studio-text-primary, #0F172A)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          transform: visible ? 'scale(1)' : 'scale(0.96)',
          opacity: visible ? 1 : 0,
        }}
        role="dialog"
        aria-modal="true"
        aria-label={dialog.title}
      >
        {/* 标题栏 */}
        <div className="mb-3 flex items-start justify-between gap-3">
          <div className="flex items-center gap-2">
            {isDestructive && (
              <AlertTriangle size={18} style={{ color: 'var(--studio-status-error, #B91C1C)' }} />
            )}
            <h2 className="text-lg font-semibold leading-tight">{dialog.title}</h2>
          </div>
          <button
            type="button"
            onClick={dismissConfirm}
            className="rounded-md p-1 opacity-60 transition-opacity hover:opacity-100 cursor-pointer"
            aria-label={cancelLabel}
          >
            <X size={18} />
          </button>
        </div>

        {/* 正文 */}
        <p
          className="mb-6 text-sm leading-relaxed"
          style={{ color: 'var(--studio-text-secondary, #334155)' }}
        >
          {dialog.message}
        </p>

        {/* 操作区 */}
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={dismissConfirm}
            className="rounded-lg border px-4 py-2 text-sm font-medium transition-colors cursor-pointer hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              color: 'var(--studio-text-secondary, #334155)',
              backgroundColor: 'transparent',
            }}
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            onClick={() => {
              dialog.onConfirm();
              dismissConfirm();
            }}
            className="rounded-lg px-4 py-2 text-sm font-semibold transition-colors cursor-pointer shadow-xs hover:opacity-95"
            style={{
              backgroundColor: isDestructive
                ? 'var(--studio-status-destructive, #B91C1C)'
                : 'var(--md-sys-color-primary, #0284C7)',
              color: isDestructive
                ? 'var(--studio-status-on-destructive, #FFFFFF)'
                : 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};

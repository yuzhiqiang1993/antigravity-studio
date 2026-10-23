import React, { useEffect } from 'react';
import { AlertTriangle } from 'lucide-react';
import { useNotificationStore } from '../stores/useNotificationStore';
import { useTranslation } from '../i18n';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioButton } from './StudioButton';

/**
 * 通用确认对话框（1:1 对齐 CMP `dialogs/ConfirmDialog.kt` + `StudioDialogScaffold`）
 *
 * - 420px 固定宽度；
 * - Enter 键直接确认（非破坏性操作时）；
 * - Esc 关闭；
 * - 破坏性操作确认按钮走 destructive 红色；
 * - 全局唯一实例，由 `useNotificationStore.confirmDialog` 驱动；
 * - 接入 `StudioDialogScaffold`，享受 100% 物理全屏覆盖与高质量毛玻璃遮罩。
 */
export const ConfirmDialogHost: React.FC = () => {
  const dialog = useNotificationStore((s) => s.confirmDialog);
  const dismissConfirm = useNotificationStore((s) => s.dismissConfirm);
  const { s } = useTranslation();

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
    <StudioDialogScaffold
      title={dialog.title}
      onDismiss={dismissConfirm}
      icon={
        isDestructive ? (
          <AlertTriangle size={18} style={{ color: 'var(--studio-status-error, #B91C1C)' }} />
        ) : undefined
      }
      maxWidth={420}
      zIndex={9998}
      actions={
        <>
          <StudioButton
            variant="outlined"
            size="md"
            onClick={dismissConfirm}
          >
            {cancelLabel}
          </StudioButton>
          <StudioButton
            variant={isDestructive ? 'destructive' : 'primary'}
            size="md"
            onClick={() => {
              dialog.onConfirm();
              dismissConfirm();
            }}
          >
            {confirmLabel}
          </StudioButton>
        </>
      }
    >
      <p
        className="text-sm leading-relaxed"
        style={{ color: 'var(--studio-text-secondary, #334155)' }}
      >
        {dialog.message}
      </p>
    </StudioDialogScaffold>
  );
};

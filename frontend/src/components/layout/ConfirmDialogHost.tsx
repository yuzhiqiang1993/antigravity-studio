import React from 'react';
import { useNotificationStore } from '../../stores/useNotificationStore';
import { ConfirmDialog } from '../ui/ConfirmDialog';

/**
 * 全局确认对话框宿主
 *
 * 全局唯一实例，由 `useNotificationStore.confirmDialog` 驱动。
 */
export const ConfirmDialogHost: React.FC = () => {
  const dialog = useNotificationStore((s) => s.confirmDialog);
  const dismissConfirm = useNotificationStore((s) => s.dismissConfirm);

  if (!dialog) return null;

  return (
    <ConfirmDialog
      title={dialog.title}
      message={dialog.message}
      confirmLabel={dialog.confirmLabel}
      cancelLabel={dialog.cancelLabel}
      isDestructive={dialog.isDestructive}
      onConfirm={() => {
        dialog.onConfirm();
        dismissConfirm();
      }}
      onDismiss={dismissConfirm}
      zIndex={9998}
    />
  );
};

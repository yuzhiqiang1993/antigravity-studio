import type { ReactNode } from 'react';
import { StudioButton } from '../../../components/ui/StudioButton';

/** 模型弹窗底部的取消与确认。确认按钮在不可提交时禁用。 */
export function DialogDismissActions({
  dismissLabel,
  confirmLabel,
  onDismiss,
  onConfirm,
  confirmDisabled = false,
}: {
  dismissLabel: ReactNode;
  confirmLabel: ReactNode;
  onDismiss: () => void;
  onConfirm: () => void;
  confirmDisabled?: boolean;
}) {
  return (
    <>
      <StudioButton variant="outlined" size="sm" onClick={onDismiss}>
        {dismissLabel}
      </StudioButton>
      <StudioButton variant="primary" size="sm" disabled={confirmDisabled} onClick={onConfirm}>
        {confirmLabel}
      </StudioButton>
    </>
  );
}

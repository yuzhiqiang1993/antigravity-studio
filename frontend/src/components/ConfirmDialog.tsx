import React, { useEffect } from 'react';
import { AlertTriangle } from 'lucide-react';
import { useTranslation } from '../i18n';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioButton } from './StudioButton';

export interface ConfirmDialogProps {
  /** 弹窗标题 */
  title: React.ReactNode;
  /** 弹窗正文内容 */
  message: React.ReactNode;
  /** 确认按钮文案（默认 commonConfirm / '确认'） */
  confirmLabel?: string;
  /** 取消按钮文案（默认 commonCancel / '取消'） */
  cancelLabel?: string;
  /** 是否为破坏性操作（为 true 时确认按钮为红色，Enter 键默认不自动确认防误触） */
  isDestructive?: boolean;
  /** 确认回调 */
  onConfirm: () => void;
  /** 取消/关闭回调 */
  onDismiss: () => void;
  /** 自定义遮罩层级，默认 9998 */
  zIndex?: number;
}

/**
 * 通用确认对话框（1:1 对齐 CMP `dialogs/ConfirmDialog.kt` + `StudioDialogScaffold`）
 *
 * - 420px 固定宽度；
 * - Enter 键直接确认（非破坏性操作时）；
 * - Esc 关闭；
 * - 破坏性操作确认按钮走 destructive 红色；
 * - 接入 `StudioDialogScaffold`，享受 100% 物理全屏覆盖与高质量毛玻璃遮罩。
 */
export const ConfirmDialog: React.FC<ConfirmDialogProps> = ({
  title,
  message,
  confirmLabel,
  cancelLabel,
  isDestructive = false,
  onConfirm,
  onDismiss,
  zIndex = 9998,
}) => {
  const { s } = useTranslation();

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.key === 'Enter' || e.key === 'NumpadEnter') && !isDestructive) {
        e.preventDefault();
        onConfirm();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [isDestructive, onConfirm]);

  const resolvedConfirmLabel = confirmLabel ?? s.commonConfirm ?? '确认';
  const resolvedCancelLabel = cancelLabel ?? s.commonCancel ?? '取消';

  return (
    <StudioDialogScaffold
      title={title}
      onDismiss={onDismiss}
      icon={
        isDestructive ? (
          <AlertTriangle size={18} style={{ color: 'var(--studio-status-error, #B91C1C)' }} />
        ) : undefined
      }
      maxWidth={420}
      zIndex={zIndex}
      actions={
        <>
          <StudioButton
            variant="outlined"
            size="md"
            onClick={onDismiss}
          >
            {resolvedCancelLabel}
          </StudioButton>
          <StudioButton
            variant={isDestructive ? 'destructive' : 'primary'}
            size="md"
            onClick={onConfirm}
          >
            {resolvedConfirmLabel}
          </StudioButton>
        </>
      }
    >
      <div
        className="text-sm leading-relaxed whitespace-pre-line break-words"
        style={{ color: 'var(--studio-text-secondary, #334155)' }}
      >
        {message}
      </div>
    </StudioDialogScaffold>
  );
};

import React from 'react';
import { X, Copy, Check, Braces } from 'lucide-react';
import copy from 'react-useanimations/lib/copy';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
import { useTranslation } from '../../../i18n';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';

export interface DebugJsonDialogProps {
  title: string;
  jsonContent: string;
  onDismiss: () => void;
  onCopy: () => void;
  /** 复制成功反馈（由调用方控制短暂提示） */
  copied?: boolean;
  className?: string;
}

/**
 * 官方目录 JSON 调试弹窗（1:1 对齐 CMP `OfficialCatalogDebugDialog.kt`）。
 *
 * - 固定宽度 720px，最小高度 360px，最大高度 78vh；
 * - 代码区使用 inverse-surface 深色底 + 等宽字体，自身即滚动容器（纵向 + 横向），
 *   并覆盖全局隐藏滚动条的样式，保证可滚动的视觉反馈；
 * - 标题栏与底部都提供复制入口，避免内容过长时找不到按钮。
 */
export const DebugJsonDialog: React.FC<DebugJsonDialogProps> = ({
  title,
  jsonContent,
  onDismiss,
  onCopy,
  copied = false,
}) => {
  const { s } = useTranslation();
  const [visible, setVisible] = React.useState(false);

  React.useEffect(() => {
    const timer = requestAnimationFrame(() => setVisible(true));
    return () => cancelAnimationFrame(timer);
  }, []);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onDismiss]);

  return (
    <StudioModalBackdrop onDismiss={onDismiss} zIndex={10110}>
      <div
        className="flex max-h-[78vh] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl transition-all duration-200 ease-out"
        style={{
          width: 'min(720px, 94vw)',
          maxHeight: '78vh',
          // 最小高度不能反过来盖过 maxHeight，否则矮窗口下底部按钮会被顶出视口
          minHeight: 'min(360px, 78vh)',
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          transform: visible ? 'scale(1)' : 'scale(0.97)',
          opacity: visible ? 1 : 0,
        }}
        role="dialog"
        aria-modal="true"
        aria-label={title}
      >
        {/* Header */}
        <div className="flex shrink-0 items-center justify-between gap-3 px-6 pt-5 pb-4">
          <div className="flex min-w-0 items-center gap-2.5">
            <Braces size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
            <h2 className="truncate text-base font-bold leading-tight">{title}</h2>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <StudioAnimatedIcon
              animation={copy}
              size={17}
              disabled={copied}
              fallback={copied ? <Check size={17} /> : <Copy size={17} />}
              render={(events, icon) => (
                <button
                  {...events}
                  type="button"
                  onClick={onCopy}
                  aria-label={s.modelsCopyJson}
                  title={s.modelsCopyJson}
                  className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                  style={{
                    color: copied
                      ? 'var(--studio-status-success, #047857)'
                      : 'var(--studio-text-tertiary, #475569)',
                  }}
                >
                  {icon}
                </button>
              )}
            />
            <button
              type="button"
              onClick={onDismiss}
              aria-label={s.commonClose}
              className="flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10"
              style={{ color: 'var(--studio-text-tertiary, #475569)' }}
            >
              <X size={18} />
            </button>
          </div>
        </div>

        <div className="h-px w-full" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />

        {/* Code area：自身即滚动容器，纵向/横向均可滚动 */}
        <div
          className="studio-scroll-visible mx-6 my-4 min-h-0 flex-1 overflow-auto overscroll-contain rounded-lg px-4 py-3"
          style={{
            backgroundColor: 'var(--md-sys-color-inverse-surface, #0F172A)',
            color: 'var(--md-sys-color-inverse-on-surface, #F8FAFC)',
          }}
          tabIndex={0}
          role="region"
          aria-label={title}
        >
          <pre className="whitespace-pre font-mono text-[12px] leading-5">{jsonContent}</pre>
        </div>

        <div className="h-px w-full" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />

        {/* Footer */}
        <div className="flex shrink-0 items-center justify-end gap-2 px-6 pt-4 pb-5">
          <button
            type="button"
            onClick={onDismiss}
            className="cursor-pointer rounded-lg border px-4 py-2 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              color: 'var(--studio-text-secondary, #334155)',
            }}
          >
            {s.commonClose}
          </button>
          <StudioAnimatedIcon
            animation={copy}
            size={14}
            disabled={copied}
            fallback={copied ? <Check size={14} /> : <Copy size={14} />}
            render={(events, icon) => (
              <button
                {...events}
                type="button"
                onClick={onCopy}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
                style={{
                  backgroundColor: copied
                    ? 'var(--studio-status-success, #047857)'
                    : 'var(--md-sys-color-primary, #0284C7)',
                  color: 'var(--md-sys-color-on-primary, #FFFFFF)',
                }}
              >
                {icon}
                <span>{s.modelsCopyJson}</span>
              </button>
            )}
          />
        </div>
      </div>
    </StudioModalBackdrop>
  );
};

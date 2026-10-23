import React from 'react';
import { Copy, Check, Braces } from 'lucide-react';
import copy from 'react-useanimations/lib/copy';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';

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

  const copyHeaderButton = (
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
  );

  return (
    <StudioDialogScaffold
      title={title}
      icon={<Braces size={18} />}
      headerAccessory={copyHeaderButton}
      maxWidth={720}
      maxHeight="78vh"
      zIndex={10110}
      onDismiss={onDismiss}
      contentClassName="p-0 flex flex-col min-h-0"
      cardStyle={{ minHeight: 'min(360px, 78vh)' }}
      actions={
        <>
          <StudioButton
            variant="outlined"
            size="sm"
            onClick={onDismiss}
          >
            {s.commonClose}
          </StudioButton>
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
        </>
      }
    >
      {/* Code area：自身即滚动容器，纵向/横向均可滚动 */}
      <div
        className="studio-scroll-visible mx-6 my-2 min-h-0 flex-1 overflow-auto overscroll-contain rounded-lg px-4 py-3"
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
    </StudioDialogScaffold>
  );
};

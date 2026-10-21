import React, { useEffect, useState, useRef } from 'react';
import { X } from 'lucide-react';
import { StudioModalBackdrop } from './StudioModalBackdrop';

export interface StudioDialogScaffoldProps {
  /** 对话框标题 */
  title: string;
  /** 关闭回调 */
  onDismiss: () => void;
  /** 副标题（可选，1:1 对齐 CMP `subtitle`） */
  subtitle?: string;
  /** 标题左侧图标（可选，1:1 对齐 CMP `icon`） */
  icon?: React.ReactNode;
  /** 最大宽度，默认 500px（1:1 对齐 CMP `maxWidth = 500.dp`） */
  maxWidth?: number;
  /** 内容区自定义类名 */
  contentClassName?: string;
  /** 底部操作区（1:1 对齐 CMP `actions: RowScope.() -> Unit`） */
  actions?: React.ReactNode;
  /** 是否禁止点击遮罩关闭 */
  disableBackdropClose?: boolean;
  children: React.ReactNode;
}

/**
 * Antigravity Studio 标准弹窗脚手架 (StudioDialogScaffold)
 * 1:1 对齐 CMP `components/StudioSurfaces.kt::StudioDialogScaffold`
 *
 * 视觉与工程契约：
 * 1. 底层接入 `StudioModalBackdrop`，100% 物理全屏毛玻璃与景深暗角，彻底覆盖包括侧边栏在内的窗口；
 * 2. 桌面居中：严密居中于整个应用窗口，尺寸 `min 360px`，`max = maxWidth`（默认 500px），占视口最大 92%；
 * 3. 浮岛卡片：圆角 24px (`StudioRadius.dialog`)，双层微透光边框与 25px 扩散深度立体阴影；
 * 4. 标准 Header：图标容器 36×36 圆角 8px (primary 10% 底 + 20% 边框) + 标题 16px 粗体 + 副标题 12px；
 * 5. 规范 Actions：右对齐操作区；
 * 6. 交互响应：Esc 关闭、点击遮罩关闭（可禁用）、打开自动聚焦。
 */
export const StudioDialogScaffold: React.FC<StudioDialogScaffoldProps> = ({
  title,
  onDismiss,
  subtitle,
  icon,
  maxWidth = 500,
  contentClassName,
  actions,
  disableBackdropClose = false,
  children,
}) => {
  const [visible, setVisible] = useState(false);
  const cardRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const timer = requestAnimationFrame(() => setVisible(true));
    cardRef.current?.focus();
    return () => cancelAnimationFrame(timer);
  }, []);

  return (
    <StudioModalBackdrop onDismiss={onDismiss} disableBackdropClose={disableBackdropClose}>
      <div
        ref={cardRef}
        tabIndex={-1}
        className="flex max-h-[88vh] w-full flex-col overflow-hidden rounded-3xl border outline-none transition-all duration-200 ease-out"
        style={{
          width: `min(${maxWidth}px, 92vw)`,
          minWidth: 360,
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
        aria-label={title}
      >
        {/* 1. Header */}
        <div className="flex shrink-0 items-center justify-between gap-3 px-6 pt-6 pb-4">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            {icon && (
              <div
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border"
                style={{
                  backgroundColor:
                    'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                  borderColor:
                    'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 20%, transparent)',
                  color: 'var(--md-sys-color-primary, #0284C7)',
                }}
              >
                {icon}
              </div>
            )}
            <div className="flex min-w-0 flex-col gap-0.5">
              <h2 className="truncate text-base font-bold leading-tight">{title}</h2>
              {subtitle && subtitle.trim() !== '' && (
                <p
                  className="truncate text-xs leading-snug"
                  style={{ color: 'var(--studio-text-tertiary, #475569)' }}
                >
                  {subtitle}
                </p>
              )}
            </div>
          </div>

          <button
            type="button"
            onClick={onDismiss}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10 cursor-pointer"
            style={{ color: 'var(--studio-text-tertiary, #475569)' }}
            aria-label="Close"
          >
            <X size={18} />
          </button>
        </div>

        {/* 2. Content */}
        <div className={`flex-1 overflow-y-auto px-6 pb-2 ${contentClassName ?? ''}`}>
          {children}
        </div>

        {/* 3. Actions (Footer) */}
        {actions && (
          <div className="flex shrink-0 items-center justify-end gap-2 px-6 pt-4 pb-6">
            {actions}
          </div>
        )}
      </div>
    </StudioModalBackdrop>
  );
};

export interface SkeletonCardProps {
  /** 骨架卡高度，默认 72px（1:1 对齐 CMP `SkeletonCard`） */
  height?: number;
  className?: string;
}

/**
 * 优雅骨架屏加载卡片（1:1 对齐 CMP `StudioSurfaces.kt::SkeletonCard`）
 *
 * 结构：36px 方形头像占位 + 两行文本占位（40% / 70% 宽度）。
 */
export const SkeletonCard: React.FC<SkeletonCardProps> = ({ height = 72, className }) => (
  <div
    className={`studio-skeleton-shimmer flex w-full items-center gap-4 rounded-xl border px-5 ${className ?? ''}`}
    style={{
      height,
      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
    }}
  >
    <div
      className="h-9 w-9 shrink-0 rounded-lg"
      style={{ backgroundColor: 'var(--md-sys-color-surface-container-highest, #E2E8F0)' }}
    />
    <div className="flex flex-1 flex-col gap-1.5">
      <div
        className="h-3.5 w-2/5 rounded"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-highest, #E2E8F0)' }}
      />
      <div
        className="h-2.5 w-[70%] rounded"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-highest, #E2E8F0)' }}
      />
    </div>
  </div>
);

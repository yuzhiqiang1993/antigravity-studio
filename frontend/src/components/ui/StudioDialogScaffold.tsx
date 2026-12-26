import React, { useEffect, useState, useRef } from 'react';
import { X } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { StudioModalBackdrop } from './StudioModalBackdrop';

interface StudioDialogScaffoldProps {
  /** 对话框标题（bare 模式下可选） */
  title?: React.ReactNode;
  /** 关闭回调 */
  onDismiss: () => void;
  /** 副标题（可选） */
  subtitle?: string;
  /** 标题左侧图标（可选） */
  icon?: React.ReactNode;
  /** 标题右侧附加操作/控件（在关闭按钮左侧） */
  headerAccessory?: React.ReactNode;
  /** 最大宽度，默认 500px */
  maxWidth?: number;
  /** 自定义最大高度（如 '86vh', '92vh', 650），默认 '88vh' */
  maxHeight?: number | string;
  /** 显式卡片高度（可选，如固定高度向导弹窗） */
  height?: number | string;
  /** 内容区自定义类名 */
  contentClassName?: string;
  /** 底部操作区 */
  actions?: React.ReactNode;
  /** 底部操作区容器类名（默认 'justify-end'） */
  actionsClassName?: string;
  /** 是否禁止点击遮罩关闭 */
  disableBackdropClose?: boolean;
  /** 是否禁止 Esc 键关闭 */
  disableEscapeKey?: boolean;
  /** 是否隐藏右上角关闭按钮（用于强制更新等不可关闭的模态流） */
  hideCloseButton?: boolean;
  /** 自定义遮罩层级（透传给 StudioModalBackdrop），默认 9990 */
  zIndex?: number;
  /** 裸卡片/向导模式：为 true 时不渲染默认 Header 与 Actions 外壳，由 children 全权负责内部排版，但保留统一 Backdrop、圆角 24px、边框阴影与进场 scale+fade 动画 */
  bare?: boolean;
  /** 自定义卡片外层类名 */
  cardClassName?: string;
  /** 自定义卡片样式 */
  cardStyle?: React.CSSProperties;
  children: React.ReactNode;
}

/**
 * Antigravity Studio 标准弹窗脚手架 (StudioDialogScaffold)
 * :StudioDialogScaffold`
 *
 * 视觉与工程契约：
 * 1. 底层接入 `StudioModalBackdrop`，100% 物理全屏毛玻璃与景深暗角，彻底覆盖包括侧边栏在内的窗口；
 * 2. 桌面居中：严密居中于整个应用窗口，尺寸 `min 360px`（或 <= maxWidth），`max = maxWidth`（默认 500px），占视口最大 92%；
 * 3. 浮岛卡片：圆角 24px (`StudioRadius.dialog` / `rounded-3xl`)，双层微透光边框与 25px 扩散深度立体阴影；
 * 4. 标准 Header：图标容器 36×36 圆角 8px (primary 10% 底 + 20% 边框) + 标题 16px 粗体 + 副标题 12px；
 * 5. 规范 Actions：操作区（支持 actionsClassName 调整排版如 `justify-between`）；
 * 6. 向导支持：bare 模式支持多步向导完全自定义内嵌面板，统一继承 Backdrop、卡片基底与平滑进场动效；
 * 7. 交互响应：Esc 关闭（可配置 disableEscapeKey）、点击遮罩关闭（可禁用）、打开自动聚焦。
 */
const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',');

export const StudioDialogScaffold: React.FC<StudioDialogScaffoldProps> = ({
  title,
  onDismiss,
  subtitle,
  icon,
  headerAccessory,
  maxWidth = 500,
  maxHeight = '88vh',
  height,
  contentClassName,
  actions,
  actionsClassName,
  disableBackdropClose = false,
  disableEscapeKey = false,
  hideCloseButton = false,
  zIndex,
  bare = false,
  cardClassName,
  cardStyle,
  children,
}) => {
  const { visible, cardRef } = useDialogFocus();

  const resolvedMaxHeight = typeof maxHeight === 'number' ? `${maxHeight}px` : maxHeight;
  const resolvedHeight = typeof height === 'number' ? `${height}px` : height;

  return (
    <StudioModalBackdrop
      onDismiss={onDismiss}
      disableBackdropClose={disableBackdropClose}
      disableEscapeKey={disableEscapeKey}
      zIndex={zIndex}
    >
      <div
        ref={cardRef}
        tabIndex={-1}
        className={`flex w-full flex-col overflow-hidden rounded-3xl border outline-none transition-all duration-200 ease-out ${cardClassName ?? ''}`}
        style={{
          width: `min(${maxWidth}px, 92vw)`,
          minWidth: Math.min(360, maxWidth),
          height: resolvedHeight,
          // 对话框居中，按上下对称空间限制高度，避免大弹窗的关闭键落入系统按钮区。
          maxHeight: `min(${resolvedMaxHeight}, 100vh - 2 * var(--studio-titlebar-height, 0px))`,
          backgroundColor: 'var(--md-sys-color-surface-container-high)',
          borderColor: 'var(--md-sys-color-outline-variant)',
          color: 'var(--studio-text-primary)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
          transform: visible ? 'scale(1)' : 'scale(0.96)',
          opacity: visible ? 1 : 0,
          ...cardStyle,
        }}
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === 'string' ? title : undefined}
      >
        {bare ? (
          children
        ) : (
          <>
            {/* 1. Header */}
            {(title !== undefined || icon !== undefined || headerAccessory !== undefined) && (
              <DialogHeader
                icon={icon}
                title={title}
                subtitle={subtitle}
                headerAccessory={headerAccessory}
                hideCloseButton={hideCloseButton}
                onDismiss={onDismiss}
              />
            )}

            {/* 2. Content */}
            <div className={`flex-1 overflow-y-auto px-6 pb-2 ${contentClassName ?? ''}`}>
              {children}
            </div>

            {/* 3. Actions (Footer) */}
            {actions && (
              <div
                className={`flex shrink-0 items-center gap-2 px-6 pt-4 pb-6 ${actionsClassName ?? 'justify-end'}`}
              >
                {actions}
              </div>
            )}
          </>
        )}
      </div>
    </StudioModalBackdrop>
  );
};

interface SkeletonCardProps {
  /** 骨架卡高度，默认 72px */
  height?: number;
  className?: string;
}

/**
 * 优雅骨架屏加载卡片
 *
 * 结构：36px 方形头像占位 + 两行文本占位（40% / 70% 宽度）。
 */
export const SkeletonCard: React.FC<SkeletonCardProps> = ({ height = 72, className }) => (
  <div
    className={`studio-skeleton-shimmer flex w-full items-center gap-4 rounded-xl border px-5 ${className ?? ''}`}
    style={{
      height,
      borderColor: 'var(--md-sys-color-outline-variant)',
    }}
  >
    <div
      className="h-9 w-9 shrink-0 rounded-lg"
      style={{ backgroundColor: 'var(--md-sys-color-surface-container-highest)' }}
    />
    <div className="flex flex-1 flex-col gap-1.5">
      <div
        className="h-3.5 w-2/5 rounded"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-highest)' }}
      />
      <div
        className="h-2.5 w-[70%] rounded"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-highest)' }}
      />
    </div>
  </div>
);

function useDialogFocus() {
  const [visible, setVisible] = useState(false);
  const cardRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const previouslyFocused =
      typeof document !== 'undefined' && document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const timer = requestAnimationFrame(() => setVisible(true));
    cardRef.current?.focus();

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Tab') return;
      const container = cardRef.current;
      if (!container) return;
      const focusables = Array.from(
        container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
      ).filter((el) => el.offsetParent !== null || el === document.activeElement);
      if (focusables.length === 0) {
        event.preventDefault();
        container.focus();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement;
      if (event.shiftKey) {
        if (active === first || active === container || !container.contains(active)) {
          event.preventDefault();
          last.focus();
        }
      } else if (active === last || !container.contains(active)) {
        event.preventDefault();
        first.focus();
      }
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => {
      cancelAnimationFrame(timer);
      document.removeEventListener('keydown', handleKeyDown);
      if (previouslyFocused && previouslyFocused.isConnected) {
        previouslyFocused.focus();
      }
    };
  }, []);
  return { visible, cardRef };
}


function DialogHeader({icon, title, subtitle, headerAccessory, hideCloseButton, onDismiss}: {
  icon: StudioDialogScaffoldProps["icon"];
  title: StudioDialogScaffoldProps["title"];
  subtitle: StudioDialogScaffoldProps["subtitle"];
  headerAccessory: StudioDialogScaffoldProps["headerAccessory"];
  hideCloseButton: boolean;
  onDismiss: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 items-center justify-between gap-3 px-6 pt-6 pb-4">
      <div className="flex min-w-0 flex-1 items-center gap-3">
        {icon && (
          <div
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-primary) 20%, transparent)',
              color: 'var(--studio-text-accent)',
            }}
          >
            {icon}
          </div>
        )}
        <div className="flex min-w-0 flex-col gap-0.5">
          {typeof title === 'string' ? (
            <h2 className="truncate text-base font-bold leading-tight">{title}</h2>
          ) : (
            title
          )}
          {subtitle && subtitle.trim() !== '' && (
            <p
              className="line-clamp-3 wrap-anywhere text-xs leading-snug"
              title={subtitle}
              style={{ color: 'var(--studio-text-tertiary)' }}
            >
              {subtitle}
            </p>
          )}
        </div>
      </div>

      <div className="flex items-center gap-2 shrink-0">
        {headerAccessory}
        {!hideCloseButton && (
          <button
            type="button"
            onClick={onDismiss}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10 cursor-pointer"
            style={{ color: 'var(--studio-text-tertiary)' }}
            aria-label={s.commonClose}
          >
            <X size={18} />
          </button>
        )}
      </div>
    </div>
  );
}

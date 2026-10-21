import React from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown } from 'lucide-react';

/**
 * Studio 下拉菜单（符合 MyGo 桌面端规范）
 *
 * - 圆角 12px，消费 surface-container-high 底板 + 1px outline-variant 边框 + 层级阴影；
 * - 宽度弹性，最大 360px（由调用方通过 className 覆写）；
 * - 点击外部关闭；Esc 关闭；
 * - 遵循 1:1 绝对等字号法则（菜单项与触发器一律 12px text-xs）。
 */
export interface StudioDropdownMenuProps {
  open: boolean;
  onClose: () => void;
  children: React.ReactNode;
  /** 对齐方式，默认 left */
  align?: 'left' | 'right';
  /** 最小宽度 */
  minWidth?: number;
  /** 最大高度，超出滚动 */
  maxHeight?: number;
  className?: string;
}

export const StudioDropdownMenu: React.FC<StudioDropdownMenuProps> = ({
  open,
  onClose,
  children,
  align = 'left',
  minWidth = 200,
  maxHeight = 420,
  className,
}) => {
  const anchorRef = React.useRef<HTMLSpanElement | null>(null);
  const menuRef = React.useRef<HTMLDivElement | null>(null);
  const [position, setPosition] = React.useState<{ top: number; left: number; maxHeight: number } | null>(null);

  /**
   * 菜单通过 Portal 渲染到 body：
   * 弹窗内容区是 `overflow-y-auto`，绝对定位的菜单会被裁掉一截，
   * 因此改成 fixed 定位 + 隐藏锚点测量触发器位置，空间不足时向上翻转。
   */
  const updatePosition = React.useCallback(() => {
    const anchor = anchorRef.current;
    const menu = menuRef.current;
    const host = anchor?.parentElement;
    if (!host) return;

    const rect = host.getBoundingClientRect();
    const viewportWidth = window.innerWidth;
    const viewportHeight = window.innerHeight;
    const gap = 4;
    const edge = 8;

    const menuWidth = Math.max(menu?.offsetWidth || 0, minWidth);
    let left = align === 'right' ? rect.right - menuWidth : rect.left;
    left = Math.max(edge, Math.min(left, viewportWidth - menuWidth - edge));

    const spaceBelow = viewportHeight - rect.bottom - gap - edge;
    const spaceAbove = rect.top - gap - edge;
    const wantedHeight = Math.min(menu?.scrollHeight || maxHeight, maxHeight);
    const placeAbove = spaceBelow < Math.min(wantedHeight, 180) && spaceAbove > spaceBelow;
    const available = placeAbove ? spaceAbove : spaceBelow;
    const resolvedMaxHeight = Math.max(120, Math.min(maxHeight, available));
    const top = placeAbove
      ? Math.max(edge, rect.top - gap - Math.min(wantedHeight, resolvedMaxHeight))
      : rect.bottom + gap;

    setPosition({ top, left, maxHeight: resolvedMaxHeight });
  }, [align, minWidth, maxHeight]);

  React.useLayoutEffect(() => {
    if (!open) {
      setPosition(null);
      return;
    }
    updatePosition();
    const raf = requestAnimationFrame(updatePosition);
    return () => cancelAnimationFrame(raf);
  }, [open, updatePosition]);

  React.useEffect(() => {
    if (!open) return;
    const onDocMouseDown = (e: MouseEvent) => {
      const target = e.target as Node;
      const host = anchorRef.current?.parentElement;
      // 点在菜单或触发器容器内都不算「外部」，否则触发器无法再次点击收起
      if (menuRef.current?.contains(target) || host?.contains(target)) return;
      onClose();
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        onClose();
      }
    };
    const onReflow = () => updatePosition();
    document.addEventListener('mousedown', onDocMouseDown);
    document.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('resize', onReflow);
    // 捕获阶段监听滚动：菜单跟着触发器走，避免错位
    window.addEventListener('scroll', onReflow, true);
    return () => {
      document.removeEventListener('mousedown', onDocMouseDown);
      document.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('resize', onReflow);
      window.removeEventListener('scroll', onReflow, true);
    };
  }, [open, onClose, updatePosition]);

  const portalTarget =
    typeof document !== 'undefined'
      ? document.getElementById('studio-dialog-root') || document.body
      : null;

  return (
    <>
      <span ref={anchorRef} aria-hidden className="hidden" />
      {open && portalTarget && position
        ? createPortal(
            <div
              ref={menuRef}
              role="menu"
              data-app-region="no-drag"
              className={`fixed z-[9998] flex flex-col overflow-y-auto rounded-xl border py-1.5 shadow-2xl backdrop-blur-md select-none ${className ?? ''}`}
              style={{
                top: position.top,
                left: position.left,
                minWidth,
                maxHeight: position.maxHeight,
                backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                boxShadow: '0 16px 36px -8px rgba(15, 23, 42, 0.22), 0 0 0 1px rgba(15, 23, 42, 0.05)',
              }}
              onMouseDown={(e) => e.stopPropagation()}
            >
              {children}
            </div>,
            portalTarget
          )
        : null}
    </>
  );
};

/** 下拉菜单分组标题 */
export const StudioMenuSectionLabel: React.FC<{ text: string }> = ({ text }) => (
  <div
    className="px-3 py-1.5 text-[11px] font-semibold leading-none tracking-wide"
    style={{ color: 'var(--studio-text-muted, #64748B)' }}
  >
    {text}
  </div>
);

/** 下拉菜单分隔线 */
export const StudioMenuDivider: React.FC<{ className?: string }> = ({ className }) => (
  <div
    className={`my-1 h-px w-full ${className ?? ''}`}
    style={{
      backgroundColor:
        'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
    }}
  />
);

export interface StudioDropdownMenuItemProps {
  text: React.ReactNode;
  onClick?: () => void;
  /** 选中态（显示勾选槽） */
  isSelected?: boolean;
  /** 是否预留勾选槽（保证文字左对齐一致） */
  showCheckSlot?: boolean;
  /** 是否显示勾选标记（默认 = isSelected） */
  showCheck?: boolean;
  leadingIcon?: React.ReactNode;
  trailingText?: string | null;
  disabled?: boolean;
  /** 破坏性操作（错误色文字） */
  isDestructive?: boolean;
  className?: string;
}

/** 下拉菜单项（规范要求主文案严格 1:1 对齐为 12px Normal/Medium） */
export const StudioDropdownMenuItem: React.FC<StudioDropdownMenuItemProps> = ({
  text,
  onClick,
  isSelected = false,
  showCheckSlot = false,
  showCheck,
  leadingIcon,
  trailingText,
  disabled = false,
  isDestructive = false,
  className,
}) => {
  const renderCheck = showCheck ?? isSelected;
  const slot = showCheckSlot || renderCheck;

  const color = disabled
    ? 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 38%, transparent)'
    : isDestructive
      ? 'var(--studio-status-error, #B91C1C)'
      : isSelected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--studio-text-primary, #0F172A)';

  return (
    <button
      type="button"
      role="menuitem"
      disabled={disabled}
      onClick={onClick}
      className={`flex w-full items-center gap-2 px-3 py-2 text-left text-xs transition-colors ${
        disabled
          ? 'cursor-not-allowed opacity-40'
          : 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)]'
      } ${className ?? ''}`}
      style={{ color, fontWeight: isSelected ? 600 : 500 }}
    >
      {slot && (
        <span className="flex w-3.5 shrink-0 items-center justify-center">
          {renderCheck && (
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
              <path d="M20 6L9 17l-5-5" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          )}
        </span>
      )}
      {leadingIcon && <span className="flex shrink-0 items-center">{leadingIcon}</span>}
      <span className="min-w-0 flex-1 truncate">{text}</span>
      {trailingText != null && trailingText !== '' && (
        <span
          className="shrink-0 font-mono text-[11px]"
          style={{ color: 'var(--studio-text-muted, #64748B)' }}
        >
          {trailingText}
        </span>
      )}
    </button>
  );
};

/** 小型可点击胶囊触发器（主文字号 12px Medium 500，高度 34~36px） */
export const StudioChipTrigger: React.FC<{
  children: React.ReactNode;
  onClick?: () => void;
  active?: boolean;
  disabled?: boolean;
  height?: number;
  className?: string;
  title?: string;
}> = ({ children, onClick, active = false, disabled = false, height = 36, className, title }) => (
  <button
    type="button"
    title={title}
    disabled={disabled}
    onClick={onClick}
    data-app-region="no-drag"
    className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 transition-colors select-none ${
      disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer'
    } ${className ?? ''}`}
    style={{
      height,
      backgroundColor: active
        ? 'var(--md-sys-color-primary-container, #E0F2FE)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 80%, transparent)',
      borderColor: active
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--md-sys-color-outline-variant, #CBD5E1)',
      color: active
        ? 'var(--md-sys-color-on-primary-container, #075985)'
        : 'var(--studio-text-primary, #0F172A)',
      fontSize: 12,
      fontWeight: active ? 600 : 500,
    }}
  >
    {children}
    <ChevronDown size={13} className="shrink-0 opacity-70" />
  </button>
);

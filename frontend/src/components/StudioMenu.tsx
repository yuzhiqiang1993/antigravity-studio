import React from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown } from 'lucide-react';
import type { Animation, EventProps, Interaction } from 'react-useanimations';
import { StudioAnimatedIcon } from './StudioAnimatedIcon';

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
  const { anchorRef, menuRef, updatePosition, position, visible } = useMenuPosition(open, align, minWidth, maxHeight);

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
                opacity: visible ? 1 : 0,
                transform: visible ? 'scale(1)' : 'scale(0.97)',
                transformOrigin: position.placeAbove
                  ? (align === 'right' ? 'bottom right' : 'bottom left')
                  : (align === 'right' ? 'top right' : 'top left'),
                transition: 'opacity 150ms ease-out, transform 150ms ease-out',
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
    style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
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
  /** 可选微动效定义；传入时鼠标移入/移出整行菜单项触发动画 */
  animation?: Animation;
  /** 动效图标尺寸，默认 16px */
  animationSize?: number;
  /** 动效交互方式，默认 hover-replay */
  interaction?: Interaction;
  /** 是否处于已激活状态 */
  active?: boolean;
  trailingText?: string | null;
  trailing?: React.ReactNode;
  disabled?: boolean;
  /** 破坏性操作（错误色文字） */
  isDestructive?: boolean;
  title?: string;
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
  animation,
  animationSize = 16,
  interaction = 'hover',
  active,
  trailingText,
  trailing,
  disabled = false,
  isDestructive = false,
  title,
  className,
}) => {
  const renderCheck = showCheck ?? isSelected;
  const slot = showCheckSlot || renderCheck;

  const color = disabled
    ? 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 38%, transparent)'
    : isDestructive
      ? 'var(--studio-status-error, #B91C1C)'
      : isSelected
        ? 'var(--studio-text-accent, #075985)'
        : 'var(--studio-text-primary, #0F172A)';

  const renderContent = (events: Partial<EventProps> = {}, animatedIconNode?: React.ReactNode) => (
    <button
      type="button"
      role="menuitem"
      title={title}
      disabled={disabled}
      {...events}
      onClick={(e) => {
        events.onClick?.(e);
        onClick?.();
      }}
      className={`mx-1 flex items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors ${
        disabled
          ? trailing != null
            ? 'cursor-not-allowed opacity-75'
            : 'cursor-not-allowed opacity-40'
          : isSelected
            ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_16%,transparent)] cursor-pointer'
            : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)] cursor-pointer'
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
      {(animatedIconNode ?? leadingIcon) && (
        <span className="flex shrink-0 items-center">{animatedIconNode ?? leadingIcon}</span>
      )}
      <span className="min-w-0 flex-1 truncate">{text}</span>
      {trailing != null ? (
        <span className="flex shrink-0 items-center">{trailing}</span>
      ) : trailingText != null && trailingText !== '' ? (
        <span
          className="shrink-0 font-mono text-[11px]"
          style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
        >
          {trailingText}
        </span>
      ) : null}
    </button>
  );

  if (animation) {
    return (
      <StudioAnimatedIcon
        animation={animation}
        fallback={leadingIcon}
        size={animationSize}
        strokeColor={color}
        interaction={interaction}
        active={active}
        disabled={disabled}
        render={renderContent}
      />
    );
  }

  return renderContent();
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
    <ChevronDown
      size={13}
      className={`shrink-0 opacity-70 transition-transform duration-200 ${active ? 'rotate-180' : ''}`}
    />
  </button>
);

export interface StudioSelectOption<T> {
  value: T;
  label: React.ReactNode;
  triggerLabel?: React.ReactNode;
  triggerTrailing?: React.ReactNode;
  icon?: React.ReactNode;
  description?: string;
  trailing?: React.ReactNode;
  disabled?: boolean;
  dividerBefore?: boolean;
  sectionLabel?: string;
  title?: string;
}

export interface StudioSelectProps<T> {
  value: T;
  options: StudioSelectOption<T>[];
  onChange: (value: T) => void;
  placeholder?: string;
  disabled?: boolean;
  size?: 'sm' | 'md';
  className?: string;
  triggerClassName?: string;
  triggerHeight?: number;
  align?: 'left' | 'right';
  minWidth?: number;
  maxHeight?: number;
}

/**
 * 通用单选下拉组件 (StudioSelect)
 * 封装 StudioChipTrigger + StudioDropdownMenu + StudioDropdownMenuItem
 */
export function StudioSelect<T>({
  value,
  options,
  onChange,
  placeholder,
  disabled = false,
  size = 'md',
  className,
  triggerClassName,
  triggerHeight,
  align = 'left',
  minWidth,
  maxHeight,
}: StudioSelectProps<T>): React.ReactElement {
  const [open, setOpen] = React.useState(false);
  const selectedOption = options.find((opt) => opt.value === value);
  const resolvedHeight = triggerHeight ?? (size === 'sm' ? 28 : 34);

  return (
    <div className={`relative inline-flex ${className ?? ''}`}>
      <StudioChipTrigger
        disabled={disabled}
        active={open}
        height={resolvedHeight}
        onClick={() => setOpen((prev) => !prev)}
        className={triggerClassName}
      >
        {selectedOption?.icon && (
          <span className="flex shrink-0 items-center mr-0.5">{selectedOption.icon}</span>
        )}
        <span className="truncate">
          {selectedOption ? (selectedOption.triggerLabel ?? selectedOption.label) : (placeholder ?? '')}
        </span>
        {selectedOption?.triggerTrailing && (
          <span className="flex shrink-0 items-center">{selectedOption.triggerTrailing}</span>
        )}
      </StudioChipTrigger>
      <StudioDropdownMenu
        open={open}
        onClose={() => setOpen(false)}
        align={align}
        minWidth={minWidth}
        maxHeight={maxHeight}
      >
        {options.map((opt, idx) => (
          <React.Fragment key={`${String(opt.value)}-${idx}`}>
            {opt.dividerBefore && <StudioMenuDivider />}
            {opt.sectionLabel && <StudioMenuSectionLabel text={opt.sectionLabel} />}
            <StudioDropdownMenuItem
              disabled={opt.disabled}
              title={opt.title}
              isSelected={opt.value === value}
              leadingIcon={opt.icon}
              trailing={opt.trailing}
              trailingText={opt.description}
              text={opt.label}
              onClick={() => {
                if (opt.disabled) return;
                onChange(opt.value);
                setOpen(false);
              }}
            />
          </React.Fragment>
        ))}
      </StudioDropdownMenu>
    </div>
  );
}

function useMenuPosition(open: boolean, align: 'left' | 'right', minWidth: number, maxHeight: number) {
  const anchorRef = React.useRef<HTMLSpanElement | null>(null);
  const menuRef = React.useRef<HTMLDivElement | null>(null);
  const [position, setPosition] = React.useState<{ top: number; left: number; maxHeight: number; placeAbove?: boolean } | null>(null);
  const [visible, setVisible] = React.useState(false);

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

    setPosition({ top, left, maxHeight: resolvedMaxHeight, placeAbove });
  }, [align, minWidth, maxHeight]);

  React.useLayoutEffect(() => {
    if (!open) {
      setPosition(null);
      setVisible(false);
      return;
    }
    updatePosition();
    const raf = requestAnimationFrame(() => {
      updatePosition();
      setVisible(true);
    });
    return () => {
      cancelAnimationFrame(raf);
      setVisible(false);
    };
  }, [open, updatePosition]);
  return { anchorRef, menuRef, updatePosition, position, visible };
}

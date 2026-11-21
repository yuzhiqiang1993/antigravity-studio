import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { Loader2 } from 'lucide-react';
import type { Animation, EventProps, Interaction } from 'react-useanimations';
import { StudioAnimatedIcon } from './StudioAnimatedIcon';
import { StudioTooltip, type TooltipPosition } from './StudioTooltip';
import type { StudioButtonVariant } from './StudioButton';

export type StudioIconButtonSize = 'xs' | 'sm' | 'md' | 'lg' | number;

export interface StudioIconButtonProps
  extends Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  icon: React.ReactNode;
  /** 可选微动效定义；传入时自动呈现动效图标，原静态 icon 作为降级回退 */
  animation?: Animation;
  /** 动效交互方式，默认为 hover-replay，状态开关可传 click-toggle */
  interaction?: Interaction;
  /** 用于 click-toggle 等两态动效，标记当前是否为激活/已切换态 */
  active?: boolean;
  /** 仅在真正处于在途任务时保持持续循环播放 */
  playing?: boolean;
  /** 动效图标线条颜色，默认跟随前景色 currentColor */
  strokeColor?: string;
  /** 动效图标填充颜色 */
  fillColor?: string;
  /** 动效图标尺寸，默认按按钮规格自适应 */
  animationSize?: number;
  variant?: StudioButtonVariant;
  size?: StudioIconButtonSize;
  loading?: boolean;
  tooltip?: string | null;
  tooltipPosition?: TooltipPosition;
  contentDescription?: string | null;
  isDestructive?: boolean;
}

export const StudioIconButton: React.FC<StudioIconButtonProps> = ({
  icon,
  animation,
  interaction,
  active,
  playing = false,
  strokeColor,
  fillColor,
  animationSize,
  variant = 'text',
  size = 'md',
  loading = false,
  tooltip,
  tooltipPosition,
  contentDescription,
  isDestructive = false,
  disabled = false,
  className,
  style,
  onClick,
  ...props
}) => {
  const effectiveVariant = isDestructive ? 'destructive' : variant;
  const isCustomSize = typeof size === 'number';



  const sizeClasses = isCustomSize
    ? ''
    : {
        xs: 'w-6 h-6 text-xs',
        sm: 'w-8 h-8 text-xs',
        md: 'w-9 h-9 text-sm',
        lg: 'w-10 h-10 text-base',
      }[size];

  const variantClasses = variantClassesByName[effectiveVariant];

  const customStyle: React.CSSProperties = isCustomSize
    ? { width: size, height: size, ...style }
    : { ...style };

  const spinnerSize = size === 'xs' ? 12 : isCustomSize && size < 30 ? 14 : 16;
  const accessibleLabel = contentDescription ?? (typeof tooltip === 'string' ? tooltip : undefined);
  const resolvedTooltip = tooltip !== undefined ? tooltip : contentDescription;

  const defaultAnimatedSize = isCustomSize
    ? Math.max(14, Math.round((size as number) * 0.5))
    : {
        xs: 12,
        sm: 14,
        md: 18,
        lg: 20,
      }[size];

  const renderButton = (events: Partial<EventProps> = {}, animatedIcon?: React.ReactNode) => {
    const isInteractive = !disabled && !loading;
    const buttonProps: React.ButtonHTMLAttributes<HTMLButtonElement> = {
      ...props,
      ...(isInteractive ? events : {}),
      onClick: isInteractive
        ? (e: React.MouseEvent<HTMLButtonElement>) => {
            events.onClick?.(e);
            onClick?.(e);
          }
        : undefined,
    };

    const button = (
      <button
        type="button"
        disabled={disabled || loading}
        data-app-region="no-drag"
        aria-label={accessibleLabel}
        className={twMerge(clsx(baseClasses, sizeClasses, variantClasses, className))}
        style={customStyle}
        {...buttonProps}
      >
        {loading ? (
          <Loader2 size={spinnerSize} className="animate-spin shrink-0" />
        ) : (
          <span className="flex items-center justify-center shrink-0">
            {animatedIcon ?? icon}
          </span>
        )}
      </button>
    );

    if (!resolvedTooltip) {
      return button;
    }

    return (
      <StudioTooltip text={resolvedTooltip} position={tooltipPosition}>
        {button}
      </StudioTooltip>
    );
  };

  if (!animation) {
    return renderButton();
  }

  return (
    <StudioAnimatedIcon
      animation={animation}
      fallback={icon}
      size={animationSize ?? defaultAnimatedSize}
      strokeColor={strokeColor}
      fillColor={fillColor}
      disabled={disabled || loading}
      playing={playing || loading}
      interaction={interaction}
      active={active}
      render={renderButton}
    />
  );
};

const baseClasses =
  'relative inline-flex items-center justify-center shrink-0 rounded-lg select-none transition-all duration-150 active:scale-[0.97] disabled:opacity-40 disabled:pointer-events-none disabled:cursor-not-allowed cursor-pointer';

const variantClassesByName = {
  primary:
    'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105 shadow-2xs active:brightness-95',
  tonal:
    'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] hover:brightness-95 dark:hover:brightness-110 active:brightness-90',
  neutral:
    'bg-[var(--md-sys-color-surface-container)] text-[var(--md-sys-color-on-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:border-[var(--md-sys-color-outline)]',
  outlined:
    'border border-[var(--md-sys-color-outline-variant)] bg-transparent text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container)] hover:border-[var(--md-sys-color-outline)]',
  text:
    'bg-transparent text-[var(--studio-icon-base,#334155)] dark:text-[var(--studio-icon-base,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 hover:text-[var(--studio-text-accent,#075985)]',
  danger:
    'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] hover:brightness-105 active:brightness-95',
  destructive:
    'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] hover:brightness-105 active:brightness-95',
  'destructive-outline':
    'border border-[color-mix(in_srgb,var(--md-sys-color-error,#B91C1C)_55%,transparent)] bg-transparent text-[var(--md-sys-color-error,#B91C1C)] hover:bg-[var(--studio-badge-error-bg)] active:scale-[0.97]',
};

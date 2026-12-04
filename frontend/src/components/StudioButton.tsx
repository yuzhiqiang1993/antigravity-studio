import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { Loader2 } from 'lucide-react';
import type { Animation, EventProps, Interaction } from 'react-useanimations';
import { StudioAnimatedIcon } from './StudioAnimatedIcon';

export type StudioButtonVariant =
  | 'primary'
  | 'tonal'
  | 'neutral'
  | 'outlined'
  | 'text'
  | 'danger'
  | 'destructive'
  | 'destructive-outline';

export type StudioButtonSize = 'xs' | 'sm' | 'md' | 'lg';

export interface StudioButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: StudioButtonVariant;
  size?: StudioButtonSize;
  loading?: boolean;
  icon?: React.ReactNode;
  animation?: Animation;
  animationSize?: number;
  strokeColor?: string;
  fillColor?: string;
  interaction?: Interaction;
  isDestructive?: boolean;
}

export function studioButtonEventProps(
  props: React.ButtonHTMLAttributes<HTMLButtonElement>,
  events: Partial<EventProps>,
  isInteractive: boolean,
  onClick?: React.MouseEventHandler<HTMLButtonElement>,
): React.ButtonHTMLAttributes<HTMLButtonElement> {
  return {
    ...props,
    ...(isInteractive ? events : {}),
    onClick: isInteractive
      ? (event) => {
          events.onClick?.(event);
          onClick?.(event);
        }
      : undefined,
  };
}

export const StudioButton: React.FC<StudioButtonProps> = ({
  children,
  variant = 'primary',
  size = 'md',
  loading = false,
  icon,
  animation,
  animationSize,
  strokeColor,
  fillColor,
  interaction = 'hover-replay',
  isDestructive = false,
  disabled,
  className,
  onClick,
  ...props
}) => {
  const effectiveVariant = isDestructive ? 'destructive' : variant;

  const baseClasses =
    'relative inline-flex items-center justify-center font-semibold select-none transition-all duration-150 active:scale-[0.98] disabled:opacity-40 disabled:pointer-events-none disabled:cursor-not-allowed cursor-pointer';

  const sizeClasses = {
    xs: 'h-[26px] text-[11px] px-2 gap-1 rounded-lg',
    sm: 'h-[32px] text-xs px-3 gap-1.5 rounded-lg',
    md: 'h-[36px] text-xs px-4 gap-2 rounded-lg',
    lg: 'h-[40px] text-sm px-5 gap-2.5 rounded-xl',
  }[size];

  const variantClasses = {
    primary:
      'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105 shadow-2xs active:brightness-95',
    tonal:
      'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] hover:brightness-95 dark:hover:brightness-110 active:brightness-90',
    neutral:
      'bg-[var(--md-sys-color-surface-container)] text-[var(--md-sys-color-on-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:border-[var(--md-sys-color-outline)] active:bg-[var(--md-sys-color-surface-container-highest)]',
    outlined:
      'border border-[var(--md-sys-color-outline-variant)] bg-transparent text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container)] hover:border-[var(--md-sys-color-outline)]',
    text:
      'bg-transparent text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-container-high)]',
    danger:
      'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] border border-[var(--studio-status-destructive-border,rgba(185,28,28,0.4))] hover:brightness-105 shadow-2xs active:brightness-95',
    destructive:
      'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] border border-[var(--studio-status-destructive-border,rgba(185,28,28,0.4))] hover:brightness-105 shadow-2xs active:brightness-95',
    'destructive-outline':
      'border border-[color-mix(in_srgb,var(--md-sys-color-error,#B91C1C)_55%,transparent)] bg-transparent text-[var(--md-sys-color-error,#B91C1C)] hover:bg-[var(--studio-badge-error-bg)] active:scale-[0.98]',
  }[effectiveVariant];

  const spinnerSize = size === 'xs' ? 12 : 16;
  const defaultIconSize = size === 'xs' ? 14 : size === 'sm' ? 16 : size === 'lg' ? 20 : 18;
  const isInteractive = !disabled && !loading;

  const renderButton = (events: Partial<EventProps> = {}, animatedIcon?: React.ReactNode) => {
    const buttonProps = studioButtonEventProps(props, events, isInteractive, onClick);

    return (
      <button
        disabled={disabled || loading}
        data-app-region="no-drag"
        className={twMerge(clsx(baseClasses, sizeClasses, variantClasses, className))}
        {...buttonProps}
      >
        {loading ? (
          <Loader2 size={spinnerSize} className="animate-spin shrink-0" />
        ) : animatedIcon || icon ? (
          <span className="shrink-0 flex items-center justify-center">{animatedIcon || icon}</span>
        ) : null}
        {children}
      </button>
    );
  };

  if (animation) {
    return (
      <StudioAnimatedIcon
        animation={animation}
        fallback={icon || null}
        size={animationSize || defaultIconSize}
        strokeColor={strokeColor || 'currentColor'}
        fillColor={fillColor}
        disabled={disabled || loading}
        interaction={interaction}
        onActivate={onClick}
        render={(events, animatedIcon) => renderButton(events, animatedIcon)}
      />
    );
  }

  return renderButton();
};

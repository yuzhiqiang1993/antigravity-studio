import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { Loader2 } from 'lucide-react';
import { StudioTooltip, type TooltipPosition } from './StudioTooltip';
import type { StudioButtonVariant } from './StudioButton';

export type StudioIconButtonSize = 'xs' | 'sm' | 'md' | 'lg' | number;

export interface StudioIconButtonProps
  extends Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  icon: React.ReactNode;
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
  ...props
}) => {
  const effectiveVariant = isDestructive ? 'destructive' : variant;
  const isCustomSize = typeof size === 'number';

  const baseClasses =
    'relative inline-flex items-center justify-center shrink-0 rounded-lg select-none transition-all duration-150 active:scale-[0.97] disabled:opacity-40 disabled:pointer-events-none disabled:cursor-not-allowed cursor-pointer';

  const sizeClasses = isCustomSize
    ? ''
    : {
        xs: 'w-6 h-6 text-xs',
        sm: 'w-8 h-8 text-xs',
        md: 'w-9 h-9 text-sm',
        lg: 'w-10 h-10 text-base',
      }[size];

  const variantClasses = {
    primary:
      'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105 shadow-2xs active:brightness-95',
    tonal:
      'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] hover:brightness-95 dark:hover:brightness-110 active:brightness-90',
    neutral:
      'bg-[var(--md-sys-color-surface-container)] text-[var(--md-sys-color-on-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:border-[var(--md-sys-color-outline)]',
    outlined:
      'border border-[var(--md-sys-color-outline-variant)] bg-transparent text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container)] hover:border-[var(--md-sys-color-outline)]',
    text:
      'bg-transparent text-[var(--studio-icon-base,#334155)] dark:text-[var(--studio-icon-base,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 hover:text-[var(--md-sys-color-primary,#0284C7)]',
    danger:
      'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] hover:brightness-105 active:brightness-95',
    destructive:
      'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] hover:brightness-105 active:brightness-95',
    'destructive-outline':
      'border border-[color-mix(in_srgb,var(--md-sys-color-error,#B91C1C)_55%,transparent)] bg-transparent text-[var(--md-sys-color-error,#B91C1C)] hover:bg-red-500/10 active:scale-[0.97]',
  }[effectiveVariant];

  const customStyle: React.CSSProperties = isCustomSize
    ? { width: size, height: size, ...style }
    : { ...style };

  const spinnerSize = size === 'xs' ? 12 : isCustomSize && size < 30 ? 14 : 16;
  const accessibleLabel = contentDescription ?? (typeof tooltip === 'string' ? tooltip : undefined);

  const button = (
    <button
      type="button"
      disabled={disabled || loading}
      data-app-region="no-drag"
      aria-label={accessibleLabel}
      className={twMerge(clsx(baseClasses, sizeClasses, variantClasses, className))}
      style={customStyle}
      {...props}
    >
      {loading ? (
        <Loader2 size={spinnerSize} className="animate-spin shrink-0" />
      ) : (
        <span className="flex items-center justify-center shrink-0">{icon}</span>
      )}
    </button>
  );

  const resolvedTooltip = tooltip !== undefined ? tooltip : contentDescription;
  if (!resolvedTooltip) {
    return button;
  }

  return (
    <StudioTooltip text={resolvedTooltip} position={tooltipPosition}>
      {button}
    </StudioTooltip>
  );
};

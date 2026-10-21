import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { Loader2 } from 'lucide-react';

export type StudioButtonVariant = 'primary' | 'tonal' | 'outlined' | 'text' | 'danger' | 'destructive';
export type StudioButtonSize = 'sm' | 'md' | 'lg';

export interface StudioButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: StudioButtonVariant;
  size?: StudioButtonSize;
  loading?: boolean;
  icon?: React.ReactNode;
  isDestructive?: boolean;
}

export const StudioButton: React.FC<StudioButtonProps> = ({
  children,
  variant = 'primary',
  size = 'md',
  loading = false,
  icon,
  isDestructive = false,
  disabled,
  className,
  ...props
}) => {
  const effectiveVariant = isDestructive ? 'destructive' : variant;

  const baseClasses =
    'relative inline-flex items-center justify-center font-semibold rounded-xl select-none transition-all duration-150 active:scale-[0.98] disabled:opacity-40 disabled:pointer-events-none disabled:cursor-not-allowed cursor-pointer';

  const sizeClasses = {
    sm: 'h-[32px] text-xs px-3 gap-1.5',
    md: 'h-[36px] text-xs px-4 gap-2',
    lg: 'h-[40px] text-sm px-5 gap-2.5',
  }[size];

  const variantClasses = {
    primary:
      'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105 shadow-2xs active:brightness-95',
    tonal:
      'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] hover:brightness-95 dark:hover:brightness-110 active:brightness-90',
    outlined:
      'border border-[var(--md-sys-color-outline-variant)] bg-transparent text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container)] hover:border-[var(--md-sys-color-outline)]',
    text:
      'bg-transparent text-[var(--md-sys-color-primary)] hover:bg-[var(--md-sys-color-surface-container-high)]',
    danger:
      'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] border border-[var(--studio-status-destructive-border,rgba(185,28,28,0.4))] hover:brightness-105 shadow-2xs active:brightness-95',
    destructive:
      'bg-[var(--studio-status-destructive,#B91C1C)] text-[var(--studio-status-on-destructive,#FFFFFF)] border border-[var(--studio-status-destructive-border,rgba(185,28,28,0.4))] hover:brightness-105 shadow-2xs active:brightness-95',
  }[effectiveVariant];

  return (
    <button
      disabled={disabled || loading}
      data-app-region="no-drag"
      className={twMerge(clsx(baseClasses, sizeClasses, variantClasses, className))}
      {...props}
    >
      {loading ? (
        <Loader2 className="w-4 h-4 animate-spin shrink-0" />
      ) : icon ? (
        <span className="shrink-0">{icon}</span>
      ) : null}
      {children}
    </button>
  );
};

import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export type StatusBadgeVariant = 'success' | 'warning' | 'error' | 'info' | 'neutral';

export interface StatusBadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: StatusBadgeVariant;
  label: React.ReactNode;
  showDot?: boolean;
  ping?: boolean;
  size?: 'sm' | 'md';
}

export const StatusBadge: React.FC<StatusBadgeProps> = ({
  variant = 'neutral',
  label,
  showDot = true,
  ping = false,
  size = 'md',
  className,
  ...props
}) => {
  const variantStyles = {
    success: {
      badge: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300 border-emerald-200/60 dark:border-emerald-800/40',
      dot: 'bg-emerald-500',
    },
    warning: {
      badge: 'bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-300 border-amber-200/60 dark:border-amber-800/40',
      dot: 'bg-amber-500',
    },
    error: {
      badge: 'bg-rose-50 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300 border-rose-200/60 dark:border-rose-800/40',
      dot: 'bg-rose-500',
    },
    info: {
      badge: 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)]',
      dot: 'bg-[var(--md-sys-color-primary)]',
    },
    neutral: {
      badge: 'bg-slate-100 text-slate-700 dark:bg-slate-800/60 dark:text-slate-300 border-slate-200/60 dark:border-slate-700/40',
      dot: 'bg-slate-400',
    },
  }[variant];

  const sizeStyles = {
    sm: 'text-[11px] px-2 py-0.5 gap-1.5',
    md: 'text-xs px-2.5 py-1 gap-1.5',
  }[size];

  return (
    <span
      className={twMerge(
        clsx(
          'inline-flex items-center font-medium rounded-full border shadow-2xs select-none transition-colors duration-150',
          variantStyles.badge,
          sizeStyles,
          className
        )
      )}
      {...props}
    >
      {showDot && (
        <span className="relative flex h-2 w-2">
          {ping && (
            <span
              className={clsx(
                'animate-ping absolute inline-flex h-full w-full rounded-full opacity-75',
                variantStyles.dot
              )}
            />
          )}
          <span
            className={clsx(
              'relative inline-flex rounded-full h-2 w-2',
              variantStyles.dot
            )}
          />
        </span>
      )}
      <span>{label}</span>
    </span>
  );
};

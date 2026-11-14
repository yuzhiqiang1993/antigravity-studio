import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export type StatusBadgeVariant = 'active' | 'success' | 'warning' | 'error' | 'info' | 'neutral';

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
    active: {
      badge:
        'bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] border-[var(--studio-badge-active-border)]',
      dot: 'bg-[var(--studio-badge-active-dot)]',
    },
    success: {
      badge:
        'bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)] border-[var(--studio-badge-success-border)]',
      dot: 'bg-[var(--studio-badge-success-dot)]',
    },
    warning: {
      badge:
        'bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)] border-[var(--studio-badge-warning-border)]',
      dot: 'bg-[var(--studio-badge-warning-dot)]',
    },
    error: {
      badge:
        'bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)] border-[var(--studio-badge-error-border)]',
      dot: 'bg-[var(--studio-badge-error-dot)]',
    },
    info: {
      badge:
        'bg-[var(--studio-badge-info-bg)] text-[var(--studio-badge-info-fg)] border-[var(--studio-badge-info-border)]',
      dot: 'bg-[var(--studio-badge-info-dot)]',
    },
    neutral: {
      badge:
        'bg-[var(--studio-badge-neutral-bg)] text-[var(--studio-badge-neutral-fg)] border-[var(--studio-badge-neutral-border)]',
      dot: 'bg-[var(--studio-badge-neutral-dot)]',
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
          'inline-flex items-center font-semibold rounded-full border shadow-2xs select-none transition-colors duration-150',
          variantStyles.badge,
          sizeStyles,
          className
        )
      )}
      {...props}
    >
      {showDot && (
        <span
          className={clsx(
            'inline-flex h-2 w-2 shrink-0 rounded-full',
            variantStyles.dot,
            ping && 'studio-dot-gentle'
          )}
        />
      )}
      <span>{label}</span>
    </span>
  );
};

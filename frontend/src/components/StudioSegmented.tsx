import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface StudioSegmentedOption<T extends string | number> {
  label: React.ReactNode;
  value: T;
  icon?: React.ReactNode;
  count?: number;
}

export interface StudioSegmentedProps<T extends string | number> {
  options: StudioSegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  size?: 'sm' | 'md';
  className?: string;
}

export function StudioSegmented<T extends string | number>({
  options,
  value,
  onChange,
  size = 'md',
  className,
}: StudioSegmentedProps<T>) {
  const sizeClasses = {
    sm: 'p-0.5 text-xs rounded-xl h-[32px]',
    md: 'p-1 text-xs rounded-xl h-[36px]',
  }[size];

  const itemSizeClasses = {
    sm: 'px-2.5 py-1 gap-1.5 h-full text-xs',
    md: 'px-3 py-1.5 gap-2 h-full text-xs',
  }[size];

  return (
    <div
      className={twMerge(
        clsx(
          'inline-flex items-center bg-[var(--md-sys-color-surface-container-high)] border border-[var(--md-sys-color-outline-variant)] select-none',
          sizeClasses,
          className
        )
      )}
    >
      {options.map((opt) => {
        const isSelected = opt.value === value;
        return (
          <button
            key={String(opt.value)}
            type="button"
            onClick={() => onChange(opt.value)}
            className={clsx(
              'relative flex items-center justify-center rounded-lg transition-all duration-150 cursor-pointer',
              itemSizeClasses,
              isSelected
                ? 'bg-[var(--md-sys-color-surface)] text-[var(--md-sys-color-on-surface)] shadow-xs font-semibold'
                : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:text-[var(--md-sys-color-on-surface)] hover:bg-[var(--md-sys-color-surface-container-lowest)]/50 font-medium'
            )}
          >
            {opt.icon && <span className="shrink-0">{opt.icon}</span>}
            <span>{opt.label}</span>
            {opt.count !== undefined && (
              <span
                className={clsx(
                  'ml-1 text-[11px] px-1.5 py-0.2 rounded-full font-mono',
                  isSelected
                    ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-primary)] font-semibold'
                    : 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                )}
              >
                {opt.count}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

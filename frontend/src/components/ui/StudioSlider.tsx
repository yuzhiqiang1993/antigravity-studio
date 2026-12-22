import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

interface StudioSliderProps {
  value: number;
  onChange: (value: number) => void;
  onCommit?: (value: number) => void;
  min?: number;
  max?: number;
  step?: number;
  disabled?: boolean;
  className?: string;
  ariaLabel?: string;
  formatValue?: (val: number) => string;
}

export const StudioSlider: React.FC<StudioSliderProps> = ({
  value,
  onChange,
  onCommit,
  min = 0,
  max = 100,
  step = 1,
  disabled = false,
  className,
  ariaLabel,
  formatValue,
}) => {
  const pct = max > min ? Math.min(100, Math.max(0, ((value - min) / (max - min)) * 100)) : 0;
  const formattedValue = formatValue ? formatValue(value) : `${value}`;
  const commit = (raw: string) => {
    if (!onCommit) return;
    const next = Number(raw);
    if (Number.isFinite(next)) onCommit(next);
  };

  return (
    <div
      className={twMerge(
        clsx(
          'group relative flex h-6 w-full items-center select-none rounded-full focus-within:outline-2 focus-within:outline-offset-4 focus-within:outline-[var(--md-sys-color-primary)]',
          disabled ? 'cursor-not-allowed opacity-45' : 'cursor-pointer',
          className
        )
      )}
    >
      {/* Background and active progress track */}
      <div className="relative h-1.5 w-full overflow-hidden rounded-full bg-[var(--md-sys-color-surface-container-highest)]">
        <div
          className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-75 ease-out"
          style={{ width: `${pct}%` }}
        />
      </div>

      {/* Floating thumb with hover / active scale */}
      <span
        aria-hidden="true"
        className={clsx(
          'pointer-events-none absolute top-1/2 h-4 w-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 bg-white shadow-sm transition-transform duration-150 ease-out',
          'border-[var(--md-sys-color-primary)]',
          !disabled && 'group-hover:scale-115 group-active:scale-125 group-active:ring-4 group-active:ring-[var(--md-sys-color-primary)]/20'
        )}
        style={{ left: `${pct}%` }}
      />

      {/* Single permitted native range input overlay */}
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-valuetext={formattedValue}
        title={formattedValue}
        onChange={(e) => onChange(Number(e.target.value))}
        onPointerUp={(e) => commit(e.currentTarget.value)}
        onKeyUp={(e) => commit(e.currentTarget.value)}
        onBlur={(e) => commit(e.currentTarget.value)}
        className="absolute inset-0 z-10 h-full w-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
      />
    </div>
  );
};

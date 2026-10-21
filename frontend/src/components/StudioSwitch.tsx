import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface StudioSwitchProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  disabled?: boolean;
  size?: 'sm' | 'md';
  label?: React.ReactNode;
  description?: React.ReactNode;
  className?: string;
}

export const StudioSwitch: React.FC<StudioSwitchProps> = ({
  checked,
  onChange,
  disabled = false,
  size = 'md',
  label,
  description,
  className,
}) => {
  const isSm = size === 'sm';

  const trackWidth = isSm ? 'w-8 h-4.5' : 'w-11 h-6';
  const thumbSize = isSm ? 'w-3.5 h-3.5' : 'w-5 h-5';
  const thumbTranslate = isSm ? 'translate-x-3.5' : 'translate-x-5';

  return (
    <label
      className={twMerge(
        clsx(
          'inline-flex items-center justify-between gap-3 select-none',
          disabled ? 'opacity-50 cursor-not-allowed' : 'cursor-pointer',
          className
        )
      )}
    >
      {(label || description) && (
        <div className="flex flex-col">
          {label && (
            <span className="text-sm font-medium text-[var(--md-sys-color-on-surface)]">
              {label}
            </span>
          )}
          {description && (
            <span className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
              {description}
            </span>
          )}
        </div>
      )}

      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={(e) => {
          e.preventDefault();
          if (!disabled) onChange(!checked);
        }}
        className={clsx(
          'relative inline-flex shrink-0 items-center rounded-full transition-colors duration-200 ease-in-out focus:outline-hidden',
          trackWidth,
          checked
            ? 'bg-[var(--md-sys-color-primary)]'
            : 'bg-slate-300 dark:bg-slate-700'
        )}
      >
        <span
          className={clsx(
            'pointer-events-none inline-block transform rounded-full bg-white shadow-sm ring-0 transition duration-200 ease-in-out',
            thumbSize,
            checked ? `${thumbTranslate} translate-x-0.5` : 'translate-x-0.5'
          )}
        />
      </button>
    </label>
  );
};

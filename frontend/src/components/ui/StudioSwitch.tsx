import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

interface StudioSwitchProps {
  checked: boolean;
  onChange?: (checked: boolean) => void;
  onCheckedChange?: (checked: boolean) => void;
  disabled?: boolean;
  enabled?: boolean;
  size?: 'sm' | 'md';
  label?: React.ReactNode;
  description?: React.ReactNode;
  ariaLabel?: string;
  className?: string;
}

export const StudioSwitch: React.FC<StudioSwitchProps> = ({
  checked,
  onChange,
  onCheckedChange,
  disabled = false,
  enabled = true,
  size = 'md',
  label,
  description,
  ariaLabel,
  className,
}) => {
  const isInteractive = enabled && !disabled;
  const isSm = size === 'sm';

  const toggle = (e?: React.MouseEvent) => {
    e?.preventDefault();
    e?.stopPropagation();
    if (!isInteractive) return;
    const next = !checked;
    onChange?.(next);
    onCheckedChange?.(next);
  };

  const button = (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={!isInteractive}
      onClick={toggle}
      className={twMerge(
        clsx(
          'group relative inline-flex shrink-0 items-center rounded-full transition-colors duration-200 ease-out select-none',
          isSm ? 'h-[18px] w-8' : 'h-[22px] w-[38px]',
          isInteractive ? 'cursor-pointer' : 'cursor-not-allowed opacity-50',
          !label && !description && className
        )
      )}
      style={{
        backgroundColor: checked
          ? 'var(--md-sys-color-primary)'
          : 'var(--md-sys-color-surface-container-highest)',
        boxShadow: checked
          ? 'none'
          : 'inset 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline) 42%, transparent)',
      }}
    >
      <SwitchThumb checked={checked} small={isSm} />
    </button>
  );

  if (!label && !description) {
    return button;
  }

  return (
    <label
      className={twMerge(
        clsx(
          'inline-flex items-center justify-between gap-3 select-none',
          isInteractive ? 'cursor-pointer' : 'cursor-not-allowed opacity-50',
          className
        )
      )}
      onClick={toggle}
    >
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
      {button}
    </label>
  );
};

function SwitchThumb({ checked, small }: { checked: boolean; small: boolean }) {
  const start = small ? 2 : 3;
  const end = small ? 16 : 19;
  return (
    <span
      className={clsx(
        'pointer-events-none inline-block rounded-full shadow-xs transition-all duration-200 ease-out',
        'group-active:scale-x-125',
        small ? 'h-3.5 w-3.5' : 'h-4 w-4'
      )}
      style={{
        backgroundColor: checked
          ? 'var(--md-sys-color-on-primary)'
          : 'var(--md-sys-color-outline)',
        transform: `translateX(${checked ? end : start}px)`,
      }}
    />
  );
}

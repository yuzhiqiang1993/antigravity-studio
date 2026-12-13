import React from 'react';
import { Check } from 'lucide-react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface StudioCheckboxProps {
  checked: boolean;
  onCheckedChange?: (checked: boolean) => void;
  onChange?: (checked: boolean) => void;
  enabled?: boolean;
  disabled?: boolean;
  size?: number;
  className?: string;
  label?: React.ReactNode;
  id?: string;
  'aria-label'?: string;
}

export const StudioCheckbox: React.FC<StudioCheckboxProps> = ({
  checked,
  onCheckedChange,
  onChange,
  enabled = true,
  disabled = false,
  size = 16,
  className,
  label,
  id,
  'aria-label': ariaLabel,
}) => {
  const isEnabled = enabled && !disabled;
  const radius = Math.max(4, Math.round(size * 0.25));

  const toggle = (e?: React.MouseEvent) => {
    e?.stopPropagation();
    if (!isEnabled) return;
    const next = !checked;
    onCheckedChange?.(next);
    onChange?.(next);
  };

  const box = (
    <button
      id={id}
      type="button"
      role="checkbox"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={!isEnabled}
      onClick={toggle}
      className={twMerge(
        clsx(
          'flex shrink-0 items-center justify-center transition-all duration-150 select-none',
          isEnabled ? 'cursor-pointer active:scale-90 hover:brightness-105' : 'cursor-not-allowed opacity-45',
          !label && className
        )
      )}
      style={{
        width: size,
        height: size,
        borderRadius: radius,
        backgroundColor: checked
          ? 'var(--md-sys-color-primary)'
          : 'transparent',
        border: checked
          ? '1px solid var(--md-sys-color-primary)'
          : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 90%, transparent)',
      }}
    >
      {checked && (
        <Check
          size={Math.round(size * 0.72)}
          strokeWidth={3.2}
          style={{ color: 'var(--md-sys-color-on-primary)' }}
        />
      )}
    </button>
  );

  if (!label) {
    return box;
  }

  return (
    <label
      className={twMerge(
        clsx(
          'inline-flex items-center gap-2 select-none',
          isEnabled ? 'cursor-pointer' : 'cursor-not-allowed opacity-50',
          className
        )
      )}
      onClick={(e) => {
        e.preventDefault();
        toggle(e);
      }}
    >
      {box}
      <span className="text-xs font-medium text-[var(--md-sys-color-on-surface)]">
        {label}
      </span>
    </label>
  );
};

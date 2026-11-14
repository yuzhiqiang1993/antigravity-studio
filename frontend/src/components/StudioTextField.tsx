import React from 'react';
import { X } from 'lucide-react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface StudioInputClearButtonProps {
  onClick: () => void;
  className?: string;
  size?: number;
}

export const StudioInputClearButton: React.FC<StudioInputClearButtonProps> = ({
  onClick,
  className,
  size = 14,
}) => (
  <button
    type="button"
    tabIndex={-1}
    onClick={(e) => {
      e.stopPropagation();
      onClick();
    }}
    className={twMerge(
      clsx(
        'rounded-full p-0.5 text-[var(--studio-text-muted,#4B5B70)] hover:text-[var(--md-sys-color-on-surface,#0F172A)] hover:bg-black/5 dark:hover:bg-white/10 transition-colors cursor-pointer',
        className
      )
    )}
    aria-label="Clear input"
  >
    <X size={size} />
  </button>
);

export interface StudioTextFieldProps {
  value?: string;
  onValueChange?: (value: string) => void;
  onChange?: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => void;
  placeholder?: string;
  leadingIcon?: React.ReactNode;
  trailingIcon?: React.ReactNode;
  disabled?: boolean;
  isError?: boolean;
  multiline?: boolean;
  rows?: number;
  height?: number;
  fontSize?: number;
  className?: string;
  inputClassName?: string;
  maxLength?: number;
  autoFocus?: boolean;
  onKeyDown?: React.KeyboardEventHandler<HTMLInputElement | HTMLTextAreaElement>;
  name?: string;
  id?: string;
  type?: string;
  clearable?: boolean;
  onClear?: () => void;
}

export const StudioTextField: React.FC<StudioTextFieldProps> = ({
  value = '',
  onValueChange,
  onChange,
  placeholder,
  leadingIcon,
  trailingIcon,
  disabled = false,
  isError = false,
  multiline = false,
  rows = 4,
  height,
  fontSize = 13,
  className,
  inputClassName,
  maxLength,
  autoFocus = false,
  onKeyDown,
  name,
  id,
  type = 'text',
  clearable = false,
  onClear,
}) => {
  const [focused, setFocused] = React.useState(false);

  const borderColor = isError
    ? 'var(--md-sys-color-error, #B91C1C)'
    : focused
      ? 'var(--md-sys-color-primary, #0284C7)'
      : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)';

  const sharedClass =
    'w-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-[var(--studio-text-muted,#4B5B70)] disabled:cursor-not-allowed';

  const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    onChange?.(e);
    onValueChange?.(e.target.value);
  };

  return (
    <div
      className={twMerge(
        clsx(
          'flex items-center gap-2 rounded-lg border px-2.5 transition-colors',
          focused && 'ring-1 ring-[var(--md-sys-color-primary,#0284C7)]/20',
          className
        )
      )}
      style={{
        height: multiline ? undefined : (height ?? 36),
        borderColor,
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
        opacity: disabled ? 0.6 : 1,
      }}
    >
      {leadingIcon && <span className="flex shrink-0 items-center">{leadingIcon}</span>}
      {multiline ? (
        <textarea
          id={id}
          name={name}
          value={value}
          disabled={disabled}
          rows={rows}
          maxLength={maxLength}
          autoFocus={autoFocus}
          onKeyDown={onKeyDown}
          onChange={handleChange}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          placeholder={placeholder}
          className={twMerge(clsx(sharedClass, 'resize-none py-2', inputClassName))}
          style={{ fontSize, color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />
      ) : (
        <input
          id={id}
          name={name}
          type={type}
          value={value}
          disabled={disabled}
          maxLength={maxLength}
          autoFocus={autoFocus}
          onKeyDown={onKeyDown}
          onChange={handleChange}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          placeholder={placeholder}
          className={twMerge(clsx(sharedClass, inputClassName))}
          style={{ fontSize, color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />
      )}
      {clearable && value && onClear && !disabled && (
        <StudioInputClearButton onClick={onClear} />
      )}
      {trailingIcon && <span className="flex shrink-0 items-center">{trailingIcon}</span>}
    </div>
  );
};

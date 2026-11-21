import React from 'react';
import { Eye, EyeOff, X } from 'lucide-react';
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

export type StudioTextFieldSurface = 'default' | 'card' | 'subtle';

export interface StudioTextFieldProps {
  value?: string;
  onValueChange?: (value: string) => void;
  onChange?: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => void;
  onBlur?: React.FocusEventHandler<HTMLInputElement | HTMLTextAreaElement>;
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
  onEnter?: () => void;
  name?: string;
  id?: string;
  type?: string;
  clearable?: boolean;
  onClear?: () => void;
  /** 开启密码明暗切换按钮（仅单行输入框有效）。 */
  passwordToggle?: boolean;
  /** 仅允许数字输入，自动剥离非数字字符。 */
  digitsOnly?: boolean;
  /** 与 digitsOnly 配合，限制允许输入的最大整数值。 */
  maxDigitsValue?: number;
  /** 输入框底色风格：默认半透表面 / card 实心卡片底 / subtle 低对比度底。 */
  surface?: StudioTextFieldSurface;
  inputMode?: React.HTMLAttributes<HTMLInputElement>['inputMode'];
  autoComplete?: string;
  ariaLabel?: string;
}

const SURFACE_BG: Record<StudioTextFieldSurface, string> = {
  default: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
  card: 'var(--md-sys-color-surface, #FFFFFF)',
  subtle: 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 80%, transparent)',
};

export const StudioTextField: React.FC<StudioTextFieldProps> = ({
  value = '',
  onValueChange,
  onChange,
  onBlur,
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
  onEnter,
  name,
  id,
  type = 'text',
  clearable = false,
  onClear,
  passwordToggle = false,
  digitsOnly = false,
  maxDigitsValue,
  surface = 'default',
  inputMode,
  autoComplete,
  ariaLabel,
}) => {
  const [focused, setFocused] = React.useState(false);
  const [revealed, setRevealed] = React.useState(false);

  const borderColor = isError
    ? 'var(--md-sys-color-error, #B91C1C)'
    : focused
      ? 'var(--md-sys-color-primary, #0284C7)'
      : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)';

  const sharedClass =
    'w-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-[var(--studio-text-muted,#4B5B70)] disabled:cursor-not-allowed';

  const sanitizeValue = (raw: string): string => {
    if (!digitsOnly) return raw;
    let digits = raw.replace(/\D/g, '');
    if (digits && maxDigitsValue !== undefined) {
      const parsed = Number(digits);
      if (Number.isFinite(parsed) && parsed > maxDigitsValue) {
        digits = String(maxDigitsValue);
      }
    }
    return digits;
  };

  const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    const nextValue = sanitizeValue(e.target.value);
    if (digitsOnly && nextValue !== e.target.value) {
      e.target.value = nextValue;
    }
    onChange?.(e);
    onValueChange?.(nextValue);
  };

  const handleBlur = (e: React.FocusEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    setFocused(false);
    onBlur?.(e);
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    onKeyDown?.(e);
    if (!e.defaultPrevented && !multiline && e.key === 'Enter' && onEnter) {
      e.preventDefault();
      onEnter();
    }
  };

  const resolvedType = passwordToggle ? (revealed ? 'text' : 'password') : type;
  const resolvedInputMode = inputMode ?? (digitsOnly ? 'numeric' : undefined);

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
        backgroundColor: SURFACE_BG[surface],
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
          onKeyDown={handleKeyDown}
          onChange={handleChange}
          onFocus={() => setFocused(true)}
          onBlur={handleBlur}
          placeholder={placeholder}
          aria-label={ariaLabel}
          className={twMerge(clsx(sharedClass, 'resize-none py-2', inputClassName))}
          style={{ fontSize, color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />
      ) : (
        <input
          id={id}
          name={name}
          type={resolvedType}
          inputMode={resolvedInputMode}
          autoComplete={autoComplete}
          value={value}
          disabled={disabled}
          maxLength={maxLength}
          autoFocus={autoFocus}
          onKeyDown={handleKeyDown}
          onChange={handleChange}
          onFocus={() => setFocused(true)}
          onBlur={handleBlur}
          placeholder={placeholder}
          aria-label={ariaLabel}
          className={twMerge(clsx(sharedClass, inputClassName))}
          style={{ fontSize, color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />
      )}
      {(clearable ? Boolean(value) : true) && onClear && !disabled && (
        <StudioInputClearButton onClick={onClear} />
      )}
      {passwordToggle && !multiline && (
        <button
          type="button"
          tabIndex={-1}
          disabled={disabled}
          onClick={() => setRevealed((prev) => !prev)}
          className="flex shrink-0 cursor-pointer items-center rounded p-0.5 text-[var(--studio-text-muted,#4B5B70)] transition-colors hover:text-[var(--md-sys-color-on-surface,#0F172A)] disabled:cursor-not-allowed"
          aria-label={revealed ? 'Hide secret' : 'Show secret'}
        >
          {revealed ? <EyeOff size={14} /> : <Eye size={14} />}
        </button>
      )}
      {trailingIcon && <span className="flex shrink-0 items-center">{trailingIcon}</span>}
    </div>
  );
};

import React from 'react';
import { Eye, EyeOff, X } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

interface StudioInputClearButtonProps {
  onClick: () => void;
  className?: string;
  size?: number;
  label: string;
}

const StudioInputClearButton: React.FC<StudioInputClearButtonProps> = ({
  onClick,
  className,
  size = 14,
  label,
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
        'rounded-full p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--md-sys-color-on-surface)] hover:bg-black/5 dark:hover:bg-white/10 transition-colors cursor-pointer',
        className
      )
    )}
    aria-label={label}
  >
    <X size={size} />
  </button>
);

type StudioTextFieldSurface = 'default' | 'card' | 'subtle';

interface StudioTextFieldProps {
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
  min?: React.InputHTMLAttributes<HTMLInputElement>['min'];
  step?: React.InputHTMLAttributes<HTMLInputElement>['step'];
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
  default: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
  card: 'var(--md-sys-color-surface)',
  subtle: 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 80%, transparent)',
};

function sanitizeDigits(raw: string, maximum?: number): string {
  const digits = raw.replace(/\D/g, '');
  if (!digits || maximum === undefined) return digits;
  const parsed = Number(digits);
  return Number.isFinite(parsed) && parsed > maximum ? String(maximum) : digits;
}

export const StudioTextField: React.FC<StudioTextFieldProps> = ({
  value = '', onValueChange, onChange, onBlur, placeholder, leadingIcon, trailingIcon,
  disabled = false, isError = false, multiline = false, rows = 4, height, fontSize = 13,
  className, inputClassName, maxLength, autoFocus = false, onKeyDown, onEnter, name, id,
  type = 'text', min, step, clearable = false, onClear, passwordToggle = false, digitsOnly = false,
  maxDigitsValue, surface = 'default', inputMode, autoComplete, ariaLabel,
}) => {
  const [focused, setFocused] = React.useState(false);
  const { s } = useTranslation();
  const [revealed, setRevealed] = React.useState(false);

  const borderColor = isError
    ? 'var(--md-sys-color-error)'
    : focused
      ? 'var(--md-sys-color-primary)'
      : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)';

  const sharedClass =
    'w-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-[var(--studio-text-muted)] disabled:cursor-not-allowed';

  const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    const nextValue = digitsOnly ? sanitizeDigits(e.target.value, maxDigitsValue) : e.target.value;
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
  const fieldProps = {
    id, name, value, disabled, maxLength, autoFocus, placeholder, 'aria-label': ariaLabel,
    onKeyDown: handleKeyDown, onChange: handleChange, onFocus: () => setFocused(true), onBlur: handleBlur,
    style: { fontSize, color: 'var(--md-sys-color-on-surface)' },
  };

  return (
    <div
      className={twMerge(
        clsx(
          'flex items-center gap-2 rounded-lg border px-2.5 transition-colors',
          focused && 'ring-1 ring-[var(--md-sys-color-primary)]/20',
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
          {...fieldProps}
          rows={rows}
          className={twMerge(clsx(sharedClass, 'resize-none py-2', inputClassName))}
        />
      ) : (
        <input
          {...fieldProps}
          type={resolvedType}
          min={min}
          step={step}
          inputMode={resolvedInputMode}
          autoComplete={autoComplete}
          className={twMerge(clsx(sharedClass, inputClassName))}
        />
      )}
      {(clearable ? Boolean(value) : true) && onClear && !disabled && (
        <StudioInputClearButton onClick={onClear} label={s.commonClearInput} />
      )}
      {passwordToggle && !multiline && (
        <PasswordToggle disabled={disabled} revealed={revealed} onToggle={() => setRevealed((prev) => !prev)} />
      )}
      {trailingIcon && <span className="flex shrink-0 items-center">{trailingIcon}</span>}
    </div>
  );
};

function PasswordToggle({ disabled, revealed, onToggle }: {
  disabled: boolean;
  revealed: boolean;
  onToggle: () => void;
}) {
  const { s } = useTranslation();
  return (
    <button
      type="button"
      tabIndex={-1}
      disabled={disabled}
      onClick={onToggle}
      className="flex shrink-0 cursor-pointer items-center rounded p-0.5 text-[var(--studio-text-muted)] transition-colors hover:text-[var(--md-sys-color-on-surface)] disabled:cursor-not-allowed"
      aria-label={revealed ? s.commonHideSecret : s.commonShowSecret}
    >
      {revealed ? <EyeOff size={14} /> : <Eye size={14} />}
    </button>
  );
}

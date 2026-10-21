import React from 'react';
import { Check } from 'lucide-react';

/**
 * Studio 复选框（1:1 对齐 CMP `components/StudioCheckbox`）
 *
 * - 尺寸 16px（`StudioDesignTokens.Sizes.checkboxSize`）；
 * - 圆角 = size * 0.22（下限 3px）；
 * - 选中底色 primary、勾选图标 onPrimary；
 * - 未选中：透明底 + 1px outline-variant 边框；
 * - disabled：降低不透明度并禁用指针事件。
 */
export interface StudioCheckboxProps {
  checked: boolean;
  onCheckedChange?: (checked: boolean) => void;
  enabled?: boolean;
  size?: number;
  className?: string;
}

export const StudioCheckbox: React.FC<StudioCheckboxProps> = ({
  checked,
  onCheckedChange,
  enabled = true,
  size = 16,
  className,
}) => {
  const radius = Math.max(3, size * 0.22);
  const interactive = enabled && !!onCheckedChange;

  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={checked}
      disabled={!interactive}
      onClick={(e) => {
        e.stopPropagation();
        if (interactive) onCheckedChange?.(!checked);
      }}
      className={`flex shrink-0 items-center justify-center transition-colors ${
        interactive ? 'cursor-pointer' : 'cursor-not-allowed'
      } ${className ?? ''}`}
      style={{
        width: size,
        height: size,
        borderRadius: radius,
        backgroundColor: checked
          ? 'var(--md-sys-color-primary, #0284C7)'
          : 'transparent',
        border: checked
          ? '1px solid var(--md-sys-color-primary, #0284C7)'
          : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 90%, transparent)',
        opacity: enabled ? 1 : 0.45,
      }}
    >
      {checked && (
        <Check
          size={Math.round(size * 0.72)}
          strokeWidth={3.2}
          style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }}
        />
      )}
    </button>
  );
};

/** Studio 开关（1:1 对齐 CMP `components/StudioSwitch`：桌面端微型开关 38×22） */
export const StudioSwitch: React.FC<{
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  enabled?: boolean;
  className?: string;
}> = ({ checked, onCheckedChange, enabled = true, className }) => (
  <button
    type="button"
    role="switch"
    aria-checked={checked}
    disabled={!enabled}
    onClick={() => enabled && onCheckedChange(!checked)}
    className={`relative inline-flex shrink-0 items-center rounded-full transition-colors ${
      enabled ? 'cursor-pointer' : 'cursor-not-allowed opacity-50'
    } ${className ?? ''}`}
    style={{
      width: 38,
      height: 22,
      backgroundColor: checked
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--md-sys-color-surface-container-highest, #E2E8F0)',
    }}
  >
    <span
      className="pointer-events-none inline-block rounded-full bg-white shadow-sm transition-transform duration-200 ease-out"
      style={{
        width: 16,
        height: 16,
        transform: checked ? 'translateX(19px)' : 'translateX(3px)',
      }}
    />
  </button>
);

/**
 * Studio 文本输入框（1:1 对齐 CMP `components/StudioFormFields.kt::StudioTextField`）
 *
 * - 圆角 6px；surface-variant 底（alpha 0.5/0.6）；
 * - 聚焦时边框切 primary；
 * - 支持 leadingIcon / trailingIcon / 错误态。
 */
export interface StudioTextFieldProps {
  value: string;
  onValueChange: (value: string) => void;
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
}

export const StudioTextField: React.FC<StudioTextFieldProps> = ({
  value,
  onValueChange,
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
}) => {
  const [focused, setFocused] = React.useState(false);

  const borderColor = isError
    ? 'var(--md-sys-color-error, #B91C1C)'
    : focused
      ? 'var(--md-sys-color-primary, #0284C7)'
      : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)';

  const sharedClass =
    'w-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-[var(--studio-text-muted,#64748B)] disabled:cursor-not-allowed';

  return (
    <div
      className={`flex items-center gap-2 rounded-md border px-2.5 transition-colors ${className ?? ''}`}
      style={{
        height: multiline ? undefined : (height ?? 36),
        borderColor,
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
        opacity: disabled ? 0.6 : 1,
      }}
    >
      {leadingIcon && <span className="flex shrink-0 items-center">{leadingIcon}</span>}
      {multiline ? (
        <textarea
          value={value}
          disabled={disabled}
          rows={rows}
          maxLength={maxLength}
          autoFocus={autoFocus}
          onKeyDown={onKeyDown}
          onChange={(e) => onValueChange(e.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          placeholder={placeholder}
          className={`${sharedClass} resize-none py-2 ${inputClassName ?? ''}`}
          style={{ fontSize, color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />
      ) : (
        <input
          type="text"
          value={value}
          disabled={disabled}
          maxLength={maxLength}
          autoFocus={autoFocus}
          onKeyDown={onKeyDown}
          onChange={(e) => onValueChange(e.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          placeholder={placeholder}
          className={`${sharedClass} ${inputClassName ?? ''}`}
          style={{ fontSize, color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />
      )}
      {trailingIcon && <span className="flex shrink-0 items-center">{trailingIcon}</span>}
    </div>
  );
};

/** Studio 分段选择器（1:1 对齐 CMP `StudioSegmentedControl`：等宽药丸切换） */
export interface StudioSegmentedItem<T> {
  key: T;
  label: React.ReactNode;
  badge?: string | null;
}

export function StudioSegmentedControl<T extends string | number | boolean>({
  items,
  selectedKey,
  onSelect,
  height = 32,
  equalWidth = false,
  className,
}: {
  items: StudioSegmentedItem<T>[];
  selectedKey: T;
  onSelect: (key: T) => void;
  height?: number;
  equalWidth?: boolean;
  className?: string;
}) {
  return (
    <div
      className={`inline-flex items-center rounded-[10px] border p-1 ${className ?? ''}`}
      style={{
        height,
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
        width: equalWidth ? '100%' : undefined,
      }}
    >
      {items.map((item) => {
        const selected = item.key === selectedKey;
        return (
          <button
            key={String(item.key)}
            type="button"
            onClick={() => onSelect(item.key)}
            className={`flex items-center justify-center gap-1.5 rounded-md transition-all duration-150 ${
              equalWidth ? 'flex-1' : ''
            } cursor-pointer`}
            style={{
              height: height - 8,
              paddingLeft: equalWidth ? 4 : 10,
              paddingRight: equalWidth ? 4 : 10,
              backgroundColor: selected
                ? 'var(--md-sys-color-surface, #FFFFFF)'
                : 'transparent',
              boxShadow: selected ? '0 1px 3px rgba(15,23,42,0.10)' : undefined,
              color: selected
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'var(--md-sys-color-on-surface-variant, #475569)',
              fontSize: 12,
              fontWeight: selected ? 700 : 500,
            }}
          >
            <span className="truncate">{item.label}</span>
            {item.badge != null && item.badge !== '' && (
              <span
                className="shrink-0 rounded-full px-1.5 text-[11px] font-mono leading-[16px]"
                style={{
                  backgroundColor: selected
                    ? 'color-mix(in srgb, currentColor 14%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 95%, transparent)',
                }}
              >
                {item.badge}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface StudioPillOption<T extends string> {
  value: T;
  label: React.ReactNode;
  /** 角标文案（CMP `StudioPillOption(..., badge = "推荐")`）。 */
  badge?: React.ReactNode;
}

export interface StudioPillGroupProps<T extends string> {
  options: StudioPillOption<T>[];
  selectedValue: T;
  onSelect: (value: T) => void;
  className?: string;
  /** 单个胶囊横向内边距，默认 10px（CMP `itemHorizontalPadding = 8.dp` 变体）。 */
  itemPaddingX?: number;
  /** 字号，默认 12px（CMP `StudioDesignTokens.TextSize.micro`）。 */
  fontSize?: number;
}

/**
 * 胶囊单选组（1:1 对齐 CMP `components/StudioPillGroup`）。
 *
 * 视觉契约：
 * - 外层容器 `surfaceVariant` 55% 底 + `outlineVariant` 65% 边框 + 2px 内边距；
 * - 选中项：primary 实底 + `onPrimary` 文字 + 粗体；
 * - 未选中项：透明底 + `onSurfaceVariant` 文字，悬停提升到 `onSurface`；
 * - 圆角 6px（`AppTokens.Radius.small` 的胶囊近似），行高 28px。
 */
export function StudioPillGroup<T extends string>({
  options,
  selectedValue,
  onSelect,
  className,
  itemPaddingX = 10,
  fontSize = 12,
}: StudioPillGroupProps<T>) {
  return (
    <div
      className={twMerge(
        clsx(
          'inline-flex h-7 items-center gap-0.5 rounded-lg border p-0.5 select-none',
          'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)]',
          'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)]',
          className
        )
      )}
    >
      {options.map((option) => {
        const isSelected = option.value === selectedValue;
        return (
          <button
            key={option.value}
            type="button"
            data-app-region="no-drag"
            onClick={() => onSelect(option.value)}
            className={clsx(
              'inline-flex h-full cursor-pointer items-center gap-1 rounded-md transition-all duration-150',
              isSelected
                ? 'bg-[var(--md-sys-color-primary)] font-bold text-[var(--md-sys-color-on-primary)] shadow-xs'
                : 'bg-transparent font-medium text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]'
            )}
            style={{ paddingLeft: itemPaddingX, paddingRight: itemPaddingX, fontSize }}
            aria-pressed={isSelected}
          >
            <span className="whitespace-nowrap leading-none">{option.label}</span>
            {option.badge !== undefined && (
              <span
                className={clsx(
                  'rounded-sm px-1 py-px text-[10px] font-bold leading-none',
                  isSelected
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-on-primary)_22%,transparent)] text-[var(--md-sys-color-on-primary)]'
                    : 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                )}
              >
                {option.badge}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

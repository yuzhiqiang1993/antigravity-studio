import React from 'react';
import type { TierFilterValue } from './tierResolver';
import { tierGroupTone } from './tierGroupTone';

export type { TierFilterValue } from './tierResolver';

export interface TierFilterOption {
  value: TierFilterValue;
  label: string;
  count: number;
}

export interface TierFilterChipsProps {
  options: TierFilterOption[];
  value: TierFilterValue;
  onChange: (value: TierFilterValue) => void;
}

/**
 * 顶部订阅层级筛选（分段控件）。
 *
 * 与右侧 Gemini / Claude 切换保持同一套视觉：单一容器 + 选中段浮起，
 * 数量放在段内的小徽章里。点击当前段回到「全部」。
 */
export const TierFilterChips: React.FC<TierFilterChipsProps> = ({ options, value, onChange }) => (
  <div
    role="group"
    className="flex h-9 min-w-0 shrink items-center gap-0.5 overflow-x-auto rounded-xl border p-1"
    style={{
      backgroundColor:
        'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 85%, transparent)',
      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
    }}
  >
    {options.map((option) => {
      const active = option.value === value;
      const tone = tierGroupTone(option.value);
      return (
        <button
          key={option.value}
          type="button"
          aria-pressed={active}
          title={`${option.label} ${option.count}`}
          onClick={() => onChange(active && option.value !== 'ALL' ? 'ALL' : option.value)}
          className={`flex h-full shrink-0 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs transition-all ${
            active
              ? 'bg-(--md-sys-color-surface) shadow-xs font-semibold'
              : 'font-medium hover:bg-(--md-sys-color-surface-container-lowest)/50'
          }`}
          style={{
            color: active ? tone : 'var(--studio-text-secondary, #334155)',
          }}
        >
          <span className="whitespace-nowrap">{option.label}</span>
          <span
            className="rounded-full px-1.5 py-0.2 font-mono text-[10px] font-semibold leading-none"
            style={{
              backgroundColor: active
                ? `color-mix(in srgb, ${tone} 14%, transparent)`
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 75%, transparent)',
              color: active ? tone : 'var(--studio-text-muted, #64748B)',
            }}
          >
            {option.count}
          </span>
        </button>
      );
    })}
  </div>
);

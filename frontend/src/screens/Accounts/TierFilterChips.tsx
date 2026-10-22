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
 * 顶部层级筛选条：点击只看该层级，再点一次回到「全部」。
 *
 * 计数始终按当前模型族标签页统计，等于一个常驻的分布概览。
 */
export const TierFilterChips: React.FC<TierFilterChipsProps> = ({ options, value, onChange }) => (
  <div
    role="group"
    className="flex min-w-0 items-center gap-1.5 overflow-x-auto py-0.5"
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
          className="flex h-7 shrink-0 cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-medium transition-colors"
          style={{
            backgroundColor: active
              ? `color-mix(in srgb, ${tone} 12%, transparent)`
              : 'transparent',
            borderColor: active
              ? `color-mix(in srgb, ${tone} 45%, transparent)`
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 70%, transparent)',
            color: active ? tone : 'var(--studio-text-secondary, #334155)',
            fontWeight: active ? 600 : 500,
          }}
        >
          {option.value !== 'ALL' && (
            <span
              className="h-1.5 w-1.5 shrink-0 rounded-full"
              style={{ backgroundColor: tone, opacity: active ? 1 : 0.55 }}
            />
          )}
          <span className="whitespace-nowrap">{option.label}</span>
          <span className="font-mono text-[10px]" style={{ opacity: active ? 0.9 : 0.6 }}>
            {option.count}
          </span>
        </button>
      );
    })}
  </div>
);

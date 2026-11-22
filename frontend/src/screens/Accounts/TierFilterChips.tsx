import React from 'react';
import type { TierFilterValue } from '../../domain/quota/tierResolver';
import { tierGroupTone } from './tierGroupTone';
import { StudioSegmented } from '../../components/StudioSegmented';
import { UltraCrownIcon } from '../../components/StudioTierBadge';

export type { TierFilterValue } from '../../domain/quota/tierResolver';

export interface TierFilterOption {
  value: TierFilterValue;
  label: string;
  count: number;
}

export interface TierFilterChipsProps {
  options: TierFilterOption[];
  value: TierFilterValue;
  onChange: (value: TierFilterValue) => void;
  className?: string;
}

/**
 * 顶部订阅层级筛选（分段控件）。
 *
 * 现已委托至全局统一 StudioSegmented 组件：单一容器 + 选中段浮动白卡滑动，
 * 数量放入段内小徽章，支持层级专属 activeColor 高亮。点击当前选中段（非 ALL）自动回到「全部」。
 */
export const TierFilterChips: React.FC<TierFilterChipsProps> = ({
  options,
  value,
  onChange,
  className,
}) => {
  return (
    <StudioSegmented<TierFilterValue>
      size="md"
      value={value}
      onChange={(next) => {
        onChange(next === value && next !== 'ALL' ? 'ALL' : next);
      }}
      className={className}
      options={options.map((option) => ({
        value: option.value,
        label: option.label,
        icon:
          option.value === 'ULTRA' ? (
            <UltraCrownIcon
              size={12}
              style={{ color: 'var(--studio-tier-ultra-accent, #B45309)' }}
            />
          ) : undefined,
        count: option.count,
        activeColor: tierGroupTone(option.value),
        title: `${option.label} ${option.count}`,
      }))}
    />
  );
};

import React from 'react';
import { StudioSegmented } from '../../../components/StudioSegmented';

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
  itemPaddingX?: number;
  fontSize?: number;
}

/**
 * 胶囊单选组（1:1 对齐 CMP `components/StudioPillGroup`）。
 *
 * 现已委托至全局统一 StudioSegmented 组件，统一设置面板各卡片（子代理、出站代理等）
 * 的圆角矩形滑动指示白卡交互体验。
 */
export function StudioPillGroup<T extends string>({
  options,
  selectedValue,
  onSelect,
  className,
}: StudioPillGroupProps<T>) {
  return (
    <StudioSegmented<T>
      size="xs"
      value={selectedValue}
      onChange={onSelect}
      className={className}
      options={options.map((opt) => ({
        value: opt.value,
        label: opt.label,
        badge: opt.badge,
      }))}
    />
  );
}

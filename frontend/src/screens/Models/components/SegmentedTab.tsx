import React from 'react';
import { Sparkles, Server } from 'lucide-react';
import type { ProviderTabItem } from '../types';
import { StudioSegmented } from '../../../components/StudioSegmented';

export interface SegmentedTabProps {
  items: ProviderTabItem[];
  selectedId: string;
  onSelect: (id: string) => void;
  /** 右侧附加动作（如「添加服务商」按钮） */
  trailingAction?: React.ReactNode;
  className?: string;
}

/**
 * 模型服务商 Tab 导航栏（1:1 对齐 CMP `ProviderTabLayout` + `StudioSlidingTabLayout`）。
 *
 * 现已委托至全局统一 StudioSegmented 组件，消除重复滑动测量逻辑，提供丝滑圆角矩形滑动指示白卡与零抖动体验。
 */
export const SegmentedTab: React.FC<SegmentedTabProps> = ({
  items,
  selectedId,
  onSelect,
  trailingAction,
  className,
}) => {
  return (
    <div
      data-app-region="no-drag"
      className={`flex w-full items-center justify-between gap-4 select-none ${className ?? ''}`}
    >
      <StudioSegmented<string>
        size="md"
        value={selectedId}
        onChange={onSelect}
        className="flex-1 min-w-0"
        options={items.map((item) => ({
          value: item.id,
          label: item.title,
          icon: item.iconKind === 'official' ? <Sparkles size={14} /> : <Server size={14} />,
          count: item.count,
        }))}
      />
      {trailingAction && <div className="shrink-0">{trailingAction}</div>}
    </div>
  );
};

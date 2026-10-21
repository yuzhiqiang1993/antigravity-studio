import React, { useLayoutEffect, useRef, useState } from 'react';
import { Sparkles, Server } from 'lucide-react';
import type { ProviderTabItem } from '../types';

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
 * 统一现代滑动药丸模式：选中项用滑动指示块承载，每一项带数量徽标；
 * 图标语义与 CMP 一致：官方默认走 AutoAwesome，自定义 Provider 走 Dns。
 */
export const SegmentedTab: React.FC<SegmentedTabProps> = ({
  items,
  selectedId,
  onSelect,
  trailingAction,
  className,
}) => {
  const listRef = useRef<HTMLDivElement | null>(null);
  const itemRefs = useRef<Map<string, HTMLButtonElement>>(new Map());
  const [indicator, setIndicator] = useState<{ left: number; width: number } | null>(null);

  useLayoutEffect(() => {
    const container = listRef.current;
    const active = itemRefs.current.get(selectedId);
    if (!container || !active) {
      setIndicator(null);
      return;
    }
    const containerRect = container.getBoundingClientRect();
    const activeRect = active.getBoundingClientRect();
    setIndicator({ left: activeRect.left - containerRect.left, width: activeRect.width });
  }, [items, selectedId]);

  return (
    <div data-app-region="no-drag" className={`flex w-full items-center justify-between gap-4 select-none ${className ?? ''}`}>
      <div
        ref={listRef}
        className="relative flex h-[36px] min-w-0 flex-1 items-center gap-0.5 overflow-x-auto rounded-[10px] border p-1"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 65%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
        }}
      >
        {indicator && (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute top-1 bottom-1 rounded-[6px] transition-all duration-200 ease-out"
            style={{
              left: indicator.left,
              width: indicator.width,
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
              boxShadow: '0 1px 3px rgba(15, 23, 42, 0.12), 0 1px 2px rgba(15, 23, 42, 0.08)',
            }}
          />
        )}

        {items.map((item) => {
          const isSelected = item.id === selectedId;
          return (
            <button
              key={item.id}
              type="button"
              ref={(node) => {
                if (node) itemRefs.current.set(item.id, node);
                else itemRefs.current.delete(item.id);
              }}
              onClick={() => onSelect(item.id)}
              className={`relative z-10 inline-flex h-full shrink-0 cursor-pointer items-center gap-1.5 rounded-[6px] px-3 text-xs transition-colors duration-150 ${
                isSelected ? 'font-semibold' : 'font-medium hover:text-[var(--md-sys-color-on-surface)]'
              }`}
              style={{
                color: isSelected
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--studio-text-secondary, #475569)',
              }}
            >
              {item.iconKind === 'official' ? <Sparkles size={14} /> : <Server size={14} />}
              <span className="max-w-[168px] truncate">{item.title}</span>
              <span
                className="ml-0.5 inline-flex h-[20px] items-center rounded-[10px] px-1.5 font-mono text-[11px]"
                style={{
                  backgroundColor: isSelected
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
                  color: isSelected
                    ? 'var(--md-sys-color-primary, #0284C7)'
                    : 'var(--studio-text-secondary, #475569)',
                  fontWeight: 600,
                }}
              >
                {item.count}
              </span>
            </button>
          );
        })}
      </div>

      {trailingAction && <div className="shrink-0">{trailingAction}</div>}
    </div>
  );
};

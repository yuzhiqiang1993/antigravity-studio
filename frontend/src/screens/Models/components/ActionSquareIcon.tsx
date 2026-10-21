import React from 'react';
import { StudioTooltip } from '../../../components/StudioTooltip';
import type { TooltipPosition } from '../../../components/StudioTooltip';

export interface ActionSquareIconProps {
  /** 图标元素（lucide 图标实例） */
  icon: React.ReactNode;
  /** 无障碍描述，同时作为 tooltip 默认文案 */
  contentDescription?: string | null;
  /** 点击回调；为 null 表示禁用态 */
  onClick?: (() => void) | null;
  /** tooltip 文案，默认取 contentDescription */
  tooltip?: string | null;
  /** 图标主色 */
  tint?: string;
  /** 容器底色 */
  containerColor?: string;
  /** 容器边框色 */
  borderColor?: string;
  /** 按钮边长，默认 28px（1:1 对齐 CMP `size = 28.dp`） */
  size?: number;
  /** 附加到图标上的类名（如旋转动画） */
  iconClassName?: string;
  /** Tooltip 定位方向 */
  tooltipPosition?: TooltipPosition;
  className?: string;
}

/**
 * 方形动作图标按钮（1:1 对齐 CMP `ActionSquareIcon`）：
 * 8px 圆角 + 悬停时底色 +18% / 边框 +35% / 图标满不透明度，禁用态下点击与悬停均失效。
 */
export const ActionSquareIcon: React.FC<ActionSquareIconProps> = ({
  icon,
  contentDescription,
  onClick,
  tooltip,
  tint = 'var(--md-sys-color-primary, #0284C7)',
  containerColor = 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)',
  borderColor = 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 22%, transparent)',
  size = 28,
  iconClassName,
  tooltipPosition = 'above',
  className,
}) => {
  const enabled = typeof onClick === 'function';
  const resolvedTooltip = tooltip !== undefined ? tooltip : contentDescription;

  const button = (
    <button
      type="button"
      disabled={!enabled}
      aria-label={contentDescription ?? undefined}
      onClick={enabled ? onClick! : undefined}
      className={`group flex shrink-0 items-center justify-center rounded-lg border transition-all duration-150 ${
        enabled ? 'cursor-pointer hover:brightness-[1.06] active:scale-[0.97]' : 'cursor-default'
      } ${className ?? ''}`}
      style={{
        width: size,
        height: size,
        backgroundColor: containerColor,
        borderColor,
        color: tint,
        opacity: enabled ? 1 : 0.62,
      }}
    >
      <span className={`flex items-center justify-center transition-opacity duration-150 ${iconClassName ?? ''}`}>
        {icon}
      </span>
    </button>
  );

  return (
    <StudioTooltip text={resolvedTooltip} position={tooltipPosition}>
      {button}
    </StudioTooltip>
  );
};

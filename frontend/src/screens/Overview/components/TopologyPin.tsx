import React, { useState } from 'react';

export interface TopologyPinProps {
  /** 贴在卡片左边缘还是右边缘 */
  side: 'left' | 'right';
  /** 相对卡片顶部的偏移（数字或 CSS 表达式） */
  top: number | string;
  /** 圆环描边色 */
  ringColor: string;
  /** 中心点颜色 */
  dotColor: string;
  /** 对应会话 requestId（用于悬停高亮光缆） */
  requestId?: string;
  onHover?: (requestId: string | null) => void;
  size?: number;
  dotSize?: number;
}

/**
 * 拓扑卡片边缘锚点半圆。
 *
 * 左侧宿主卡片依赖 overflow-hidden 把 8px 圆环裁成内半圆；中枢和目标卡片没有
 * 裁剪容器，直接画整圆会显得突兀。这里显式只绘制卡片内侧的一半，三种卡片
 * 使用同一几何，避免给中枢额外加 overflow-hidden 影响光晕和爆发动效。
 *
 * 外层提供 12×16 的透明命中区，内层才绘制 4×8 的可见半圆，
 * 既保持视觉纤细，又让鼠标更容易悬停到具体会话。
 */
export const TopologyPin: React.FC<TopologyPinProps> = ({
  side,
  top,
  ringColor,
  dotColor,
  requestId,
  onHover,
  size = 8,
  dotSize = 4,
}) => {
  const half = size / 2;
  const isLeft = side === 'left';
  const interactive = Boolean(requestId && onHover);
  const [hovered, setHovered] = useState(false);

  return (
    <span
      className={`absolute z-20 ${interactive ? 'pointer-events-auto cursor-pointer' : 'pointer-events-none'}`}
      aria-hidden={interactive ? undefined : true}
      style={{
        [side]: -6,
        top,
        width: 12,
        height: 16,
        transform: 'translateY(-50%)',
      }}
      onMouseEnter={interactive ? () => { setHovered(true); onHover?.(requestId ?? null); } : undefined}
      onMouseLeave={interactive ? () => { setHovered(false); onHover?.(null); } : undefined}
    >
      <span
        className="absolute"
        style={{
          [side]: 6,
          top: (16 - size) / 2,
          width: half,
          height: size,
          overflow: 'hidden',
          transform: hovered ? 'scale(1.35)' : 'scale(1)',
          transformOrigin: isLeft ? 'left center' : 'right center',
          transition: 'transform 120ms ease',
        }}
      >
        <span
          className="absolute rounded-full"
          style={{
            left: isLeft ? -half : 0,
            top: 0,
            width: size,
            height: size,
            border: `1.2px solid ${ringColor}`,
            animation: 'studio-breathing 1800ms cubic-bezier(0.4, 0, 0.2, 1) infinite',
          }}
        />
        <span
          className="absolute rounded-full"
          style={{
            left: half - dotSize / 2,
            top: (size - dotSize) / 2,
            width: dotSize,
            height: dotSize,
            backgroundColor: dotColor,
          }}
        />
      </span>
    </span>
  );
};

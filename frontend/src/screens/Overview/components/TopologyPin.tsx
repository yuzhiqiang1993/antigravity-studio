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
  /** 标识是否处于活跃会话工作态（半圆波纹向外荡漾扩散） */
  isActive?: boolean;
}

/**
 * 拓扑卡片边缘锚点半圆与工作态半圆波纹扩散。
 *
 * 采用 SVG 矢量裁剪与渲染：
 * 贴在卡片边缘（side: 'left' 或 'right'），
 * 静态时露出精确的 4×8 内半圆和 2×4 中心点；
 * 活跃时，两道半圆形水波光波从接驳点向卡片内侧一圈圈扩散放大并渐隐，
 * 中心圆点微弱呼吸发光，生动标识“会话正在工作传输”。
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
  isActive,
}) => {
  const isLeft = side === 'left';
  const interactive = Boolean(requestId && onHover);
  const active = isActive ?? Boolean(requestId);
  const [hovered, setHovered] = useState(false);

  // SVG 视口：宽度 20px（向卡片内侧舒展扩散），高度 28px（垂直居中）
  const width = 20;
  const height = 28;
  const cx = isLeft ? 0 : width;
  const cy = height / 2;
  const rRing = size / 2; // 4px
  const rDot = dotSize / 2; // 2px
  const origin = `${cx}px ${cy}px`;

  return (
    <div
      className="absolute z-20 pointer-events-none select-none"
      style={{
        [side]: 0,
        top,
        width,
        height,
        transform: 'translateY(-50%)',
        overflow: 'hidden', // 严格限制在卡片内侧，绝不溢出到卡片外边缘
      }}
    >
      <svg
        width={width}
        height={height}
        viewBox={`0 0 ${width} ${height}`}
        className="w-full h-full block overflow-visible"
        style={{
          transform: hovered ? 'scale(1.2)' : 'scale(1)',
          transformOrigin: origin,
          transition: 'transform 120ms ease',
        }}
      >
        {/* 1. 活跃会话工作状态：半圆波纹向卡片内侧舒展扩散 (平缓微澜) */}
        {active && (
          <>
            <circle
              cx={cx}
              cy={cy}
              r={rRing}
              fill="none"
              stroke={dotColor}
              style={{
                transformOrigin: origin,
                animation: 'studio-semi-ripple 2200ms cubic-bezier(0.16, 0.4, 0.2, 1) infinite',
              }}
            />
            <circle
              cx={cx}
              cy={cy}
              r={rRing}
              fill="none"
              stroke={dotColor}
              style={{
                transformOrigin: origin,
                animation: 'studio-semi-ripple 2200ms cubic-bezier(0.16, 0.4, 0.2, 1) 1100ms infinite',
              }}
            />
          </>
        )}

        {/* 2. 基底内半圆环 (常规呼吸动效) */}
        <circle
          cx={cx}
          cy={cy}
          r={rRing}
          fill="none"
          stroke={ringColor}
          strokeWidth="1.2"
          style={{
            transformOrigin: origin,
            animation: 'studio-breathing 1800ms cubic-bezier(0.4, 0, 0.2, 1) infinite',
          }}
        />

        {/* 3. 中心实心半圆点 (活跃时伴随微弱能量脉冲发光) */}
        <circle
          cx={cx}
          cy={cy}
          r={rDot}
          fill={dotColor}
          style={{
            transformOrigin: origin,
            animation: active ? 'studio-semi-core-pulse 2200ms cubic-bezier(0.4, 0, 0.2, 1) infinite' : undefined,
            filter: active ? `drop-shadow(0 0 1.2px ${dotColor})` : undefined,
          }}
        />

        {/* 4. 精确半圆交互命中热区 (半径 8px，不挡卡片内部内容) */}
        {interactive && (
          <circle
            cx={cx}
            cy={cy}
            r="8"
            fill="transparent"
            className="pointer-events-auto cursor-pointer"
            onMouseEnter={() => { setHovered(true); onHover?.(requestId ?? null); }}
            onMouseLeave={() => { setHovered(false); onHover?.(null); }}
          />
        )}
      </svg>
    </div>
  );
};

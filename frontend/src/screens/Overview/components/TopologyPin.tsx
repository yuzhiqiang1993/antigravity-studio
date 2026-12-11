import React, { useState } from 'react';
import { useThemeStore } from '../../../stores/useThemeStore';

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
  /** 退场透明度（0~1），与连线/卡片同步淡出 */
  opacity?: number;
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
  opacity,
}) => {
  const reduceMotion = useThemeStore((s) => s.reduceMotion);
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
      className="studio-topology-pin absolute z-20 pointer-events-none select-none"
      data-motion-enabled={!reduceMotion}
      style={{
        [side]: 0,
        top,
        width,
        height,
        transform: 'translateY(-50%)',
        overflow: 'hidden', // 严格限制在卡片内侧，绝不溢出到卡片外边缘
        opacity: opacity === undefined ? undefined : Math.max(0, Math.min(1, opacity)),
        transition: opacity === undefined ? undefined : 'opacity 140ms linear',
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
              className="studio-topology-pin-ripple"
              style={{ transformOrigin: origin }}
            />
            <circle
              cx={cx}
              cy={cy}
              r={rRing}
              fill="none"
              stroke={dotColor}
              className="studio-topology-pin-ripple"
              style={{ transformOrigin: origin, animationDelay: '1100ms' }}
            />
          </>
        )}

        {/* 2. 基底内半圆环 (活跃时伴随常规呼吸动效) */}
        <circle
          cx={cx}
          cy={cy}
          r={rRing}
          fill="none"
          stroke={ringColor}
          strokeWidth="1.2"
          className={active ? 'studio-topology-pin-ring' : undefined}
          style={{ transformOrigin: origin }}
        />

        {/* 3. 中心实心半圆点 (活跃时伴随微弱能量脉冲发光) */}
        <circle
          cx={cx}
          cy={cy}
          r={rDot}
          fill={dotColor}
          className={active ? 'studio-topology-pin-core' : undefined}
          style={{
            transformOrigin: origin,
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

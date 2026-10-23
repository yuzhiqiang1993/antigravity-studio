import React, { useLayoutEffect, useRef, useState } from 'react';
import {
  buildMarqueeOutline,
  calculateMarqueeBeamLength,
  calculateDampedMarqueeSpeed,
  MARQUEE_BASE_PERIMETER,
} from './lib/marqueeGeometry';

export interface StudioMarqueeBorderProps {
  enabled?: boolean;
  cornerRadius?: number;
  strokeWidth?: number;
  glowWidth?: number;
  primaryColor?: string;
  accentColor?: string;
  /** 第二条流光独立着色；不影响第一条的尾部渐变。 */
  secondaryColor?: string;
  dualComet?: boolean;
  /** 基准周长下的巡航周期；默认 5 秒，灵动流畅。 */
  durationMs?: number;
  beamRatio?: number;
  fallbackBorderOnReducedMotion?: boolean;
  children?: React.ReactNode;
  className?: string;
  style?: React.CSSProperties;
}

/** 单条细流光沿真实尺寸的圆角轮廓巡航，不旋转/缩放整张画布。 */
export const StudioMarqueeBorder: React.FC<StudioMarqueeBorderProps> = ({
  enabled = true,
  cornerRadius = 12,
  strokeWidth = 1.6,
  glowWidth = 4,
  primaryColor = 'var(--md-sys-color-primary, #0284C7)',
  accentColor = primaryColor,
  secondaryColor = primaryColor,
  dualComet = false,
  durationMs = 5000,
  beamRatio,
  fallbackBorderOnReducedMotion = false,
  children,
  className,
  style,
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    const report = () => {
      // The SVG occupies the padding box, including when the caller owns a border.
      const width = container.clientWidth;
      const height = container.clientHeight;
      setSize((previous) => previous.width === width && previous.height === height
        ? previous : { width, height });
    };
    report();
    const observer = new ResizeObserver(report);
    observer.observe(container);
    return () => observer.disconnect();
  }, []);

  const outline = buildMarqueeOutline(size.width, size.height, cornerRadius, strokeWidth);
  const beamLength = calculateMarqueeBeamLength(outline.perimeter, 1, beamRatio);
  const speed = calculateDampedMarqueeSpeed(outline.perimeter, MARQUEE_BASE_PERIMETER, Math.max(100, durationMs) / 1000);
  const cycleMs = speed > 0 ? outline.perimeter / speed * 1000 : durationMs;
  const sliceCount = 32;
  const sliceLength = beamLength / sliceCount;

  return (
    <div
      ref={containerRef}
      className={`studio-marquee ${className ?? ''}`}
      data-marquee-enabled={enabled}
      data-marquee-reduced-border={fallbackBorderOnReducedMotion}
      style={{
        ...style,
        '--marquee-primary': primaryColor,
        '--marquee-secondary': dualComet ? secondaryColor : primaryColor,
        '--marquee-radius': `${cornerRadius}px`,
        '--marquee-stroke': `${strokeWidth}px`,
      } as React.CSSProperties}
    >
      {/* Keep the same content tree for idle/working states: toggles must not remount cards. */}
      {children}
      <svg
        aria-hidden="true"
        className="studio-marquee-orbit"
        width={size.width}
        height={size.height}
        style={{
          opacity: enabled && outline.perimeter > 0 ? 1 : 0,
          '--marquee-perimeter': `${outline.perimeter}px`,
          '--marquee-cycle': `${cycleMs}ms`,
        } as React.CSSProperties}
      >
        {/* Keep both phases mounted so enabling the second beam does not restart its orbit. */}
        {Array.from({ length: 2 }, (_, comet) => {
          const color = comet === 0 ? primaryColor : secondaryColor;
          const tailColor = comet === 0 ? accentColor : secondaryColor;
          const phase = comet * outline.perimeter / 2;
          const headLength = Math.min(8, outline.perimeter);
          const headStyle = { '--marquee-start': `${headLength - phase}px` } as React.CSSProperties;
          return (
            <g key={comet} fill="none" strokeWidth={strokeWidth} strokeLinejoin="round"
              style={{ color }} opacity={comet === 0 || dualComet ? 1 : 0}>
              {Array.from({ length: sliceCount }, (_, index) => {
                const progress = (index + 1) / sliceCount;
                return (
                  <path
                    key={index}
                    d={outline.path}
                    className="studio-marquee-slice"
                    stroke={`color-mix(in srgb, ${tailColor}, ${color} ${Math.round(progress * 100)}%)`}
                    strokeOpacity={0.08 + 0.92 * Math.pow(progress, 1.2)}
                    strokeLinecap={index === sliceCount - 1 ? 'round' : 'butt'}
                    strokeDasharray={`${sliceLength} ${Math.max(0, outline.perimeter - sliceLength)}`}
                    style={{ '--marquee-start': `${beamLength - index * sliceLength - phase}px` } as React.CSSProperties}
                  />
                );
              })}
              {/* 头部与彗尾共用 dash 时钟和轮廓，过弯与跨周界时不会脱节。 */}
              <path d={outline.path} className="studio-marquee-slice studio-marquee-head-glow"
                stroke="currentColor" strokeWidth={strokeWidth + glowWidth * 2} strokeOpacity={0.45}
                strokeLinecap="round" strokeDasharray={`${headLength} ${Math.max(0, outline.perimeter - headLength)}`}
                style={{ ...headStyle, filter: `blur(${glowWidth / 2}px)` }} />
              <path d={outline.path} className="studio-marquee-slice studio-marquee-head"
                stroke="currentColor" strokeWidth={strokeWidth + 2.4} strokeLinecap="round"
                strokeDasharray={`${headLength} ${Math.max(0, outline.perimeter - headLength)}`} style={headStyle} />
              <path d={outline.path} className="studio-marquee-slice studio-marquee-head-core"
                stroke={`color-mix(in srgb, ${color} 15%, white)`} strokeWidth={Math.max(1, strokeWidth * 0.85)}
                strokeLinecap="round" strokeDasharray={`${headLength} ${Math.max(0, outline.perimeter - headLength)}`} style={headStyle} />
            </g>
          );
        })}
      </svg>
    </div>
  );
};

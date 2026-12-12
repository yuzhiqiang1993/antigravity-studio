import React, { useLayoutEffect, useRef, useState } from 'react';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import {
  buildMarqueeOutline,
  calculateMarqueeBeamLength,
  calculateDampedMarqueeSpeed,
  MARQUEE_BASE_PERIMETER,
} from '../lib/marqueeGeometry';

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

function buildMarqueeSvg(params: {
  enabled: boolean;
  width: number;
  height: number;
  outlinePath: string;
  perimeter: number;
  cycleMs: number;
  beamLength: number;
  strokeWidth: number;
  glowWidth: number;
  primaryColor: string;
  accentColor: string;
  secondaryColor: string;
  dualComet: boolean;
}): React.ReactElement {
  const {
    enabled, width, height, outlinePath, perimeter, cycleMs, beamLength,
    strokeWidth, glowWidth, primaryColor, accentColor, secondaryColor, dualComet,
  } = params;
  const sliceCount = 32;
  const sliceLength = beamLength / sliceCount;
  const glowBlurPx = Math.min(2.2, Math.max(1.4, glowWidth / 2));

  return (
    <svg
      aria-hidden="true"
      className="studio-marquee-orbit"
      width={width}
      height={height}
      style={{
        opacity: enabled && perimeter > 0 ? 1 : 0,
        '--marquee-perimeter': `${perimeter}px`,
        '--marquee-cycle': `${cycleMs}ms`,
      } as React.CSSProperties}
    >
      {/* Keep both phases mounted; display:none on inactive second comet halts paint without resetting structure. */}
      {Array.from({ length: 2 }, (_, comet) => {
        const cometActive = comet === 0 || dualComet;
        const color = comet === 0 ? primaryColor : secondaryColor;
        const tailColor = comet === 0 ? accentColor : secondaryColor;
        const phase = (comet * perimeter) / 2;
        const headLength = Math.min(8, perimeter);
        const headStyle = { '--marquee-start': `${headLength - phase}px` } as React.CSSProperties;
        return (
          <g
            key={comet}
            fill="none"
            strokeWidth={strokeWidth}
            strokeLinejoin="round"
            data-comet-active={cometActive}
            style={cometActive ? { color } : { color, display: 'none' }}
            opacity={cometActive ? 1 : 0}
          >
            {Array.from({ length: sliceCount }, (_, index) => {
              const progress = (index + 1) / sliceCount;
              const sliceWidth = Number((Math.max(1.0, strokeWidth * 0.6) + strokeWidth * 0.8 * Math.pow(progress, 1.4)).toFixed(2));
              const sliceColor = progress > 0.8
                ? `color-mix(in srgb, ${color}, white ${Math.round((progress - 0.8) * 5 * 30)}%)`
                : `color-mix(in srgb, ${tailColor}, ${color} ${Math.round(progress * 100)}%)`;
              const sliceOpacity = Number((0.12 + 0.88 * Math.pow(progress, 1.3)).toFixed(3));
              return (
                <path
                  key={index}
                  d={outlinePath}
                  className="studio-marquee-slice"
                  stroke={sliceColor}
                  strokeWidth={sliceWidth}
                  strokeOpacity={sliceOpacity}
                  strokeLinecap={index === 0 || index === sliceCount - 1 ? 'round' : 'butt'}
                  strokeDasharray={`${sliceLength} ${Math.max(0, perimeter - sliceLength)}`}
                  style={{ '--marquee-start': `${beamLength - index * sliceLength - phase}px` } as React.CSSProperties}
                />
              );
            })}
            <path d={outlinePath} className="studio-marquee-slice studio-marquee-head-glow"
              stroke="currentColor" strokeWidth={strokeWidth + 1.6} strokeOpacity={0.65}
              strokeLinecap="round" strokeDasharray={`${headLength} ${Math.max(0, perimeter - headLength)}`}
              style={cometActive ? { ...headStyle, filter: `blur(${glowBlurPx}px)` } : headStyle} />
            <path d={outlinePath} className="studio-marquee-slice studio-marquee-head"
              stroke="currentColor" strokeWidth={strokeWidth + 0.6} strokeLinecap="round"
              strokeDasharray={`${headLength} ${Math.max(0, perimeter - headLength)}`} style={headStyle} />
            <path d={outlinePath} className="studio-marquee-slice studio-marquee-head-core"
              stroke="var(--color-white)" strokeWidth={Math.max(1.0, strokeWidth * 0.6)}
              strokeLinecap="round" strokeDasharray={`${headLength} ${Math.max(0, perimeter - headLength)}`} style={headStyle} />
          </g>
        );
      })}
    </svg>
  );
}

/** 单条细流光沿真实尺寸的圆角轮廓巡航，不旋转/缩放整张画布。 */
export const StudioMarqueeBorder: React.FC<StudioMarqueeBorderProps> = ({
  enabled = true,
  cornerRadius = 12,
  strokeWidth = 1.6,
  glowWidth = 4,
  primaryColor = 'var(--md-sys-color-primary)',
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
  const reducedMotion = useReducedMotion();
  const motionEnabled = enabled && !reducedMotion;
  const { containerRef, size } = useMarqueeSize(motionEnabled);
  const svgCacheRef = useRef<{ key: string; node: React.ReactElement } | null>(null);

  const outline = buildMarqueeOutline(size.width, size.height, cornerRadius, strokeWidth);
  const beamLength = calculateMarqueeBeamLength(outline.perimeter, 1, beamRatio);
  const speed = calculateDampedMarqueeSpeed(outline.perimeter, MARQUEE_BASE_PERIMETER, Math.max(100, durationMs) / 1000);
  const cycleMs = speed > 0 ? (outline.perimeter / speed) * 1000 : durationMs;

  const svgKey = `${enabled}|${size.width}|${size.height}|${cornerRadius}|${strokeWidth}|${glowWidth}|${primaryColor}|${accentColor}|${secondaryColor}|${dualComet}|${durationMs}|${beamRatio ?? ''}`;
  if (!motionEnabled) svgCacheRef.current = null;
  let svgNode = svgCacheRef.current?.key === svgKey ? svgCacheRef.current.node : null;
  if (motionEnabled && !svgNode) {
    svgNode = buildMarqueeSvg({
      enabled,
      width: size.width,
      height: size.height,
      outlinePath: outline.path,
      perimeter: outline.perimeter,
      cycleMs,
      beamLength,
      strokeWidth,
      glowWidth,
      primaryColor,
      accentColor,
      secondaryColor,
      dualComet,
    });
    svgCacheRef.current = { key: svgKey, node: svgNode };
  }

  return (
    <div
      ref={containerRef}
      className={`studio-marquee ${className ?? ''}`}
      data-marquee-enabled={enabled}
      data-marquee-reduced-border={fallbackBorderOnReducedMotion}
      data-marquee-reduced={reducedMotion}
      style={{
        ...style,
        borderRadius: `${cornerRadius}px`,
        '--marquee-primary': primaryColor,
        '--marquee-secondary': dualComet ? secondaryColor : primaryColor,
        '--marquee-radius': `${cornerRadius}px`,
        '--marquee-stroke': `${strokeWidth}px`,
      } as React.CSSProperties}
    >
      {/* Keep the same content tree for idle/working states: toggles must not remount cards. */}
      {children}
      {svgNode}
    </div>
  );
};

function useMarqueeSize(motionEnabled: boolean) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container || !motionEnabled) return;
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
  }, [motionEnabled]);
  return { containerRef, size };
}

import React from 'react';
import {
  TREND_PLOT_BOTTOM,
  TREND_PLOT_HEIGHT,
  TREND_PLOT_LEFT,
  TREND_PLOT_TOP,
  TREND_SVG_HEIGHT,
  type TrendBarRect,
} from '../../../domain/usage/chartGeometry';
import {
  compactTokens,
  formatCompactCnyAxis,
  formatShortDate,
  formatTokens,
  formatUsageAxisLabel,
} from '../../../domain/usage/usageNumberFormatter';
import {
  type UsageCurrency,
  type UsageTokenDimension,
  type UsageTrendMetric,
} from '../../../domain/usage/usageWorkbench';
import { isChineseLanguage } from '../../../i18n/language.ts';
import { useTranslation } from '../../../i18n';

export function formatBucketClockLabel(rawDate: string, isHourly: boolean, language: string): string {
  if (!rawDate) return '';
  if (rawDate.includes('~')) {
    const [a, b] = rawDate.split('~');
    return `${formatShortDate(a, language)}–${formatShortDate(b, language)}`;
  }
  return formatUsageAxisLabel(rawDate, isHourly, language);
}

function formatCompactAxisDate(rawDate: string, isHourly: boolean, language: string): string {
  if (!rawDate) return '';
  if (isHourly) return formatBucketClockLabel(rawDate, true, language);
  const compactSingle = (s: string) => {
    const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s.trim());
    if (m) return `${Number(m[2])}/${Number(m[3])}`;
    return formatShortDate(s, language);
  };
  if (rawDate.includes('~')) {
    const [a, b] = rawDate.split('~');
    return `${compactSingle(a)}–${compactSingle(b)}`;
  }
  return compactSingle(rawDate);
}

export function formatIdleGapRange(
  startDate: string,
  endDate: string,
  isHourly: boolean,
  language: string,
): string {
  const start = formatBucketClockLabel(startDate, isHourly, language);
  const end = formatBucketClockLabel(endDate, isHourly, language);
  return isHourly ? `${start.slice(0, 2)}–${end.slice(0, 2)}` : `${start}–${end}`;
}

function formatCompactUsdAxis(value: number): string {
  if (value <= 0) return '$0';
  if (value >= 1000) return `$${(value / 1000).toFixed(1).replace(/\.0$/, '')}K`;
  if (value >= 100) return `$${Math.round(value)}`;
  if (value >= 1) return `$${value.toFixed(1).replace(/\.0$/, '')}`;
  return `$${value.toFixed(2)}`;
}

/** 统一趋势图 Y 轴与顶部峰值摘要的金额紧凑格式，保证口径一致不打架。 */
export function formatTrendCostCompact(
  amountInCurrency: number,
  currency: UsageCurrency,
  incomplete: boolean,
): string {
  const prefix = incomplete ? '≈' : '';
  const body =
    currency === 'cny'
      ? formatCompactCnyAxis(amountInCurrency)
      : formatCompactUsdAxis(amountInCurrency);
  return `${prefix}${body}`;
}

/** 统一趋势图 Token Y 轴格式：中文保持「万/亿」体系，英文使用 K/M/B，不中途分裂单位制。 */
function formatTrendTokenAxis(value: number, language: string): string {
  const safe = Math.max(0, Math.round(value));
  if (safe <= 0) return '0';
  return isChineseLanguage(language) ? formatTokens(safe, language).replace(/\s+/g, '') : compactTokens(safe);
}

interface UsageTrendSvgPlotProps {
  width: number;
  plotRight: number;
  rects: TrendBarRect[];
  rawMax: number;
  axisMax: number;
  peakSlotIdx: number;
  hoverSlotIdx: number | null;
  visibleAxisSet: Set<number>;
  effectiveMetric: UsageTrendMetric;
  focusedDimension: UsageTokenDimension | null;
  currency: UsageCurrency;
  incomplete: boolean;
  isHourly: boolean;
  language: string;
  isDark: boolean;
  accentColor: string;
  onHoverSlot: (idx: number | null) => void;
  onExpandIdle: () => void;
}

function TrendYAxisGrid({
  plotRight,
  rawMax,
  axisMax,
  effectiveMetric,
  focusedDimension,
  currency,
  incomplete,
  language,
}: Pick<
  UsageTrendSvgPlotProps,
  'plotRight' | 'rawMax' | 'axisMax' | 'effectiveMetric' | 'focusedDimension' | 'currency' | 'incomplete' | 'language'
>) {
  const zeroText = !focusedDimension && effectiveMetric === 'cost' ? (currency === 'cny' ? '¥0' : '$0') : '0';
  const formatVal = (val: number) => {
    if (rawMax <= 0) return zeroText;
    if (!focusedDimension && effectiveMetric === 'cost') {
      return formatTrendCostCompact(val, currency, incomplete);
    }
    if (!focusedDimension && effectiveMetric === 'calls') {
      return compactTokens(Math.round(val));
    }
    return formatTrendTokenAxis(val, language);
  };

  return (
    <>
      {[0, 0.5, 1].map((frac) => {
        const y = TREND_PLOT_BOTTOM - frac * TREND_PLOT_HEIGHT;
        return (
          <g key={frac}>
            <line
              x1={TREND_PLOT_LEFT}
              y1={y}
              x2={plotRight}
              y2={y}
              stroke="var(--md-sys-color-outline-variant)"
              strokeOpacity={frac === 0 ? 0.6 : 0.35}
              strokeDasharray={frac === 0 ? undefined : '3 3'}
              strokeWidth="1"
            />
            <text
              x={TREND_PLOT_LEFT - 6}
              y={y + 3.5}
              textAnchor="end"
              fontSize="10"
              fill="var(--studio-text-muted)"
              className="font-mono tabular-nums"
            >
              {frac === 0 ? zeroText : formatVal(axisMax * frac)}
            </text>
          </g>
        );
      })}
    </>
  );
}

function selectNonCollidingAxisLabels(
  rects: TrendBarRect[],
  visibleAxisSet: Set<number>,
  isHourly: boolean,
  language: string,
) {
  const chosen: { rect: TrendBarRect; idx: number; label: string }[] = [];
  const showAll = rects.length <= 9;
  const minSpacingPx = 40;
  for (let idx = 0; idx < rects.length; idx += 1) {
    const r = rects[idx];
    const isGap = r.slot.kind === 'idle_gap';
    const isLast = idx === rects.length - 1;
    if (!showAll && !isGap && !isLast && !visibleAxisSet.has(idx)) continue;
    const label =
      r.slot.kind === 'idle_gap'
        ? formatIdleGapRange(r.slot.startDate, r.slot.endDate, isHourly, language)
        : formatCompactAxisDate(r.slot.bucket.date, isHourly, language);
    const prev = chosen[chosen.length - 1];
    if (prev && r.cx - prev.rect.cx < minSpacingPx) {
      if (isLast && prev.rect.slot.kind !== 'idle_gap') {
        chosen[chosen.length - 1] = { rect: r, idx, label };
      }
      continue;
    }
    chosen.push({ rect: r, idx, label });
  }
  return chosen;
}

// 悬停时只有移入、移出的柱子需要重新绘制。
const TrendBar = React.memo(function TrendBar({
  rect: r, isHovered, isPeak, isDark, accentColor, onExpandIdle, unpricedHint,
}: Pick<UsageTrendSvgPlotProps, 'isDark' | 'accentColor' | 'onExpandIdle'> & {
  rect: TrendBarRect;
  isHovered: boolean;
  isPeak: boolean;
  unpricedHint: string;
}) {
  if (r.slot.kind === 'idle_gap') {
    // 低矮贴底斜纹折断胶囊：明确表达“折叠跳过零消费空窗”，绝不画成满高柱误导视觉
    const gapH = 16;
    const gapY = TREND_PLOT_BOTTOM - gapH - 2;
    return (
      <g className="cursor-pointer" onClick={onExpandIdle}>
        <rect
          x={r.barX}
          y={gapY}
          width={r.barW}
          height={gapH}
          rx={4}
          fill="url(#usage-idle-hatch)"
          stroke="var(--md-sys-color-outline-variant)"
          strokeOpacity={isHovered ? 0.95 : 0.6}
          strokeDasharray="2 2"
        />
        <path
          d={`M ${r.cx - 4} ${gapY + gapH / 2 + 2} L ${r.cx - 1} ${gapY + gapH / 2 - 2} M ${r.cx + 1} ${gapY + gapH / 2 + 2} L ${r.cx + 4} ${gapY + gapH / 2 - 2}`}
          stroke="var(--studio-text-muted)"
          strokeWidth="1.2"
          strokeLinecap="round"
        />
      </g>
    );
  }
  const fill =
    r.value <= 0
      ? 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)'
      : isHovered || isPeak
        ? accentColor
        : `color-mix(in srgb, ${accentColor} 54%, var(--md-sys-color-surface-variant))`;

  return (
    <g>
      {isHovered && (
        <rect
          x={r.x + 1}
          y={TREND_PLOT_TOP}
          width={Math.max(2, r.w - 2)}
          height={TREND_PLOT_HEIGHT}
          rx={4}
          fill={accentColor}
          fillOpacity={isDark ? 0.12 : 0.08}
        />
      )}
      <rect
        x={r.barX}
        y={r.barY}
        width={r.barW}
        height={r.barH}
        rx={Math.min(5, r.barW / 2)}
        fill={fill}
        style={{ transition: 'y 220ms cubic-bezier(0.22,1,0.36,1), height 220ms cubic-bezier(0.22,1,0.36,1)' }}
      />
      {r.hasActiveUnpricedCall && (
        <circle cx={r.cx} cy={TREND_PLOT_BOTTOM - 3} r={2.5} fill={accentColor}>
          <title>{unpricedHint}</title>
        </circle>
      )}
    </g>
  );
});

function TrendBarsAndAxes({
  rects,
  peakSlotIdx,
  hoverSlotIdx,
  visibleAxisSet,
  isHourly,
  language,
  isDark,
  accentColor,
  onExpandIdle,
}: Pick<
  UsageTrendSvgPlotProps,
  'rects' | 'peakSlotIdx' | 'hoverSlotIdx' | 'visibleAxisSet' | 'isHourly' | 'language' | 'isDark' | 'accentColor' | 'onExpandIdle'
>) {
  const { s } = useTranslation();
  const axisLabels = React.useMemo(
    () => selectNonCollidingAxisLabels(rects, visibleAxisSet, isHourly, language),
    [rects, visibleAxisSet, isHourly, language],
  );

  return (
    <>
      {rects.map((r) => (
        <TrendBar
          key={r.slot.key}
          rect={r}
          isHovered={hoverSlotIdx === r.slotIdx}
          isPeak={peakSlotIdx === r.slotIdx && r.value > 0}
          isDark={isDark}
          accentColor={accentColor}
          onExpandIdle={onExpandIdle}
          unpricedHint={s.usageWbTrendUnpricedActiveDot}
        />
      ))}

      {axisLabels.map(({ rect: r, idx, label }) => {
        const isHighlighted = hoverSlotIdx === idx;
        return (
          <text
            key={`axis-${r.slot.key}`}
            x={r.cx}
            y={TREND_SVG_HEIGHT - 4}
            textAnchor="middle"
            fontSize="10"
            fontWeight={isHighlighted ? 700 : 500}
            fill={isHighlighted ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)'}
            className="font-mono tabular-nums"
          >
            {label}
          </text>
        );
      })}
    </>
  );
}

export const UsageTrendSvgPlot: React.FC<UsageTrendSvgPlotProps> = (props) => {
  const { width, rects, isDark, onHoverSlot } = props;

  const handlePointerMove = (e: React.PointerEvent<SVGSVGElement>) => {
    if (rects.length === 0) return;
    const localX = e.clientX - e.currentTarget.getBoundingClientRect().left;
    const hit = rects.findIndex((r) => localX >= r.x && localX <= r.x + r.w);
    onHoverSlot(hit >= 0 ? hit : localX < TREND_PLOT_LEFT ? 0 : rects.length - 1);
  };

  return (
    <svg
      width={width}
      height={TREND_SVG_HEIGHT}
      viewBox={`0 0 ${width} ${TREND_SVG_HEIGHT}`}
      className="w-full h-full block overflow-visible cursor-crosshair"
      onPointerMove={handlePointerMove}
      onPointerLeave={() => onHoverSlot(null)}
    >
      <defs>
        <pattern
          id="usage-idle-hatch"
          width="6"
          height="6"
          patternTransform="rotate(45 0 0)"
          patternUnits="userSpaceOnUse"
        >
          <line
            x1="0"
            y1="0"
            x2="0"
            y2="6"
            stroke="var(--md-sys-color-outline-variant)"
            strokeOpacity={isDark ? 0.55 : 0.75}
            strokeWidth="1.2"
          />
        </pattern>
      </defs>

      <TrendYAxisGrid {...props} />
      <TrendBarsAndAxes {...props} />
    </svg>
  );
};

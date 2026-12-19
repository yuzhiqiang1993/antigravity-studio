import React, { useEffect, useMemo, useRef, useState } from 'react';
import { FoldHorizontal, UnfoldHorizontal, X } from 'lucide-react';
import type { DailyUsageBucket, UsageStats } from '../../../types/ipc';
import {
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
  computeTrendBarRects,
  TREND_PLOT_LEFT,
  TREND_PLOT_RIGHT_PAD,
  TREND_SVG_HEIGHT,
  type TrendBarRect,
} from '../../../domain/usage/chartGeometry';
import {
  DEFAULT_CNY_RATE,
  formatCount,
  formatTokens,
} from '../../../domain/usage/usageNumberFormatter';
import {
  bucketDimensionTokens,
  buildTrendSlots,
  hasCollapsibleIdleRun,
  type UsageCurrency,
  type UsageTokenDimension,
  type UsageTrendMetric,
} from '../../../domain/usage/usageWorkbench';
import { dimensionLabel, usageSpectrumColors } from '../../../domain/usage/usageTokens';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';
import {
  formatBucketClockLabel,
  formatIdleGapRange,
  formatTrendCostCompact,
  UsageTrendSvgPlot,
} from './UsageTrendSvgPlot';

interface UsageTrendPulseCardProps {
  pricingMatched: boolean;
  incomplete: boolean;
  stats: UsageStats;
  timeRange: string;
  currency: UsageCurrency;
  isDark: boolean;
  metric: UsageTrendMetric;
  onMetricChange: (metric: UsageTrendMetric) => void;
  collapseIdle: boolean;
  onCollapseIdleChange: (collapse: boolean) => void;
  focusedDimension: UsageTokenDimension | null;
  onClearFocusedDimension: () => void;
}

function useContainerWidth() {
  const ref = useRef<HTMLDivElement | null>(null);
  const [width, setWidth] = useState(420);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const update = () => {
      if (el.clientWidth > 120) setWidth(el.clientWidth);
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return { ref, width };
}

function TrendMetricTabs({
  activeMetric,
  focusedDimension,
  onMetricChange,
  onClearFocusedDimension,
}: {
  activeMetric: UsageTrendMetric;
  focusedDimension: UsageTokenDimension | null;
  onMetricChange: (metric: UsageTrendMetric) => void;
  onClearFocusedDimension: () => void;
}) {
  const { s } = useTranslation();
  const tabs: { key: UsageTrendMetric; label: string }[] = [
    { key: 'cost', label: s.usageWbSortCost },
    { key: 'tokens', label: s.usageWbSortTokens },
    { key: 'calls', label: s.usageWbSortCalls },
  ];
  return (
    <div
      className="inline-flex items-center rounded-lg p-0.5 border shrink-0"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-variant)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      {tabs.map((tab) => {
        const active = !focusedDimension && activeMetric === tab.key;
        return (
          <button
            key={tab.key}
            type="button"
            onClick={() => {
              if (focusedDimension) onClearFocusedDimension();
              onMetricChange(tab.key);
            }}
            className="rounded-md px-2 py-0.5 text-[11px] font-semibold transition-all cursor-pointer"
            style={
              active
                ? {
                    backgroundColor: 'var(--md-sys-color-surface-container-lowest)',
                    color: 'var(--studio-text-accent)',
                    boxShadow: '0 1px 2px rgba(15, 23, 42, 0.08)',
                  }
                : { color: 'var(--studio-text-secondary)' }
            }
          >
            {tab.label}
          </button>
        );
      })}
    </div>
  );
}

function TrendPeakAnimatedValue({
  bucket,
  effectiveMetric,
  focusedDimension,
  currency,
  cnyRate,
  incomplete,
  isEnglish,
}: {
  bucket: DailyUsageBucket;
  effectiveMetric: UsageTrendMetric;
  focusedDimension: UsageTokenDimension | null;
  currency: UsageCurrency;
  cnyRate: number;
  incomplete: boolean;
  isEnglish: boolean;
}) {
  const { t } = useTranslation();
  const peakKey = focusedDimension ? `dim:${focusedDimension}` : effectiveMetric;
  if (focusedDimension) {
    return (
      <StudioAnimatedCounter
        key={peakKey}
        value={bucketDimensionTokens(bucket, focusedDimension)}
        format={(v) => formatTokens(v, isEnglish)}
      />
    );
  }
  if (effectiveMetric === 'cost') {
    return (
      <StudioAnimatedCounter
        key={peakKey}
        value={(bucket.cost_usd ?? 0) * (currency === 'cny' ? cnyRate : 1)}
        round={false}
        format={(v) => formatTrendCostCompact(v, currency, incomplete)}
      />
    );
  }
  if (effectiveMetric === 'calls') {
    return (
      <StudioAnimatedCounter
        key={peakKey}
        value={bucket.call_count ?? 0}
        format={(v) => t('usageWbCallsBrief', { count: formatCount(v) })}
      />
    );
  }
  return (
    <StudioAnimatedCounter
      key={peakKey}
      value={bucket.total_tokens ?? 0}
      format={(v) => formatTokens(v, isEnglish)}
    />
  );
}

function FocusedDimensionLabel({ dimension, color, onClear }: {
  dimension: UsageTokenDimension;
  color: string;
  onClear: () => void;
}) {
  const { s, t } = useTranslation();
  return (
    <span
      className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold border"
      style={{
        backgroundColor: `color-mix(in srgb, ${color} 12%, transparent)`,
        borderColor: `color-mix(in srgb, ${color} 40%, transparent)`,
        color: color,
      }}
    >
      <span>{t('usageWbDimensionFocusActive', { label: dimensionLabel(dimension, s) })}</span>
      <button
        type="button"
        onClick={onClear}
        aria-label={s.usageWbDimensionFocusClear}
        className="rounded-full p-0.5 hover:bg-black/10 dark:hover:bg-white/15 cursor-pointer"
      >
        <X size={10} />
      </button>
    </span>
  );
}

function TrendOscilloscopeStatus({
  hoveredRect,
  peakRect,
  rawMax,
  effectiveMetric,
  focusedDimension,
  incomplete,
  isHourly,
  isEnglish,
  currency,
  cnyRate,
  accentColor,
  onClearFocusedDimension,
}: {
  hoveredRect: TrendBarRect | null;
  peakRect: TrendBarRect | null;
  rawMax: number;
  effectiveMetric: UsageTrendMetric;
  focusedDimension: UsageTokenDimension | null;
  incomplete: boolean;
  isHourly: boolean;
  isEnglish: boolean;
  currency: UsageCurrency;
  cnyRate: number;
  accentColor: string;
  onClearFocusedDimension: () => void;
}) {
  const { s, t } = useTranslation();
  const formatPrimary = (bucket: DailyUsageBucket) => {
    if (focusedDimension) return formatTokens(bucketDimensionTokens(bucket, focusedDimension), isEnglish);
    if (effectiveMetric === 'cost') {
      const val = (bucket.cost_usd ?? 0) * (currency === 'cny' ? cnyRate : 1);
      return formatTrendCostCompact(val, currency, incomplete);
    }
    if (effectiveMetric === 'calls') return t('usageWbCallsBrief', { count: formatCount(bucket.call_count ?? 0) });
    return formatTokens(bucket.total_tokens ?? 0, isEnglish);
  };

  if (hoveredRect) {
    if (hoveredRect.slot.kind === 'idle_gap') {
      return (
        <span className="text-[var(--studio-text-secondary)] truncate">
          {t('usageWbTrendIdleGapTooltip', {
            range: formatIdleGapRange(hoveredRect.slot.startDate, hoveredRect.slot.endDate, isHourly, isEnglish),
            count: hoveredRect.slot.count,
          })}
        </span>
      );
    }
    const b = hoveredRect.slot.bucket;
    return (
      <>
        <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: accentColor }} />
        <span className="font-mono font-semibold text-[var(--studio-text-primary)] shrink-0">
          {formatBucketClockLabel(b.date, isHourly, isEnglish)}
        </span>
        <span className="text-[var(--studio-text-muted)]">·</span>
        <span className="font-mono font-bold shrink-0" style={{ color: accentColor }}>
          {formatPrimary(b)}
        </span>
        <span className="font-mono text-[var(--studio-text-secondary)] truncate">
          · {formatTokens(b.total_tokens ?? 0, isEnglish)} · {t('usageWbCallsBrief', { count: formatCount(b.call_count ?? 0) })}
        </span>
      </>
    );
  }

  if (focusedDimension) {
    return <FocusedDimensionLabel dimension={focusedDimension} color={accentColor} onClear={onClearFocusedDimension} />;
  }

  if (peakRect && peakRect.slot.kind === 'bucket' && rawMax > 0) {
    const peakBucket = peakRect.slot.bucket;
    return (
      <>
        <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: accentColor }} />
        <span className="text-[var(--studio-text-secondary)] shrink-0">{s.usageWbTrendPeak}</span>
        <span className="font-mono font-semibold text-[var(--studio-text-primary)] shrink-0">
          {formatBucketClockLabel(peakBucket.date, isHourly, isEnglish)}
        </span>
        <span className="text-[var(--studio-text-muted)]">·</span>
        <span className="font-mono font-bold text-[var(--studio-text-primary)] truncate">
          <TrendPeakAnimatedValue
            bucket={peakBucket}
            effectiveMetric={effectiveMetric}
            focusedDimension={focusedDimension}
            currency={currency}
            cnyRate={cnyRate}
            incomplete={incomplete}
            isEnglish={isEnglish}
          />
        </span>
      </>
    );
  }

  return <span className="text-[var(--studio-text-muted)]">{s.usageTrendChartEmpty}</span>;
}

function TrendChartBody({
  containerRef,
  showUnpricedCostEmpty,
  rectsEmpty,
  onSwitchToTokens,
  plotProps,
}: {
  containerRef: React.RefObject<HTMLDivElement | null>;
  showUnpricedCostEmpty: boolean;
  rectsEmpty: boolean;
  onSwitchToTokens: () => void;
  plotProps: React.ComponentProps<typeof UsageTrendSvgPlot>;
}) {
  const { s } = useTranslation();
  return (
    <div ref={containerRef} className="relative mt-1.5 w-full" style={{ height: TREND_SVG_HEIGHT }}>
      {showUnpricedCostEmpty ? (
        <div className="h-full flex flex-col items-center justify-center gap-2 text-center">
          <span className="text-xs text-[var(--studio-text-muted)]">{s.usageWbTrendUnpricedEmpty}</span>
          <button
            type="button"
            onClick={onSwitchToTokens}
            className="rounded-lg border px-3 py-1 text-xs font-semibold text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] transition-colors cursor-pointer"
            style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)' }}
          >
            {s.usageWbTrendSwitchToTokens}
          </button>
        </div>
      ) : rectsEmpty ? (
        <div className="h-full flex items-center justify-center text-xs text-[var(--studio-text-muted)]">
          {s.usageTrendChartEmpty}
        </div>
      ) : (
        <UsageTrendSvgPlot {...plotProps} />
      )}
    </div>
  );
}

function IdleCollapseButton({
  collapseIdle,
  onToggle,
}: {
  collapseIdle: boolean;
  onToggle: () => void;
}) {
  const { s } = useTranslation();
  return (
    <button
      type="button"
      onClick={onToggle}
      className="inline-flex items-center gap-1 shrink-0 rounded-md border px-1.5 py-0.5 text-[11px] font-medium text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:border-[var(--md-sys-color-primary)] transition-colors cursor-pointer"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
      }}
    >
      {collapseIdle ? <UnfoldHorizontal size={11} /> : <FoldHorizontal size={11} />}
      <span>{collapseIdle ? s.usageWbTrendExpandAll : s.usageWbTrendFoldIdle}</span>
    </button>
  );
}

function useTrendSeries({
  stats, timeRange, currency, pricingMatched, metric, collapseIdle, focusedDimension,
}: UsageTrendPulseCardProps) {
  const { ref, width } = useContainerWidth();
  const [hoverSlotIdx, setHoverSlotIdx] = useState<number | null>(null);
  const [manualCostRequested, setManualCostRequested] = useState(false);

  const cnyRate = stats.cny_rate && stats.cny_rate > 0 ? stats.cny_rate : DEFAULT_CNY_RATE;
  const isHourly = timeRange === 'today' || timeRange === '1d' || timeRange === '24h';

  const activeMetric: UsageTrendMetric =
    !pricingMatched && metric === 'cost' && !manualCostRequested ? 'tokens' : metric;
  const effectiveMetric: UsageTrendMetric = focusedDimension ? 'tokens' : activeMetric;

  const preparedBuckets = useMemo(
    () => prepareUsageTrendBuckets(stats.daily_buckets ?? [], timeRange),
    [stats.daily_buckets, timeRange],
  );
  const canCollapse = useMemo(() => hasCollapsibleIdleRun(preparedBuckets), [preparedBuckets]);
  const slots = useMemo(() => buildTrendSlots(preparedBuckets, collapseIdle), [preparedBuckets, collapseIdle]);

  useEffect(() => {
    setHoverSlotIdx(null);
  }, [timeRange, effectiveMetric, collapseIdle, focusedDimension]);

  const plotRight = Math.max(TREND_PLOT_LEFT + 80, width - TREND_PLOT_RIGHT_PAD);
  const plotWidth = plotRight - TREND_PLOT_LEFT;
  const { rects, rawMax, axisMax, peakSlotIdx } = useMemo(
    () => computeTrendBarRects({ slots, plotWidth, metric: effectiveMetric, focusedDimension, currency, cnyRate }),
    [slots, plotWidth, effectiveMetric, focusedDimension, currency, cnyRate],
  );
  const visibleAxisSet = useMemo(() => calculateVisibleAxisIndices(rects.length, plotWidth, 46), [rects.length, plotWidth]);
  return {
    ref, width, cnyRate, isHourly, activeMetric, effectiveMetric, rects, rawMax, axisMax, peakSlotIdx,
    hoverSlotIdx, setHoverSlotIdx, setManualCostRequested, visibleAxisSet, plotRight, canCollapse,
  };
}

export const UsageTrendPulseCard = React.memo<UsageTrendPulseCardProps>((props) => {
  const {
    pricingMatched, incomplete, currency, isDark, onMetricChange,
    collapseIdle, onCollapseIdleChange, focusedDimension, onClearFocusedDimension,
  } = props;
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const {
    ref, width, cnyRate, isHourly, activeMetric, effectiveMetric, rects, rawMax, axisMax, peakSlotIdx,
    hoverSlotIdx, setHoverSlotIdx, setManualCostRequested, visibleAxisSet, plotRight, canCollapse,
  } = useTrendSeries(props);
  const spectrum = usageSpectrumColors(isDark);
  const expandIdle = React.useCallback(() => onCollapseIdleChange(false), [onCollapseIdleChange]);
  const accentColor = focusedDimension ? spectrum[focusedDimension] : 'var(--md-sys-color-primary)';
  const showUnpricedCostEmpty = !focusedDimension && effectiveMetric === 'cost' && !pricingMatched;

  return (
    <div
      className="flex flex-col rounded-2xl border p-3.5 shadow-xs select-none"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 86%, transparent)'
          : 'var(--md-sys-color-surface-container-lowest)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-[14px] font-semibold text-[var(--studio-text-primary)] truncate">
          {isHourly ? s.usageWbTrendHourlyTitle : s.usageWbTrendDailyTitle}
        </h3>
        <TrendMetricTabs
          activeMetric={activeMetric}
          focusedDimension={focusedDimension}
          onMetricChange={(next) => {
            setManualCostRequested(next === 'cost');
            onMetricChange(next);
          }}
          onClearFocusedDimension={onClearFocusedDimension}
        />
      </div>

      {!showUnpricedCostEmpty && (
        <div className="flex items-center justify-between gap-2 min-h-[22px] text-[11px] mt-1">
          <div className="min-w-0 flex items-center gap-1.5 truncate tabular-nums">
            <TrendOscilloscopeStatus
              hoveredRect={hoverSlotIdx !== null ? rects[hoverSlotIdx] ?? null : null}
              peakRect={peakSlotIdx >= 0 ? rects[peakSlotIdx] ?? null : null}
              rawMax={rawMax}
              effectiveMetric={effectiveMetric}
              focusedDimension={focusedDimension}
              incomplete={incomplete}
              isHourly={isHourly}
              isEnglish={isEnglish}
              currency={currency}
              cnyRate={cnyRate}
              accentColor={accentColor}
              onClearFocusedDimension={onClearFocusedDimension}
            />
          </div>
          {canCollapse && (
            <IdleCollapseButton collapseIdle={collapseIdle} onToggle={() => onCollapseIdleChange(!collapseIdle)} />
          )}
        </div>
      )}

      <TrendChartBody
        containerRef={ref}
        showUnpricedCostEmpty={showUnpricedCostEmpty}
        rectsEmpty={rects.length === 0}
        onSwitchToTokens={() => {
          setManualCostRequested(false);
          onMetricChange('tokens');
        }}
        plotProps={{
          width, plotRight, rects, rawMax, axisMax, peakSlotIdx, hoverSlotIdx, visibleAxisSet,
          effectiveMetric, focusedDimension, currency, incomplete, isHourly, isEnglish, isDark,
          accentColor, onHoverSlot: setHoverSlotIdx, onExpandIdle: expandIdle,
        }}
      />
    </div>
  );
});

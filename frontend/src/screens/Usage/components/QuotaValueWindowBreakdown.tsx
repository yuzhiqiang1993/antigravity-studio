import { useMemo } from 'react';
import type { QuotaWindowValueEstimate } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';
import { formatPercent, formatTokens } from '../../../domain/usage/usageNumberFormatter';
import { usageSpectrumColors } from '../../../domain/usage/usageTokens';
import type { UsageCurrency } from '../../../domain/usage/usageWorkbench';
import {
  computeHeroThreeSegmentBreakdown,
  isLocalWindowReady,
  type HeroSpectrumKey,
  type HeroThreeSegmentBreakdown,
  type QuotaValueWindowKey,
} from '../../../domain/usage/quotaValueLogic';
import { QuotaValueSampleSummaryStrip } from './QuotaValueSampleDialog';
import { HeroModelUsageRow } from './QuotaValueModelPills';

function spectrumSegmentColor(key: HeroSpectrumKey, isDark: boolean): string {
  const palette = usageSpectrumColors(isDark);
  switch (key) {
    case 'input':
      return palette.input;
    case 'cache':
      return palette.cacheRead;
    case 'output':
      return palette.output;
  }
}

function spectrumSegmentLabel(
  key: HeroSpectrumKey,
  s: ReturnType<typeof useTranslation>['s'],
): string {
  switch (key) {
    case 'input':
      return s.quotaValueSpectrumInput;
    case 'cache':
      return s.quotaValueSpectrumCache;
    case 'output':
      return s.quotaValueSpectrumOutput;
  }
}

function buildSpectrumTooltip(
  local: QuotaWindowValueEstimate,
  breakdown: HeroThreeSegmentBreakdown,
  isEnglish: boolean,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
): string {
  const lines: string[] = [];
  const inputSeg = breakdown.segments[0];
  lines.push(`${s.quotaValueSpectrumInput}: ${formatTokens(inputSeg.tokens, isEnglish)} (${inputSeg.percentInt}%)`);
  if (breakdown.cacheWrite > 0) {
    lines.push(
      t('quotaValueSpectrumTooltipCacheDetail', {
        read: formatTokens(breakdown.cacheRead, isEnglish),
        write: formatTokens(breakdown.cacheWrite, isEnglish),
      }),
    );
  } else {
    const cacheSeg = breakdown.segments[1];
    lines.push(`${s.quotaValueSpectrumCache}: ${formatTokens(cacheSeg.tokens, isEnglish)} (${cacheSeg.percentInt}%)`);
  }
  if (breakdown.reasoning > 0) {
    lines.push(
      t('quotaValueSpectrumTooltipOutputDetail', {
        output: formatTokens(breakdown.outputDirect, isEnglish),
        reasoning: formatTokens(breakdown.reasoning, isEnglish),
      }),
    );
  } else {
    const outputSeg = breakdown.segments[2];
    lines.push(`${s.quotaValueSpectrumOutput}: ${formatTokens(outputSeg.tokens, isEnglish)} (${outputSeg.percentInt}%)`);
  }
  const coveragePct = Math.round(Math.max(0, Math.min(1, local.pricing_coverage_ratio)) * 100);
  const metaParts = [t('quotaValueSpectrumTooltipPricedShare', { pct: coveragePct })];
  if (local.prompt_cache_hit_ratio != null) {
    metaParts.push(
      t('quotaValueSpectrumTooltipCacheHit', {
        pct: formatPercent(local.prompt_cache_hit_ratio * 100),
      }),
    );
  }
  lines.push(metaParts.join(' · '));
  return lines.join('\n');
}

function BreakdownDimensionCards({
  local, isDark, isEnglish, ariaLabel,
}: {
  local: QuotaWindowValueEstimate;
  isDark: boolean;
  isEnglish: boolean;
  ariaLabel: string;
}) {
  const { s, t } = useTranslation();
  const breakdown = useMemo(
    () => computeHeroThreeSegmentBreakdown(local.token_breakdown),
    [local.token_breakdown],
  );
  if (!breakdown.hasData) return null;

  const tooltipText = buildSpectrumTooltip(local, breakdown, isEnglish, s, t);
  const activeSegments = breakdown.segments.filter((seg) => seg.tokens > 0);

  return (
    <div className="space-y-2.5">
      <StudioTooltip text={tooltipText} position="above" maxWidth={300} className="w-full">
        <div
          className="flex h-2.5 w-full overflow-hidden rounded-full gap-0.5"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)' }}
          aria-label={ariaLabel}
        >
          {activeSegments.map((seg) => (
            <span
              key={seg.key}
              className="h-full min-w-[5px] first:rounded-l-full last:rounded-r-full transition-[flex-grow] duration-300 ease-out motion-reduce:transition-none"
              style={{
                flexGrow: Math.max(0.02, seg.ratio),
                flexBasis: 0,
                backgroundColor: spectrumSegmentColor(seg.key, isDark),
              }}
            />
          ))}
        </div>
      </StudioTooltip>

      <div className="grid grid-cols-3 gap-2">
        {breakdown.segments.map((seg) => {
          const color = spectrumSegmentColor(seg.key, isDark);
          return (
            <div
              key={seg.key}
              className="rounded-xl px-3 py-2 min-w-0"
              style={{
                backgroundColor: isDark
                  ? 'color-mix(in srgb, var(--md-sys-color-on-surface) 4.5%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
              }}
            >
              <div className="flex items-center justify-between gap-1.5 min-w-0">
                <span className="inline-flex items-center gap-1.5 min-w-0">
                  <span className="h-2 w-2 rounded-full shrink-0" style={{ backgroundColor: color }} />
                  <span className="truncate text-xs font-medium text-[var(--studio-text-secondary)]">
                    {spectrumSegmentLabel(seg.key, s)}
                  </span>
                </span>
                <span className="shrink-0 font-mono text-xs tabular-nums text-[var(--studio-text-muted)]">
                  {seg.percentInt}%
                </span>
              </div>
              <div className="mt-1 truncate font-mono text-sm font-bold tabular-nums text-[var(--studio-text-primary)]">
                {seg.tokens > 0 ? (
                  <StudioAnimatedCounter value={seg.tokens} format={(v) => formatTokens(v, isEnglish)} />
                ) : '0'}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function QuotaValueWindowBreakdownCard({
  windowKey, title, supported, local, currency, cnyRate, isDark, isEnglish, contextLabel,
}: {
  windowKey: QuotaValueWindowKey;
  title: string;
  supported: boolean;
  local?: QuotaWindowValueEstimate;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
  contextLabel: string;
}) {
  const { s } = useTranslation();
  const ready = supported && isLocalWindowReady(local) && local != null;

  return (
    <div
      className="flex flex-col rounded-2xl border p-4 shadow-xs"
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 86%, transparent)'
          : 'var(--md-sys-color-surface-container-lowest)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
      }}
    >
      <div className="mb-3 flex items-baseline justify-between gap-2">
        <span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">{title}</span>
        {!supported && (
          <span className="text-xs text-[var(--studio-text-muted)]">{s.quotaValueWeeklyOnlyShort}</span>
        )}
      </div>

      {ready ? (
        <div className="flex flex-1 flex-col">
          <BreakdownDimensionCards local={local} isDark={isDark} isEnglish={isEnglish} ariaLabel={title} />
          <HeroModelUsageRow
            models={local.model_mix} currency={currency} cnyRate={cnyRate} isDark={isDark} isEnglish={isEnglish}
          />
          <div className="mt-auto pt-3.5">
            <QuotaValueSampleSummaryStrip
              key={`${contextLabel}:${windowKey}`}
              windowKey={windowKey} samples={local.samples} currency={currency} cnyRate={cnyRate}
              isDark={isDark} isEnglish={isEnglish} contextLabel={contextLabel}
            />
          </div>
        </div>
      ) : (
        <div className="flex flex-1 items-center justify-center py-8 text-xs text-[var(--studio-text-muted)]">
          {supported ? s.quotaValueLocalEmptyHint : s.quotaValueWeeklyOnlyDesc}
        </div>
      )}
    </div>
  );
}

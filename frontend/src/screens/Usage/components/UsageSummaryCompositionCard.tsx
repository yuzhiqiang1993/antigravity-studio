import React, { useMemo } from 'react';
import type { UsageStats } from '../../../types/ipc';
import {
  formatCount,
  formatPercent,
  formatTokens,
} from '../../../domain/usage/usageNumberFormatter';
import {
  extractStatsDimensions,
  formatSharePercent,
  type TokenDimensionEntry,
  type UsageTokenDimension,
} from '../../../domain/usage/usageWorkbench';
import { usageSpectrumColors, type UsageSpectrumColors } from '../../../domain/usage/usageTokens';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';

interface UsageSummaryCompositionCardProps {
  stats: UsageStats;
  isDark: boolean;
  focusedDimension: UsageTokenDimension | null;
  onToggleDimension: (dim: UsageTokenDimension) => void;
}

// 缓存写入（Anthropic 协议特有）与未归因按需展示，值为 0 时自动隐藏避免空置噪音
const ALWAYS_VISIBLE_DIMENSIONS: readonly UsageTokenDimension[] = [
  'input',
  'cacheRead',
  'output',
  'reasoning',
];

function dimensionLabel(
  dim: UsageTokenDimension,
  s: ReturnType<typeof useTranslation>['s'],
): string {
  switch (dim) {
    case 'input': return s.usageWbDimInput;
    case 'cacheRead': return s.usageWbDimCacheRead;
    case 'cacheWrite': return s.usageWbDimCacheWrite;
    case 'output': return s.usageWbDimOutput;
    case 'reasoning': return s.usageWbDimReasoning;
    case 'unattributed': return s.usageWbDimUnattributed;
  }
}

function dimensionGridColsClass(count: number): string {
  if (count >= 6) return 'grid-cols-3 sm:grid-cols-6';
  if (count === 5) return 'grid-cols-2 sm:grid-cols-5';
  return 'grid-cols-2 sm:grid-cols-4';
}

function TopMetricSlot({
  label,
  value,
  subText,
  valueColor,
  tooltip,
}: {
  label: string;
  value: React.ReactNode;
  subText?: React.ReactNode;
  valueColor?: string;
  tooltip?: string;
}) {
  return (
    <StudioTooltip text={tooltip}>
      <div className="min-w-0">
        <div className="text-[11px] font-medium text-[var(--studio-text-secondary)] truncate">
          {label}
        </div>
        <div
          className="mt-0.5 text-[19px] font-bold font-mono tabular-nums tracking-tight leading-snug truncate"
          style={{ color: valueColor ?? 'var(--studio-text-primary)' }}
        >
          {value}
        </div>
        {subText && (
          <div className="mt-0.5 text-[11px] font-mono tabular-nums text-[var(--studio-text-muted)] truncate">
            {subText}
          </div>
        )}
      </div>
    </StudioTooltip>
  );
}

function SummaryMetricStrip({
  stats,
  isEnglish,
}: {
  stats: UsageStats;
  isEnglish: boolean;
}) {
  const { s, t } = useTranslation();
  const totalTokens = Math.max(0, stats.total_tokens ?? 0);
  const totalCalls = Math.max(0, stats.total_calls ?? 0);
  const totalConversations = Math.max(0, stats.total_conversations ?? 0);
  const totalCacheRead = Math.max(0, stats.total_cache_read ?? 0);

  const hitRatio = stats.prompt_cache_hit_ratio;
  const covRatio = stats.cache_coverage_ratio;
  const hasPartialCov = covRatio != null && covRatio < 1;
  const cacheSub = hasPartialCov ? (
    <StudioAnimatedCounter
      value={(covRatio ?? 0) * 100}
      round={false}
      format={(v) => t('usageCacheCoverageLabel', { pct: formatPercent(v) })}
    />
  ) : totalCacheRead > 0 ? (
    <StudioAnimatedCounter
      value={totalCacheRead}
      format={(v) => t('usageWbCacheHitSub', { tokens: formatTokens(v, isEnglish) })}
    />
  ) : undefined;
  const cacheTooltip = hasPartialCov
    ? t('usageCacheCoverageTooltip', {
        reported: formatTokens(stats.cache_reported_input ?? 0, isEnglish),
        unreported: formatTokens(stats.cache_unreported_input ?? 0, isEnglish),
      })
    : undefined;

  const avgTokensNode =
    totalCalls > 0 ? (
      <StudioAnimatedCounter
        value={Math.round(totalTokens / totalCalls)}
        format={(v) => t('usageWbAvgTokensPerCall', { tokens: formatTokens(v, isEnglish) })}
      />
    ) : undefined;
  const avgCallsNode =
    totalConversations > 0 && totalCalls > 0 ? (
      <StudioAnimatedCounter
        value={totalCalls / totalConversations}
        round={false}
        format={(v) => t('usageWbAvgCallsPerSession', { calls: v.toFixed(1).replace(/\.0$/, '') })}
      />
    ) : undefined;

  const outCombined = Math.max(0, (stats.total_output ?? 0) + (stats.total_reasoning ?? 0));
  const outRatio = totalTokens > 0 ? outCombined / totalTokens : 0;

  return (
    <div
      className="grid grid-cols-2 sm:grid-cols-4 gap-3.5 pb-3 border-b"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
    >
      <TopMetricSlot
        label={s.usageKpiTotalTokensTitle}
        value={<StudioAnimatedCounter value={totalTokens} format={(v) => formatTokens(v, isEnglish)} />}
        subText={avgTokensNode}
        tooltip={`${formatCount(totalTokens)} Tokens`}
      />
      <TopMetricSlot
        label={s.usageWbCacheHitTitle}
        value={
          hitRatio == null ? (
            '—'
          ) : (
            <StudioAnimatedCounter
              value={hitRatio * 100}
              round={false}
              format={(v) => `${stats.cache_hit_rate_incomplete ? '≈' : ''}${formatPercent(v)}%`}
            />
          )
        }
        valueColor={hitRatio != null && hitRatio > 0 ? 'var(--studio-text-success)' : undefined}
        subText={cacheSub}
        tooltip={cacheTooltip}
      />
      <TopMetricSlot
        label={s.usageWbCallsAndSessions}
        value={
          <span className="inline-flex items-baseline gap-1">
            <StudioAnimatedCounter value={totalCalls} format={formatCount} />
            {totalConversations > 0 && (
              <span className="text-xs font-medium text-[var(--studio-text-muted)]">
                / <StudioAnimatedCounter value={totalConversations} format={formatCount} />
              </span>
            )}
          </span>
        }
        subText={avgCallsNode}
      />
      <TopMetricSlot
        label={s.usageWbEffectiveOutputShare}
        value={<StudioAnimatedCounter value={outCombined} format={(v) => formatTokens(v, isEnglish)} />}
        subText={
          <StudioAnimatedCounter
            value={outRatio}
            round={false}
            format={(v) => t('usageWbEffectiveOutputRatio', { pct: formatSharePercent(v, v > 0 ? 1 : 0) })}
          />
        }
        tooltip={t('usageWbTotalOutputTooltip', {
          output: formatTokens(Math.max(0, stats.total_output ?? 0), isEnglish),
          reasoning: formatTokens(Math.max(0, stats.total_reasoning ?? 0), isEnglish),
        })}
      />
    </div>
  );
}

function DimensionSpectrumSection({
  totalTokens,
  visibleDimensions,
  colors,
  isEnglish,
  focusedDimension,
  onToggleDimension,
}: {
  totalTokens: number;
  visibleDimensions: TokenDimensionEntry[];
  colors: UsageSpectrumColors;
  isEnglish: boolean;
  focusedDimension: UsageTokenDimension | null;
  onToggleDimension: (dim: UsageTokenDimension) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="pt-3 space-y-2.5">
      <div className="flex items-center gap-2">
        <div
          className="h-2.5 flex-1 rounded-full overflow-hidden flex gap-0.5"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)' }}
          title={s.usageWbDimensionFocusHint}
        >
          {totalTokens > 0 &&
            visibleDimensions.map((dim) => {
              if (dim.tokens <= 0) return null;
              const isFocused = focusedDimension === dim.key;
              const isDimmed = focusedDimension !== null && !isFocused;
              return (
                <button
                  key={dim.key}
                  type="button"
                  onClick={() => onToggleDimension(dim.key)}
                  aria-pressed={isFocused}
                  title={`${dimensionLabel(dim.key, s)}: ${formatTokens(dim.tokens, isEnglish)} (${formatSharePercent(dim.ratio, dim.tokens)})`}
                  className="h-full min-w-[4px] first:rounded-l-full last:rounded-r-full transition-all duration-200 cursor-pointer hover:brightness-110"
                  style={{
                    width: `${dim.ratio * 100}%`,
                    backgroundColor: colors[dim.key],
                    opacity: isDimmed ? 0.25 : 1,
                  }}
                />
              );
            })}
        </div>
        <span className="shrink-0 text-[11px] text-[var(--studio-text-muted)] hidden xl:inline">
          {s.usageWbDimensionFocusHint}
        </span>
      </div>

      <div className={`grid gap-1.5 ${dimensionGridColsClass(visibleDimensions.length)}`}>
        {visibleDimensions.map((dim) => {
          const label = dimensionLabel(dim.key, s);
          const dimColor = colors[dim.key];
          const isFocused = focusedDimension === dim.key;
          const isDisabled = dim.tokens <= 0;
          const pctText = formatSharePercent(dim.ratio, dim.tokens);

          return (
            <button
              key={dim.key}
              type="button"
              disabled={isDisabled}
              data-usage-dimension={dim.key}
              onClick={() => onToggleDimension(dim.key)}
              aria-pressed={isFocused}
              title={
                dim.key === 'unattributed'
                  ? s.usageUnattributedHint
                  : `${label} · ${pctText} (${s.usageWbDimensionFocusHint})`
              }
              className={`group rounded-lg px-2 py-1.5 text-left transition-all border ${
                isDisabled
                  ? 'opacity-55 cursor-default border-transparent'
                  : 'cursor-pointer active:scale-[0.98] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3.5%,transparent)]'
              }`}
              style={
                isFocused
                  ? {
                      backgroundColor: `color-mix(in srgb, ${dimColor} 12%, transparent)`,
                      borderColor: `color-mix(in srgb, ${dimColor} 48%, transparent)`,
                    }
                  : {
                      backgroundColor: 'transparent',
                      borderColor: isDisabled
                        ? 'transparent'
                        : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
                    }
              }
            >
              <div className="flex items-center gap-1.5 min-w-0">
                <span className="w-2 h-2 rounded-full shrink-0" style={{ backgroundColor: dimColor }} />
                <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] whitespace-nowrap group-hover:text-[var(--studio-text-primary)]">
                  {label}
                </span>
              </div>
              <div className="mt-1 flex items-baseline justify-between gap-1.5 min-w-0">
                <StudioAnimatedCounter
                  value={dim.tokens}
                  className="text-[11.5px] font-bold font-mono tabular-nums text-[var(--studio-text-primary)] whitespace-nowrap"
                  format={(v) => formatTokens(v, isEnglish)}
                />
                <StudioAnimatedCounter
                  value={dim.ratio}
                  round={false}
                  className="text-[11px] font-mono tabular-nums text-[var(--studio-text-muted)] shrink-0"
                  format={(v) => formatSharePercent(v, v > 0 ? 1 : 0)}
                />
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}

/**
 * 方案 C 右上总览与 Token 构成卡：
 * - 上排 4 格专注吞吐与上下文效率，所有数字与占比统一平滑过渡；
 * - 下排维度按需展示：缓存写入（仅 Anthropic 等上报写入时非零）与未归因在为 0 时自动隐藏。
 */
export const UsageSummaryCompositionCard: React.FC<UsageSummaryCompositionCardProps> = ({
  stats,
  isDark,
  focusedDimension,
  onToggleDimension,
}) => {
  const { language } = useTranslation();
  const isEnglish = language === 'en-US';
  const colors = useMemo(() => usageSpectrumColors(isDark), [isDark]);
  const dimensions = useMemo(() => extractStatsDimensions(stats), [stats]);
  const visibleDimensions = useMemo(
    () =>
      dimensions.filter(
        (d) =>
          ALWAYS_VISIBLE_DIMENSIONS.includes(d.key) ||
          d.tokens > 0 ||
          focusedDimension === d.key,
      ),
    [dimensions, focusedDimension],
  );

  return (
    <div
      className="flex flex-col justify-between rounded-2xl border p-4 shadow-xs select-none transition-colors"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 86%, transparent)'
          : 'var(--md-sys-color-surface-container-lowest)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <SummaryMetricStrip stats={stats} isEnglish={isEnglish} />
      <DimensionSpectrumSection
        totalTokens={Math.max(0, stats.total_tokens ?? 0)}
        visibleDimensions={visibleDimensions}
        colors={colors}
        isEnglish={isEnglish}
        focusedDimension={focusedDimension}
        onToggleDimension={onToggleDimension}
      />
    </div>
  );
};

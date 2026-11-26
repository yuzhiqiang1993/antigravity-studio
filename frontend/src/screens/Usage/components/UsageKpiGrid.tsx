import React from 'react';
import { Zap, TrendingUp, ArrowDownToLine, ArrowUpFromLine, Sparkles } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { StudioTooltip } from '../../../components/StudioTooltip';
import type { UsageStats } from '../../../types/ipc';
import {
  formatTokens,
  formatCount,
  formatUsdAmount,
  formatCnyAmount,
  formatPercent,
  usageCostLabel,
} from '../../../domain/usage/usageNumberFormatter';
import { usageTokenColors, CardPadding } from '../../../domain/usage/usageTokens';

/**
 * 现代高阶 Hero 看板。
 *
 * 1. 突出真实消耗 Token（超大数字 + 万/亿换算，主视觉焦点）；
 * 2. 弱化请求数与总成本（右上角紧凑微卡片承载，支持人民币折算）；
 * 3. 结构化输入/输出/缓存三指标卡（带专属图标与百分比）；
 * 4. 底部多维色彩比例条（按输入/输出/缓存读取/推理等真实比例无缝切割渲染，高度 6px）；
 * 5. 费用仅供估算，缺少价格时保留未定价状态，不在看板展开诊断说明。
 */

export type UsageKpiStats = UsageStats;

interface UsageKpiGridProps {
  stats: UsageKpiStats;
  isDark?: boolean;
}

export const UsageKpiGrid: React.FC<UsageKpiGridProps> = ({ stats, isDark = false }) => {
  const { language } = useTranslation();
  const isEnglish = language === 'en-US';
  const colors = usageTokenColors(isDark);

  const totalTokens = stats.total_tokens ?? 0;

  return (
    <div
      className="w-full rounded-2xl border shadow-sm transition-all select-none"
      style={{
        padding: CardPadding + 4,
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        backdropFilter: 'blur(8px)',
      }}
    >
      {/* 1. Hero 主视觉栏：左侧超大 Token 消耗 + 右侧弱化的请求与成本徽标卡 */}
      <UsageHeroMetrics
        totalTokens={totalTokens}
        isEnglish={isEnglish}
        isDark={isDark}
        stats={stats}
      />

      {/* 2. 输入 / 输出 / 缓存卡片。 */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 mt-4">
        {/* 卡片 1：输入用量 (Prompt Input) */}
        <UsageInputMetric
          stats={stats}
          totalTokens={totalTokens}
          isDark={isDark}
          colors={colors}
          isEnglish={isEnglish}
        />

        {/* 卡片 2：输出用量 (Model Output) */}
        <UsageOutputMetric
          stats={stats}
          totalTokens={totalTokens}
          isDark={isDark}
          colors={colors}
          isEnglish={isEnglish}
        />

        {/* 卡片 3：缓存命中与效率 (Cache Performance) */}
        <UsageCacheMetric
          stats={stats}
          isDark={isDark}
          colors={colors}
          isEnglish={isEnglish}
        />
      </div>

    </div>
  );
};

interface UsageCostSummaryProps {
  stats: UsageStats;
  isEnglish: boolean;
}

function UsageCostSummary({ stats, isEnglish }: UsageCostSummaryProps) {
  const { s } = useTranslation();
  const cnyRate = stats.cny_rate && stats.cny_rate > 0 ? stats.cny_rate : 7.25;

  const unpricedCalls = stats.unpriced_calls ?? 0;
  const unpricedTokens = stats.unpriced_tokens ?? 0;
  const uncertainCalls = stats.uncertain_calls ?? 0;
  const incomplete = stats.cost_lower_bound || unpricedCalls > 0 || unpricedTokens > 0 || uncertainCalls > 0;
  // 单次请求也可能只有部分价格匹配，不能仅凭 unpriced_calls == total_calls 判断全未定价。
  const pricingMatched = (stats.model_buckets ?? []).some((b) => b.pricing_matched)
    || stats.total_calls > unpricedCalls
    || !incomplete;
  const costValue = usageCostLabel(stats.estimated_cost_usd ?? 0, pricingMatched, false, s);
  const pricingRevision = stats.pricing_revision
    ? s.usagePricingRevision.replace('$revision', stats.pricing_revision)
    : undefined;
  const pricingCoverageHint = (() => {
    const totalCalls = stats.total_calls ?? 0;
    if (totalCalls <= 0 || (!incomplete && unpricedCalls <= 0 && uncertainCalls <= 0)) {
      return undefined;
    }
    const pricedCalls = Math.max(0, totalCalls - unpricedCalls);
    const pct = ((pricedCalls / totalCalls) * 100).toFixed(1).replace(/\.0$/, '');
    const unpricedModels = (stats.model_buckets ?? [])
      .filter((b) => !b.pricing_matched || b.pricing_status === 'unpriced')
      .map((b) => b.display_name || b.id)
      .filter(Boolean);
    const preview = unpricedModels.slice(0, 3).join(', ');
    const more = unpricedModels.length > 3 ? ` +${unpricedModels.length - 3}` : '';
    const base = isEnglish
      ? `Coverage ${pct}% (${pricedCalls}/${totalCalls} calls)`
      : `计价覆盖率 ${pct}%（${pricedCalls}/${totalCalls} 次）`;
    if (!preview) return base;
    return isEnglish ? `${base} · Unpriced: ${preview}${more}` : `${base} · 缺价: ${preview}${more}`;
  })();
  const costTooltip = [pricingRevision, pricingCoverageHint].filter(Boolean).join(' · ') || undefined;

  return (
    <div>
      <div className="text-xs font-medium text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
        <StudioTooltip text={costTooltip}>
          <span tabIndex={costTooltip ? 0 : undefined}>{s.usageKpiCostTitle}</span>
        </StudioTooltip>
      </div>
      <div className="flex items-baseline gap-1.5 mt-0.5">
        <span
          className="text-xl font-bold font-mono"
          style={{
            color:
              (stats.estimated_cost_usd ?? 0) > 0
                ? 'var(--studio-text-accent, #075985)'
                : 'var(--studio-text-primary, #0F172A)',
          }}
          title={costValue}
        >
          {costValue}
        </span>
        {isEnglish === false && (stats.estimated_cost_usd ?? 0) > 0 && (
          <span className="text-xs text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] font-mono">
            ≈ ¥{formatCnyAmount((stats.estimated_cost_usd ?? 0) * cnyRate)}
          </span>
        )}
      </div>
    </div>
  );
}

interface UsageHeroMetricsProps {
  totalTokens: number;
  isEnglish: boolean;
  isDark: boolean;
  stats: UsageStats;
}

function UsageHeroMetrics({ totalTokens, isEnglish, isDark, stats }: UsageHeroMetricsProps) {
  const { t } = useTranslation();

  return (
    <div className="flex items-center justify-between gap-4 flex-wrap">
      {/* 左侧主视觉：真实消耗 Tokens */}
      <div className="flex items-center gap-3.5">
        <div
          className="w-[46px] h-[46px] rounded-[14px] flex items-center justify-center shrink-0 transition-transform duration-200 hover:scale-105 cursor-pointer"
          style={{
            background: 'color-mix(in srgb, var(--md-sys-color-primary, #0284c7) 12%, transparent)',
          }}
        >
          <Zap size={24} style={{ color: 'var(--md-sys-color-primary, #0284c7)' }} />
        </div>
        <div>
          <div className="text-xs font-medium text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
            {t('usageKpiTotalTokensTitle')}
          </div>
          <div className="flex items-end gap-2">
            <StudioAnimatedCounter
              value={totalTokens}
              format={formatCount}
              className="text-[32px] font-bold leading-10 tracking-tight text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]"
            />
            {totalTokens >= 10_000 && (
              <span className="text-sm font-medium text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] pb-1">
                ≈ {formatTokens(totalTokens, isEnglish)}
              </span>
            )}
          </div>
        </div>
      </div>

      {/* 右侧弱化辅助指标卡：总请求数 + 预估成本 */}
      <div
        className="flex items-center gap-4 px-4 py-2.5 rounded-xl border transition-all duration-200"
        style={{
          background: isDark
            ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 92%, transparent)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        }}
      >
        {/* 请求数 */}
        <div>
          <div className="text-xs font-medium text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
            {t('usageKpiCallsTitle')}
          </div>
          <div className="flex items-center gap-1.5 mt-0.5">
            <TrendingUp size={18} style={{ color: 'var(--md-sys-color-primary, #0284c7)' }} />
            <StudioAnimatedCounter
              value={stats.total_calls ?? 0}
              format={formatCount}
              className="text-xl font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]"
            />
          </div>
        </div>

        <div className="w-px h-8 bg-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))]" />

        {/* 预估总成本 (对齐 CMP: 无额外美元图标，主色高亮) */}
        <UsageCostSummary stats={stats} isEnglish={isEnglish} />
      </div>
    </div>
  );
}

interface UsageCacheMetricProps {
  stats: UsageStats;
  isDark: boolean;
  colors: ReturnType<typeof usageTokenColors>;
  isEnglish: boolean;
}

function UsageCacheMetric({ stats, isDark, colors, isEnglish }: UsageCacheMetricProps) {
  const { t, s } = useTranslation();
  // 缓存命中率：无数据显示 "—"，不完整时加 ≈ 前缀
  const ratio = stats.prompt_cache_hit_ratio;
  const cacheHitText =
    ratio == null
      ? '—'
      : `${stats.cache_hit_rate_incomplete ? '≈' : ''}${formatPercent(ratio * 100)}%`;

  const cacheReadTokens = stats.total_cache_read ?? 0;

  return (
    <div
      className="group rounded-xl border p-4 space-y-2 transition-all duration-200 hover:border-[var(--md-sys-color-primary)] hover:shadow-md hover:-translate-y-0.5 cursor-pointer"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 92%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1.5">
          <Sparkles size={16} style={{ color: colors.cacheRead }} className="transition-transform duration-200 group-hover:scale-110" />
          <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
            {t('usageCacheCardTitle')}
          </span>
        </div>
        <span className="text-xs font-bold font-mono" style={{ color: colors.cacheRead }}>
          {cacheHitText}
        </span>
      </div>
      <StudioAnimatedCounter
        value={cacheReadTokens}
        format={(v: number) => formatTokens(v, isEnglish)}
        className="text-[22px] font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)] block"
      />
      <div className="flex items-center gap-3 text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
        <div className="flex items-center gap-1">
          <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.cacheRead }} />
          <span>{t('usageCacheHitLabel')}: {formatTokens(cacheReadTokens, isEnglish)}</span>
        </div>
        {(stats.estimated_savings_usd ?? 0) > 0 && (
          <div className="flex items-center gap-1 text-[var(--studio-text-success,#064E3B)] font-semibold">
            <span>{s.usageSavedAmountLabel} ${formatUsdAmount(stats.estimated_savings_usd ?? 0)}</span>
          </div>
        )}
      </div>
    </div>
  );
}

interface UsageOutputMetricProps {
  stats: UsageStats;
  totalTokens: number;
  isDark: boolean;
  colors: ReturnType<typeof usageTokenColors>;
  isEnglish: boolean;
}

function UsageOutputMetric({ stats, totalTokens, isDark, colors, isEnglish }: UsageOutputMetricProps) {
  const { t } = useTranslation();
  const totalOutputTokens = (stats.total_output ?? 0) + (stats.total_reasoning ?? 0);

  const outputPct = totalTokens > 0 ? (totalOutputTokens / totalTokens) * 100 : 0;

  const rawOutputTokens = stats.total_output ?? 0;
  const reasoningTokens = stats.total_reasoning ?? 0;

  return (
    <div
      className="group rounded-xl border p-4 space-y-2 transition-all duration-200 hover:border-[var(--md-sys-color-primary)] hover:shadow-md hover:-translate-y-0.5 cursor-pointer"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 92%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1.5">
          <ArrowUpFromLine size={16} style={{ color: colors.output }} className="transition-transform duration-200 group-hover:scale-110" />
          <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
            {t('usageTotalOutputTitle')}
          </span>
        </div>
        <span className="text-xs font-bold font-mono" style={{ color: colors.output }}>
          {formatPercent(outputPct)}%
        </span>
      </div>
      <StudioAnimatedCounter
        value={totalOutputTokens}
        format={(v: number) => formatTokens(v, isEnglish)}
        className="text-[22px] font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)] block"
      />
      <div className="flex items-center gap-3 text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
        <div className="flex items-center gap-1">
          <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.output }} />
          <span>{t('usageGenerationLabel')}: {formatTokens(rawOutputTokens, isEnglish)}</span>
        </div>
        {reasoningTokens > 0 && (
          <div className="flex items-center gap-1">
            <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.reasoning }} />
            <span>{t('usageTokenThinking')}: {formatTokens(reasoningTokens, isEnglish)}</span>
          </div>
        )}
      </div>
    </div>
  );
}

interface UsageInputMetricProps {
  stats: UsageStats;
  totalTokens: number;
  isDark: boolean;
  colors: ReturnType<typeof usageTokenColors>;
  isEnglish: boolean;
}

function UsageInputMetric({ stats, totalTokens, isDark, colors, isEnglish }: UsageInputMetricProps) {
  const { t } = useTranslation();
  // 缓存写入并入输入、推理并入输出；未归因单列，均直接使用后端聚合值。
  const totalInputTokens = (stats.total_input ?? 0) + (stats.total_cache_write ?? 0);

  const inputPct = totalTokens > 0 ? (totalInputTokens / totalTokens) * 100 : 0;

  const rawInputTokens = stats.total_input ?? 0;

  return (
    <div
      className="group rounded-xl border p-4 space-y-2 transition-all duration-200 hover:border-[var(--md-sys-color-primary)] hover:shadow-md hover:-translate-y-0.5 cursor-pointer"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 92%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1.5">
          <ArrowDownToLine size={16} style={{ color: colors.input }} className="transition-transform duration-200 group-hover:scale-110" />
          <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
            {t('usageTotalInputTitle')}
          </span>
        </div>
        <span className="text-xs font-bold font-mono" style={{ color: colors.input }}>
          {formatPercent(inputPct)}%
        </span>
      </div>
      <StudioAnimatedCounter
        value={totalInputTokens}
        format={(v: number) => formatTokens(v, isEnglish)}
        className="text-[22px] font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)] block"
      />
      <div className="flex items-center gap-1.5 text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
        <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.input }} />
        <span>{t('usageUncachedInputLabel')}: {formatTokens(rawInputTokens, isEnglish)}</span>
      </div>

    </div>
  );
}

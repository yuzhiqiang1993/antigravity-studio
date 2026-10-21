import React from 'react';
import {
  Zap,
  TrendingUp,
  ArrowDownToLine,
  ArrowUpFromLine,
  Sparkles,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import {
  formatTokens,
  formatCount,
  formatUsdAmount,
  formatCnyAmount,
  formatPercent,
} from '../lib/usageNumberFormatter';
import { usageTokenColors, CardPadding } from '../lib/usageTokens';

/**
 * 现代高阶 Hero 看板。
 *
 * 1:1 对齐 Kotlin `ui/.../screens/usage/UsageKpiGrid.kt`：
 * 1. 突出真实消耗 Token（超大数字 + 万/亿换算，主视觉焦点）；
 * 2. 弱化请求数与总成本（右上角紧凑微卡片承载，支持人民币折算）；
 * 3. 结构化输入/输出/缓存三指标卡（带专属图标与百分比）；
 * 4. 底部多维色彩比例条（按输入/输出/缓存读取/推理等真实比例无缝切割渲染，高度 6px）；
 * 5. 成本在"未定价"与"下界"之间诚实区分，不把未计价误读为免费。
 */

export interface UsageKpiStats {
  total_tokens: number;
  total_input: number;
  total_output: number;
  total_cache_read: number;
  total_cache_write: number;
  total_reasoning: number;
  total_calls: number;
  estimated_cost_usd: number;
  estimated_savings_usd?: number;
  cost_lower_bound?: boolean;
  prompt_cache_hit_ratio?: number | null;
  cache_hit_rate_incomplete?: boolean;
  cny_rate?: number;
}

interface UsageKpiGridProps {
  stats: UsageKpiStats;
  isDark?: boolean;
}

export const UsageKpiGrid: React.FC<UsageKpiGridProps> = ({ stats, isDark = false }) => {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const colors = usageTokenColors(isDark);

  const cnyRate = stats.cny_rate && stats.cny_rate > 0 ? stats.cny_rate : 7.25;
  const totalTokens = stats.total_tokens ?? 0;

  // 成本文案：区分"未定价"（1:1 对齐 CMP Kotlin costValue 分支）
  const costAmount = formatUsdAmount(stats.estimated_cost_usd ?? 0);
  let costValue: string;
  if ((stats.total_calls ?? 0) === 0) {
    costValue = `$${costAmount}`;
  } else if ((stats.estimated_cost_usd ?? 0) === 0 && stats.cost_lower_bound) {
    costValue = (s as any).usageCostUnavailable || '未定价';
  } else if (stats.cost_lower_bound && isEnglish) {
    costValue = `$${costAmount} (lower bound)`;
  } else {
    costValue = `$${costAmount}`;
  }

  // 缓存命中率：无数据显示 "—"，不完整时加 ≈ 前缀（1:1 对齐 Kotlin）
  const ratio = stats.prompt_cache_hit_ratio;
  const cacheHitText =
    ratio == null
      ? '—'
      : `${stats.cache_hit_rate_incomplete ? '≈' : ''}${formatPercent(ratio * 100)}%`;

  // 中层三卡：输入 / 输出 / 缓存（正交独立、相加闭环）
  const totalInputTokens = (stats.total_input ?? 0) + (stats.total_cache_write ?? 0);
  const totalOutputTokens = (stats.total_output ?? 0) + (stats.total_reasoning ?? 0);
  const inputPct = totalTokens > 0 ? (totalInputTokens / totalTokens) * 100 : 0;
  const outputPct = totalTokens > 0 ? (totalOutputTokens / totalTokens) * 100 : 0;
  const cacheReadTokens = stats.total_cache_read ?? 0;
  const rawInputTokens = stats.total_input ?? 0;
  const rawOutputTokens = stats.total_output ?? 0;
  const reasoningTokens = stats.total_reasoning ?? 0;



  return (
    <div
      className="w-full rounded-2xl border shadow-sm transition-all select-none"
      style={{
        padding: CardPadding + 4,
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 95%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        backdropFilter: 'blur(8px)',
      }}
    >
      {/* 1. Hero 主视觉栏：左侧超大 Token 消耗 + 右侧弱化的请求与成本徽标卡 */}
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
              {(s as any).usageKpiTotalTokensTitle || '总 Token 消耗'}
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
              : 'color-mix(in srgb, var(--md-sys-color-surface-container-lowest, #FFFFFF) 90%, transparent)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          {/* 请求数 */}
          <div>
            <div className="text-xs font-medium text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
              {(s as any).usageKpiCallsTitle || 'API 调用次数'}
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
          <div>
            <div className="text-xs font-medium text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
              {(s as any).usageKpiCostTitle || '预估总花费'}
            </div>
            <div className="flex items-baseline gap-1.5 mt-0.5">
              <span
                className="text-xl font-bold font-mono"
                style={{
                  color:
                    (stats.estimated_cost_usd ?? 0) > 0
                      ? 'var(--md-sys-color-primary, #0284c7)'
                      : undefined,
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
        </div>
      </div>

      {/* 2. 中层三指标卡：输入 / 输出 / 缓存（正交独立、相加闭环） */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 mt-4">
        {/* 卡片 1：输入用量 (Prompt Input) */}
        <div
          className="group rounded-xl border p-4 space-y-2 transition-all duration-200 hover:border-[var(--md-sys-color-primary)] hover:shadow-md hover:-translate-y-0.5 cursor-pointer"
          style={{
            background: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-container-lowest, #FFFFFF) 90%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
          }}
        >
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <ArrowDownToLine size={16} style={{ color: colors.input }} className="transition-transform duration-200 group-hover:scale-110" />
              <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                {(s as any).usageTotalInputTitle || '输入'}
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
            <span className="w-1.5 h-1.5 rounded-full" style={{ background: colors.input }} />
            <span>{(s as any).usageUncachedInputLabel || '普通输入'}: {formatTokens(rawInputTokens, isEnglish)}</span>
          </div>
        </div>

        {/* 卡片 2：输出用量 (Model Output) */}
        <div
          className="group rounded-xl border p-4 space-y-2 transition-all duration-200 hover:border-[var(--md-sys-color-primary)] hover:shadow-md hover:-translate-y-0.5 cursor-pointer"
          style={{
            background: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-container-lowest, #FFFFFF) 90%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
          }}
        >
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <ArrowUpFromLine size={16} style={{ color: colors.output }} className="transition-transform duration-200 group-hover:scale-110" />
              <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                {(s as any).usageTotalOutputTitle || '输出'}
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
              <span className="w-1.5 h-1.5 rounded-full" style={{ background: colors.output }} />
              <span>{(s as any).usageGenerationLabel || '内容生成'}: {formatTokens(rawOutputTokens, isEnglish)}</span>
            </div>
            {reasoningTokens > 0 && (
              <div className="flex items-center gap-1">
                <span className="w-1.5 h-1.5 rounded-full" style={{ background: colors.reasoning }} />
                <span>{(s as any).usageTokenThinking || '思考推理'}: {formatTokens(reasoningTokens, isEnglish)}</span>
              </div>
            )}
          </div>
        </div>

        {/* 卡片 3：缓存命中与效率 (Cache Performance) */}
        <div
          className="group rounded-xl border p-4 space-y-2 transition-all duration-200 hover:border-[var(--md-sys-color-primary)] hover:shadow-md hover:-translate-y-0.5 cursor-pointer"
          style={{
            background: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 80%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-container-lowest, #FFFFFF) 90%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
          }}
        >
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <Sparkles size={16} style={{ color: colors.cacheRead }} className="transition-transform duration-200 group-hover:scale-110" />
              <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                {(s as any).usageCacheCardTitle || '缓存'}
              </span>
            </div>
            <span className="text-xs font-bold font-mono" style={{ color: colors.cacheRead }}>
              {cacheHitText}
            </span>
          </div>
          <StudioAnimatedCounter
            value={cacheReadTokens}
            format={(v: number) => formatTokens(v, isEnglish)}
            className="text-[22px] font-bold text-slate-900 dark:text-slate-50 block"
          />
          <div className="flex items-center gap-3 text-[11px] text-slate-400">
            <div className="flex items-center gap-1">
              <span className="w-1.5 h-1.5 rounded-full" style={{ background: colors.cacheRead }} />
              <span>{(s as any).usageCacheHitLabel || '缓存读取'}: {formatTokens(cacheReadTokens, isEnglish)}</span>
            </div>
            {(stats.estimated_savings_usd ?? 0) > 0 && !stats.cost_lower_bound && (
              <div className="flex items-center gap-1 text-emerald-600 dark:text-emerald-400 font-medium">
                <span>已省 ${formatUsdAmount(stats.estimated_savings_usd ?? 0)}</span>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};

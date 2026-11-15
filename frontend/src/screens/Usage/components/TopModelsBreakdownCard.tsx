import React, { useState } from 'react';
import { ChevronDown, ChevronUp, SlidersHorizontal } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { formatTokens, formatCount, formatCnyAmount, usageCostLabel } from '../lib/usageNumberFormatter';
import type { ModelPricingOverride, UsageModelBucket } from '../../../mygo';
import { usageTokenColors, ModelListTokens, TypographyTokens, CardPadding } from '../lib/usageTokens';
import { StudioTooltip } from '../../../components/StudioTooltip';

/**
 * 热门模型消耗排行榜。
 *
 * 1:1 对齐 CMP Kotlin `TopModelsBreakdownCard.kt`：
 * - 前三名徽章采用主题主色高光容器 (primaryContainer + primary)；
 * - 模型总消耗与预估成本高亮对齐（主色美元 + 次级人民币折算）；
 * - 多维色彩切片进度条 (Segmented Composition Bar)；
 * - 纯净精准的 Token 细项构成指示。
 */

export type TopModelBucket = UsageModelBucket;

interface TopModelsBreakdownCardProps {
  buckets: TopModelBucket[];
  cnyRate?: number;
  isDark?: boolean;
  pricingOverrides?: Record<string, ModelPricingOverride>;
  onConfigurePricing?: (bucket: TopModelBucket) => void;
}

const MAX_ROWS = 8;

export const TopModelsBreakdownCard: React.FC<TopModelsBreakdownCardProps> = ({
  buckets,
  cnyRate = 7.25,
  isDark = false,
  pricingOverrides,
  onConfigurePricing,
}) => {
  const { t, s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const colors = usageTokenColors(isDark);
  const [showAll, setShowAll] = useState(false);

  const validBuckets = (buckets || []).filter((b) => (b.total_tokens ?? 0) > 0);
  const hasMore = validBuckets.length > MAX_ROWS;
  const rows = showAll ? validBuckets : validBuckets.slice(0, MAX_ROWS);

  return (
    <div
      className="w-full rounded-2xl border shadow-sm select-none transition-all"
      style={{
        padding: CardPadding + 4,
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 95%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        backdropFilter: 'blur(8px)',
      }}
    >
      <div className="flex items-center justify-between mb-4">
        <h4 style={{ fontSize: TypographyTokens.cardTitle }} className="font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
          {t('usageTopModelsTitle')}
        </h4>
        <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
          {t('usageModelCount', { count: validBuckets.length })}
        </span>
      </div>

      {rows.length === 0 ? (
        <div className="py-10 text-center text-xs text-[var(--studio-text-muted,#64748B)]">
          {t('usageTopModelsEmpty')}
        </div>
      ) : (
        <div className="space-y-2.5">
          {rows.map((b, idx) => {
            const isUnpriced = b.pricing_status === 'unpriced';
            const costText = isUnpriced
              ? s.usageCostUnavailable
              : usageCostLabel(b.cost_usd ?? 0, b.pricing_matched === true, false, s);
            const activeOverride =
              (b.pricing_override_key && pricingOverrides?.[b.pricing_override_key]) ||
              (b.pricing_target_key && pricingOverrides?.[b.pricing_target_key]) ||
              undefined;
            const overrideBadgeLabel = activeOverride
              ? activeOverride.mode === 'free'
                ? s.usagePricingBadgeFree
                : activeOverride.mode === 'custom'
                  ? s.usagePricingBadgeCustom
                  : s.usagePricingBadgeAlias
              : null;

            const inputTokens = (b.input ?? 0) + (b.cache_write ?? 0);
            const cacheReadTokens = b.cache_read ?? 0;
            const outputTokens = b.output ?? 0;
            const reasoningTokens = b.reasoning ?? 0;
            const unattributedTokens = b.unattributed ?? 0;
            const modelTokens = b.total_tokens ?? 0;

            return (
              <div
                key={b.id || idx}
                onClick={onConfigurePricing ? () => onConfigurePricing(b) : undefined}
                className={`group rounded-xl border p-3.5 space-y-3 transition-all duration-200 hover:border-[var(--md-sys-color-primary)]/40 hover:shadow-xs hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] ${
                  onConfigurePricing ? 'cursor-pointer' : ''
                }`}
                style={{
                  background: isDark ? 'rgba(15, 23, 42, 0.4)' : 'rgba(248, 250, 252, 0.9)',
                  borderColor: isDark ? 'rgba(255,255,255,0.05)' : 'rgba(15, 23, 42, 0.06)',
                }}
              >
                {/* 头部：排名徽章 + 模型名 + 消耗与成本 (1:1 对齐 CMP) */}
                <div className="flex items-center justify-between gap-3 flex-wrap">
                  <div className="flex items-center gap-2 min-w-0" style={{ gap: ModelListTokens.headerGap }}>
                    <span
                      className="shrink-0 flex items-center justify-center rounded-full font-mono font-bold transition-transform duration-200 group-hover:scale-110"
                      style={{
                        width: ModelListTokens.rankBadgeSize,
                        height: ModelListTokens.rankBadgeSize,
                        fontSize: TypographyTokens.rankNumber,
                        background:
                          idx < 3
                            ? 'var(--studio-badge-active-bg)'
                            : 'var(--md-sys-color-surface-variant)',
                        color:
                          idx < 3
                            ? 'var(--studio-badge-active-fg)'
                            : 'var(--studio-text-secondary)',
                      }}
                    >
                      {idx + 1}
                    </span>
                    <span className="text-sm font-bold text-[var(--studio-text-primary)] truncate transition-colors group-hover:text-[var(--studio-text-accent)]" title={b.id}>
                      {b.display_name || b.id}
                    </span>
                    {overrideBadgeLabel && (
                      <span
                        className="shrink-0 px-1.5 py-0.5 rounded-md text-[10px] font-semibold"
                        style={{
                          background: 'color-mix(in srgb, var(--md-sys-color-primary, #0284c7) 10%, transparent)',
                          color: 'var(--studio-text-accent, #0369a1)',
                        }}
                      >
                        {overrideBadgeLabel}
                      </span>
                    )}
                  </div>

                  {/* 右侧：Tokens 总量 + 预估费用 + 人民币折算 + 计费配置入口 */}
                  <div className="flex items-center gap-2.5 flex-wrap">
                    <span className="text-sm font-medium text-[var(--studio-text-muted)]">
                      {formatTokens(b.total_tokens ?? 0, isEnglish)} Tokens
                    </span>
                    {isUnpriced && onConfigurePricing ? (
                      <StudioTooltip text={s.usagePricingEditTooltip}>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            onConfigurePricing(b);
                          }}
                          className="inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 text-xs font-semibold transition-all hover:brightness-95 cursor-pointer"
                          style={{
                            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284c7) 35%, transparent)',
                            background: 'color-mix(in srgb, var(--md-sys-color-primary, #0284c7) 10%, transparent)',
                            color: 'var(--studio-text-accent, #0369a1)',
                          }}
                        >
                          <span>{s.usageCostUnavailable}</span>
                          <span className="opacity-60">·</span>
                          <span>{s.usagePricingConfigureBtn}</span>
                        </button>
                      </StudioTooltip>
                    ) : (
                      <div className="flex items-center gap-1.5">
                        <div className="flex items-baseline gap-1">
                          <span
                            className="text-sm font-bold font-mono"
                            style={{
                              color:
                                !isUnpriced && b.pricing_matched && (b.cost_usd ?? 0) > 0
                                  ? 'var(--studio-text-accent, #075985)'
                                  : 'var(--studio-text-secondary)',
                            }}
                            title={b.pricing_matched_key || costText}
                          >
                            {costText}
                          </span>
                          {!isEnglish && !isUnpriced && b.pricing_matched && (b.cost_usd ?? 0) > 0 && (
                            <span className="text-[11px] font-semibold text-[var(--studio-text-muted)] font-mono">
                              ≈ ¥{formatCnyAmount((b.cost_usd ?? 0) * cnyRate)}
                            </span>
                          )}
                        </div>
                        {onConfigurePricing && (
                          <StudioTooltip text={s.usagePricingEditTooltip}>
                            <button
                              type="button"
                              aria-label={s.usagePricingEditTooltip}
                              onClick={(e) => {
                                e.stopPropagation();
                                onConfigurePricing(b);
                              }}
                              className="opacity-0 group-hover:opacity-100 focus:opacity-100 p-1 rounded-md text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-all cursor-pointer"
                            >
                              <SlidersHorizontal size={12} />
                            </button>
                          </StudioTooltip>
                        )}
                      </div>
                    )}
                  </div>
                </div>

                {/* 占比多维色彩切片进度条 (TokenCompositionSegment 1:1 对齐 CMP) */}
                <div
                  className="flex w-full overflow-hidden rounded-full h-2 group-hover:h-2.5 transition-all duration-200"
                  style={{
                    background: isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.06)',
                  }}
                >
                  {modelTokens > 0 ? (
                    <>
                      {inputTokens > 0 && (
                        <div
                          title={`${s.usageTokenPromptInput}: ${formatTokens(inputTokens, isEnglish)} (${Math.round((inputTokens / modelTokens) * 100)}%) · ${s.usagePromptIncludesCacheWrite}`}
                          style={{
                            width: `${(inputTokens / modelTokens) * 100}%`,
                            backgroundColor: colors.input,
                          }}
                          className="h-full transition-[width] duration-500 ease-out hover:opacity-90 border-r-2 border-white dark:border-slate-900 last:border-r-0"
                        />
                      )}
                      {cacheReadTokens > 0 && (
                        <div
                          title={`${s.usageTokenCacheRead}: ${formatTokens(cacheReadTokens, isEnglish)} (${Math.round((cacheReadTokens / modelTokens) * 100)}%)`}
                          style={{
                            width: `${(cacheReadTokens / modelTokens) * 100}%`,
                            backgroundColor: colors.cacheRead,
                          }}
                          className="h-full transition-[width] duration-500 ease-out hover:opacity-90 border-r-2 border-white dark:border-slate-900 last:border-r-0"
                        />
                      )}
                      {outputTokens > 0 && (
                        <div
                          title={`${s.usageTokenModelOutput}: ${formatTokens(outputTokens, isEnglish)} (${Math.round((outputTokens / modelTokens) * 100)}%)`}
                          style={{
                            width: `${(outputTokens / modelTokens) * 100}%`,
                            backgroundColor: colors.output,
                            minWidth: 4,
                          }}
                          className="h-full transition-[width] duration-500 ease-out hover:opacity-90 shrink-0 border-r-2 border-white dark:border-slate-900 last:border-r-0"
                        />
                      )}
                      {reasoningTokens > 0 && (
                        <div
                          title={`${s.usageTokenThinking}: ${formatTokens(reasoningTokens, isEnglish)} (${Math.round((reasoningTokens / modelTokens) * 100)}%)`}
                          style={{
                            width: `${(reasoningTokens / modelTokens) * 100}%`,
                            backgroundColor: colors.reasoning,
                            minWidth: 4,
                          }}
                          className="h-full transition-[width] duration-500 ease-out hover:opacity-90 shrink-0 border-r-2 border-white dark:border-slate-900 last:border-r-0"
                        />
                      )}
                      {unattributedTokens > 0 && (
                        <div
                          title={`${s.usageTokenUnattributed}: ${formatCount(unattributedTokens)} (${Math.round((unattributedTokens / modelTokens) * 100)}%)`}
                          style={{ width: `${(unattributedTokens / modelTokens) * 100}%`, backgroundColor: colors.unattributed }}
                          className="h-full transition-[width] duration-500 ease-out hover:opacity-90 border-r-2 border-white dark:border-slate-900 last:border-r-0"
                        />
                      )}
                    </>
                  ) : null}
                </div>

                {/* 底部：结构化 Token 分项构成指标 (仅展示 > 0 的维度，对齐 CMP) */}
                <div className="flex items-center flex-wrap gap-x-4 gap-y-1.5 text-[11px] pt-0.5">
                  {inputTokens > 0 && (
                    <span className="flex items-center gap-1.5" title={s.usagePromptIncludesCacheWrite}>
                      <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.input }} />
                      <span className="text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                        {s.usageTokenPromptInput}:
                      </span>
                      <span className="font-semibold text-[var(--studio-text-primary)] font-mono">
                        {formatTokens(inputTokens, isEnglish)}
                      </span>
                    </span>
                  )}
                  {cacheReadTokens > 0 && (
                    <span className="flex items-center gap-1.5">
                      <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.cacheRead }} />
                      <span className="text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                        {s.usageTokenCacheRead}:
                      </span>
                      <span className="font-semibold text-[var(--studio-text-primary)] font-mono">
                        {formatTokens(cacheReadTokens, isEnglish)}
                      </span>
                    </span>
                  )}
                  {outputTokens > 0 && (
                    <span className="flex items-center gap-1.5">
                      <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.output }} />
                      <span className="text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                        {s.usageTokenModelOutput}:
                      </span>
                      <span className="font-semibold text-[var(--studio-text-primary)] font-mono">
                        {formatTokens(outputTokens, isEnglish)}
                      </span>
                    </span>
                  )}
                  {reasoningTokens > 0 && (
                    <span className="flex items-center gap-1.5">
                      <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.reasoning }} />
                      <span className="text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                        {s.usageTokenThinking}:
                      </span>
                      <span className="font-semibold text-[var(--studio-text-primary)] font-mono">
                        {formatTokens(reasoningTokens, isEnglish)}
                      </span>
                    </span>
                  )}
                  {unattributedTokens > 0 && (
                    <span className="flex items-center gap-1.5" title={s.usageUnattributedHint}>
                      <span className="w-2.5 h-2.5 rounded-full shrink-0 ring-1 ring-black/5 dark:ring-white/10" style={{ background: colors.unattributed }} />
                      <span className="text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                        {s.usageTokenUnattributed}:
                      </span>
                      <span className="font-semibold text-[var(--studio-text-primary)] font-mono">
                        {formatTokens(unattributedTokens, isEnglish)}
                      </span>
                    </span>
                  )}
                </div>
              </div>
            );
          })}
          {hasMore && (
            <div className="pt-1 flex justify-center">
              <button
                type="button"
                onClick={() => setShowAll((prev) => !prev)}
                className="inline-flex items-center gap-1 rounded-lg px-3 py-1 text-xs font-semibold text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] transition-colors cursor-pointer"
              >
                {showAll ? (
                  <>
                    <ChevronUp size={13} />
                    <span>{s.usagePricingCollapseModels}</span>
                  </>
                ) : (
                  <>
                    <ChevronDown size={13} />
                    <span>{t('usagePricingShowAllModels', { count: validBuckets.length })}</span>
                  </>
                )}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};

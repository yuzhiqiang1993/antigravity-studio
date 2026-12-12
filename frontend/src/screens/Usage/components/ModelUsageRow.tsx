import { readableModelName } from '../../../domain/model/modelDisplayName';
import { SlidersHorizontal } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import {
  formatTokens,
  formatCount,
  formatCnyAmount,
  usageCostLabel,
  modelCostCoverage,
} from '../../../domain/usage/usageNumberFormatter';
import type { ModelPricingOverride, UsageModelBucket } from '../../../types/ipc';
import {
  usageTokenColors,
  ModelListTokens,
  TypographyTokens,
} from '../../../domain/usage/usageTokens';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';

interface ModelCostProps {
  b: UsageModelBucket;
  isEnglish: boolean;
  onConfigurePricing: ((bucket: UsageModelBucket) => void) | undefined;
  cnyRate: number;
}

function ModelCost({ b, isEnglish, onConfigurePricing, cnyRate }: ModelCostProps) {
  const { s } = useTranslation();
  const { pricingMatched, incomplete } = modelCostCoverage(b);
  const isUnpriced = !pricingMatched;
  const costText = isUnpriced
    ? s.usageCostUnavailable
    : usageCostLabel(b.cost_usd ?? 0, pricingMatched, incomplete, s);

  return (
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
                  pricingMatched && (b.cost_usd ?? 0) > 0
                    ? 'var(--studio-text-accent, #075985)'
                    : 'var(--studio-text-secondary)',
              }}
              title={b.pricing_matched_key || costText}
            >
              {costText}
            </span>
            {!isEnglish && pricingMatched && (b.cost_usd ?? 0) > 0 && (
              <span className="text-[11px] font-semibold text-[var(--studio-text-muted)] font-mono">
                {incomplete ? '≥' : '≈'} ¥{formatCnyAmount((b.cost_usd ?? 0) * cnyRate)}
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
  );
}

interface ModelTokenSegmentsProps extends ModelTokenLegendProps {
  modelTokens: number;
  isDark: boolean;
}

function ModelTokenSegments({
  isDark,
  modelTokens,
  inputTokens,
  isEnglish,
  colors,
  cacheReadTokens,
  outputTokens,
  reasoningTokens,
  unattributedTokens,
}: ModelTokenSegmentsProps) {
  const { s } = useTranslation();

  return (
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
              className="h-full transition-[width] duration-500 ease-out hover:opacity-90 border-r-2 border-[var(--md-sys-color-surface-container-low)] last:border-r-0"
            />
          )}
          {cacheReadTokens > 0 && (
            <div
              title={`${s.usageTokenCacheRead}: ${formatTokens(cacheReadTokens, isEnglish)} (${Math.round((cacheReadTokens / modelTokens) * 100)}%)`}
              style={{
                width: `${(cacheReadTokens / modelTokens) * 100}%`,
                backgroundColor: colors.cacheRead,
              }}
              className="h-full transition-[width] duration-500 ease-out hover:opacity-90 border-r-2 border-[var(--md-sys-color-surface-container-low)] last:border-r-0"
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
              className="h-full transition-[width] duration-500 ease-out hover:opacity-90 shrink-0 border-r-2 border-[var(--md-sys-color-surface-container-low)] last:border-r-0"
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
              className="h-full transition-[width] duration-500 ease-out hover:opacity-90 shrink-0 border-r-2 border-[var(--md-sys-color-surface-container-low)] last:border-r-0"
            />
          )}
          {unattributedTokens > 0 && (
            <div
              title={`${s.usageTokenUnattributed}: ${formatCount(unattributedTokens)} (${Math.round((unattributedTokens / modelTokens) * 100)}%)`}
              style={{ width: `${(unattributedTokens / modelTokens) * 100}%`, backgroundColor: colors.unattributed }}
              className="h-full transition-[width] duration-500 ease-out hover:opacity-90 border-r-2 border-[var(--md-sys-color-surface-container-low)] last:border-r-0"
            />
          )}
        </>
      ) : null}
    </div>
  );
}

interface ModelTokenLegendProps {
  inputTokens: number;
  colors: ReturnType<typeof usageTokenColors>;
  isEnglish: boolean;
  cacheReadTokens: number;
  outputTokens: number;
  reasoningTokens: number;
  unattributedTokens: number;
}

function ModelTokenLegend({
  inputTokens,
  colors,
  isEnglish,
  cacheReadTokens,
  outputTokens,
  reasoningTokens,
  unattributedTokens,
}: ModelTokenLegendProps) {
  const { s } = useTranslation();

  return (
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
  );
}

interface ModelUsageRowProps {
  b: UsageModelBucket;
  pricingOverrides: Record<string, ModelPricingOverride> | undefined;
  idx: number;
  onConfigurePricing: ((bucket: UsageModelBucket) => void) | undefined;
  isDark: boolean;
  isEnglish: boolean;
  cnyRate: number;
  colors: ReturnType<typeof usageTokenColors>;
}

export function ModelUsageRow({
  b,
  pricingOverrides,
  idx,
  onConfigurePricing,
  isDark,
  isEnglish,
  cnyRate,
  colors,
}: ModelUsageRowProps) {
  const { s } = useTranslation();
  const modelName = readableModelName(b.id, b.display_name, null) || '—';
  const lookupOverride = (key?: string) =>
    key ? pricingOverrides?.[key] ?? pricingOverrides?.[key.toLowerCase()] : undefined;
  const activeOverride =
    lookupOverride(b.pricing_override_key) ??
    lookupOverride(b.pricing_response_key) ??
    lookupOverride(b.pricing_target_key);
  const overrideBadgeLabel = activeOverride
    ? activeOverride.mode === 'free'
      ? s.usagePricingBadgeFree
      : activeOverride.mode === 'custom'
        ? s.usagePricingBadgeCustom
        : s.usagePricingBadgeAlias
    : null;

  const composition = {
    inputTokens: (b.input ?? 0) + (b.cache_write ?? 0),
    cacheReadTokens: b.cache_read ?? 0,
    outputTokens: b.output ?? 0,
    reasoningTokens: b.reasoning ?? 0,
    unattributedTokens: b.unattributed ?? 0,
    colors,
    isEnglish,
  };

  return (
    <div
      onClick={onConfigurePricing ? () => onConfigurePricing(b) : undefined}
      className={`group rounded-xl border p-3.5 space-y-3 transition-all duration-200 hover:border-[var(--md-sys-color-primary)]/40 hover:shadow-xs hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] ${
        onConfigurePricing ? 'cursor-pointer' : ''
      }`}
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 76%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 90%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
      }}
    >
      {/* 头部：排名徽章 + 模型名 + 消耗与成本 */}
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
          <span className="text-sm font-bold text-[var(--studio-text-primary)] truncate transition-colors group-hover:text-[var(--studio-text-accent)]" title={modelName}>
            {modelName}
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
        <ModelCost
          b={b}
          isEnglish={isEnglish}
          onConfigurePricing={onConfigurePricing}
          cnyRate={cnyRate}
        />
      </div>

      {/* 占比多维色彩切片进度条 */}
      <ModelTokenSegments {...composition} isDark={isDark} modelTokens={b.total_tokens ?? 0} />

      {/* 底部：结构化 Token 分项构成指标（仅展示 > 0 的维度） */}
      <ModelTokenLegend {...composition} />
    </div>
  );
}

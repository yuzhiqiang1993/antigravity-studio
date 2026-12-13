import React, { useState } from 'react';
import { ChevronDown, ChevronUp } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { ModelPricingOverride, UsageModelBucket } from '../../../types/ipc';
import { usageTokenColors, TypographyTokens, CardPadding } from '../../../domain/usage/usageTokens';
import { DEFAULT_CNY_RATE } from '../../../domain/usage/usageNumberFormatter';
import { ModelUsageRow } from './ModelUsageRow';

/**
 * 热门模型消耗排行榜。
 *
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
  cnyRate = DEFAULT_CNY_RATE,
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
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface) 95%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant)',
        backdropFilter: 'blur(8px)',
      }}
    >
      <div className="flex items-center justify-between mb-4">
        <h4 style={{ fontSize: TypographyTokens.cardTitle }} className="font-semibold text-[var(--studio-text-primary)] dark:text-[var(--studio-text-primary)]">
          {t('usageTopModelsTitle')}
        </h4>
        <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)]">
          {t('usageModelCount', { count: validBuckets.length })}
        </span>
      </div>

      {rows.length === 0 ? (
        <div className="py-10 text-center text-xs text-[var(--studio-text-muted)]">
          {t('usageTopModelsEmpty')}
        </div>
      ) : (
        <div className="space-y-2.5">
          {rows.map((bucket, index) => (
            <ModelUsageRow
              key={bucket.id || index}
              b={bucket}
              idx={index}
              pricingOverrides={pricingOverrides}
              onConfigurePricing={onConfigurePricing}
              isDark={isDark}
              isEnglish={isEnglish}
              cnyRate={cnyRate}
              colors={colors}
            />
          ))}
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

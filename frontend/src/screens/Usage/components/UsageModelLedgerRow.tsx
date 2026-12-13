import React, { useMemo } from 'react';
import { ChevronRight, Filter, RotateCcw, SlidersHorizontal } from 'lucide-react';
import type { ModelPricingOverride, UsageModelBucket } from '../../../types/ipc';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import {
  formatCount,
  formatPercent,
  formatTokens,
  modelCostCoverage,
} from '../../../domain/usage/usageNumberFormatter';
import {
  computeModelCacheInputShare,
  formatCurrencyAmount,
  hasVisibleCurrencyAmount,
  modelSortMetricValue,
  type UsageCurrency,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { UsageTokenBreakdownStrip } from './UsageTokenBreakdownStrip';
import { useTranslation } from '../../../i18n';

// 精确适配最小视口 1360×760（左栏约 610px 内宽）：调用与 Token 留足安全间隔，零图标裁切
export const MODEL_LEDGER_GRID_COLS =
  'grid-cols-[36px_minmax(136px,1.8fr)_minmax(48px,0.68fr)_46px_84px_68px_68px_24px]';

/**
 * 仅保留「免费」「自定义单价」特殊标识，按用户要求彻底移除「关联计费」标识。
 */
function resolveOverrideBadge(
  bucket: UsageModelBucket,
  pricingOverrides: Record<string, ModelPricingOverride> | undefined,
  s: ReturnType<typeof useTranslation>['s'],
): string | null {
  const lookup = (key?: string) =>
    key ? pricingOverrides?.[key] ?? pricingOverrides?.[key.toLowerCase()] : undefined;
  const active =
    lookup(bucket.pricing_override_key) ??
    lookup(bucket.pricing_response_key) ??
    lookup(bucket.pricing_target_key);
  if (!active || active.mode === 'alias') return null;
  if (active.mode === 'free') return s.usagePricingBadgeFree;
  if (active.mode === 'custom') return s.usagePricingBadgeCustom;
  return null;
}

function ModelDetailActions({
  bucket,
  isOnlySelected,
  onFilterSingleModel,
  onResetModelFilter,
  onConfigurePricing,
}: {
  bucket: UsageModelBucket;
  isOnlySelected: boolean;
  onFilterSingleModel: (modelId: string) => void;
  onResetModelFilter: () => void;
  onConfigurePricing: (bucket: UsageModelBucket) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex items-center gap-1.5 shrink-0">
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          if (isOnlySelected) onResetModelFilter();
          else onFilterSingleModel(bucket.id);
        }}
        className="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition-all active:scale-[0.97] cursor-pointer"
        style={
          isOnlySelected
            ? {
                backgroundColor: 'var(--studio-badge-active-bg)',
                borderColor: 'var(--studio-badge-active-border)',
                color: 'var(--studio-badge-active-fg)',
              }
            : {
                backgroundColor: 'var(--md-sys-color-surface-container-lowest)',
                borderColor: 'var(--md-sys-color-outline-variant)',
                color: 'var(--studio-text-secondary)',
              }
        }
      >
        {isOnlySelected ? <RotateCcw size={11} /> : <Filter size={11} />}
        <span>{isOnlySelected ? s.usageWbClearThisModel : s.usageWbFilterThisModel}</span>
      </button>

      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onConfigurePricing(bucket);
        }}
        className="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition-all active:scale-[0.97] cursor-pointer"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 32%, transparent)',
          color: 'var(--studio-text-accent)',
        }}
      >
        <SlidersHorizontal size={11} />
        <span>{s.usagePricingConfigureBtn}</span>
      </button>
    </div>
  );
}

function ModelExpandedDetail({
  bucket,
  isDark,
  isEnglish,
  isOnlySelected,
  onFilterSingleModel,
  onResetModelFilter,
  onConfigurePricing,
}: {
  bucket: UsageModelBucket;
  isDark: boolean;
  isEnglish: boolean;
  isOnlySelected: boolean;
  onFilterSingleModel: (modelId: string) => void;
  onResetModelFilter: () => void;
  onConfigurePricing: (bucket: UsageModelBucket) => void;
}) {
  const { s, t } = useTranslation();
  const cacheInputShare = useMemo(() => computeModelCacheInputShare(bucket), [bucket]);
  const fullName = readableModelName(bucket.id, bucket.display_name, null) || bucket.id;
  // 仅当名称较长可能被父行截断时才在抽屉里补显全名，避免短名与父行紧贴重复
  const showFullName = fullName.length > 18;

  return (
    <div
      className="mx-3 mb-2.5 mt-0.5 rounded-xl border px-3.5 py-2.5 space-y-2"
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 88%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, var(--md-sys-color-surface-container-lowest))',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <div className="flex items-center justify-between gap-3 flex-wrap">
        <div className="min-w-0 flex-1">
          {showFullName && (
            <div className="text-xs font-semibold text-[var(--studio-text-primary)] break-all leading-snug mb-0.5">
              {fullName}
            </div>
          )}
          {cacheInputShare ? (
            <StudioTooltip text={s.usageWbModelCacheInputHint}>
              <span
                tabIndex={0}
                className="inline-block text-[11px] font-mono tabular-nums text-[var(--studio-text-success)] underline decoration-dotted underline-offset-2"
              >
                <StudioAnimatedCounter
                  value={cacheInputShare.ratio * 100}
                  round={false}
                  format={(v) => t('usageWbModelCacheInputShare', { pct: formatPercent(v) })}
                />
              </span>
            </StudioTooltip>
          ) : (
            <span className="text-[11px] text-[var(--studio-text-muted)]">
              <StudioAnimatedCounter
                value={bucket.total_tokens ?? 0}
                format={(v) => `${formatTokens(v, isEnglish)} Tokens`}
              />
            </span>
          )}
        </div>

        <ModelDetailActions
          bucket={bucket}
          isOnlySelected={isOnlySelected}
          onFilterSingleModel={onFilterSingleModel}
          onResetModelFilter={onResetModelFilter}
          onConfigurePricing={onConfigurePricing}
        />
      </div>

      <UsageTokenBreakdownStrip bucket={bucket} isDark={isDark} isEnglish={isEnglish} />
    </div>
  );
}

function ModelCostAndSavingsCells({
  bucket,
  currency,
  cnyRate,
  onConfigurePricing,
}: {
  bucket: UsageModelBucket;
  currency: UsageCurrency;
  cnyRate: number;
  onConfigurePricing: (bucket: UsageModelBucket) => void;
}) {
  const { s } = useTranslation();
  const { pricingMatched, incomplete } = modelCostCoverage(bucket);
  const costUsd = Math.max(0, bucket.cost_usd ?? 0);
  const savingsUsd = Math.max(0, bucket.savings_usd ?? 0);
  const displayCost = currency === 'cny' ? costUsd * cnyRate : costUsd;
  const displaySavings = currency === 'cny' ? savingsUsd * cnyRate : savingsUsd;
  const showSavings = pricingMatched && hasVisibleCurrencyAmount(displaySavings, currency);
  const costPrefix = incomplete ? '≈' : '';

  return (
    <>
      <div className="text-right">
        {!pricingMatched ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onConfigurePricing(bucket);
            }}
            className="inline-flex items-center rounded-md border px-1.5 py-0.5 text-[11px] font-semibold transition-all hover:brightness-95 active:scale-[0.97] cursor-pointer"
            style={{
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)',
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
              color: 'var(--studio-text-accent)',
            }}
          >
            {s.usageCostUnavailable}
          </button>
        ) : (
          <span
            className="font-mono font-semibold tabular-nums whitespace-nowrap"
            style={{ color: costUsd > 0 ? 'var(--studio-text-primary)' : 'var(--studio-text-secondary)' }}
            title={bucket.pricing_matched_key || undefined}
          >
            <StudioAnimatedCounter
              value={displayCost}
              round={false}
              format={(v) => `${costPrefix}${formatCurrencyAmount(v, currency)}`}
            />
          </span>
        )}
      </div>

      <span
        className="text-right font-mono tabular-nums whitespace-nowrap"
        style={{
          color: showSavings ? 'var(--studio-text-success)' : 'var(--studio-text-muted)',
          fontWeight: showSavings ? 600 : 400,
        }}
      >
        {showSavings ? (
          <StudioAnimatedCounter
            value={displaySavings}
            round={false}
            format={(v) => `-${formatCurrencyAmount(v, currency)}`}
          />
        ) : (
          '—'
        )}
      </span>

      <div className="flex justify-end">
        <StudioTooltip text={s.usagePricingEditTooltip}>
          <button
            type="button"
            aria-label={s.usagePricingEditTooltip}
            onClick={(e) => {
              e.stopPropagation();
              onConfigurePricing(bucket);
            }}
            className="p-1 rounded-md text-[var(--studio-text-muted)] opacity-60 group-hover:opacity-100 focus-visible:opacity-100 hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-all cursor-pointer"
          >
            <SlidersHorizontal size={12} />
          </button>
        </StudioTooltip>
      </div>
    </>
  );
}

function ModelIdentityAndBarCells({
  index,
  name,
  overrideBadge,
  sharePct,
  isExpanded,
}: {
  index: number;
  name: string;
  overrideBadge: string | null;
  sharePct: number;
  isExpanded: boolean;
}) {
  return (
    <>
      <span className="inline-flex items-center gap-0.5 font-mono text-[11px] font-bold tabular-nums">
        <ChevronRight
          size={12}
          className="shrink-0 text-[var(--studio-text-muted)] transition-transform duration-200 group-hover:text-[var(--studio-text-accent)]"
          style={{ transform: isExpanded ? 'rotate(90deg)' : 'rotate(0deg)' }}
        />
        <span style={{ color: index < 3 ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)' }}>
          {index + 1}
        </span>
      </span>

      <div className="min-w-0 flex items-center gap-1.5">
        <span
          className="truncate font-semibold text-[var(--studio-text-primary)] group-hover:text-[var(--studio-text-accent)] transition-colors"
          title={name}
        >
          {name}
        </span>
        {overrideBadge && (
          <span
            className="shrink-0 rounded px-1.5 py-px text-[11px] font-semibold"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 11%, transparent)',
              color: 'var(--studio-text-accent)',
            }}
          >
            {overrideBadge}
          </span>
        )}
      </div>

      <div
        className="h-2 w-full rounded-full overflow-hidden"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)' }}
      >
        {sharePct > 0 && (
          <div
            className="h-full rounded-full transition-[width] duration-300 ease-out"
            style={{
              width: `${sharePct}%`,
              minWidth: 6,
              backgroundColor:
                index === 0
                  ? 'var(--md-sys-color-primary)'
                  : 'color-mix(in srgb, var(--md-sys-color-primary) 62%, transparent)',
            }}
          />
        )}
      </div>
    </>
  );
}

export interface UsageModelLedgerRowProps {
  bucket: UsageModelBucket;
  index: number;
  maxMetric: number;
  sortBy: UsageModelSortKey;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
  isExpanded: boolean;
  isFilteredOut: boolean;
  isOnlySelected: boolean;
  pricingOverrides?: Record<string, ModelPricingOverride>;
  onToggleExpand: () => void;
  onConfigurePricing: (bucket: UsageModelBucket) => void;
  onFilterSingleModel: (modelId: string) => void;
  onResetModelFilter: () => void;
}

export const UsageModelLedgerRow: React.FC<UsageModelLedgerRowProps> = ({
  bucket,
  index,
  maxMetric,
  sortBy,
  currency,
  cnyRate,
  isDark,
  isEnglish,
  isExpanded,
  isFilteredOut,
  isOnlySelected,
  pricingOverrides,
  onToggleExpand,
  onConfigurePricing,
  onFilterSingleModel,
  onResetModelFilter,
}) => {
  const { s } = useTranslation();
  const name = readableModelName(bucket.id, bucket.display_name, null) || '—';
  const overrideBadge = resolveOverrideBadge(bucket, pricingOverrides, s);
  const metricVal = modelSortMetricValue(bucket, sortBy);
  const sharePct = maxMetric > 0 && metricVal > 0 ? Math.max(8, Math.min(100, (metricVal / maxMetric) * 100)) : 0;

  return (
    <div
      className="transition-colors"
      style={{
        opacity: isFilteredOut ? 0.52 : 1,
        backgroundColor: isExpanded
          ? isDark
            ? 'color-mix(in srgb, var(--md-sys-color-primary) 9%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-primary) 4.5%, transparent)'
          : 'transparent',
      }}
    >
      <div
        role="button"
        tabIndex={0}
        aria-expanded={isExpanded}
        onClick={onToggleExpand}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onToggleExpand();
          }
        }}
        className={`group grid ${MODEL_LEDGER_GRID_COLS} items-center gap-2 px-3.5 py-2.5 text-xs transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3.5%,transparent)] cursor-pointer outline-none focus-visible:ring-1 focus-visible:ring-[var(--md-sys-color-primary)]`}
      >
        <ModelIdentityAndBarCells
          index={index}
          name={name}
          overrideBadge={overrideBadge}
          sharePct={sharePct}
          isExpanded={isExpanded}
        />

        <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)]">
          <StudioAnimatedCounter value={bucket.calls ?? 0} format={formatCount} />
        </span>

        <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)] whitespace-nowrap">
          <StudioAnimatedCounter
            value={bucket.total_tokens ?? 0}
            format={(v) => formatTokens(v, isEnglish)}
          />
        </span>

        <ModelCostAndSavingsCells
          bucket={bucket}
          currency={currency}
          cnyRate={cnyRate}
          onConfigurePricing={onConfigurePricing}
        />
      </div>

      <div
        className="grid transition-[grid-template-rows,opacity] duration-200 ease-out"
        style={{ gridTemplateRows: isExpanded ? '1fr' : '0fr', opacity: isExpanded ? 1 : 0 }}
      >
        <div className="overflow-hidden">
          {isExpanded && (
            <ModelExpandedDetail
              bucket={bucket}
              isDark={isDark}
              isEnglish={isEnglish}
              isOnlySelected={isOnlySelected}
              onFilterSingleModel={onFilterSingleModel}
              onResetModelFilter={onResetModelFilter}
              onConfigurePricing={onConfigurePricing}
            />
          )}
        </div>
      </div>
    </div>
  );
};

import React from 'react';
import { SlidersHorizontal } from 'lucide-react';
import type { UsageStats } from '../../../types/ipc';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import {
  DEFAULT_CNY_RATE,
  formatPercent,
  usageCostCoverage,
} from '../../../domain/usage/usageNumberFormatter';
import {
  computeSavingsShare,
  formatAvgCurrencyAmount,
  formatCurrencyAmount,
  type UsageCurrency,
} from '../../../domain/usage/usageWorkbench';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';

interface UsageCostSpotlightCardProps {
  stats: UsageStats;
  currency: UsageCurrency;
  onCurrencyChange: (currency: UsageCurrency) => void;
  isDark: boolean;
  onQuickConfigureUnpriced?: () => void;
}

function SpotlightCurrencySwitch({
  currency,
  isDark,
  onChange,
}: {
  currency: UsageCurrency;
  isDark: boolean;
  onChange: (next: UsageCurrency) => void;
}) {
  const { s } = useTranslation();

  return (
    <StudioTooltip text={s.usageWbCurrencyToggleTooltip}>
      <div
        role="radiogroup"
        aria-label={s.usageWbCurrencyToggleTooltip}
        className="relative inline-grid grid-cols-2 items-center rounded-full p-[2px] border shrink-0"
        style={{
          backgroundColor: isDark ? 'rgba(2, 6, 23, 0.32)' : 'rgba(2, 6, 23, 0.22)',
          borderColor: 'rgba(255, 255, 255, 0.16)',
          boxShadow: 'inset 0 1px 2px rgba(2, 6, 23, 0.2)',
          backdropFilter: 'blur(8px)',
        }}
      >
        <span
          aria-hidden="true"
          className="pointer-events-none absolute top-[2px] bottom-[2px] left-[2px] w-[calc(50%-2px)] rounded-full border transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none"
          style={{
            transform: currency === 'usd' ? 'translateX(100%)' : 'translateX(0%)',
            background:
              'linear-gradient(180deg, rgba(255, 255, 255, 0.28) 0%, rgba(255, 255, 255, 0.18) 100%)',
            borderColor: 'rgba(255, 255, 255, 0.28)',
            boxShadow:
              '0 1px 2px rgba(2, 6, 23, 0.18), inset 0 0.5px 0 rgba(255, 255, 255, 0.28)',
          }}
        />
        {(['cny', 'usd'] as const).map((code) => {
          const isSelected = currency === code;
          return (
            <button
              key={code}
              type="button"
              role="radio"
              aria-checked={isSelected}
              aria-label={code === 'cny' ? s.usageWbCurrencyCny : s.usageWbCurrencyUsd}
              onClick={() => onChange(code)}
              className={`relative z-10 flex h-5 w-7 items-center justify-center rounded-full font-mono text-[11px] leading-none transition-colors duration-150 cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-white/65 ${
                isSelected ? 'font-bold text-white' : 'font-semibold text-white/58 hover:text-white/90'
              }`}
            >
              {code === 'cny' ? '¥' : '$'}
            </button>
          );
        })}
      </div>
    </StudioTooltip>
  );
}

function buildCostTooltip(
  stats: UsageStats,
  incomplete: boolean,
  t: ReturnType<typeof useTranslation>['t'],
): string | undefined {
  const totalCalls = Math.max(0, stats.total_calls ?? 0);
  if (totalCalls <= 0 || !incomplete) return undefined;

  const missingCalls = Math.max(0, stats.unpriced_calls ?? 0);
  const pricedCalls = Math.max(0, totalCalls - missingCalls);
  if (missingCalls <= 0) return undefined;

  const unpricedModels = (stats.model_buckets ?? [])
    .filter((b) => !b.pricing_matched || b.pricing_status === 'unpriced')
    .map((b) => readableModelName(b.id, b.display_name, null))
    .filter(Boolean);
  if (unpricedModels.length > 0) {
    const preview = unpricedModels.slice(0, 3).join(', ');
    const more = unpricedModels.length > 3 ? ` +${unpricedModels.length - 3}` : '';
    return t('usageWbCostCoverageTooltipWithModels', {
      priced: pricedCalls,
      total: totalCalls,
      missing: missingCalls,
      models: `${preview}${more}`,
    });
  }
  return t('usageWbCostCoverageTooltip', {
    priced: pricedCalls,
    total: totalCalls,
    missing: missingCalls,
  });
}

function SpotlightCostHero({
  costUsd,
  totalCalls,
  currency,
  cnyRate,
  pricingMatched,
  incomplete,
  onSwitchCurrency,
}: {
  costUsd: number;
  totalCalls: number;
  currency: UsageCurrency;
  cnyRate: number;
  pricingMatched: boolean;
  incomplete: boolean;
  onSwitchCurrency: (next: UsageCurrency) => void;
}) {
  const { s } = useTranslation();
  if (!pricingMatched) {
    return (
      <div className="my-2 text-[26px] font-bold tracking-tight leading-tight text-white">
        {s.usageCostUnavailable}
      </div>
    );
  }

  const primaryPrefix = incomplete ? '≈' : '';
  const primaryAmount = currency === 'cny' ? costUsd * cnyRate : costUsd;
  const secondaryCurrency: UsageCurrency = currency === 'cny' ? 'usd' : 'cny';
  const secondaryAmount = secondaryCurrency === 'cny' ? costUsd * cnyRate : costUsd;
  const hasAvgCost = totalCalls > 0 && costUsd > 0;
  const avgAmount = hasAvgCost ? (costUsd / totalCalls) * (currency === 'cny' ? cnyRate : 1) : 0;

  return (
    <div className="my-2">
      <div className="text-[30px] font-bold font-mono tabular-nums tracking-tight leading-tight text-white">
        <StudioAnimatedCounter
          value={primaryAmount}
          round={false}
          format={(v) => `${primaryPrefix}${formatCurrencyAmount(v, currency)}`}
        />
      </div>
      <div className="mt-1 flex items-center flex-wrap gap-x-2 gap-y-0.5 text-xs text-white/85 font-mono tabular-nums">
        <button
          type="button"
          onClick={() => onSwitchCurrency(secondaryCurrency)}
          aria-label={secondaryCurrency === 'cny' ? s.usageWbCurrencyCny : s.usageWbCurrencyUsd}
          title={s.usageWbCurrencyToggleTooltip}
          className="rounded px-1 -mx-1 py-px transition-colors duration-150 hover:bg-white/14 hover:text-white active:scale-[0.98] cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-white/60"
        >
          <StudioAnimatedCounter
            value={secondaryAmount}
            round={false}
            format={(v) => `≈${formatCurrencyAmount(v, secondaryCurrency)}`}
          />
        </button>
        {hasAvgCost && (
          <>
            <span className="opacity-50">·</span>
            <span className="font-sans text-white/85">
              {s.usageWbAvgCallCost}{' '}
              <StudioAnimatedCounter
                value={avgAmount}
                round={false}
                className="font-mono font-semibold text-white"
                format={(v) => `${primaryPrefix}${formatAvgCurrencyAmount(v, currency)}`}
              />
            </span>
          </>
        )}
      </div>
    </div>
  );
}

function SpotlightProgressBar({
  hasSavings,
  savingsPct,
  coveragePct,
}: {
  hasSavings: boolean;
  savingsPct: number;
  coveragePct: number;
}) {
  return (
    <div
      className="h-2 w-full rounded-full overflow-hidden flex gap-0.5 p-[2px]"
      style={{ backgroundColor: 'rgba(255, 255, 255, 0.16)' }}
    >
      {hasSavings ? (
        <>
          <div
            className="h-full rounded-l-full transition-[width] duration-300 ease-out"
            style={{ width: `${savingsPct}%`, backgroundColor: 'rgba(255, 255, 255, 0.92)' }}
          />
          <div
            className="h-full rounded-r-full transition-[width] duration-300 ease-out"
            style={{ width: `${100 - savingsPct}%`, backgroundColor: 'rgba(255, 255, 255, 0.36)' }}
          />
        </>
      ) : (
        <div
          className="h-full rounded-full transition-[width] duration-300 ease-out"
          style={{ width: `${coveragePct}%`, backgroundColor: 'rgba(255, 255, 255, 0.88)' }}
        />
      )}
    </div>
  );
}

function SpotlightFooter({
  stats,
  currency,
  cnyRate,
  pricingMatched,
  incomplete,
}: {
  stats: UsageStats;
  currency: UsageCurrency;
  cnyRate: number;
  pricingMatched: boolean;
  incomplete: boolean;
}) {
  const { s, t } = useTranslation();
  const totalCalls = Math.max(0, stats.total_calls ?? 0);
  const pricedCalls = Math.max(0, totalCalls - (stats.unpriced_calls ?? 0));
  const coveragePct = totalCalls > 0 ? Math.round((pricedCalls / totalCalls) * 100) : 100;
  const savingsUsd = Math.max(0, stats.estimated_savings_usd ?? 0);
  const savingsAmount = currency === 'cny' ? savingsUsd * cnyRate : savingsUsd;
  const savingsShare = computeSavingsShare(stats);

  if (!pricingMatched) {
    const unpricedModelsCount = (stats.model_buckets ?? []).filter(
      (b) => (b.total_tokens ?? 0) > 0 && !b.pricing_matched,
    ).length;
    return (
      <div className="pt-2">
        <p className="text-xs leading-relaxed text-white/85">
          {t('usageWbUnpricedGuideHint', { count: Math.max(1, unpricedModelsCount) })}
        </p>
      </div>
    );
  }

  const prefix = incomplete ? '≈' : '';
  const hasSavings = savingsUsd > 0 && savingsShare !== null;
  const savingsPct = savingsShare !== null ? Math.max(6, Math.min(94, savingsShare * 100)) : 0;
  const costSharePct = savingsShare !== null ? Math.max(0.1, (1 - savingsShare) * 100) : 100;

  return (
    <div className="space-y-2 pt-1.5">
      <SpotlightProgressBar
        hasSavings={hasSavings}
        savingsPct={savingsPct}
        coveragePct={coveragePct}
      />

      <div className="flex items-center justify-between gap-2 text-[11px] leading-tight">
        <div className="min-w-0 flex items-center gap-1.5">
          <span className="text-white/80 shrink-0">{s.usageWbCacheSavedLabel}</span>
          <span className="font-mono font-bold text-white tabular-nums truncate">
            {savingsUsd > 0 ? (
              <StudioAnimatedCounter
                value={savingsAmount}
                round={false}
                format={(v) => `${prefix}${formatCurrencyAmount(v, currency)}`}
              />
            ) : (
              '—'
            )}
          </span>
          {hasSavings && (
            <span
              className="inline-flex items-center rounded-full px-1.5 py-px text-[10px] font-mono font-semibold tabular-nums text-white/95 shrink-0 border"
              style={{
                backgroundColor: 'rgba(255, 255, 255, 0.14)',
                borderColor: 'rgba(255, 255, 255, 0.22)',
              }}
            >
              <StudioAnimatedCounter
                value={savingsShare * 100}
                round={false}
                format={(v) => `${prefix}${formatPercent(v)}%`}
              />
            </span>
          )}
        </div>

        <div className="shrink-0 flex items-center gap-1.5 text-right">
          {hasSavings ? (
            <>
              <span className="text-white/80 shrink-0">{s.usageWbCostShareLabel}</span>
              <StudioAnimatedCounter
                value={costSharePct}
                round={false}
                className="font-mono font-semibold text-white/95 tabular-nums whitespace-nowrap"
                format={(v) => `${prefix}${formatPercent(v)}%`}
              />
            </>
          ) : (
            <>
              <span className="text-white/80 shrink-0">{s.usageWbPricingCoverageShort}</span>
              <span className="font-mono font-semibold text-white/95 tabular-nums whitespace-nowrap">
                {incomplete ? (
                  <StudioAnimatedCounter
                    value={coveragePct}
                    format={(v) => t('usageWbPricingPartialCoverage', { pct: v })}
                  />
                ) : (
                  s.usageWbPricingFullCoverage
                )}
              </span>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

/**
 * 方案 C 左上角主题色费用聚焦卡：
 * - 背景跟随 4 套 MD3 主题主色，内部采用高对比 on-primary 白/半透白玻璃层级；
 * - 所有金额、均费与占比数值统一接入平滑过渡动效。
 */
export const UsageCostSpotlightCard: React.FC<UsageCostSpotlightCardProps> = ({
  stats,
  currency,
  onCurrencyChange,
  isDark,
  onQuickConfigureUnpriced,
}) => {
  const { s, t } = useTranslation();
  const cnyRate = stats.cny_rate && stats.cny_rate > 0 ? stats.cny_rate : DEFAULT_CNY_RATE;
  const { pricingMatched, incomplete } = usageCostCoverage(stats);
  const costUsd = Math.max(0, stats.estimated_cost_usd ?? 0);
  const tooltipText = buildCostTooltip(stats, incomplete, t);
  const totalCalls = Math.max(0, stats.total_calls ?? 0);
  const pricedCalls = Math.max(0, totalCalls - (stats.unpriced_calls ?? 0));
  const coveragePct = totalCalls > 0 ? Math.round((pricedCalls / totalCalls) * 100) : 100;

  const surfaceBackground = isDark
    ? 'radial-gradient(circle at 90% 10%, color-mix(in srgb, var(--md-sys-color-inverse-primary) 24%, transparent), transparent 56%), linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-primary-container) 84%, #020617 16%) 0%, color-mix(in srgb, var(--md-sys-color-primary-container) 52%, var(--md-sys-color-surface-container-low) 48%) 100%)'
    : 'radial-gradient(circle at 90% 10%, color-mix(in srgb, var(--md-sys-color-inverse-primary) 28%, transparent), transparent 58%), linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-on-primary-container) 84%, var(--md-sys-color-primary) 16%) 0%, color-mix(in srgb, var(--md-sys-color-on-primary-container) 94%, #020617 6%) 100%)';

  return (
    <div
      className="relative flex flex-col justify-between rounded-2xl p-4 text-white shadow-sm overflow-hidden select-none transition-colors duration-200"
      style={{
        background: surfaceBackground,
        border: isDark
          ? '1px solid color-mix(in srgb, var(--md-sys-color-inverse-primary) 32%, transparent)'
          : '1px solid color-mix(in srgb, var(--md-sys-color-primary) 28%, transparent)',
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <StudioTooltip text={tooltipText}>
          <span
            tabIndex={tooltipText ? 0 : undefined}
            className="text-xs font-semibold tracking-wide text-white/90 inline-flex items-center gap-1.5"
          >
            <span>{s.usageWbKnownCostBadge}</span>
            {pricingMatched && incomplete && (
              <span className="font-mono text-[11px] font-medium text-white/75 tabular-nums">
                · {s.usageWbPricingCoverageShort}{' '}
                <StudioAnimatedCounter value={coveragePct} format={(v) => `${v}%`} />
              </span>
            )}
          </span>
        </StudioTooltip>

        <div className="flex items-center gap-1.5 shrink-0">
          {!pricingMatched && onQuickConfigureUnpriced && (
            <button
              type="button"
              onClick={onQuickConfigureUnpriced}
              className="inline-flex items-center gap-1 h-[26px] rounded-full px-2.5 text-[11px] font-semibold bg-white/18 hover:bg-white/28 text-white border border-white/30 transition-all active:scale-[0.97] cursor-pointer"
            >
              <SlidersHorizontal size={11} />
              <span>{s.usageWbSetupPricingAction}</span>
            </button>
          )}
          <SpotlightCurrencySwitch
            currency={currency}
            isDark={isDark}
            onChange={onCurrencyChange}
          />
        </div>
      </div>

      <SpotlightCostHero
        costUsd={costUsd}
        totalCalls={totalCalls}
        currency={currency}
        cnyRate={cnyRate}
        pricingMatched={pricingMatched}
        incomplete={incomplete}
        onSwitchCurrency={onCurrencyChange}
      />

      <SpotlightFooter
        stats={stats}
        currency={currency}
        cnyRate={cnyRate}
        pricingMatched={pricingMatched}
        incomplete={incomplete}
      />
    </div>
  );
};

import React, { useMemo } from 'react';
import { ChevronRight, Gauge } from 'lucide-react';
import type { QuotaValueEstimateReport } from '../../types/ipc';
import { useUsageStore } from '../../stores/useUsageStore';
import { useTranslation } from '../../i18n';
import { StudioTooltip } from '../ui/StudioTooltip';
import { resolveDisplayCurrency, type UsageCurrency } from '../../domain/usage/usageWorkbench';
import {
  formatQuotaValueMoney,
  isLocalWindowReady,
  normalizeTierList,
  pickDefaultQuotaTier,
  resolveReportCnyRate,
  tierKeyToBadgeMeta,
  type QuotaValueFamilyKey,
  type QuotaValueTierKey,
} from '../../domain/usage/quotaValueLogic';

export interface QuotaValueEntrySummary {
  family: QuotaValueFamilyKey;
  tierKey: QuotaValueTierKey;
  fiveHourCostText: string | null;
  weeklyCostText: string | null;
}

function resolveFamilyEntryCandidate(
  report: QuotaValueEstimateReport,
  family: QuotaValueFamilyKey,
  preferredTier: QuotaValueTierKey | undefined,
  currency: UsageCurrency,
  cnyRate: number,
): QuotaValueEntrySummary | null {
  const familyReport = (report.families ?? []).find((item) => item.family === family);
  if (!familyReport) return null;
  const tiers = normalizeTierList(familyReport);
  const defaultTierKey = pickDefaultQuotaTier(familyReport);
  const chosen =
    (preferredTier ? tiers.find((item) => item.tier_key === preferredTier && item.account_count > 0) : null) ??
    tiers.find((item) => item.tier_key === defaultTierKey) ??
    tiers[1] ??
    tiers[0];
  if (!chosen) return null;

  const fiveHourLocal = chosen.five_hour_supported ? chosen.five_hour.local : undefined;
  const weeklyLocal = chosen.weekly.local;
  const fiveHourCostText =
    isLocalWindowReady(fiveHourLocal) && fiveHourLocal != null
      ? formatQuotaValueMoney(fiveHourLocal.estimated_cost_usd, currency, cnyRate)
      : null;
  const weeklyCostText =
    isLocalWindowReady(weeklyLocal) && weeklyLocal != null
      ? formatQuotaValueMoney(weeklyLocal.estimated_cost_usd, currency, cnyRate)
      : null;

  return {
    family,
    tierKey: chosen.tier_key as QuotaValueTierKey,
    fiveHourCostText,
    weeklyCostText,
  };
}

/**
 * 为「账号额度 / 用量总览」顶栏直达入口提取紧凑实测摘要。
 * 优先匹配当前模型池；若指定允许回退且当前池尚无估算，则自动回退到另一池已有估算。
 */
export function summarizeQuotaValueEntry(params: {
  report: QuotaValueEstimateReport | null | undefined;
  family: QuotaValueFamilyKey;
  preferredTier?: QuotaValueTierKey;
  allowFamilyFallback?: boolean;
  currency: UsageCurrency;
}): QuotaValueEntrySummary {
  const { report, family, preferredTier, allowFamilyFallback = false, currency } = params;
  const fallbackTier: QuotaValueTierKey = preferredTier ?? 'PRO';
  if (!report) {
    return { family, tierKey: fallbackTier, fiveHourCostText: null, weeklyCostText: null };
  }
  const cnyRate = resolveReportCnyRate(report);
  const primary = resolveFamilyEntryCandidate(report, family, preferredTier, currency, cnyRate);
  if (primary && (primary.fiveHourCostText || primary.weeklyCostText)) {
    return primary;
  }
  if (allowFamilyFallback) {
    const otherFamily: QuotaValueFamilyKey = family === 'gemini' ? 'claude' : 'gemini';
    const secondary = resolveFamilyEntryCandidate(report, otherFamily, preferredTier, currency, cnyRate);
    if (secondary && (secondary.fiveHourCostText || secondary.weeklyCostText)) {
      return secondary;
    }
  }
  return primary ?? { family, tierKey: fallbackTier, fiveHourCostText: null, weeklyCostText: null };
}

interface QuotaValueEntryPillProps {
  family: QuotaValueFamilyKey;
  preferredTier?: QuotaValueTierKey;
  allowFamilyFallback?: boolean;
  label?: string;
  report?: QuotaValueEstimateReport | null;
  currency?: UsageCurrency;
  isDark: boolean;
  onClick: (target: { family: QuotaValueFamilyKey; tier?: QuotaValueTierKey }) => void;
}

export const QuotaValueEntryPill: React.FC<QuotaValueEntryPillProps> = ({
  family,
  preferredTier,
  allowFamilyFallback = false,
  label,
  report: reportProp,
  currency: currencyProp,
  isDark,
  onClick,
}) => {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const storeReport = useUsageStore((st) => st.quotaValueReport);
  const displayCurrencyPref = useUsageStore((st) => st.displayCurrency);
  const report = reportProp !== undefined ? reportProp : storeReport;
  const currency = currencyProp ?? resolveDisplayCurrency(displayCurrencyPref, isEnglish);

  const summary = useMemo(
    () =>
      summarizeQuotaValueEntry({
        report,
        family,
        preferredTier,
        allowFamilyFallback,
        currency,
      }),
    [report, family, preferredTier, allowFamilyFallback, currency],
  );

  const tierLabel = s[tierKeyToBadgeMeta(summary.tierKey, isDark).labelKey];
  const hasEstimate = Boolean(summary.fiveHourCostText || summary.weeklyCostText);
  const primaryValue = summary.fiveHourCostText
    ? `${s.quotaValueEntryFiveHourShort} ≈${summary.fiveHourCostText}`
    : summary.weeklyCostText
      ? `${s.quotaValueEntryWeeklyShort} ≈${summary.weeklyCostText}`
      : null;
  const secondaryValue =
    summary.fiveHourCostText && summary.weeklyCostText
      ? `${s.quotaValueEntryWeeklyShort} ≈${summary.weeklyCostText}`
      : null;

  return (
    <StudioTooltip text={s.quotaValueEntryTooltip} position="below" maxWidth={300}>
      <button
        type="button"
        data-quota-value-entry="true"
        onClick={() => onClick({ family: summary.family, tier: summary.tierKey })}
        className="group inline-flex h-9 max-w-full cursor-pointer items-center gap-2 rounded-xl border px-3 text-xs font-semibold shadow-2xs transition-[border-color,background-color,box-shadow,filter,transform] duration-150 hover:brightness-[0.97] dark:hover:brightness-110 active:scale-[0.98] motion-reduce:transition-none"
        style={{
          background: isDark
            ? 'linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-primary-container) 56%, var(--md-sys-color-surface-container)) 0%, color-mix(in srgb, var(--md-sys-color-primary-container) 26%, var(--md-sys-color-surface-container)) 100%)'
            : 'linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-primary-container) 78%, var(--md-sys-color-surface)) 0%, color-mix(in srgb, var(--md-sys-color-primary-container) 36%, var(--md-sys-color-surface-container-lowest)) 100%)',
          borderColor: isDark
            ? 'color-mix(in srgb, var(--md-sys-color-inverse-primary) 34%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-primary) 30%, transparent)',
          color: isDark ? 'var(--md-sys-color-on-primary-container)' : 'var(--studio-text-accent)',
        }}
      >
        <Gauge size={14} className="shrink-0" />
        <span className="whitespace-nowrap">{label ?? s.quotaValueEntryLabel}</span>

        <span
          aria-hidden="true"
          className="hidden h-3.5 w-px shrink-0 sm:inline-block"
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-inverse-primary) 32%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-primary) 26%, transparent)',
          }}
        />

        {hasEstimate && primaryValue ? (
          <span className="hidden items-center gap-1.5 whitespace-nowrap font-mono text-[11.5px] font-medium tabular-nums sm:inline-flex">
            <span className="font-sans font-semibold opacity-85">{tierLabel}</span>
            <span>{primaryValue}</span>
            {secondaryValue && (
              <span className="hidden items-center gap-1.5 xl:inline-flex">
                <span aria-hidden="true" className="opacity-45">·</span>
                <span>{secondaryValue}</span>
              </span>
            )}
          </span>
        ) : (
          <span className="hidden whitespace-nowrap text-[11.5px] font-medium opacity-80 sm:inline">
            {s.quotaValueEntryWindowHint}
          </span>
        )}

        <ChevronRight
          size={14}
          className="shrink-0 opacity-75 transition-transform duration-150 group-hover:translate-x-0.5 group-hover:opacity-100 motion-reduce:transition-none"
        />
      </button>
    </StudioTooltip>
  );
};

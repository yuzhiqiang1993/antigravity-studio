import React, { useMemo } from 'react';
import type {
  QuotaTierValueEstimate,
  QuotaWindowValueEstimate,
} from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { SpotlightCurrencySwitch } from './UsageCostSpotlightCard';
import { useTranslation } from '../../../i18n';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';
import { formatCurrencyAmount, type UsageCurrency } from '../../../domain/usage/usageWorkbench';
import {
  computeWeeklyToFiveHourRatio,
  formatQuotaRatioCount,
  formatQuotaValueMoney,
  isLocalWindowReady,
  summarizeTierWindowLiveActivity,
  tierKeyToBadgeMeta,
  type QuotaValueFamilyKey,
  type TierLiveActivitySummary,
  type WeeklyToFiveHourRatio,
} from '../../../domain/usage/quotaValueLogic';
import { QuotaValueWindowBreakdownCard } from './QuotaValueWindowBreakdown';

interface QuotaValueLocalHeroProps {
  family: QuotaValueFamilyKey;
  tier: QuotaTierValueEstimate;
  hasOwnedAccounts: boolean;
  currency: UsageCurrency;
  onCurrencyChange?: (currency: UsageCurrency) => void;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
}

function formatCyclesLabel(
  local: QuotaWindowValueEstimate,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
): string {
  const count = Math.max(1, local.sample_window_count ?? 0);
  if (local.includes_live_window) {
    return count <= 1
      ? s.quotaValueCycleLiveOnly
      : t('quotaValueCyclesCountWithLive', { count });
  }
  return t('quotaValueCyclesCount', { count });
}

function pendingEstimateHint(
  activity: TierLiveActivitySummary,
  { s, t }: ReturnType<typeof useTranslation>,
) {
  const { pending } = activity;
  if (!pending) return '';
  const { reason, percent, required_percent: required } = pending;
  const rounded = Number(percent.toFixed(2));
  const pct = percent > 0 && percent < 0.01 ? '<0.01'
    : percent < required && rounded >= required ? required - 0.01 : rounded;
  switch (reason) {
    case 'matched_usage':
      return t('quotaValueMatchedUsage', { pct, required });
    case 'window_usage':
      return t('quotaValueWindowUsage', { pct, required });
    case 'pricing_coverage':
      return t('quotaValuePricingProgress', { pct, required });
    case 'zero_cost':
      return s.quotaValueZeroCost;
    case 'quota_change':
      return s.quotaValueWaitingForChange;
    case 'no_matching_logs':
      return s.quotaValueNoMatchingLogs;
    default:
      return '';
  }
}

function resolvePendingMessage(
  supported: boolean,
  liveActivity: TierLiveActivitySummary | null,
  currency: UsageCurrency,
  cnyRate: number,
  isEnglish: boolean,
  translation: ReturnType<typeof useTranslation>,
): { primary: string; secondary: string } {
  const { s, t } = translation;
  const detail = supported && liveActivity ? pendingEstimateHint(liveActivity, translation) : '';
  if (supported && liveActivity && liveActivity.activeAccountCount > 0) {
    const valueText = liveActivity.totalObservedCostUsd > 0
      ? `≈ ${formatQuotaValueMoney(liveActivity.totalObservedCostUsd, currency, cnyRate)}`
      : `${formatTokens(liveActivity.totalObservedTokens, isEnglish)} tok`;
    const count = liveActivity.activeAccountCount;
    const recorded = count > 1
      ? t('quotaValueLocalRecordedMulti', { count, value: valueText })
      : t('quotaValueLocalRecordedSingle', { value: valueText });
    if (!detail) return { primary: t('quotaValueLocalPendingFallback', { recorded }), secondary: '' };
    return {
      primary: recorded,
      secondary: count > 1 ? t('quotaValueOneAccountProgress', { detail }) : detail,
    };
  }
  if (detail) return { primary: detail, secondary: '' };
  return {
    primary: supported ? s.quotaValueLocalEmptyHint : s.quotaValueWeeklyOnlyDesc,
    secondary: '',
  };
}

function SpotlightRatioBadge({ ratio }: { ratio: WeeklyToFiveHourRatio }) {
  const { s, t } = useTranslation();
  const tooltip = ratio.tokenRatioLabel
    ? t('quotaValueWeeklyFiveHourRatioTooltipWithTokens', {
        cost: ratio.costRatioLabel,
        tokens: ratio.tokenRatioLabel,
      })
    : s.quotaValueWeeklyFiveHourRatioTooltip;

  return (
    <StudioTooltip text={tooltip} position="above" maxWidth={280}>
      <span
        data-weekly-five-hour-ratio="true"
        className="inline-flex items-center rounded-full border px-2.5 py-1 text-xs font-semibold leading-none tabular-nums text-white cursor-help"
        style={{
          backgroundColor: 'rgba(255, 255, 255, 0.16)',
          borderColor: 'rgba(255, 255, 255, 0.28)',
          boxShadow: 'inset 0 0.5px 0 rgba(255, 255, 255, 0.22)',
        }}
      >
        <StudioAnimatedCounter
          value={ratio.costRatio}
          round={false}
          format={(v) =>
            t('quotaValueWeeklyFiveHourMultiple', {
              count: formatQuotaRatioCount(Math.max(0.1, v)),
            })
          }
        />
      </span>
    </StudioTooltip>
  );
}

function SpotlightSecondaryMeta({
  totalTokens,
  secondaryAmount,
  secondaryCurrency,
  isEnglish,
  onCurrencyChange,
}: {
  totalTokens: number;
  secondaryAmount: number;
  secondaryCurrency: UsageCurrency;
  isEnglish: boolean;
  onCurrencyChange?: (currency: UsageCurrency) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs tabular-nums text-white/85">
      <StudioAnimatedCounter
        value={Math.round(totalTokens)}
        className="font-mono font-medium"
        format={(v) => `${formatTokens(v, isEnglish)} tok`}
      />
      <span className="text-white/45" aria-hidden="true">·</span>
      {onCurrencyChange ? (
        <button
          type="button"
          onClick={() => onCurrencyChange(secondaryCurrency)}
          title={s.usageWbCurrencyToggleTooltip}
          className="rounded px-1 -mx-1 py-px font-mono text-white/80 transition-colors duration-150 hover:bg-white/14 hover:text-white cursor-pointer"
        >
          <StudioAnimatedCounter
            value={secondaryAmount}
            round={false}
            format={(v) => `≈${formatCurrencyAmount(v, secondaryCurrency)}`}
          />
        </button>
      ) : (
        <span className="font-mono text-white/75">
          ≈{formatCurrencyAmount(secondaryAmount, secondaryCurrency)}
        </span>
      )}
    </div>
  );
}

function SpotlightWindowPane({
  title, supported, local, weeklyRatio, liveActivity, currency, onCurrencyChange, cnyRate, isEnglish, className,
}: {
  title: string;
  supported: boolean;
  local?: QuotaWindowValueEstimate;
  weeklyRatio?: WeeklyToFiveHourRatio | null;
  liveActivity: TierLiveActivitySummary | null;
  currency: UsageCurrency;
  onCurrencyChange?: (currency: UsageCurrency) => void;
  cnyRate: number;
  isEnglish: boolean;
  className?: string;
}) {
  const translation = useTranslation();
  const { s, t } = translation;
  const ready = supported && isLocalWindowReady(local) && local != null;
  const secondaryCurrency: UsageCurrency = currency === 'cny' ? 'usd' : 'cny';
  const primaryAmount = ready ? (currency === 'cny' ? local.estimated_cost_usd * cnyRate : local.estimated_cost_usd) : 0;
  const secondaryAmount = ready ? (secondaryCurrency === 'cny' ? local.estimated_cost_usd * cnyRate : local.estimated_cost_usd) : 0;
  const coveragePct = ready ? Math.round(Math.max(0, Math.min(1, local.pricing_coverage_ratio)) * 100) : 0;
  const pendingMsg = !ready
    ? resolvePendingMessage(supported, liveActivity, currency, cnyRate, isEnglish, translation)
    : null;

  return (
    <div className={`flex flex-col justify-between min-w-0 ${className ?? ''}`}>
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-xs font-semibold tracking-wide text-white/90">{title}</span>
        {!supported ? (
          <span className="shrink-0 text-xs text-white/65">{s.quotaValueWeeklyOnlyShort}</span>
        ) : ready ? (
          <span className="shrink-0 text-xs tabular-nums text-white/75">
            {formatCyclesLabel(local, s, t)}
          </span>
        ) : null}
      </div>

      {ready ? (
        <>
          <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
            <div className="inline-flex items-baseline font-mono text-[34px] font-bold leading-none tracking-tight tabular-nums text-white">
              {local.cost_lower_bound ? (
                <StudioTooltip text={t('quotaValueLowerBoundTooltip', { pct: coveragePct })} position="above" maxWidth={280}>
                  <span className="mr-1 cursor-help text-[22px] font-medium text-amber-200">≥</span>
                </StudioTooltip>
              ) : (
                <span className="mr-0.5 text-[22px] font-normal text-white/65">≈</span>
              )}
              <StudioAnimatedCounter
                value={primaryAmount}
                round={false}
                format={(v) => formatCurrencyAmount(v, currency)}
              />
            </div>
            {weeklyRatio && <SpotlightRatioBadge ratio={weeklyRatio} />}
          </div>
          <SpotlightSecondaryMeta
            totalTokens={local.estimated_total_tokens}
            secondaryAmount={secondaryAmount}
            secondaryCurrency={secondaryCurrency}
            isEnglish={isEnglish}
            onCurrencyChange={onCurrencyChange}
          />
        </>
      ) : (
        <div className="mt-2.5 flex flex-col gap-1">
          <div className="font-mono text-[32px] font-bold leading-none tabular-nums text-white/45">—</div>
          {pendingMsg && (
            <p className="mt-1 text-xs leading-relaxed text-white/80">{pendingMsg.primary}</p>
          )}
          {pendingMsg?.secondary && (
            <p className="text-xs leading-snug tabular-nums text-white/70">
              {pendingMsg.secondary}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

function SpotlightSummaryCard({
  heading, familyLabel, tier, fiveHourLive, weeklyLive, weeklyRatio,
  currency, onCurrencyChange, cnyRate, isDark, isEnglish,
}: {
  heading: string;
  familyLabel: string;
  tier: QuotaTierValueEstimate;
  fiveHourLive: TierLiveActivitySummary | null;
  weeklyLive: TierLiveActivitySummary | null;
  weeklyRatio: WeeklyToFiveHourRatio | null;
  currency: UsageCurrency;
  onCurrencyChange?: (currency: UsageCurrency) => void;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
}) {
  const { s, t } = useTranslation();
  const spotlightBg = isDark
    ? 'radial-gradient(circle at 92% 10%, color-mix(in srgb, var(--md-sys-color-inverse-primary) 24%, transparent), transparent 56%), linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-primary-container) 84%, #020617 16%) 0%, color-mix(in srgb, var(--md-sys-color-primary-container) 52%, var(--md-sys-color-surface-container-low) 48%) 100%)'
    : 'radial-gradient(circle at 92% 10%, color-mix(in srgb, var(--md-sys-color-inverse-primary) 28%, transparent), transparent 58%), linear-gradient(135deg, color-mix(in srgb, var(--md-sys-color-on-primary-container) 84%, var(--md-sys-color-primary) 16%) 0%, color-mix(in srgb, var(--md-sys-color-on-primary-container) 94%, #020617 6%) 100%)';

  return (
    <div
      className="relative rounded-2xl px-5 py-4 text-white shadow-sm overflow-hidden select-none transition-colors duration-200"
      style={{
        background: spotlightBg,
        border: isDark
          ? '1px solid color-mix(in srgb, var(--md-sys-color-inverse-primary) 32%, transparent)'
          : '1px solid color-mix(in srgb, var(--md-sys-color-primary) 28%, transparent)',
      }}
    >
      <div
        className="flex items-center justify-between gap-3 pb-3 border-b"
        style={{ borderColor: 'rgba(255, 255, 255, 0.14)' }}
      >
        <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 min-w-0">
          <h2 className="text-[15px] font-semibold tracking-tight text-white">{heading}</h2>
          <span className="text-xs text-white/75">{t('quotaValueHeroSubtitle', { family: familyLabel })}</span>
        </div>
        {onCurrencyChange && (
          <SpotlightCurrencySwitch
            currency={currency}
            isDark={isDark}
            onChange={onCurrencyChange}
          />
        )}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-[1fr_1px_1fr] gap-y-4 pt-3.5">
        <SpotlightWindowPane
          title={s.quotaValueWindowFiveHourFull}
          supported={tier.five_hour_supported}
          local={tier.five_hour.local}
          liveActivity={fiveHourLive}
          currency={currency}
          onCurrencyChange={onCurrencyChange}
          cnyRate={cnyRate}
          isEnglish={isEnglish}
          className="md:pr-6"
        />
        <div
          aria-hidden="true"
          className="h-px w-full md:h-auto md:w-px"
          style={{ backgroundColor: 'rgba(255, 255, 255, 0.16)' }}
        />
        <SpotlightWindowPane
          title={s.quotaValueWindowWeeklyFull}
          supported
          local={tier.weekly.local}
          weeklyRatio={weeklyRatio}
          liveActivity={weeklyLive}
          currency={currency}
          onCurrencyChange={onCurrencyChange}
          cnyRate={cnyRate}
          isEnglish={isEnglish}
          className="md:pl-6"
        />
      </div>
    </div>
  );
}

export const QuotaValueLocalHero: React.FC<QuotaValueLocalHeroProps> = ({
  family, tier, hasOwnedAccounts, currency, onCurrencyChange, cnyRate, isDark, isEnglish,
}) => {
  const { s, t } = useTranslation();
  const badge = useMemo(() => tierKeyToBadgeMeta(tier.tier_key, isDark), [tier.tier_key, isDark]);
  const tierLabel = s[badge.labelKey];
  const familyLabel = family === 'claude' ? 'Claude' : 'Gemini';

  const fiveHourLive = useMemo(
    () => summarizeTierWindowLiveActivity(tier.accounts ?? [], 'five_hour'),
    [tier.accounts],
  );
  const weeklyLive = useMemo(
    () => summarizeTierWindowLiveActivity(tier.accounts ?? [], 'weekly'),
    [tier.accounts],
  );
  const weeklyRatio = useMemo(
    () =>
      isLocalWindowReady(tier.five_hour.local) && isLocalWindowReady(tier.weekly.local)
        ? computeWeeklyToFiveHourRatio({
            fiveHourSupported: tier.five_hour_supported,
            fiveHourCostUsd: tier.five_hour.local?.estimated_cost_usd,
            weeklyCostUsd: tier.weekly.local?.estimated_cost_usd,
            fiveHourTokens: tier.five_hour.local?.estimated_total_tokens,
            weeklyTokens: tier.weekly.local?.estimated_total_tokens,
          })
        : null,
    [tier.five_hour_supported, tier.five_hour.local, tier.weekly.local],
  );

  const heading = hasOwnedAccounts
    ? t('quotaValueHeroTitleWithTier', { tier: tierLabel })
    : s.quotaValueHeroTitleGeneric;
  const hasAnyReady =
    (tier.five_hour_supported && isLocalWindowReady(tier.five_hour.local)) ||
    isLocalWindowReady(tier.weekly.local);
  const contextLabel = `${tierLabel} · ${familyLabel}`;

  return (
    <section aria-label={heading} className="flex flex-col gap-3">
      <SpotlightSummaryCard
        heading={heading} familyLabel={familyLabel} tier={tier}
        fiveHourLive={fiveHourLive} weeklyLive={weeklyLive} weeklyRatio={weeklyRatio}
        currency={currency} onCurrencyChange={onCurrencyChange} cnyRate={cnyRate}
        isDark={isDark} isEnglish={isEnglish}
      />

      {hasAnyReady && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3 items-stretch">
          <QuotaValueWindowBreakdownCard
            windowKey="five_hour" title={s.quotaValueWindowFiveHourFull}
            supported={tier.five_hour_supported} local={tier.five_hour.local}
            currency={currency} cnyRate={cnyRate} isDark={isDark} isEnglish={isEnglish}
            contextLabel={contextLabel}
          />
          <QuotaValueWindowBreakdownCard
            windowKey="weekly" title={s.quotaValueWindowWeeklyFull}
            supported local={tier.weekly.local}
            currency={currency} cnyRate={cnyRate} isDark={isDark} isEnglish={isEnglish}
            contextLabel={contextLabel}
          />
        </div>
      )}
    </section>
  );
};

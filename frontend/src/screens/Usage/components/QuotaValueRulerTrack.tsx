import React from 'react';
import type { QuotaCommunityWindowEstimate } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';
import { formatCurrencyAmount, type UsageCurrency } from '../../../domain/usage/usageWorkbench';
import {
  formatQuotaValueMoney,
  type CommunityRulerLayout,
  type QuotaValueTierKey,
} from '../../../domain/usage/quotaValueLogic';

const RULER_BAR_MOTION =
  'transition-[left,width] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none';
const RULER_POS_MOTION =
  'transition-[left] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none';
const RULER_PIN_MOTION =
  'transition-[left,transform] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none';

export interface RulerPalette {
  gradient: string;
  capBorder: string;
  medianFill: string;
  accent: string;
}

export function resolveRulerPalette(tierKey: QuotaValueTierKey, isDark: boolean): RulerPalette {
  if (tierKey === 'PRO') {
    return isDark
      ? {
          gradient: 'linear-gradient(90deg, rgba(129,140,248,0.45) 0%, #818CF8 50%, rgba(129,140,248,0.45) 100%)',
          capBorder: '#818CF8',
          medianFill: '#818CF8',
          accent: 'var(--studio-tier-pro-accent)',
        }
      : {
          gradient: 'linear-gradient(90deg, #A5B4FC 0%, #6366F1 50%, #A5B4FC 100%)',
          capBorder: '#6366F1',
          medianFill: '#4F46E5',
          accent: 'var(--studio-tier-pro-accent)',
        };
  }
  if (tierKey === 'ULTRA_5X') {
    return isDark
      ? {
          gradient: 'linear-gradient(90deg, rgba(251,191,36,0.42) 0%, #F59E0B 50%, rgba(251,191,36,0.42) 100%)',
          capBorder: '#F59E0B',
          medianFill: '#FBBF24',
          accent: 'var(--studio-tier-ultra-accent)',
        }
      : {
          gradient: 'linear-gradient(90deg, #FCD34D 0%, #D97706 50%, #FCD34D 100%)',
          capBorder: '#D97706',
          medianFill: '#B45309',
          accent: 'var(--studio-tier-ultra-accent)',
        };
  }
  if (tierKey === 'ULTRA_20X') {
    return isDark
      ? {
          gradient: 'linear-gradient(90deg, rgba(192,132,252,0.45) 0%, #C084FC 50%, rgba(192,132,252,0.45) 100%)',
          capBorder: '#C084FC',
          medianFill: '#C084FC',
          accent: 'var(--studio-tier-ultra-20x-accent)',
        }
      : {
          gradient: 'linear-gradient(90deg, #D8B4FE 0%, #9333EA 50%, #D8B4FE 100%)',
          capBorder: '#9333EA',
          medianFill: '#7C3AED',
          accent: 'var(--studio-tier-ultra-20x-accent)',
        };
  }
  return isDark
    ? {
        gradient: 'linear-gradient(90deg, rgba(148,163,184,0.42) 0%, #94A3B8 50%, rgba(148,163,184,0.42) 100%)',
        capBorder: '#94A3B8',
        medianFill: '#CBD5E1',
        accent: 'var(--md-sys-color-primary)',
      }
    : {
        gradient: 'linear-gradient(90deg, #CBD5E1 0%, #64748B 50%, #CBD5E1 100%)',
        capBorder: '#64748B',
        medianFill: '#475569',
        accent: 'var(--md-sys-color-primary)',
      };
}

function minePinTransform(minePct: number): string {
  if (minePct < 10) return 'translateX(-10%)';
  if (minePct > 90) return 'translateX(-90%)';
  return 'translateX(-50%)';
}

function buildRulerTooltip(
  layout: CommunityRulerLayout,
  community: QuotaCommunityWindowEstimate,
  weeklyRatioLabel: string | null | undefined,
  currency: UsageCurrency,
  cnyRate: number,
  t: ReturnType<typeof useTranslation>['t'],
): string {
  const minText = formatQuotaValueMoney(layout.minUsd, currency, cnyRate);
  const midText = formatQuotaValueMoney(layout.midUsd, currency, cnyRate);
  const maxText = formatQuotaValueMoney(layout.maxUsd, currency, cnyRate);
  const lines: string[] = [];

  if (layout.isSinglePoint) {
    lines.push(
      t('quotaValueRulerTooltipSingle', {
        mid: midText,
        users: community.contributor_count,
        samples: community.sample_count,
      }),
    );
  } else {
    lines.push(t('quotaValueRulerTooltipRange', { min: minText, mid: midText, max: maxText }));
    lines.push(
      t('quotaValueRulerTooltipMeta', {
        users: community.contributor_count,
        samples: community.sample_count,
      }),
    );
  }
  if (weeklyRatioLabel) {
    lines.push(t('quotaValueWeeklyFiveHourMultiple', { count: weeklyRatioLabel }));
  }
  if (layout.mineUsd != null) {
    lines.push(
      t('quotaValueRulerTooltipMine', {
        value: formatQuotaValueMoney(layout.mineUsd, currency, cnyRate),
      }),
    );
  }
  return lines.join('\n');
}

function RulerMineMarker({
  mineUsd,
  minePct,
  currency,
  cnyRate,
  isDark,
  surfaceBg,
}: {
  mineUsd: number;
  minePct: number;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  surfaceBg: string;
}) {
  const { t } = useTranslation();
  const leftValue = `${minePct.toFixed(1)}%`;
  const mineAmount = currency === 'cny' ? mineUsd * cnyRate : mineUsd;

  return (
    <>
      <span
        data-mine-tag="true"
        className={`pointer-events-none absolute top-0 z-[3] inline-flex h-[19px] items-center rounded-[4.5px] border px-1.5 font-mono text-[11px] font-semibold leading-none whitespace-nowrap tabular-nums ${RULER_PIN_MOTION}`}
        style={{
          left: leftValue,
          transform: minePinTransform(minePct),
          backgroundColor: 'var(--studio-badge-active-bg)',
          borderColor: 'var(--studio-badge-active-border)',
          color: 'var(--studio-badge-active-fg)',
        }}
      >
        <StudioAnimatedCounter
          value={mineAmount}
          round={false}
          bare
          format={(v) =>
            t('quotaValueMinePinLabel', {
              value: formatCurrencyAmount(v, currency),
            })
          }
        />
      </span>
      <span
        aria-hidden="true"
        data-mine-diamond="true"
        className={`pointer-events-none absolute top-[24px] z-[3] h-2.5 w-2.5 -translate-x-1/2 rotate-45 rounded-[1.5px] border-2 shadow-xs ${RULER_POS_MOTION}`}
        style={{
          left: leftValue,
          backgroundColor: isDark ? 'var(--studio-text-accent)' : 'var(--md-sys-color-primary)',
          borderColor: surfaceBg,
        }}
      />
    </>
  );
}

function RulerTicks({
  layout,
  contributorCount,
  currency,
  cnyRate,
}: {
  layout: CommunityRulerLayout;
  contributorCount: number;
  currency: UsageCurrency;
  cnyRate: number;
}) {
  const { t } = useTranslation();
  const rate = currency === 'cny' ? cnyRate : 1;

  if (layout.isSinglePoint) {
    return (
      <span
        className={`absolute top-[37px] -translate-x-1/2 whitespace-nowrap font-mono text-[11.5px] font-medium leading-none tabular-nums text-[var(--studio-text-secondary)] ${RULER_POS_MOTION}`}
        style={{ left: `${layout.midPct.toFixed(1)}%` }}
      >
        <StudioAnimatedCounter
          value={layout.midUsd * rate}
          round={false}
          bare
          format={(v) => {
            const value = formatCurrencyAmount(v, currency);
            return contributorCount <= 1
              ? t('quotaValueSingleSampleTick', { value })
              : t('quotaValueTickMid', { value });
          }}
        />
      </span>
    );
  }

  return (
    <>
      <span
        className={`absolute top-[37px] whitespace-nowrap font-mono text-[11.5px] leading-none tabular-nums text-[var(--studio-text-muted)] ${RULER_POS_MOTION}`}
        style={{ left: `${layout.leftPct}%` }}
      >
        <StudioAnimatedCounter
          value={layout.minUsd * rate}
          round={false}
          bare
          format={(v) => t('quotaValueTickMin', { value: formatCurrencyAmount(v, currency) })}
        />
      </span>
      {layout.showMidTick && (
        <span
          className={`absolute top-[37px] -translate-x-1/2 whitespace-nowrap font-mono text-[11.5px] font-medium leading-none tabular-nums text-[var(--studio-text-secondary)] ${RULER_POS_MOTION}`}
          style={{ left: `${layout.midPct.toFixed(1)}%` }}
        >
          <StudioAnimatedCounter
            value={layout.midUsd * rate}
            round={false}
            bare
            format={(v) => t('quotaValueTickMid', { value: formatCurrencyAmount(v, currency) })}
          />
        </span>
      )}
      <span
        className={`absolute top-[37px] -translate-x-full whitespace-nowrap font-mono text-[11.5px] leading-none tabular-nums text-[var(--studio-text-muted)] ${RULER_POS_MOTION}`}
        style={{ left: `${layout.rightPct}%` }}
      >
        <StudioAnimatedCounter
          value={layout.maxUsd * rate}
          round={false}
          bare
          format={(v) => t('quotaValueTickMax', { value: formatCurrencyAmount(v, currency) })}
        />
      </span>
    </>
  );
}

export const QuotaValueRulerTrack: React.FC<{
  tierKey: QuotaValueTierKey;
  layout: CommunityRulerLayout;
  community: QuotaCommunityWindowEstimate;
  weeklyRatioLabel?: string | null;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  surfaceBg: string;
}> = ({ tierKey, layout, community, weeklyRatioLabel, currency, cnyRate, isDark, surfaceBg }) => {
  const { t } = useTranslation();
  const palette = resolveRulerPalette(tierKey, isDark);
  const tooltipText = buildRulerTooltip(layout, community, weeklyRatioLabel, currency, cnyRate, t);

  return (
    <StudioTooltip text={tooltipText} position="above" maxWidth={290} className="w-full">
      <div
        className="relative h-[54px] w-full"
        data-ruler-single={layout.isSinglePoint ? 'true' : undefined}
      >
        <div
          aria-hidden="true"
          className="absolute inset-x-0 top-[28px] h-[2px] rounded-full"
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-on-surface) 11%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
          }}
        />

        {!layout.isSinglePoint && (
          <>
            <div
              aria-hidden="true"
              className={`absolute top-[26px] h-[6px] rounded-full ${RULER_BAR_MOTION}`}
              style={{
                left: `${layout.leftPct}%`,
                width: `${layout.widthPct}%`,
                background: palette.gradient,
              }}
            />
            <span
              aria-hidden="true"
              className={`absolute top-[25px] h-2 w-2 -translate-x-1/2 rounded-full border-2 ${RULER_POS_MOTION}`}
              style={{ left: `${layout.leftPct}%`, backgroundColor: surfaceBg, borderColor: palette.capBorder }}
            />
            <span
              aria-hidden="true"
              className={`absolute top-[25px] h-2 w-2 -translate-x-1/2 rounded-full border-2 ${RULER_POS_MOTION}`}
              style={{ left: `${layout.rightPct}%`, backgroundColor: surfaceBg, borderColor: palette.capBorder }}
            />
          </>
        )}

        <span
          aria-hidden="true"
          className={`absolute top-[23px] z-[2] h-3 w-3 -translate-x-1/2 rounded-full border-2 shadow-xs ${RULER_POS_MOTION}`}
          style={{
            left: `${layout.midPct.toFixed(1)}%`,
            backgroundColor: palette.medianFill,
            borderColor: surfaceBg,
          }}
        />

        {layout.mineUsd != null && layout.minePct != null && (
          <RulerMineMarker
            mineUsd={layout.mineUsd}
            minePct={layout.minePct}
            currency={currency}
            cnyRate={cnyRate}
            isDark={isDark}
            surfaceBg={surfaceBg}
          />
        )}

        <RulerTicks
          layout={layout}
          contributorCount={community.contributor_count}
          currency={currency}
          cnyRate={cnyRate}
        />
      </div>
    </StudioTooltip>
  );
};

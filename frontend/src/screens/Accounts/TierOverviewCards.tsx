import React from 'react';
import type { TierGroupSummary } from './tierOverview';
import { TIER_GROUP_ORDER } from './tierOverview';
import type { TierFilterValue } from './tierResolver';
import { tierGroupTone } from './tierGroupTone';
import { quotaColorVar, resetDisplayText } from './types';
import { useTranslation } from '../../i18n';

const groupLabelKeys = {
  ULTRA: 'accountsTierGroupUltra',
  PRO: 'accountsTierGroupPro',
  FREE: 'accountsTierGroupFree',
  UNAVAILABLE: 'accountsTierGroupUnavailable',
  UNKNOWN: 'accountsTierGroupUnknown',
} as const;

export interface TierOverviewCardsProps {
  summaries: TierGroupSummary[];
  value: TierFilterValue;
  onSelect: (value: TierFilterValue) => void;
  isDark: boolean;
}

/** 百分比展示：没有样本时用破折号，避免把 0 当成真实余量。 */
function percentText(value: number | null): string {
  return value === null ? '—' : `${value}%`;
}

/**
 * 网格上方的订阅层级概览。
 *
 * 每张卡给出账号数、周/5h 平均余量与最近一次周额度重置；
 * 点击卡片与顶部筛选条同源，都会驱动同一份 tierFilter。
 */
export const TierOverviewCards: React.FC<TierOverviewCardsProps> = ({
  summaries,
  value,
  onSelect,
  isDark,
}) => {
  const { t, s } = useTranslation();
  const nowEpochSeconds = Math.floor(Date.now() / 1000);
  const byGroup = new Map(summaries.map((summary) => [summary.group, summary]));

  return (
    <div className="mb-4 grid grid-cols-2 gap-3 xl:grid-cols-4">
      {TIER_GROUP_ORDER.map((group) => {
        const summary = byGroup.get(group);
        if (!summary) return null;
        const active = value === group;
        const tone = tierGroupTone(group);
        const hasQuota = summary.avgWeekly !== null || summary.avgFiveHour !== null;

        const [resetText, resetDate] = summary.nextWeeklyReset
          ? resetDisplayText(
              {
                id: `tier-${group}`,
                displayName: group,
                window: 'weekly',
                remainingFraction: 0,
                percentage: 0,
                resetTimeEpochSeconds: summary.nextWeeklyReset,
              } as never,
              s,
              nowEpochSeconds
            )
          : ['—', null];

        const footer = summary.count === 0
          ? t('accountsTierOverviewEmpty')
          : !hasQuota
            ? t('accountsTierOverviewNoQuota')
            : resetText;

        return (
          <button
            key={group}
            type="button"
            aria-pressed={active}
            onClick={() => onSelect(active ? 'ALL' : group)}
            className="flex cursor-pointer flex-col gap-1.5 rounded-xl border px-3.5 py-3 text-left transition-all duration-150"
            style={{
              backgroundColor: active
                ? `color-mix(in srgb, ${tone} 8%, var(--md-sys-color-surface-container, #FFFFFF))`
                : 'var(--md-sys-color-surface-container, #FFFFFF)',
              borderColor: active
                ? `color-mix(in srgb, ${tone} 55%, transparent)`
                : 'var(--md-sys-color-outline-variant, #CBD5E1)',
              boxShadow: active
                ? `0 2px 10px color-mix(in srgb, ${tone} 16%, transparent)`
                : isDark
                  ? 'none'
                  : '0 1px 3px rgba(15, 23, 42, 0.04)',
            }}
          >
            <span className="flex w-full items-center gap-2">
              <span
                className="h-1.5 w-1.5 shrink-0 rounded-full"
                style={{ backgroundColor: tone }}
              />
              <span
                className="min-w-0 flex-1 truncate text-[12px] font-semibold"
                style={{ color: 'var(--studio-text-secondary, #334155)' }}
              >
                {t(groupLabelKeys[group])}
              </span>
              <span
                className="shrink-0 font-mono text-[16px] font-bold leading-none"
                style={{ color: 'var(--studio-text-primary, #0F172A)' }}
              >
                {summary.count}
              </span>
            </span>

            <span className="flex w-full items-center gap-2 font-mono text-[11px] leading-4">
              <span
                style={{
                  color:
                    summary.avgWeekly === null
                      ? 'var(--studio-text-muted, #64748B)'
                      : quotaColorVar(summary.avgWeekly),
                }}
              >
                {t('accountsTierOverviewWeeklyAvg')} {percentText(summary.avgWeekly)}
              </span>
              <span style={{ color: 'var(--studio-text-muted, #64748B)', opacity: 0.5 }}>·</span>
              <span
                style={{
                  color:
                    summary.avgFiveHour === null
                      ? 'var(--studio-text-muted, #64748B)'
                      : quotaColorVar(summary.avgFiveHour),
                }}
              >
                {t('accountsTierOverviewFiveHourAvg')} {percentText(summary.avgFiveHour)}
              </span>
            </span>

            <span
              className="w-full truncate text-[10px] leading-4"
              style={{ color: 'var(--studio-text-muted, #64748B)' }}
              title={resetDate ?? footer}
            >
              {footer}
            </span>
          </button>
        );
      })}
    </div>
  );
};

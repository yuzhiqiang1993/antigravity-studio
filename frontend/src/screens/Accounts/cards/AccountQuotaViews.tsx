import React from 'react';
import type { QuotaGroup } from '../../../types';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioCircularGauge, useAnimatedQuotaPercentage } from '../StudioCircularGauge';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import {
  formatQuotaPercent,
  isQuotaTrulyExhausted,
  resolveQuotaPercent,
  quotaColorVar,
  resetDisplayText,
  type AccountModelTab,
} from '../../../domain/quota/types';
import { familyQuotaBuckets, lowestQuota } from '../../../domain/quota/quotaBuckets';
import type { FeatureModelCapability } from '../../../domain/quota/modelCapabilities';
import type { AccountModelAvailability } from '../accountModelAvailability';
import { FeatureCapabilityBadges, ModelStatusDot } from './AccountCardBadges';

/** 单条环形配额行 */
export const RingQuotaRow: React.FC<{
  title: string;
  percentage: number;
  resetTimeEpochSeconds?: number;
  isExhausted: boolean;
  isBlockedByWeekly: boolean;
  weeklyResetCountdown?: string | null;
  unavailable?: boolean;
  prominentTitle?: boolean;
  titleTrailing?: React.ReactNode;
  descriptionOverride?: string;
  isDark: boolean;
}> = ({
  title,
  percentage,
  resetTimeEpochSeconds,
  isExhausted,
  isBlockedByWeekly,
  weeklyResetCountdown,
  unavailable = false,
  prominentTitle = false,
  titleTrailing,
  descriptionOverride,
  isDark,
}) => {
    const { t, s } = useTranslation();
    const pct = unavailable || isExhausted ? 0 : Math.min(Math.max(percentage ?? 0, 0), 100);
    const barColor = unavailable || isBlockedByWeekly
      ? 'var(--studio-text-muted, #4B5B70)'
      : quotaColorVar(pct);

    const [description, formattedDate] = unavailable
      ? [descriptionOverride || t('accountsQuotaUnknown'), null]
      : descriptionOverride
        ? [descriptionOverride, null]
        : resetDisplayText(
          {
            id: '',
            displayName: '',
            window: '5h',
            remainingFraction: pct / 100,
            percentage: pct,
            isExhausted,
            resetTimeEpochSeconds,
          },
          s as unknown as Record<string, string>,
        );

    const descText =
      isBlockedByWeekly && !formattedDate
        ? t('accountsQuotaWaitWeeklyReset', { countdown: weeklyResetCountdown ?? '' })
        : description;

    const animatedPct = useAnimatedQuotaPercentage(pct, 400);

    return (
      <div className="flex h-11 w-full items-center justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-1">
          <div className="flex items-center gap-1">
            <span
              title={title}
              className={prominentTitle ? 'truncate text-[14px] font-bold' : 'text-[12px] font-medium'}
              style={{
                color:
                  prominentTitle && !unavailable
                    ? 'var(--md-sys-color-on-surface)'
                    : 'var(--md-sys-color-on-surface-variant, #475569)',
              }}
            >
              {title}
            </span>
            {titleTrailing}
            {isBlockedByWeekly && (
              <span
                className="rounded-[3px] border px-1 text-[10px] font-medium leading-[14px]"
                style={{
                  backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 50 : 80
                    }%, transparent)`,
                  borderColor:
                    'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
                  color: 'var(--studio-text-muted, #4B5B70)',
                }}
              >
                {s.accountsQuotaWeeklyExhaustedBadge}
              </span>
            )}
          </div>
          <span
            className="truncate text-[11px] leading-tight"
            style={{
              color:
                unavailable || isBlockedByWeekly
                  ? 'var(--studio-text-muted, #4B5B70)'
                  : 'var(--md-sys-color-on-surface-variant, #475569)',
            }}
          >
            {descText}
            {formattedDate && (
              <span className="font-mono" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
                {' '}
                ({formattedDate})
              </span>
            )}
          </span>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <span
            className="min-w-[64px] text-right font-mono text-[15.5px] font-bold tabular-nums whitespace-nowrap"
            style={{ color: barColor }}
          >
            {unavailable ? '—' : `${formatQuotaPercent(animatedPct)}%`}
          </span>
          <StudioCircularGauge percentage={pct} barColor={barColor} size={24} strokeWidth={4} />
        </div>
      </div>
    );
  };

export const MissingQuotaRow: React.FC<{ label: string; description: string }> = ({ label, description }) => (
  <div className="flex h-11 w-full items-center justify-between">
    <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-2">
      <span className="text-[12px] font-semibold text-[var(--studio-text-tertiary)]">{label}</span>
      <span className="text-[11px] text-[var(--studio-text-muted)]">{description}</span>
    </div>
    <div className="flex shrink-0 items-center gap-1.5">
      <span className="min-w-[64px] text-right font-mono text-[15.5px] font-bold tabular-nums whitespace-nowrap text-[var(--studio-text-muted)]">
        --%
      </span>
      <StudioCircularGauge percentage={0} barColor="transparent" size={24} strokeWidth={4} />
    </div>
  </div>
);

/** 环形配额矩阵区块 */
export const RingQuotaMatrixBlock: React.FC<{
  groups: QuotaGroup[];
  isDark: boolean;
  modelTab: AccountModelTab;
  isRefreshing: boolean;
  availability: AccountModelAvailability;
  statusModelFamily?: string;
  secondaryStatusDot?: React.ReactNode;
  isForbidden: boolean;
  isError: boolean;
  statusLabel?: string | null;
  headerTrailing?: React.ReactNode;
  features?: FeatureModelCapability[];
  onScreenClaude?: (() => void) | null;
}> = ({
  groups,
  isDark,
  modelTab,
  isRefreshing,
  availability,
  statusModelFamily,
  secondaryStatusDot,
  isForbidden,
  isError,
  statusLabel,
  headerTrailing,
  features,
  onScreenClaude,
}) => {
    const { t } = useTranslation();
    const family = modelTab === 'GEMINI' ? 'gemini' : 'claude';
    const familyLabel = modelTab === 'GEMINI' ? 'Gemini' : 'Claude';
    const group = groups.find((g) => (g.family || '').toLowerCase() === family);

    const fiveHour = lowestQuota(familyQuotaBuckets(groups, family, '5h'));
    const weekly = lowestQuota(familyQuotaBuckets(groups, family, 'weekly'));
    const isWeeklyExhausted = isQuotaTrulyExhausted(weekly);

    const header = (
      <div className="flex h-6 w-full items-center justify-between">
        <div className="flex items-center gap-1.5">
          <span
            className="text-[14px] font-bold"
            style={{
              color: group
                ? 'var(--md-sys-color-on-surface, #0F172A)'
                : 'var(--studio-text-muted, #4B5B70)',
            }}
          >
            {t('accountsModelFamily', { label: familyLabel })}
          </span>
          <button
            type="button"
            onClick={(e) => {
              if (modelTab === 'CLAUDE' && onScreenClaude) {
                e.stopPropagation();
                onScreenClaude();
              }
            }}
            className={`inline-flex items-center ${modelTab === 'CLAUDE' && onScreenClaude
                ? 'cursor-pointer transition-transform hover:scale-105 active:scale-95'
                : 'cursor-default'
              }`}
            title={modelTab === 'CLAUDE' && onScreenClaude ? t('claudeScreeningTitle') : undefined}
          >
            <ModelStatusDot availability={availability} modelFamily={statusModelFamily ?? familyLabel} isDark={isDark} />
          </button>
          {secondaryStatusDot}
        </div>
        {headerTrailing && <div className="flex items-center gap-1">{headerTrailing}</div>}
      </div>
    );

    if (!group) {
      const statusText =
        statusLabel ||
        (isForbidden
          ? t('accountsQuotaRestricted')
          : isError
            ? t('accountsQuotaFetchFailed')
            : t('accountsNoQuotaData'));
      return (
        renderMissingQuotaMatrix(header, t, isForbidden, isError, isRefreshing, statusText, features, isDark)
      );
    }

    return (
      <div className="flex w-full flex-col gap-1.5 py-0.5">
        {header}
        {fiveHour ? (
          <RingQuotaRow
            title={t('accountsQuotaFiveHour')}
            percentage={resolveQuotaPercent(fiveHour)}
            resetTimeEpochSeconds={fiveHour.resetTimeEpochSeconds}
            isExhausted={isQuotaTrulyExhausted(fiveHour)}
            isBlockedByWeekly={isWeeklyExhausted}
            weeklyResetCountdown={weekly ? String(weekly.resetTimeEpochSeconds ?? '') : null}
            isDark={isDark}
          />
        ) : (
          <MissingQuotaRow label={t('accountsQuotaFiveHour')} description={t('accountsNoQuotaData')} />
        )}
        {weekly ? (
          <RingQuotaRow
            title={t('accountsQuotaWeekly')}
            percentage={resolveQuotaPercent(weekly)}
            resetTimeEpochSeconds={weekly.resetTimeEpochSeconds}
            isExhausted={isQuotaTrulyExhausted(weekly)}
            isBlockedByWeekly={false}
            isDark={isDark}
          />
        ) : (
          <MissingQuotaRow label={t('accountsQuotaWeekly')} description={t('accountsNoQuotaData')} />
        )}
        <div className="pt-0.5">
          <FeatureCapabilityBadges
            features={features ?? []}
            isDark={isDark}
            emptyLabel={t('accountsNoFeatureModels')}
          />
        </div>
      </div>
    );
  };

/** 紧凑配额横条（精简模式专用） */
export const CompactQuotaBar: React.FC<{
  label: string;
  percentage?: number;
  resetTimeEpochSeconds?: number;
  isExhausted?: boolean;
  unavailable?: boolean;
  descriptionOverride?: string;
  isBlockedByWeekly?: boolean;
  activeColor?: string;
  activeStatusLabel?: string;
}> = ({
  label,
  percentage,
  resetTimeEpochSeconds,
  isExhausted = false,
  unavailable = false,
  descriptionOverride,
  isBlockedByWeekly = false,
  activeColor,
  activeStatusLabel,
}) => {
    const { t, s } = useTranslation();
    const pct = unavailable || isExhausted ? 0 : Math.min(Math.max(percentage ?? 0, 0), 100);
    const barColor = unavailable || isBlockedByWeekly
      ? 'var(--studio-text-muted, #4B5B70)'
      : quotaColorVar(pct);

    const [description, formattedDate] = unavailable
      ? [descriptionOverride || t('accountsQuotaUnknown'), null]
      : descriptionOverride
        ? [descriptionOverride, null]
        : resetDisplayText(
          {
            id: '',
            displayName: '',
            window: '5h',
            remainingFraction: pct / 100,
            percentage: pct,
            isExhausted,
            resetTimeEpochSeconds,
          },
          s as unknown as Record<string, string>,
        );

    const tooltipText = `${label}: ${description}${formattedDate ? ` (${formattedDate})` : ''} · ${unavailable ? '--%' : `${formatQuotaPercent(pct)}%`
      }${activeStatusLabel ? ` · ${activeStatusLabel}` : ''}`;

    return (
      <StudioTooltip text={tooltipText} position="below">
        <div className="flex h-4 w-full cursor-pointer items-center gap-2">
          <span
            className={`flex w-11 shrink-0 items-center gap-1 text-[11px] ${activeColor ? 'font-semibold' : 'font-medium'
              }`}
            style={{ color: activeColor ?? 'var(--studio-text-secondary,#334155)' }}
          >
            <span className="truncate">{label}</span>
            {activeColor && (
              <span
                aria-hidden="true"
                className="relative inline-flex h-2 w-2 shrink-0 items-center justify-center"
                style={{ color: activeColor }}
              >
                <span className="studio-model-status-pulse absolute h-2 w-2 rounded-full border border-current" />
                <span className="relative h-1.5 w-1.5 rounded-full" style={{ backgroundColor: activeColor }} />
              </span>
            )}
          </span>
          <div className="relative h-1.5 flex-1 overflow-hidden rounded-full bg-[var(--md-sys-color-surface-container-highest)]">
            <div
              className="h-full rounded-full transition-all duration-300"
              style={{ width: unavailable ? '0%' : `${pct}%`, backgroundColor: barColor }}
            />
          </div>
          <span
            className="min-w-[44px] shrink-0 text-right font-mono text-[11px] font-bold tabular-nums whitespace-nowrap"
            style={{ color: barColor }}
          >
            {unavailable ? '--%' : `${formatQuotaPercent(pct)}%`}
          </span>
        </div>
      </StudioTooltip>
    );
  };

function renderMissingQuotaMatrix(header: React.JSX.Element, t: (key: I18nKey, params?: TranslationParams) => string, isForbidden: boolean, isError: boolean, isRefreshing: boolean, statusText: string, features: FeatureModelCapability[] | undefined, isDark: boolean): React.ReactNode | Promise<React.ReactNode> {
  return <div className="flex w-full flex-col gap-1.5 py-0.5">
    {header}
    {[t('accountsQuotaFiveHour'), t('accountsQuotaWeekly')].map((label) => (
      <div key={label} className="flex h-11 w-full items-center justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-2">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
            {label}
          </span>
          <span
            className="truncate text-[11px]"
            style={{
              color: isForbidden || isError
                ? 'var(--studio-text-error, #7F1D1D)'
                : 'var(--md-sys-color-on-surface-variant, #475569)',
            }}
          >
            {isRefreshing ? t('accountsFetchingQuota') : statusText}
          </span>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <span
            className="min-w-[64px] text-right font-mono text-[15.5px] font-bold tabular-nums whitespace-nowrap"
            style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
          >
            --%
          </span>
          <StudioCircularGauge percentage={0} barColor="transparent" size={24} strokeWidth={4} />
        </div>
      </div>
    ))}
    <div className="pt-0.5">
      <FeatureCapabilityBadges
        features={features ?? []}
        isDark={isDark}
        emptyLabel={t('accountsNoFeatureModels')} />
    </div>
  </div>;
}

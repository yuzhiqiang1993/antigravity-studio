import React from 'react';
import type { ModelQuotaInfo } from '../../../types';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioCircularGauge, useAnimatedQuotaPercentage } from '../components/StudioCircularGauge';
import { useTranslation } from '../../../i18n';
import {
  formattedCountdown,
  formatQuotaPercent,
  isQuotaTrulyExhausted,
  resolveQuotaPercent,
  quotaColorVar,
  resetDisplayText,
  type AccountModelTab,
} from '../../../domain/quota/types';
import type { FeatureModelCapability } from '../../../domain/quota/modelCapabilities';
import type { AccountModelAvailability } from '../../../domain/quota/accountModelAvailability';
import { FeatureCapabilityBadges, ModelStatusDot } from './AccountCardBadges';

/** 单条环形配额行 */
const RingQuotaRow: React.FC<{
  title: string;
  quota: ModelQuotaInfo;
  blockingWeekly?: ModelQuotaInfo | null;
  isDark: boolean;
}> = ({ title, quota, blockingWeekly, isDark }) => {
    const { t } = useTranslation();
    const pct = resolveQuotaPercent(quota);
    const barColor = blockingWeekly ? 'var(--studio-text-muted, #4B5B70)' : quotaColorVar(pct);
    let [description, formattedDate] = resetDisplayText(quota, t);
    if (blockingWeekly && !formattedDate) {
      const countdown = formattedCountdown(blockingWeekly, t);
      description = countdown ? t('accountsQuotaWaitWeeklyReset', { countdown }) : t('accountsQuotaResetSoon');
    }

    const animatedPct = useAnimatedQuotaPercentage(pct, 400);

    return (
      <div className="flex h-11 w-full items-center justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-1">
          <div className="flex items-center gap-1">
            <span
              title={title}
              className="text-[12px] font-medium"
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            >
              {title}
            </span>
            {blockingWeekly && (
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
                {t('accountsQuotaWeeklyExhaustedBadge')}
              </span>
            )}
          </div>
          <span
            className="truncate text-[11px] leading-tight"
            style={{
              color:
                blockingWeekly
                  ? 'var(--studio-text-muted, #4B5B70)'
                  : 'var(--md-sys-color-on-surface-variant, #475569)',
            }}
          >
            {description}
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
            {formatQuotaPercent(animatedPct)}%
          </span>
          <StudioCircularGauge percentage={pct} barColor={barColor} size={24} strokeWidth={4} />
        </div>
      </div>
    );
  };

const MissingQuotaRow: React.FC<{ label: string; description: string }> = ({ label, description }) => (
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
  hasQuotaGroup: boolean;
  fiveHour: ModelQuotaInfo | null;
  weekly: ModelQuotaInfo | null;
  isDark: boolean;
  modelTab: AccountModelTab;
  isRefreshing: boolean;
  availability: AccountModelAvailability;
  isForbidden: boolean;
  isError: boolean;
  statusLabel?: string | null;
  headerTrailing?: React.ReactNode;
  features?: FeatureModelCapability[];
  onScreenClaude?: (() => void) | null;
}> = ({
  hasQuotaGroup,
  fiveHour,
  weekly,
  isDark,
  modelTab,
  isRefreshing,
  availability,
  isForbidden,
  isError,
  statusLabel,
  headerTrailing,
  features,
  onScreenClaude,
}) => {
    const { t } = useTranslation();
    const familyLabel = modelTab === 'GEMINI' ? 'Gemini' : 'Claude';
    const header = (
      <div className="flex h-6 w-full items-center justify-between">
        <div className="flex items-center gap-1.5">
          <span
            className="text-[14px] font-bold"
            style={{
              color: hasQuotaGroup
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
            <ModelStatusDot availability={availability} modelFamily={familyLabel} isDark={isDark} />
          </button>
        </div>
        {headerTrailing && <div className="flex items-center gap-1">{headerTrailing}</div>}
      </div>
    );

    const renderRow = (label: string, quota: ModelQuotaInfo | null, blockingWeekly?: ModelQuotaInfo | null) => {
      if (quota) {
        return <RingQuotaRow title={label} quota={quota} blockingWeekly={blockingWeekly} isDark={isDark} />;
      }
      if (hasQuotaGroup) {
        return <MissingQuotaRow label={label} description={t('accountsNoQuotaData')} />;
      }
      const statusText = statusLabel || t(isForbidden ? 'accountsQuotaRestricted' : isError ? 'accountsQuotaFetchFailed' : 'accountsNoQuotaData');
      return (
        <MissingGroupRow
          label={label}
          description={isRefreshing ? t('accountsFetchingQuota') : statusText}
          isError={isForbidden || isError}
        />
      );
    };

    return (
      <div className="flex w-full flex-col gap-1.5 py-0.5">
        {header}
        {renderRow(t('accountsQuotaFiveHour'), fiveHour, isQuotaTrulyExhausted(weekly) ? weekly : null)}
        {renderRow(t('accountsQuotaWeekly'), weekly)}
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
  quota: ModelQuotaInfo | null;
  activeColor?: string;
  activeStatusLabel?: string;
}> = ({ label, quota, activeColor, activeStatusLabel }) => {
    const { t } = useTranslation();
    const pct = resolveQuotaPercent(quota);
    const barColor = quota ? quotaColorVar(pct) : 'var(--studio-text-muted, #4B5B70)';
    const [description, formattedDate] = quota ? resetDisplayText(quota, t) : [t('accountsQuotaUnknown'), null];
    const percentLabel = quota ? `${formatQuotaPercent(pct)}%` : '--%';
    const tooltipText = `${label}: ${description}${formattedDate ? ` (${formattedDate})` : ''} · ${percentLabel}${activeStatusLabel ? ` · ${activeStatusLabel}` : ''}`;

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
              style={{ width: `${pct}%`, backgroundColor: barColor }}
            />
          </div>
          <span
            className="min-w-[44px] shrink-0 text-right font-mono text-[11px] font-bold tabular-nums whitespace-nowrap"
            style={{ color: barColor }}
          >
            {percentLabel}
          </span>
        </div>
      </StudioTooltip>
    );
  };

const MissingGroupRow: React.FC<{ label: string; description: string; isError: boolean }> = ({ label, description, isError }) => (
  <div className="flex h-11 w-full items-center justify-between">
    <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-2">
      <span className="text-[12px] font-semibold" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
        {label}
      </span>
      <span
        className="truncate text-[11px]"
        style={{
          color: isError
            ? 'var(--studio-text-error, #7F1D1D)'
            : 'var(--md-sys-color-on-surface-variant, #475569)',
        }}
      >
        {description}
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
);

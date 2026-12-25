import React from 'react';
import type { ModelQuotaInfo } from '../../../types';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioCircularGauge } from '../components/StudioCircularGauge';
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
import type {
  AccountCardFeatureModelsMode,
  AccountCardQuotaStyle,
  AccountCardResetTimeMode,
} from '../../../domain/quota/cardViewConfig';
import {
  formatCompactFeatureLabel,
  formatFeatureCapabilityTooltip,
  type FeatureModelCapability,
} from '../../../domain/quota/modelCapabilities';
import type { AccountModelAvailability } from '../../../domain/quota/accountModelAvailability';
import { FeatureCapabilityBadges, ModelStatusDot } from './AccountCardBadges';

function resolveResetSubline(
  quota: ModelQuotaInfo,
  resetTimeMode: AccountCardResetTimeMode,
  blockingWeekly: ModelQuotaInfo | null | undefined,
  t: ReturnType<typeof useTranslation>['t'],
): { description: string; formattedDate: string | null } | null {
  if (resetTimeMode === 'hidden') return null;
  let [description, formattedDate] = resetDisplayText(quota, t);
  if (blockingWeekly && !formattedDate) {
    const countdown = formattedCountdown(blockingWeekly, t);
    description = countdown ? t('accountsQuotaWaitWeeklyReset', { countdown }) : t('accountsQuotaResetSoon');
  }
  return {
    description,
    formattedDate: resetTimeMode === 'full' ? formattedDate : null,
  };
}

/** 单条环形配额行 */
const RingQuotaRow: React.FC<{
  title: string;
  quota: ModelQuotaInfo;
  blockingWeekly?: ModelQuotaInfo | null;
  resetTimeMode: AccountCardResetTimeMode;
  compact: boolean;
  isDark: boolean;
  liveTip?: string | null;
}> = ({ title, quota, blockingWeekly, resetTimeMode, compact, isDark, liveTip }) => {
  const { t } = useTranslation();
  const pct = resolveQuotaPercent(quota);
  const barColor = blockingWeekly ? 'var(--studio-text-muted)' : quotaColorVar(pct);
  const resetSubline = resolveResetSubline(quota, resetTimeMode, blockingWeekly, t);
  const showSubline = resetSubline !== null;

  const row = (
    <div className={`flex w-full items-center justify-between ${showSubline ? (compact ? 'min-h-[38px]' : 'h-11') : 'h-7'}`}>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-1">
        <div className="flex items-center gap-1">
          <span
            title={title}
            className="text-[12px] font-medium"
            style={{ color: 'var(--md-sys-color-on-surface-variant)' }}
          >
            {title}
          </span>
          {blockingWeekly && (
            <span
              className="rounded-[3px] border px-1 text-[10px] font-medium leading-[14px]"
              style={{
                backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 50 : 80}%, transparent)`,
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
                color: 'var(--studio-text-muted)',
              }}
            >
              {t('accountsQuotaWeeklyExhaustedBadge')}
            </span>
          )}
        </div>
        {resetSubline && (
          <span
            className="truncate text-[11px] leading-tight"
            style={{
              color: blockingWeekly
                ? 'var(--studio-text-muted)'
                : 'var(--md-sys-color-on-surface-variant)',
            }}
          >
            {resetSubline.description}
            {resetSubline.formattedDate && (
              <span className="font-mono" style={{ color: 'var(--studio-text-muted)' }}>
                {' '}
                ({resetSubline.formattedDate})
              </span>
            )}
          </span>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-1.5">
        <span
          className={`text-right font-mono font-bold tabular-nums whitespace-nowrap ${
            compact ? 'min-w-[50px] text-[13.5px]' : 'min-w-[64px] text-[15.5px]'
          }`}
          style={{ color: barColor }}
        >
          {formatQuotaPercent(pct)}%
        </span>
        <StudioCircularGauge
          percentage={pct}
          barColor={barColor}
          size={compact ? 20 : 24}
          strokeWidth={compact ? 3.4 : 4}
        />
      </div>
    </div>
  );
  return liveTip ? <StudioTooltip text={liveTip} position="below" className="w-full">{row}</StudioTooltip> : row;
};

const MissingQuotaRow: React.FC<{
  label: string;
  description: string;
  isError?: boolean;
  hideSubline?: boolean;
  compact?: boolean;
}> = ({ label, description, isError = false, hideSubline = false, compact = false }) => (
  <div className={`flex w-full items-center justify-between ${hideSubline ? 'h-7' : compact ? 'min-h-[38px]' : 'h-11'}`}>
    <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-2">
      <span className="text-[12px] font-semibold" style={{ color: 'var(--studio-text-muted)' }}>
        {label}
      </span>
      {!hideSubline && (
        <span
          className="truncate text-[11px]"
          style={{
            color: isError ? 'var(--studio-text-error)' : 'var(--studio-text-muted)',
          }}
        >
          {description}
        </span>
      )}
    </div>
    <div className="flex shrink-0 items-center gap-1.5">
      <span
        className={`text-right font-mono font-bold tabular-nums whitespace-nowrap ${
          compact ? 'min-w-[50px] text-[13.5px]' : 'min-w-[64px] text-[15.5px]'
        }`}
        style={{ color: 'var(--studio-text-muted)' }}
      >
        --%
      </span>
      <StudioCircularGauge percentage={0} barColor="transparent" size={compact ? 20 : 24} strokeWidth={compact ? 3.4 : 4} />
    </div>
  </div>
);

/** 条形配额行（重置时间隐藏时保持单行 16px；开启倒计时/完整时自动切换双行微结构防爆行） */
const CompactQuotaBar: React.FC<{
  label: string;
  quota: ModelQuotaInfo | null;
  blockingWeekly?: ModelQuotaInfo | null;
  resetTimeMode?: AccountCardResetTimeMode;
  activeColor?: string;
  activeStatusLabel?: string;
  liveTip?: string | null;
}> = ({ label, quota, blockingWeekly, resetTimeMode = 'hidden', activeColor, activeStatusLabel, liveTip }) => {
  const { t } = useTranslation();
  const pct = resolveQuotaPercent(quota);
  const barColor = !quota || blockingWeekly ? 'var(--studio-text-muted)' : quotaColorVar(pct);
  const [fullDesc, fullDate] = quota ? resetDisplayText(quota, t) : [t('accountsQuotaUnknown'), null];
  const percentLabel = quota ? `${formatQuotaPercent(pct)}%` : '--%';
  const baseTip = `${label}: ${fullDesc}${fullDate ? ` (${fullDate})` : ''} · ${percentLabel}${activeStatusLabel ? ` · ${activeStatusLabel}` : ''}`;
  const tooltipText = liveTip ? `${baseTip}\n${liveTip}` : baseTip;
  const resetSubline = quota ? resolveResetSubline(quota, resetTimeMode, blockingWeekly, t) : null;

  return (
    <StudioTooltip text={tooltipText} position="below" className="w-full">
      <div className="flex w-full cursor-pointer flex-col gap-0.5">
        <div className="flex h-4 w-full items-center gap-2">
          <span
            className={`flex w-11 shrink-0 items-center gap-1 text-[11px] ${activeColor ? 'font-semibold' : 'font-medium'}`}
            style={{ color: activeColor ?? 'var(--studio-text-secondary)' }}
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
        {resetSubline && (
          <div
            className="truncate pl-[52px] text-[11px] leading-[14px]"
            style={{ color: 'var(--studio-text-muted)' }}
          >
            {resetSubline.description}
            {resetSubline.formattedDate && (
              <span className="font-mono"> · {resetSubline.formattedDate}</span>
            )}
          </div>
        )}
      </div>
    </StudioTooltip>
  );
};

/** 特性模型单行摘要微粒（悬停展示全量模型权限明细） */
const FeatureCapabilitySummaryChip: React.FC<{
  features: FeatureModelCapability[];
  isDark: boolean;
}> = ({ features, isDark }) => {
  const { t } = useTranslation();
  if (features.length === 0) return null;

  const okCount = features.filter((f) => f.status === 'supported').length;
  const issueCount = features.length - okCount;
  const dotBg =
    okCount === 0
      ? 'var(--studio-badge-error-dot)'
      : issueCount > 0
        ? 'var(--studio-badge-warning-dot)'
        : 'var(--studio-badge-success-dot)';
  const label =
    issueCount === 0
      ? t('accountsFeatureSummaryAvailable', { count: okCount })
      : okCount === 0
        ? t('accountsFeatureSummaryUnavailable', { count: issueCount })
        : t('accountsFeatureSummaryMixed', { ok: okCount, issue: issueCount });
  const tooltip = features
    .map((f) => {
      const marker = f.status === 'supported' ? '●' : f.status === 'notice' ? '◐' : '○';
      return `${marker} ${formatFeatureCapabilityTooltip(f)} (${formatCompactFeatureLabel(f)})`;
    })
    .join('\n');

  return (
    <div className="flex min-h-[22px] w-full items-center">
      <StudioTooltip text={tooltip} position="below" maxWidth={320} className="max-w-full">
        <span
          className="inline-flex h-[22px] max-w-full cursor-help items-center gap-1.5 rounded-md border px-2 text-[11px] font-medium leading-none whitespace-nowrap select-none"
          style={{
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 56 : 70}%, transparent)`,
            color: 'var(--md-sys-color-on-surface)',
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 36 : 45}%, transparent)`,
          }}
        >
          <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: dotBg }} />
          <span className="truncate">{label}</span>
        </span>
      </StudioTooltip>
    </div>
  );
};

const QuotaFamilyHeader: React.FC<{
  familyLabel: string;
  hasQuotaGroup: boolean;
  compact: boolean;
  modelTab: AccountModelTab;
  availability: AccountModelAvailability;
  isDark: boolean;
  onScreenClaude?: (() => void) | null;
  headerTrailing?: React.ReactNode;
}> = ({
  familyLabel,
  hasQuotaGroup,
  compact,
  modelTab,
  availability,
  isDark,
  onScreenClaude,
  headerTrailing,
}) => {
  const { t } = useTranslation();
  const canScreen = modelTab === 'CLAUDE' && Boolean(onScreenClaude);
  return (
    <div className="flex h-6 w-full items-center justify-between gap-1.5">
      <div className="flex min-w-0 items-center gap-1.5">
        <span
          className={compact ? 'text-[12.5px] font-bold' : 'text-[14px] font-bold'}
          style={{
            color: hasQuotaGroup
              ? 'var(--md-sys-color-on-surface)'
              : 'var(--studio-text-muted)',
          }}
        >
          {t('accountsModelFamily', { label: familyLabel })}
        </span>
        <button
          type="button"
          onClick={(e) => {
            if (canScreen) {
              e.stopPropagation();
              onScreenClaude?.();
            }
          }}
          className={`inline-flex items-center ${
            canScreen
              ? 'cursor-pointer transition-transform hover:scale-105 active:scale-95'
              : 'cursor-default'
          }`}
          title={canScreen ? t('claudeScreeningTitle') : undefined}
        >
          <ModelStatusDot availability={availability} modelFamily={familyLabel} isDark={isDark} />
        </button>
      </div>
      {headerTrailing && <div className="flex shrink-0 items-center gap-1">{headerTrailing}</div>}
    </div>
  );
};

/** 统一配额与特性能力区块（响应环形/条形、重置时间、调度行显隐、特性模型三态） */
export const RingQuotaMatrixBlock: React.FC<{
  hasQuotaGroup: boolean;
  fiveHour: ModelQuotaInfo | null;
  weekly: ModelQuotaInfo | null;
  fiveHourLiveTip?: string | null;
  weeklyLiveTip?: string | null;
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
  showRuntimeRow?: boolean;
  quotaStyle?: AccountCardQuotaStyle;
  resetTimeMode?: AccountCardResetTimeMode;
  featureModelsMode?: AccountCardFeatureModelsMode;
  compact?: boolean;
  activeColor?: string;
  activeStatusLabel?: string;
}> = ({
  hasQuotaGroup,
  fiveHour,
  weekly,
  fiveHourLiveTip,
  weeklyLiveTip,
  isDark,
  modelTab,
  isRefreshing,
  availability,
  isForbidden,
  isError,
  statusLabel,
  headerTrailing,
  features = [],
  onScreenClaude,
  showRuntimeRow = true,
  quotaStyle = 'ring',
  resetTimeMode = 'countdown',
  featureModelsMode = 'summary',
  compact = false,
  activeColor,
  activeStatusLabel,
}) => {
  const { t } = useTranslation();
  const familyLabel = modelTab === 'GEMINI' ? 'Gemini' : 'Claude';
  const blockingWeekly = isQuotaTrulyExhausted(weekly) ? weekly : null;
  const fallbackStatus =
    statusLabel ||
    t(isForbidden ? 'accountsQuotaRestricted' : isError ? 'accountsQuotaFetchFailed' : 'accountsNoQuotaData');

  const renderRingRow = (
    label: string,
    quota: ModelQuotaInfo | null,
    blocking?: ModelQuotaInfo | null,
    liveTip?: string | null,
  ) => {
    if (quota) {
      return (
        <RingQuotaRow
          title={label}
          quota={quota}
          blockingWeekly={blocking}
          resetTimeMode={resetTimeMode}
          compact={compact}
          isDark={isDark}
          liveTip={liveTip}
        />
      );
    }
    return (
      <MissingQuotaRow
        label={label}
        description={hasQuotaGroup ? t('accountsNoQuotaData') : isRefreshing ? t('accountsFetchingQuota') : fallbackStatus}
        isError={!hasQuotaGroup && (isForbidden || isError)}
        hideSubline={resetTimeMode === 'hidden'}
        compact={compact}
      />
    );
  };

  return (
    <div className={`flex w-full flex-col ${compact ? 'gap-1.5' : 'gap-1.5 py-0.5'}`}>
      {showRuntimeRow && (
        <QuotaFamilyHeader
          familyLabel={familyLabel}
          hasQuotaGroup={hasQuotaGroup}
          compact={compact}
          modelTab={modelTab}
          availability={availability}
          isDark={isDark}
          onScreenClaude={onScreenClaude}
          headerTrailing={headerTrailing}
        />
      )}

      {quotaStyle === 'bar' ? (
        <QuotaBars
          fiveHour={fiveHour}
          weekly={weekly}
          fiveHourLiveTip={fiveHourLiveTip}
          weeklyLiveTip={weeklyLiveTip}
          blockingWeekly={blockingWeekly}
          resetTimeMode={resetTimeMode}
          activeColor={activeColor}
          activeStatusLabel={activeStatusLabel}
        />
      ) : (
        <>
          {renderRingRow(t('accountsQuotaFiveHour'), fiveHour, blockingWeekly, fiveHourLiveTip)}
          {renderRingRow(t('accountsQuotaWeekly'), weekly, null, weeklyLiveTip)}
        </>
      )}

      <QuotaFeatures mode={featureModelsMode} features={features} isDark={isDark} />
    </div>
  );
};

function QuotaFeatures({ mode, features, isDark }: {
  mode: AccountCardFeatureModelsMode;
  features: FeatureModelCapability[];
  isDark: boolean;
}) {
  const { t } = useTranslation();
  if (mode !== 'all' && (mode !== 'summary' || !features.length)) return null;
  return (
    <div className="pt-0.5">
      {mode === 'all' ? (
        <FeatureCapabilityBadges features={features} isDark={isDark} emptyLabel={t('accountsNoFeatureModels')} />
      ) : (
        <FeatureCapabilitySummaryChip features={features} isDark={isDark} />
      )}
    </div>
  );
}

function QuotaBars({ fiveHour, weekly, fiveHourLiveTip, weeklyLiveTip, blockingWeekly, resetTimeMode, activeColor, activeStatusLabel }:
  Pick<React.ComponentProps<typeof RingQuotaMatrixBlock>, 'fiveHour' | 'weekly' | 'fiveHourLiveTip' | 'weeklyLiveTip' | 'activeColor' | 'activeStatusLabel'> & {
    blockingWeekly: ModelQuotaInfo | null;
    resetTimeMode: AccountCardResetTimeMode;
  }
) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-1.5 py-0.5">
      <CompactQuotaBar
        label={t('accountsQuotaFiveHourShort')}
        quota={fiveHour}
        blockingWeekly={blockingWeekly}
        resetTimeMode={resetTimeMode}
        activeColor={activeStatusLabel ? activeColor : undefined}
        activeStatusLabel={activeStatusLabel}
        liveTip={fiveHourLiveTip}
      />
      <CompactQuotaBar
        label={t('accountsQuotaWeeklyShort')}
        quota={weekly}
        resetTimeMode={resetTimeMode}
        liveTip={weeklyLiveTip}
      />
    </div>
  );
}

import React, { useMemo } from 'react';
import { CircleHelp, Filter, Settings } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../../types';
import {
  formatPoolCapacityNumber,
  formatPoolCapacityPercent,
  resolvePrimaryFiveHourQuota,
  formatQuotaPercent,
  formattedCountdown,
  quotaColorVar,
  type PoolFamilyQuotaSummary,
  type PoolTierBreakdown,
  type PoolWindowQuota,
  type UltraTierPreference,
} from '../../../domain/quota/types';
import { PoolQuotaMemberList } from './PoolQuotaMemberList';

interface PoolQuotaPanelProps {
  summaries: PoolFamilyQuotaSummary[];
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  panelFamily: 'gemini' | 'claude';
  onSelectPanelFamily: (family: 'gemini' | 'claude') => void;
  relayEnabled: boolean;
  candidateMinPercent: number;
  isPrivacyMode?: boolean;
  isDark: boolean;
  canFilterPool?: boolean;
  isPoolFilterActive?: boolean;
  servingAccountIdsByFamily?: Partial<Record<'gemini' | 'claude', ReadonlySet<string>>>;
  onFilterPool?: (() => void) | null;
  onOpenSettings?: (() => void) | null;
  onSelectUltraTier?: ((acc: AccountInfo, ultraTier: UltraTierPreference) => void) | null;
  onOpenQuotaValue?: ((opts?: { family?: 'claude' | 'gemini' }) => void) | null;
  onClose: () => void;
}

function formatTierBreakdownParts(
  b: PoolTierBreakdown,
  formatItem: (count: number, tier: string) => string,
): string[] {
  const parts: string[] = [];
  if (b.ultra20x > 0) parts.push(formatItem(b.ultra20x, 'Ultra 20x'));
  if (b.ultra5x > 0) parts.push(formatItem(b.ultra5x, 'Ultra 5x'));
  if (b.enterprise > 0) parts.push(formatItem(b.enterprise, 'Enterprise'));
  if (b.pro > 0) parts.push(formatItem(b.pro, 'Pro'));
  if (b.free > 0) parts.push(formatItem(b.free, 'Free'));
  return parts;
}

const PoolQuotaPanelHeader: React.FC<{
  hasGemini: boolean;
  hasClaude: boolean;
  effectiveFamily: 'gemini' | 'claude';
  relayEnabled: boolean;
  onSelectPanelFamily: (family: 'gemini' | 'claude') => void;
}> = ({ hasGemini, hasClaude, effectiveFamily, relayEnabled, onSelectPanelFamily }) => {
  const { t } = useTranslation();
  const singleFamilyDot = effectiveFamily === 'claude'
    ? 'var(--studio-brand-claude)'
    : 'var(--studio-brand-gemini)';

  return (
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-2">
        <span className="text-[13px] font-bold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
          {t('accountsPoolQuotaOverview')}
        </span>
        {hasGemini && hasClaude ? (
          <div
            className="inline-flex items-center rounded-md border p-0.5 text-[11px] font-semibold"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
            }}
          >
            {(['gemini', 'claude'] as const).map((fam) => {
              const selected = effectiveFamily === fam;
              const dotColor = fam === 'claude' ? 'var(--studio-brand-claude)' : 'var(--studio-brand-gemini)';
              return (
                <button
                  key={fam}
                  type="button"
                  onClick={() => onSelectPanelFamily(fam)}
                  className={`inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 transition-colors ${
                    selected
                      ? 'bg-[var(--md-sys-color-surface)] text-[var(--md-sys-color-on-surface)] shadow-2xs'
                      : 'text-[var(--studio-text-secondary)] hover:text-[var(--md-sys-color-on-surface)]'
                  }`}
                >
                  <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: dotColor }} />
                  <span>{fam === 'claude' ? 'Claude' : 'Gemini'}</span>
                </button>
              );
            })}
          </div>
        ) : (
          <span
            className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-semibold"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 50%, transparent)',
              color: 'var(--studio-text-secondary)',
            }}
          >
            <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: singleFamilyDot }} />
            <span>{effectiveFamily === 'claude' ? 'Claude' : 'Gemini'}</span>
          </span>
        )}
      </div>

      <div className="flex items-center gap-1.5">
        <StudioTooltip text={t('accountsPoolQuotaKnownOnly')} position="below" maxWidth={290}>
          <span
            className="inline-flex h-5 w-5 cursor-help items-center justify-center rounded-full transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--studio-text-muted)' }}
            aria-label={t('accountsPoolQuotaKnownOnly')}
          >
            <CircleHelp size={13} />
          </span>
        </StudioTooltip>
        <span
          className="rounded-full px-1.5 py-0.5 text-[10.5px] font-semibold leading-none"
          style={
            relayEnabled
              ? {
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
                  color: 'var(--studio-text-accent)',
                }
              : {
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                  color: 'var(--studio-text-secondary)',
                }
          }
        >
          {t(relayEnabled ? 'accountsPoolQuotaStatusActive' : 'accountsPoolQuotaStatusPaused')}
        </span>
      </div>
    </div>
  );
};

function buildWindowWarnings(
  quota: PoolWindowQuota | null,
  exhaustedKey: 'accountsPoolQuotaFiveHourExhaustedCount' | 'accountsPoolQuotaWeeklyExhaustedCount',
  candidateMinPercent: number,
  t: ReturnType<typeof useTranslation>['t'],
) {
  const warnings: { text: string; tone: 'error' | 'warning' }[] = [];
  if (!quota) return warnings;
  if (quota.weeklyLockedAccounts > 0) {
    warnings.push({ text: t('accountsPoolQuotaWeeklyLockedCount', { count: quota.weeklyLockedAccounts }), tone: 'error' });
  }
  if (quota.exhaustedAccounts > 0) {
    warnings.push({ text: t(exhaustedKey, { count: quota.exhaustedAccounts }), tone: 'error' });
  }
  if (quota.belowThresholdAccounts > 0) {
    warnings.push({
      text: t('accountsPoolQuotaBelowThresholdCount', { count: quota.belowThresholdAccounts, threshold: candidateMinPercent }),
      tone: 'warning',
    });
  }
  return warnings;
}

function WindowCapacity({ label, quota, percent, barColor }: {
  label: string;
  quota: PoolWindowQuota | null;
  percent: number;
  barColor: string;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-baseline justify-between gap-2">
      <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
        {label}
      </span>
      {quota ? (
        <StudioTooltip
          text={t('accountsPoolQuotaRatioTooltip', { percent: formatQuotaPercent(percent) })}
          position="above"
        >
          <div className="flex items-baseline gap-1 font-mono tabular-nums">
            <span className="text-[14px] font-bold" style={{ color: barColor }}>
              {formatPoolCapacityPercent(quota)}%
            </span>
            <span className="text-[11px] font-medium" style={{ color: 'var(--studio-text-muted)' }}>
              / {formatPoolCapacityNumber(quota.totalCapacityPercent)}%
            </span>
          </div>
        </StudioTooltip>
      ) : (
        <span className="font-mono text-[13.5px] font-bold tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
          --
        </span>
      )}
    </div>
  );
}

function PoolWindowRow({
  label,
  quota,
  exhaustedKey,
  candidateMinPercent,
  emptyHint,
}: {
  label: string;
  quota: PoolWindowQuota | null;
  exhaustedKey: 'accountsPoolQuotaFiveHourExhaustedCount' | 'accountsPoolQuotaWeeklyExhaustedCount';
  candidateMinPercent: number;
  emptyHint?: string;
}) {
  const { t } = useTranslation();
  const pct = quota?.overallPercentage ?? 0;
  const barColor = quota ? quotaColorVar(pct) : 'transparent';
  const resetCountdown = quota?.earliestResetAt
    ? formattedCountdown({ resetTimeEpochSeconds: quota.earliestResetAt } as ModelQuotaInfo, t)
    : null;
  const warnings = buildWindowWarnings(quota, exhaustedKey, candidateMinPercent, t);

  return (
    <div className="flex flex-col gap-1.5">
      <WindowCapacity label={label} quota={quota} percent={pct} barColor={barColor} />

      <div
        className="relative h-1.5 w-full overflow-hidden rounded-full"
        style={{ backgroundColor: 'var(--md-sys-color-surface-variant)' }}
      >
        <div
          className="h-full rounded-full transition-all duration-300 motion-reduce:transition-none"
          style={{ width: `${pct}%`, backgroundColor: barColor }}
        />
      </div>

      {!quota && emptyHint ? (
        <span className="text-[11px]" style={{ color: 'var(--studio-text-muted)' }}>
          {emptyHint}
        </span>
      ) : (warnings.length > 0 || resetCountdown) ? (
        <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 text-[11px]">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
            {warnings.map((w) => (
              <span
                key={w.text}
                style={{
                  color: w.tone === 'error' ? 'var(--studio-text-error)' : 'var(--studio-text-warning)',
                }}
              >
                {w.text}
              </span>
            ))}
          </div>
          {resetCountdown && (
            <span className="font-mono text-[10.5px] tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
              {t('accountsPoolQuotaEarliestReset', { countdown: resetCountdown })}
            </span>
          )}
        </div>
      ) : null}
    </div>
  );
}

const PoolQuotaPanelFooter: React.FC<{
  canFilterPool: boolean;
  isPoolFilterActive: boolean;
  effectiveFamily: 'gemini' | 'claude';
  onFilterPool?: (() => void) | null;
  onOpenSettings?: (() => void) | null;
  onOpenQuotaValue?: ((opts?: { family?: 'claude' | 'gemini' }) => void) | null;
  onClose: () => void;
}> = ({ canFilterPool, isPoolFilterActive, effectiveFamily, onFilterPool, onOpenSettings, onOpenQuotaValue, onClose }) => {
  const { t } = useTranslation();
  if (!onOpenSettings && !(canFilterPool && onFilterPool) && !onOpenQuotaValue) return null;
  return (
    <div className="flex flex-col gap-1.5">
      {onOpenQuotaValue && (
        <button
          type="button"
          onClick={() => { onClose(); onOpenQuotaValue({ family: effectiveFamily }); }}
          className="flex w-full cursor-pointer items-center justify-between rounded-lg px-2 py-1 text-[11.5px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]"
          style={{ color: 'var(--studio-text-accent)' }}
        >
          <span>{t('accountsPoolQuotaViewEstimatesLink')}</span>
          <span aria-hidden="true">→</span>
        </button>
      )}
      {(onOpenSettings || (canFilterPool && onFilterPool)) && (
        <div
          className="flex items-center justify-between gap-2 border-t pt-2"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)' }}
        >
          {canFilterPool && onFilterPool ? (
            <button
              type="button"
              onClick={() => {
                onClose();
                onFilterPool();
              }}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-1 text-[11.5px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
              style={{ color: 'var(--studio-text-secondary)' }}
            >
              <Filter size={12} />
              <span>{t(isPoolFilterActive ? 'accountsPoolQuotaShowAllBtn' : 'accountsPoolQuotaFilterPoolBtn')}</span>
            </button>
          ) : (
            <span />
          )}

          {onOpenSettings && (
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenSettings();
              }}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-1 text-[11.5px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
              style={{ color: 'var(--studio-text-accent)' }}
            >
              <Settings size={12} />
              <span>{t('accountsPoolQuotaConfigureMembersBtn')}</span>
            </button>
          )}
        </div>
      )}
    </div>
  );
};

const PoolQuotaBreakdownBar: React.FC<{
  summary: PoolFamilyQuotaSummary;
  isDark: boolean;
}> = ({ summary, isDark }) => {
  const { t, language } = useTranslation();
  const sep = language === 'en-US' ? ', ' : '、';
  const breakdownParts = formatTierBreakdownParts(summary.tierBreakdown, (count, tier) =>
    t('accountsPoolQuotaTierCountItem', { count, tier }),
  );
  const { schedulableMembers: ready, totalPoolMembers: total } = summary;
  const isNoBackup = ready === 1 && total >= 2;
  const readinessText = isNoBackup
    ? t('accountsPoolQuotaSchedulableSingle', { ready, total })
    : t('accountsPoolQuotaSchedulableCount', { ready, total });
  const readinessColor =
    ready === 0
      ? 'var(--studio-text-error)'
      : ready < total
        ? 'var(--studio-text-warning)'
        : 'var(--studio-text-success)';

  return (
    <div
      className="flex flex-col gap-1 rounded-lg px-2.5 py-2 text-[11px]"
      style={{
        backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 42 : 62}%, transparent)`,
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="truncate font-medium" style={{ color: 'var(--md-sys-color-on-surface)' }}>
          {breakdownParts.length > 0
            ? breakdownParts.join(sep)
            : t('accountsPoolQuotaSampleCount', { count: total })}
          {summary.unsyncedMembers > 0
            ? `（${t('accountsPoolQuotaUnsyncedCount', { count: summary.unsyncedMembers })}）`
            : ''}
        </span>
        <span className="shrink-0 font-mono text-[11px] font-semibold tabular-nums" style={{ color: readinessColor }}>
          {readinessText}
        </span>
      </div>
      {summary.totalCapacityPercent > 0 && (
        <span className="text-[10.5px] tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
          {summary.effectiveThreshold > 0
            ? t('accountsPoolQuotaSchedulableUnitHint', {
                threshold: summary.effectiveThreshold,
                percent: formatPoolCapacityNumber(summary.schedulableCapacityPercent),
              })
            : t('accountsPoolQuotaUnitHint', {
                percent: formatPoolCapacityNumber(summary.totalCapacityPercent),
              })}
        </span>
      )}
    </div>
  );
};

export const PoolQuotaPanelContent: React.FC<PoolQuotaPanelProps> = (props) => {
  const {
    summaries, accounts, quotas, panelFamily, onSelectPanelFamily, relayEnabled,
    candidateMinPercent, isPrivacyMode = false, isDark, canFilterPool = false,
    isPoolFilterActive = false, servingAccountIdsByFamily, onFilterPool,
    onOpenSettings, onSelectUltraTier, onOpenQuotaValue, onClose,
  } = props;
  const { t } = useTranslation();
  const hasGemini = summaries.some((s) => s.family === 'gemini');
  const hasClaude = summaries.some((s) => s.family === 'claude');
  const effectiveFamily =
    panelFamily === 'claude' && !hasClaude && hasGemini ? 'gemini' : panelFamily;
  const summary = summaries.find((s) => s.family === effectiveFamily) ?? null;

  const accountsById = useMemo(
    () => new Map(accounts.map((acc) => [acc.id, acc])),
    [accounts],
  );
  const primaryFiveHour = resolvePrimaryFiveHourQuota(summary);
  const weekly = summary?.weekly ?? null;

  return (
    <div className="flex flex-col gap-3">
      <PoolQuotaPanelHeader
        hasGemini={hasGemini}
        hasClaude={hasClaude}
        effectiveFamily={effectiveFamily}
        relayEnabled={relayEnabled}
        onSelectPanelFamily={onSelectPanelFamily}
      />

      {!relayEnabled && (
        <div
          className="rounded-lg border px-2.5 py-1.5 text-[11px]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 45%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          {t('accountsPoolQuotaPausedBanner')}
        </div>
      )}

      {!summary ? (
        <span className="py-2 text-[12px]" style={{ color: 'var(--studio-text-muted)' }}>
          {t('accountsPoolNoQuotaSnapshot')}
        </span>
      ) : (
        <>
          <PoolQuotaBreakdownBar summary={summary} isDark={isDark} />

          <div className="flex flex-col gap-3">
            <PoolWindowRow
              label={t('accountsPoolQuotaFiveHourEffectiveLabel')}
              quota={primaryFiveHour}
              exhaustedKey="accountsPoolQuotaFiveHourExhaustedCount"
              candidateMinPercent={candidateMinPercent}
              emptyHint={weekly ? t('accountsPoolQuotaFreeOnlyFiveHourHint') : undefined}
            />
            <PoolWindowRow
              label={t('accountsPoolQuotaWeeklyFullLabel')}
              quota={weekly}
              exhaustedKey="accountsPoolQuotaWeeklyExhaustedCount"
              candidateMinPercent={candidateMinPercent}
            />
          </div>

          <PoolQuotaMemberList
            members={summary.members}
            accountsById={accountsById}
            quotas={quotas}
            servingAccountIds={servingAccountIdsByFamily?.[effectiveFamily]}
            isPrivacyMode={isPrivacyMode}
            isDark={isDark}
            onSelectUltraTier={onSelectUltraTier}
          />
        </>
      )}

      <PoolQuotaPanelFooter
        canFilterPool={canFilterPool}
        isPoolFilterActive={isPoolFilterActive}
        effectiveFamily={effectiveFamily}
        onFilterPool={onFilterPool}
        onOpenSettings={onOpenSettings}
        onOpenQuotaValue={onOpenQuotaValue}
        onClose={onClose}
      />
    </div>
  );
};

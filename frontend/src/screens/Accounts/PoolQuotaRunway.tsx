import React, { useState } from 'react';
import { ChevronDownIcon } from '../../components/icons/StudioIcons';
import { StudioTooltip } from '../../components/StudioTooltip';
import { useTranslation } from '../../i18n';
import {
  formatQuotaPercent,
  quotaColorVar,
  type AccountModelTab,
  type PoolFamilyQuotaSummary,
  type PoolWindowQuota
} from '../../domain/quota/types';

/** 单周期微指标（1:1 对齐 PoolWindowCompactIndicator） */
const PoolWindowCompactIndicator: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const percent = quota?.overallPercentage ?? 0;
  const color = quota != null ? quotaColorVar(percent) : 'transparent';
  return (
    <div className="flex items-center gap-1 whitespace-nowrap">
      <span
        className="text-[12px] font-medium"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
      >
        {label}
      </span>
      <span
        className="font-mono text-[13px] font-bold tabular-nums"
        style={{
          color:
            quota != null
              ? color
              : 'var(--studio-text-muted, #4B5B70)',
        }}
      >
        {quota != null ? `${formatQuotaPercent(percent)}%` : '--'}
      </span>
    </div>
  );
};

/** 池配额概览触发器（1:1 对齐 PoolQuotaAction） */
export const PoolQuotaAction: React.FC<{
  summaries: PoolFamilyQuotaSummary[];
  modelTab: AccountModelTab;
  isDark: boolean;
}> = ({ summaries, modelTab, isDark }) => {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);

  const isClaudeActive = modelTab === 'CLAUDE';
  const activeFamily = isClaudeActive ? 'claude' : 'gemini';
  const activeAccent = isClaudeActive
    ? 'var(--studio-brand-claude, #C2410C)'
    : 'var(--studio-brand-gemini, #4338CA)';

  const activeSummary = summaries.find((s) => s.family === activeFamily);
  const fiveHour = activeSummary?.fiveHour ?? activeSummary?.effectiveCapacity ?? null;
  const weekly = activeSummary?.weekly ?? null;
  const argonWeekly = summaries.find((s) => s.family === 'gemini-argon')?.weekly ?? null;

  return (
    <div className="relative max-w-full">
      <StudioTooltip text={t('accountsPoolQuotaTooltip')}>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          className="flex h-7 max-w-full cursor-pointer items-center gap-x-2 rounded-md border px-2 transition-colors hover:brightness-[0.98]"
          style={{
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 35 : 50
              }%, transparent)`,
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 35 : 45
              }%, transparent)`,
          }}
        >
          <span
            className="h-2 w-2 shrink-0 rounded-full transition-colors duration-200"
            style={{ backgroundColor: activeAccent }}
          />
          <PoolWindowCompactIndicator label={t('accountsPoolQuotaFiveHourLabel')} quota={fiveHour} />
          <PoolWindowCompactIndicator label={t('accountsPoolQuotaWeeklyLabel')} quota={weekly} />
          {!isClaudeActive && argonWeekly && (
            <PoolWindowCompactIndicator label={t('accountsPoolArgonWeeklyLabel')} quota={argonWeekly} />
          )}
          <ChevronDownIcon
            size={14}
            style={{ color: 'var(--studio-icon-base, #334155)' }}
          />
        </button>
      </StudioTooltip>

      {open && (
        <div
          className="absolute right-0 top-[calc(100%+6px)] z-[400] w-[min(320px,calc(100vw-32px))] rounded-lg border p-3 shadow-xl"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          <PoolQuotaRunway summaries={summaries} modelTab={modelTab} />
        </div>
      )}
    </div>
  );
};

/** 池配额跑道详情（1:1 对齐 PoolQuotaRunway） */
const PoolQuotaRunway: React.FC<{
  summaries: PoolFamilyQuotaSummary[];
  modelTab: AccountModelTab;
}> = ({ summaries, modelTab }) => {
  const { t } = useTranslation();
  const family = modelTab === 'CLAUDE' ? 'claude' : 'gemini';
  const summary = summaries.find((s) => s.family === family);
  const argon = family === 'gemini' ? summaries.find((s) => s.family === 'gemini-argon') : undefined;

  if (!summary && !argon) {
    return (
      <div className="flex flex-col gap-2">
        <span className="text-[13px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {t('accountsPoolQuotaOverview')}
        </span>
        <span className="text-[12px]" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
          {t('accountsPoolNoQuotaSnapshot')}
        </span>
      </div>
    );
  }

  const rows: {
    label: string;
    quota: PoolWindowQuota | null;
    independent?: boolean;
    exhaustedKey: 'accountsPoolQuotaFiveHourExhaustedCount' | 'accountsPoolQuotaWeeklyExhaustedCount';
  }[] = [
      {
        label: t('accountsPoolQuotaFiveHourFullLabel'),
        quota: summary?.fiveHour ?? null,
        exhaustedKey: 'accountsPoolQuotaFiveHourExhaustedCount',
      },
      {
        label: t('accountsPoolQuotaWeeklyFullLabel'),
        quota: summary?.weekly ?? null,
        exhaustedKey: 'accountsPoolQuotaWeeklyExhaustedCount',
      },
    ];
  if (family === 'gemini' && (argon?.weekly?.validAccounts ?? 0) > 0) {
    rows.push({
      label: t('accountsArgonWeekly'),
      quota: argon?.weekly ?? null,
      independent: true,
      exhaustedKey: 'accountsPoolQuotaWeeklyExhaustedCount',
    });
  }

  return (
    <div className="flex flex-col gap-2.5">
      <span className="text-[13px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {t('accountsPoolQuotaOverview')}
      </span>

      {rows.map(({ label, quota, independent, exhaustedKey }) => (
        <div key={label} className="flex flex-col gap-1">
          <div className="flex items-center justify-between">
            <span
              className="text-[12px] font-medium"
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            >
              {label}
            </span>
            <span
              className="font-mono text-[13px] font-bold tabular-nums"
              style={{
                color: quota ? quotaColorVar(quota.overallPercentage) : 'var(--studio-text-muted, #4B5B70)',
              }}
            >
              {quota ? `${formatQuotaPercent(quota.overallPercentage)}%` : '--'}
            </span>
          </div>
          <div
            className="h-1 w-full overflow-hidden rounded-full"
            style={{ backgroundColor: 'var(--md-sys-color-surface-variant, #F1F5F9)' }}
          >
            <div
              className="h-full rounded-full transition-all duration-300"
              style={{
                width: `${quota?.overallPercentage ?? 0}%`,
                backgroundColor: quota ? quotaColorVar(quota.overallPercentage) : 'transparent',
              }}
            />
          </div>
          <div className="flex items-center justify-between">
            <span className="text-[11px]" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
              {t(independent ? 'accountsPoolArgonIndependentCount' : 'accountsPoolQuotaSampleCount', {
                count: quota?.validAccounts ?? 0,
              })}
            </span>
            {(quota?.exhaustedAccounts ?? 0) > 0 && (
              <span className="text-[11px]" style={{ color: 'var(--studio-text-error, #7F1D1D)' }}>
                {t(exhaustedKey, { count: quota?.exhaustedAccounts ?? 0 })}
              </span>
            )}
          </div>
        </div>
      ))}

      {(argon?.sharedAccounts ?? 0) > 0 && (
        <span className="text-[11px] text-[var(--studio-text-secondary)]">
          {t('accountsPoolArgonSharedCount', { count: argon?.sharedAccounts ?? 0 })}
        </span>
      )}
      <p className="mt-1 border-t border-[var(--md-sys-color-outline-variant)] pt-2 text-[11px] text-[var(--studio-text-muted)]">
        {t('accountsPoolQuotaKnownOnly')}
      </p>
    </div>
  );
};

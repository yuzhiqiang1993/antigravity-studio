import React, { useState } from 'react';
import { ChevronDownIcon } from '../../../components/icons/StudioIcons';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import {
  formatQuotaPercent,
  quotaColorVar,
  type AccountModelTab,
  type PoolFamilyQuotaSummary,
  type PoolWindowQuota
} from '../../../domain/quota/types';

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
        style={{ color: 'var(--md-sys-color-on-surface-variant)' }}
      >
        {label}
      </span>
      <span
        className="font-mono text-[13px] font-bold tabular-nums"
        style={{
          color:
            quota != null
              ? color
              : 'var(--studio-text-muted)',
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
    ? 'var(--studio-brand-claude)'
    : 'var(--studio-brand-gemini)';

  const activeSummary = summaries.find((s) => s.family === activeFamily);
  const fiveHour = activeSummary?.fiveHour ?? activeSummary?.effectiveCapacity ?? null;
  const weekly = activeSummary?.weekly ?? null;

  return (
    <div className="relative max-w-full">
      <StudioTooltip text={t('accountsPoolQuotaTooltip')}>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          className="flex h-7 max-w-full cursor-pointer items-center gap-x-2 rounded-md border px-2 transition-colors hover:brightness-[0.98]"
          style={{
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 35 : 50
              }%, transparent)`,
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 35 : 45
              }%, transparent)`,
          }}
        >
          <span
            className="h-2 w-2 shrink-0 rounded-full transition-colors duration-200"
            style={{ backgroundColor: activeAccent }}
          />
          <PoolWindowCompactIndicator label={t('accountsPoolQuotaFiveHourLabel')} quota={fiveHour} />
          <PoolWindowCompactIndicator label={t('accountsPoolQuotaWeeklyLabel')} quota={weekly} />
          <ChevronDownIcon
            size={14}
            style={{ color: 'var(--studio-icon-base)' }}
          />
        </button>
      </StudioTooltip>

      {open && (
        <div
          className="absolute right-0 top-[calc(100%+6px)] z-[400] w-[min(320px,calc(100vw-32px))] rounded-lg border p-3 shadow-xl"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-high)',
            borderColor: 'var(--md-sys-color-outline-variant)',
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

  if (!summary) {
    return (
      <div className="flex flex-col gap-2">
        <span className="text-[13px] font-bold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
          {t('accountsPoolQuotaOverview')}
        </span>
        <span className="text-[12px]" style={{ color: 'var(--studio-text-muted)' }}>
          {t('accountsPoolNoQuotaSnapshot')}
        </span>
      </div>
    );
  }

  const rows: {
    label: string;
    quota: PoolWindowQuota | null;
    exhaustedKey: 'accountsPoolQuotaFiveHourExhaustedCount' | 'accountsPoolQuotaWeeklyExhaustedCount';
  }[] = [
      {
        label: t('accountsPoolQuotaFiveHourFullLabel'),
        quota: summary.fiveHour ?? null,
        exhaustedKey: 'accountsPoolQuotaFiveHourExhaustedCount',
      },
      {
        label: t('accountsPoolQuotaWeeklyFullLabel'),
        quota: summary.weekly ?? null,
        exhaustedKey: 'accountsPoolQuotaWeeklyExhaustedCount',
      },
    ];

  return (
    <div className="flex flex-col gap-2.5">
      <span className="text-[13px] font-bold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
        {t('accountsPoolQuotaOverview')}
      </span>

      {rows.map(({ label, quota, exhaustedKey }) => (
        <div key={label} className="flex flex-col gap-1">
          <div className="flex items-center justify-between">
            <span
              className="text-[12px] font-medium"
              style={{ color: 'var(--md-sys-color-on-surface-variant)' }}
            >
              {label}
            </span>
            <span
              className="font-mono text-[13px] font-bold tabular-nums"
              style={{
                color: quota ? quotaColorVar(quota.overallPercentage) : 'var(--studio-text-muted)',
              }}
            >
              {quota ? `${formatQuotaPercent(quota.overallPercentage)}%` : '--'}
            </span>
          </div>
          <div
            className="h-1 w-full overflow-hidden rounded-full"
            style={{ backgroundColor: 'var(--md-sys-color-surface-variant)' }}
          >
            <div
              className="h-full rounded-full transition-all duration-300"
              style={{
                width: `${quota?.overallPercentage ?? 0}%`,
                backgroundColor: quota ? quotaColorVar(quota.overallPercentage) : 'transparent',
              }}
            />
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
              {quota && quota.totalWeight > quota.validAccounts
                ? t('accountsPoolQuotaWeightedCount', {
                    count: quota.validAccounts,
                    weight: quota.totalWeight,
                  })
                : t('accountsPoolQuotaSampleCount', {
                    count: quota?.validAccounts ?? 0,
                  })}
            </span>
            {(quota?.exhaustedAccounts ?? 0) > 0 && (
              <span className="text-[11px] shrink-0" style={{ color: 'var(--studio-text-error)' }}>
                {t(exhaustedKey, { count: quota?.exhaustedAccounts ?? 0 })}
              </span>
            )}
          </div>
        </div>
      ))}

      <p className="mt-1 border-t border-[var(--md-sys-color-outline-variant)] pt-2 text-[11px] text-[var(--studio-text-muted)]">
        {t('accountsPoolQuotaKnownOnly')}
      </p>
    </div>
  );
};

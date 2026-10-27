import React, { useMemo, useState } from 'react';
import { Filter, Timer } from 'lucide-react';
import { SettingsIcon, ChevronDownIcon } from '../../components/icons/StudioIcons';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioSwitch } from './StudioForm';
import { StudioDropdownMenu, StudioDropdownMenuItem } from './StudioMenu';
import { StudioCircularGauge } from './StudioCircularGauge';
import { AccountModelTabBar } from './AccountModelTabBar';
import { useTranslation } from '../../i18n';
import { accountPoolStrategyLabel as relayStrategyLabel } from '../../utils/accountPoolStrategy';
export { accountPoolStrategyLabel as relayStrategyLabel } from '../../utils/accountPoolStrategy';
import {
  AccountPoolRelayConfig,
  AccountPoolRelayStrategy,
  ALL_RELAY_STRATEGIES,
  PRESET_CANDIDATE_MIN_PERCENTS,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  calculatePoolQuotaSummaries,
  quotaColorVar,
  type AccountModelTab,
  type PoolFamilyQuotaSummary,
  type PoolWindowQuota,
} from './types';


/** 调度控制中枢：标题 / 调度池 Tab + 开关 + 策略选择胶囊（1:1 对齐 PoolControls） */
const PoolControls: React.FC<{
  relayConfig: AccountPoolRelayConfig;
  onToggleEnabled: (enabled: boolean) => void;
  onSelectStrategy: (strategy: AccountPoolRelayStrategy) => void;
  modelTab: AccountModelTab;
  onSelectModelTab?: (tab: AccountModelTab) => void;
  geminiCount?: number;
  claudeCount?: number;
  isDark: boolean;
  showTitle?: boolean;
}> = ({
  relayConfig,
  onToggleEnabled,
  onSelectStrategy,
  modelTab,
  onSelectModelTab,
  geminiCount,
  claudeCount,
  isDark,
}) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  const isClaudeTab = modelTab === 'CLAUDE';
  const strategyName = relayStrategyLabel(relayConfig.strategy, t);
  const hasClaudeAccounts = (claudeCount ?? 0) > 0;

  const titleText = t('accountsGlobalScheduling');

  const iconAccent = isClaudeTab
    ? 'var(--studio-brand-claude, #C2410C)'
    : 'var(--md-sys-color-primary, #0284C7)';

  const iconContainerColor = relayConfig.enabled
    ? isClaudeTab
      ? `color-mix(in srgb, ${iconAccent} ${isDark ? 25 : 15}%, transparent)`
      : 'var(--md-sys-color-primary-container, #E0F2FE)'
    : `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
        isDark ? 60 : 80
      }%, transparent)`;

  return (
    <div className="flex items-center gap-2">
      {hasClaudeAccounts && onSelectModelTab ? (
        <AccountModelTabBar
          size="xs"
          variant="dispatch"
          selectedTab={modelTab}
          onSelectTab={onSelectModelTab}
          geminiCount={geminiCount ?? 0}
          claudeCount={claudeCount ?? 0}
          isDark={isDark}
        />
      ) : (
        <div className="flex items-center gap-1.5">
          <span
            className="flex h-5 w-5 items-center justify-center rounded-full"
            style={{ backgroundColor: iconContainerColor }}
          >
            <Filter
              size={12}
              style={{
                color: relayConfig.enabled
                  ? iconAccent
                  : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 70%, transparent)',
              }}
            />
          </span>
          <span
            className="truncate text-[12px] font-bold"
            style={{ color: isClaudeTab ? iconAccent : 'var(--md-sys-color-on-surface, #0F172A)' }}
          >
            {titleText}
          </span>
        </div>
      )}

      <StudioSwitch checked={relayConfig.enabled} onCheckedChange={onToggleEnabled}
        label={<span className="sr-only">{t('accountsGlobalScheduling')}</span>} />

      <div className="relative">
        <button
          type="button"
          onClick={() => setMenuOpen(true)}
          className="flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2 text-[12px] font-semibold transition-colors hover:brightness-[0.98]"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        >
          <span className="max-w-[140px] truncate">{strategyName}</span>
          <ChevronDownIcon size={14} style={{ color: 'var(--studio-icon-base, #334155)' }} />
        </button>
        <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={180}>
          {ALL_RELAY_STRATEGIES.map((strategy) => (
            <StudioDropdownMenuItem
              key={strategy}
              text={relayStrategyLabel(strategy, t)}
              isSelected={strategy === relayConfig.strategy}
              showCheckSlot
              onClick={() => {
                setMenuOpen(false);
                onSelectStrategy(strategy);
              }}
            />
          ))}
        </StudioDropdownMenu>
      </div>
    </div>
  );
};

/** 规则配置微按钮（1:1 对齐 PoolSettingsButton） */
const PoolSettingsButton: React.FC<{ onOpenSettings: () => void; isDark: boolean }> = ({
  onOpenSettings,
  isDark,
}) => {
  const { t } = useTranslation();
  return (
    <StudioTooltip text={t('accountsRelayConfigureBtn')}>
      <button
        type="button"
        onClick={onOpenSettings}
        className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-md border transition-colors hover:brightness-[0.97]"
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
            isDark ? 35 : 50
          }%, transparent)`,
          borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
            isDark ? 35 : 45
          }%, transparent)`,
          color: 'var(--studio-icon-base, #334155)',
        }}
      >
        <SettingsIcon size={14} />
      </button>
    </StudioTooltip>
  );
};

/** 换号额度阈值微胶囊（1:1 对齐 PoolThresholdBadge） */
const PoolThresholdBadge: React.FC<{
  relayConfig: AccountPoolRelayConfig;
  onUpdateCandidateMinPercent: (percent: number) => void;
  isDark: boolean;
}> = ({ relayConfig, onUpdateCandidateMinPercent, isDark }) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <StudioTooltip text={t('accountsPoolThresholdTooltip', { percent: relayConfig.candidate_min_percent })}>
      <div className="relative">
        <button
          type="button"
          onClick={() => setMenuOpen(true)}
          className="flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2 transition-colors hover:brightness-[0.98]"
          style={{
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
              isDark ? 45 : 65
            }%, transparent)`,
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
              isDark ? 40 : 50
            }%, transparent)`,
          }}
        >
          <span
            className="text-[12px] font-medium"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            {t('accountsPoolThresholdPrefix')}
          </span>
          <span
            className="flex items-center gap-0.5 rounded border px-1 py-px text-[12px] font-bold"
            style={{
              backgroundColor: `color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) ${
                isDark ? 45 : 65
              }%, transparent)`,
              borderColor: `color-mix(in srgb, var(--studio-status-warning, #92400E) ${
                isDark ? 45 : 35
              }%, transparent)`,
              color: 'var(--studio-status-on-warning-container, #78350F)',
            }}
          >
            {relayConfig.candidate_min_percent}%
            <ChevronDownIcon size={13} />
          </span>
          <span
            className="text-[12px] font-medium"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            {t('accountsPoolThresholdSuffix')}
          </span>
        </button>

        <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={160}>
          {PRESET_CANDIDATE_MIN_PERCENTS.map((pct) => (
            <StudioDropdownMenuItem
              key={pct}
              text={
                pct === DEFAULT_CANDIDATE_MIN_PERCENT
                  ? `${pct}% (${t('accountsPoolThresholdDefaultSuffix')})`
                  : `${pct}%`
              }
              isSelected={pct === relayConfig.candidate_min_percent}
              showCheckSlot
              onClick={() => {
                setMenuOpen(false);
                onUpdateCandidateMinPercent(pct);
              }}
            />
          ))}
        </StudioDropdownMenu>
      </div>
    </StudioTooltip>
  );
};

/** 单周期微指标（1:1 对齐 PoolWindowCompactIndicator） */
const PoolWindowCompactIndicator: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const percent = quota?.overallPercentage ?? 0;
  const color = quota != null ? quotaColorVar(percent) : 'transparent';
  return (
    <div className="flex items-center gap-1">
      <span
        className="text-[11px] font-medium"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
      >
        {label}
      </span>
      <span
        className="font-mono text-[12px] font-bold"
        style={{
          color:
            quota != null
              ? color
              : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 40%, transparent)',
        }}
      >
        {quota != null ? `${percent}%` : '--'}
      </span>
      <StudioCircularGauge
        percentage={quota != null ? percent : 0}
        barColor={color}
        size={14}
        strokeWidth={2}
      />
    </div>
  );
};

/** 池配额概览触发器（1:1 对齐 PoolQuotaAction） */
const PoolQuotaAction: React.FC<{
  summaries: PoolFamilyQuotaSummary[];
  modelTab: AccountModelTab;
  isDark: boolean;
}> = ({ summaries, modelTab, isDark }) => {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);

  const isClaudeActive = modelTab === 'CLAUDE';
  const activeFamily = isClaudeActive ? 'claude' : 'gemini';
  const activeLabel = isClaudeActive ? 'Claude' : 'Gemini';
  const activeAccent = isClaudeActive
    ? 'var(--studio-brand-claude, #C2410C)'
    : 'var(--studio-brand-gemini, #4338CA)';

  const activeSummary = summaries.find((s) => s.family === activeFamily);
  const fiveHour = activeSummary?.fiveHour ?? activeSummary?.effectiveCapacity ?? null;
  const weekly = activeSummary?.weekly ?? null;
  const argonWeekly = summaries.find((s) => s.family === 'gemini-argon')?.weekly ?? null;

  return (
    <div className="relative">
      <StudioTooltip text={t('accountsPoolQuotaTooltip')}>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="flex h-7 cursor-pointer items-center gap-1.5 rounded-md border px-2 transition-colors hover:brightness-[0.98]"
          style={{
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
              isDark ? 35 : 50
            }%, transparent)`,
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
              isDark ? 35 : 45
            }%, transparent)`,
          }}
        >
          <span className="flex items-center gap-1">
            <span
              className="h-[7px] w-[7px] rounded-full"
              style={{ backgroundColor: activeAccent }}
            />
            <span
              className="text-[12px] font-bold"
              style={{ color: 'var(--studio-text-primary, #0F172A)' }}
            >
              {activeLabel}
            </span>
          </span>
          <span
            className="h-3 w-px"
            style={{
              backgroundColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
                isDark ? 35 : 50
              }%, transparent)`,
            }}
          />
          <PoolWindowCompactIndicator label={t('accountsPoolQuotaFiveHourFullLabel')} quota={fiveHour} />
          <PoolWindowCompactIndicator label={t('accountsPoolQuotaWeeklyFullLabel')} quota={weekly} />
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
          className="absolute right-0 top-[calc(100%+6px)] z-[400] w-[320px] rounded-lg border p-3 shadow-xl"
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
        <span className="text-[12px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
          {t('accountsPoolNoQuotaSnapshot')}
        </span>
      </div>
    );
  }

  const rows: { label: string; quota: PoolWindowQuota | null; independent?: boolean }[] = [
    { label: t('accountsPoolQuotaFiveHourFullLabel'), quota: summary?.fiveHour ?? null },
    { label: t('accountsPoolQuotaWeeklyFullLabel'), quota: summary?.weekly ?? null },
  ];
  if (family === 'gemini') {
    rows.push({ label: t('accountsArgonWeekly'), quota: argon?.weekly ?? null, independent: true });
  }

  return (
    <div className="flex flex-col gap-2.5">
      <span className="text-[13px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {t('accountsPoolQuotaOverview')}
      </span>

      {rows.map(({ label, quota, independent }) => (
        <div key={label} className="flex flex-col gap-1">
          <div className="flex items-center justify-between">
            <span
              className="text-[12px] font-medium"
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            >
              {label}
            </span>
            <span
              className="font-mono text-[12px] font-bold"
              style={{
                color: quota ? quotaColorVar(quota.overallPercentage) : 'var(--studio-text-muted, #64748B)',
              }}
            >
              {quota ? `${quota.overallPercentage}%` : '--'}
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
            <span className="text-[11px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
              {t(independent ? 'accountsPoolArgonIndependentCount' : 'accountsPoolQuotaSampleCount', {
                count: quota?.validAccounts ?? 0,
              })}
            </span>
            {(quota?.exhaustedAccounts ?? 0) > 0 && (
              <span className="text-[11px]" style={{ color: 'var(--studio-status-error, #B91C1C)' }}>
                {t('accountsPoolQuotaWeeklyExhaustedCount', { count: quota?.exhaustedAccounts ?? 0 })}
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

/**
 * 账号页调度状态栏（1:1 对齐 CMP `components/AccountPoolDashboard.kt`）
 *
 * 布局：宽度 ≥ 560px 时单行（左控制中枢 + 阈值 + 设置，右配额概览）；
 * 窄屏时自适应双行。
 */
export interface AccountPoolDashboardProps {
  accounts: AccountInfo[];
  poolAccountCount: number;
  quotas: Record<string, AccountQuotaSnapshot>;
  relayConfig: AccountPoolRelayConfig;
  onOpenSettings: () => void;
  onToggleEnabled: (enabled: boolean) => void;
  onSelectStrategy: (strategy: AccountPoolRelayStrategy) => void;
  onUpdateCandidateMinPercent: (percent: number) => void;
  modelTab: AccountModelTab;
  onSelectModelTab?: (tab: AccountModelTab) => void;
  geminiCount?: number;
  claudeCount?: number;
  isDark: boolean;
  containerWidth?: number;
}

export const AccountPoolDashboard: React.FC<AccountPoolDashboardProps> = ({
  accounts,
  poolAccountCount,
  quotas,
  relayConfig,
  onOpenSettings,
  onToggleEnabled,
  onSelectStrategy,
  onUpdateCandidateMinPercent,
  modelTab,
  onSelectModelTab,
  geminiCount,
  claudeCount,
  isDark,
  containerWidth = 1200,
}) => {
  const { t } = useTranslation();

  const summaries = useMemo(
    () =>
      calculatePoolQuotaSummaries(
        accounts,
        quotas,
        new Set(relayConfig.excluded_account_ids || [])
      ),
    [accounts, quotas, relayConfig.excluded_account_ids]
  );

  const isWide = containerWidth >= 560;
  const showTitle = containerWidth >= 420;

  const controls = (
    <PoolControls
      relayConfig={relayConfig}
      onToggleEnabled={onToggleEnabled}
      onSelectStrategy={onSelectStrategy}
      modelTab={modelTab}
      onSelectModelTab={onSelectModelTab}
      geminiCount={geminiCount ?? accounts.length}
      claudeCount={claudeCount ?? 0}
      isDark={isDark}
      showTitle={showTitle}
    />
  );

  const threshold = (
    <PoolThresholdBadge
      relayConfig={relayConfig}
      onUpdateCandidateMinPercent={onUpdateCandidateMinPercent}
      isDark={isDark}
    />
  );

  const settings = <PoolSettingsButton onOpenSettings={onOpenSettings} isDark={isDark} />;
  const poolCount = (
    <span className="shrink-0 whitespace-nowrap text-[11px] text-[var(--studio-text-secondary)]">
      {t('accountsPoolAccountCount', { count: poolAccountCount })}
    </span>
  );
  const quotaAction = <PoolQuotaAction summaries={summaries} modelTab={modelTab} isDark={isDark} />;

  return (
    <div className="flex w-full flex-col gap-1.5 px-4 py-1.5">
      {isWide ? (
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {controls}
            {threshold}
            {settings}
            {poolCount}
          </div>
          {quotaAction}
        </div>
      ) : (
        <>
          <div className="flex w-full flex-wrap items-center justify-between gap-2">
            {controls}
            {quotaAction}
          </div>
          <div className="flex items-center gap-2">
            {threshold}
            {settings}
            {poolCount}
          </div>
        </>
      )}

      {!relayConfig.enabled && (
        <div className="flex items-center gap-1.5">
          <Timer size={12} style={{ color: 'var(--studio-status-warning, #92400E)' }} />
          <span className="text-[11px]" style={{ color: 'var(--studio-status-warning, #92400E)' }}>
            {t('accountsPoolDisabledStatus')}
          </span>
        </div>
      )}
    </div>
  );
};

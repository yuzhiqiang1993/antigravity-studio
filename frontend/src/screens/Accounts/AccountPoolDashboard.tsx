import React, { useMemo, useState } from 'react';
import settings from 'react-useanimations/lib/settings';
import { GitBranch } from 'lucide-react';
import { StudioAnimatedIcon } from '../../components/StudioAnimatedIcon';
import { SettingsIcon, ChevronDownIcon } from '../../components/icons/StudioIcons';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioSwitch } from '../../components/StudioSwitch';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../../components/StudioMenu';
import { AccountModelTabBar } from './AccountModelTabBar';
import { useTranslation } from '../../i18n';
import {
  DEFAULT_ACCOUNT_POOL_STRATEGY,
  accountPoolStrategyLabel as relayStrategyLabel,
} from '../../utils/accountPoolStrategy';
export { accountPoolStrategyLabel as relayStrategyLabel } from '../../utils/accountPoolStrategy';
import { relayDisableReasonTooltipKey, type RelayPoolDisableReason } from '../../domain/quota/accountPoolRelayLogic';
import {
  hasModelDispatchRules,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
} from '../../domain/quota/modelDispatchLogic';
import {
  AccountPoolRelayConfig,
  AccountPoolRelayStrategy,
  ALL_RELAY_STRATEGIES,
  PRESET_CANDIDATE_MIN_PERCENTS,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  calculatePoolQuotaSummaries,
  formatQuotaPercent,
  quotaColorVar,
  type AccountModelTab,
  type PoolFamilyQuotaSummary,
  type PoolWindowQuota,
} from '../../domain/quota/types';


/** 调度控制中枢：标题 / 调度池 Tab + 开关 + 策略选择胶囊（1:1 对齐 PoolControls） */
const PoolControls: React.FC<{
  relayConfig: AccountPoolRelayConfig;
  totalAccountCount: number;
  relayDisableReason?: RelayPoolDisableReason;
  onToggleEnabled: (enabled: boolean) => void;
  onToggleModelDispatch?: (enabled: boolean) => void;
  onSelectStrategy: (strategy: AccountPoolRelayStrategy) => void;
  modelTab: AccountModelTab;
  onSelectModelTab?: (tab: AccountModelTab) => void;
  geminiCount?: number;
  claudeCount?: number;
  isDark: boolean;
}> = ({
  relayConfig,
  totalAccountCount,
  relayDisableReason,
  onToggleEnabled,
  onToggleModelDispatch,
  onSelectStrategy,
  modelTab,
  onSelectModelTab,
  geminiCount,
  claudeCount,
  isDark,
}) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  const activeStrategy = resolveCorePoolStrategy(relayConfig);
  const strategyName = relayStrategyLabel(activeStrategy, t) || relayStrategyLabel(DEFAULT_ACCOUNT_POOL_STRATEGY, t);
  const modelDispatchEnabled = resolveModelDispatchEnabled(relayConfig);
  const dispatchRulesReady = hasModelDispatchRules(relayConfig);
  const modelDispatchTooltip = modelDispatchEnabled
    ? `${t('accountsPoolModelDispatchTooltip')}\n${t('accountsPoolModelDispatchOnDesc', { strategy: strategyName })}`
    : dispatchRulesReady
      ? `${t('accountsPoolModelDispatchTooltip')}\n${t('accountsPoolModelDispatchOffDesc')}`
      : `${t('accountsPoolModelDispatchTooltip')}\n${t('accountsModelDispatchNeedsConfigToast')}`;
  const hasClaudeAccounts = (claudeCount ?? 0) > 0;
  const effectiveDisableReason: RelayPoolDisableReason =
    relayDisableReason !== undefined
      ? relayDisableReason
      : totalAccountCount === 0
        ? 'no_accounts'
        : totalAccountCount < 2
          ? 'single_account'
          : null;
  const insufficientAccounts = effectiveDisableReason !== null;
  const relayEnabled = !insufficientAccounts && relayConfig.enabled;
  const modelDispatchActive = relayEnabled && modelDispatchEnabled;
  const triggerLabel = relayEnabled ? strategyName : t('accountsPoolDisabledStatus');
  const switchDisabledTooltip = effectiveDisableReason
    ? t(relayDisableReasonTooltipKey(effectiveDisableReason))
    : '';
  const triggerTooltip = insufficientAccounts
    ? switchDisabledTooltip
    : modelDispatchActive
      ? `${t('accountsPoolModelDispatchLabel')} · ${t('accountsPoolModelDispatchOnDesc', { strategy: strategyName })}`
      : '';
  const triggerAriaLabel = modelDispatchActive
    ? `${t('accountsGlobalScheduling')}: ${triggerLabel} (${t('accountsPoolModelDispatchLabel')})`
    : `${t('accountsGlobalScheduling')}: ${triggerLabel}`;

  return (
    <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1.5">
      {hasClaudeAccounts && onSelectModelTab ? (
        <div className="flex items-center">
          <AccountModelTabBar
            size="xs"
            selectedTab={modelTab}
            onSelectTab={onSelectModelTab}
            geminiCount={geminiCount ?? 0}
            claudeCount={claudeCount ?? 0}
            isDark={isDark}
          />
          <span aria-hidden="true" className="ml-2 mr-0.5 h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]" />
        </div>
      ) : (
        <span className="whitespace-nowrap text-[12px] font-semibold text-[var(--md-sys-color-on-surface)]">
          {t('accountsGlobalScheduling')}
        </span>
      )}

      <div className="flex items-center">
        <div className="relative">
          <StudioTooltip text={triggerTooltip} enabled={!menuOpen && (insufficientAccounts || modelDispatchActive)}>
            <button
              type="button"
              onClick={() => setMenuOpen(true)}
              aria-label={triggerAriaLabel}
              className="flex h-7 cursor-pointer items-center gap-1.5 rounded-md border px-2 text-[12px] font-semibold transition-colors hover:brightness-[0.98]"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
                color: relayEnabled
                  ? 'var(--md-sys-color-on-surface, #0F172A)'
                  : 'var(--studio-text-muted, #4B5B70)',
              }}
            >
              <span
                aria-hidden="true"
                className="h-1.5 w-1.5 shrink-0 rounded-full"
                style={{
                  backgroundColor: relayEnabled
                    ? 'var(--studio-badge-success-dot, #065F46)'
                    : 'var(--studio-text-muted, #4B5B70)',
                }}
              />
              <span className="max-w-[140px] truncate">{triggerLabel}</span>
              {modelDispatchActive && (
                <GitBranch
                  size={11}
                  aria-hidden="true"
                  className="shrink-0"
                  style={{ color: 'var(--studio-text-accent, #075985)' }}
                />
              )}
              <ChevronDownIcon size={14} style={{ color: 'var(--studio-icon-base, #334155)' }} />
            </button>
          </StudioTooltip>
          <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={224}>
            <StudioTooltip text={switchDisabledTooltip} enabled={insufficientAccounts} className="w-full">
              <div className="mx-1 min-w-0 flex-1 rounded-lg px-2.5 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)]">
                <StudioSwitch
                  checked={relayEnabled}
                  disabled={insufficientAccounts}
                  onCheckedChange={onToggleEnabled}
                  size="sm"
                  className="w-full"
                  label={
                    <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
                      {t('accountsGlobalScheduling')}
                    </span>
                  }
                />
              </div>
            </StudioTooltip>
            {onToggleModelDispatch && (
              <StudioTooltip text={modelDispatchTooltip} position="right" maxWidth={260} className="w-full">
                <div
                  className={`mx-1 min-w-0 flex-1 rounded-lg px-2.5 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)] ${
                    !relayEnabled ? 'opacity-65' : ''
                  }`}
                >
                  <StudioSwitch
                    checked={modelDispatchEnabled}
                    onCheckedChange={(checked) => {
                      if (checked && !dispatchRulesReady) {
                        setMenuOpen(false);
                      }
                      onToggleModelDispatch(checked);
                    }}
                    size="sm"
                    className="w-full"
                    label={
                      <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
                        <GitBranch
                          size={12}
                          aria-hidden="true"
                          style={{
                            color: modelDispatchActive
                              ? 'var(--studio-text-accent, #075985)'
                              : 'var(--studio-text-muted, #4B5B70)',
                          }}
                        />
                        <span>{t('accountsPoolModelDispatchLabel')}</span>
                      </span>
                    }
                  />
                </div>
              </StudioTooltip>
            )}
            <StudioMenuDivider />
            {ALL_RELAY_STRATEGIES.map((strategy) => (
              <StudioDropdownMenuItem
                key={strategy}
                text={relayStrategyLabel(strategy, t)}
                isSelected={strategy === activeStrategy}
                showCheckSlot
                className={!relayEnabled ? 'opacity-65' : undefined}
                onClick={() => {
                  setMenuOpen(false);
                  onSelectStrategy(strategy);
                }}
              />
            ))}
          </StudioDropdownMenu>
        </div>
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
    <StudioAnimatedIcon
      animation={settings}
      fallback={<SettingsIcon size={14} />}
      size={14}
      strokeColor="var(--studio-icon-base, #334155)"
      interaction="hover"
      render={(events, animatedIcon) => (
        <StudioTooltip text={t('accountsRelayConfigureBtn')}>
          <button
            type="button"
            {...events}
            onClick={(e) => {
              events.onClick?.(e);
              onOpenSettings();
            }}
            aria-label={t('accountsRelayConfigureBtn')}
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
            {animatedIcon}
          </button>
        </StudioTooltip>
      )}
    />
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
          className="flex h-7 cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-md border px-2 transition-colors hover:brightness-[0.98]"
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
            className="flex items-center gap-0.5 text-[12px] font-semibold"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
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
const PoolQuotaAction: React.FC<{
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
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
              isDark ? 35 : 50
            }%, transparent)`,
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${
              isDark ? 35 : 45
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
  if (family === 'gemini') {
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

/**
 * 账号页调度状态栏
 *
 * 控制项和池概览分组排列，空间不足时按控件组换行。
 */
export interface AccountPoolDashboardProps {
  accounts: AccountInfo[];
  totalAccountCount?: number;
  poolAccountCount: number;
  relayDisableReason?: RelayPoolDisableReason;
  quotas: Record<string, AccountQuotaSnapshot>;
  relayConfig: AccountPoolRelayConfig;
  onOpenSettings: () => void;
  onToggleEnabled: (enabled: boolean) => void;
  onToggleModelDispatch?: (enabled: boolean) => void;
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
  totalAccountCount,
  poolAccountCount,
  relayDisableReason,
  quotas,
  relayConfig,
  onOpenSettings,
  onToggleEnabled,
  onToggleModelDispatch,
  onSelectStrategy,
  onUpdateCandidateMinPercent,
  modelTab,
  onSelectModelTab,
  geminiCount,
  claudeCount,
  isDark,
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

  const controls = (
    <PoolControls
      relayConfig={relayConfig}
      totalAccountCount={totalAccountCount ?? accounts.length}
      relayDisableReason={relayDisableReason}
      onToggleEnabled={onToggleEnabled}
      onToggleModelDispatch={onToggleModelDispatch}
      onSelectStrategy={onSelectStrategy}
      modelTab={modelTab}
      onSelectModelTab={onSelectModelTab}
      geminiCount={geminiCount ?? accounts.length}
      claudeCount={claudeCount ?? 0}
      isDark={isDark}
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
    <div className="flex w-full flex-wrap items-center gap-x-1.5 gap-y-1.5 px-4 py-1.5">
      {controls}
      {threshold}
      {settings}
      {poolCount}
      <div className="ml-auto max-w-full">{quotaAction}</div>
    </div>
  );
};

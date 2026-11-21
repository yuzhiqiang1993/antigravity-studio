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
import { TranslationParams, I18nKey, useTranslation } from '../../i18n';
import {
  DEFAULT_ACCOUNT_POOL_STRATEGY,
  accountPoolStrategyLabel as relayStrategyLabel,
} from '../../utils/accountPoolStrategy';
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
  calculatePoolQuotaSummaries, type AccountModelTab
} from '../../domain/quota/types';
import { PoolQuotaAction } from './PoolQuotaRunway';

export { accountPoolStrategyLabel as relayStrategyLabel } from '../../utils/accountPoolStrategy';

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
            {renderStrategyTrigger(triggerTooltip, menuOpen, insufficientAccounts, modelDispatchActive, setMenuOpen, triggerAriaLabel, relayEnabled, triggerLabel)}
            {renderPoolStrategyMenu(menuOpen, setMenuOpen, switchDisabledTooltip, insufficientAccounts, relayEnabled, onToggleEnabled, t, onToggleModelDispatch, modelDispatchTooltip, modelDispatchEnabled, dispatchRulesReady, modelDispatchActive, activeStrategy, onSelectStrategy)}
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
              backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 35 : 50
                }%, transparent)`,
              borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 35 : 45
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
            backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 45 : 65
              }%, transparent)`,
            borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 40 : 50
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

function renderStrategyTrigger(triggerTooltip: string, menuOpen: boolean, insufficientAccounts: boolean, modelDispatchActive: boolean, setMenuOpen: React.Dispatch<React.SetStateAction<boolean>>, triggerAriaLabel: string, relayEnabled: boolean, triggerLabel: string) {
  return <StudioTooltip text={triggerTooltip} enabled={!menuOpen && (insufficientAccounts || modelDispatchActive)}>
    <button
      type="button"
      onClick={() => setMenuOpen(true)}
      aria-label={triggerAriaLabel}
      className="flex h-7 cursor-pointer items-center gap-1.5 rounded-md border px-2 text-[12px] font-semibold transition-colors hover:brightness-[0.98]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 60%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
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
        }} />
      <span className="max-w-[140px] truncate">{triggerLabel}</span>
      {modelDispatchActive && (
        <GitBranch
          size={11}
          aria-hidden="true"
          className="shrink-0"
          style={{ color: 'var(--studio-text-accent, #075985)' }} />
      )}
      <ChevronDownIcon size={14} style={{ color: 'var(--studio-icon-base, #334155)' }} />
    </button>
  </StudioTooltip>;
}

function renderPoolStrategyMenu(menuOpen: boolean, setMenuOpen: React.Dispatch<React.SetStateAction<boolean>>, switchDisabledTooltip: string, insufficientAccounts: boolean, relayEnabled: boolean, onToggleEnabled: (enabled: boolean) => void, t: (key: I18nKey, params?: TranslationParams) => string, onToggleModelDispatch: ((enabled: boolean) => void) | undefined, modelDispatchTooltip: string, modelDispatchEnabled: boolean, dispatchRulesReady: boolean, modelDispatchActive: boolean, activeStrategy: string, onSelectStrategy: (strategy: AccountPoolRelayStrategy) => void) {
  return <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={224}>
    <StudioTooltip text={switchDisabledTooltip} enabled={insufficientAccounts} className="w-full">
      <div className="mx-1 min-w-0 flex-1 rounded-lg px-2.5 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)]">
        <StudioSwitch
          checked={relayEnabled}
          disabled={insufficientAccounts}
          onCheckedChange={onToggleEnabled}
          size="sm"
          className="w-full"
          label={<span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
            {t('accountsGlobalScheduling')}
          </span>} />
      </div>
    </StudioTooltip>
    {onToggleModelDispatch && (
      <StudioTooltip text={modelDispatchTooltip} position="right" maxWidth={260} className="w-full">
        <div
          className={`mx-1 min-w-0 flex-1 rounded-lg px-2.5 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)] ${!relayEnabled ? 'opacity-65' : ''}`}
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
            label={<span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
              <GitBranch
                size={12}
                aria-hidden="true"
                style={{
                  color: modelDispatchActive
                    ? 'var(--studio-text-accent, #075985)'
                    : 'var(--studio-text-muted, #4B5B70)',
                }} />
              <span>{t('accountsPoolModelDispatchLabel')}</span>
            </span>} />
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
        }} />
    ))}
  </StudioDropdownMenu>;
}

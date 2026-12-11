import React, { useMemo, useState } from 'react';
import { Check, Globe, Loader2 } from 'lucide-react';
import settings from 'react-useanimations/lib/settings';
import { StudioAnimatedIcon } from '../../../components/ui/StudioAnimatedIcon';
import { SettingsIcon, ChevronDownIcon } from '../../../components/icons/StudioIcons';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import type { EgressRegionResult } from '../../../types/ipc';
import {
  egressShortCode,
  formatEgressCountryDisplay,
  egressAvailability,
} from '../../../domain/quota/egressRegions';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/ui/StudioMenu';
import { AccountModelTabBar } from './AccountModelTabBar';
import { useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import { useTranslation } from '../../../i18n';
import {
  accountPoolStrategyLabel as relayStrategyLabel,
  normalizeAccountPoolStrategy,
} from '../../../domain/quota/accountPoolStrategy';
import {
  normalizeExcludedAccountIDs,
  relayDisableReasonTooltipKey,
  type RelayPoolDisableReason,
} from '../../../domain/quota/accountPoolRelayLogic';
import {
  AccountPoolRelayConfig,
  AccountPoolRelayStrategy,
  ALL_RELAY_STRATEGIES,
  PRESET_CANDIDATE_MIN_PERCENTS,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  calculatePoolQuotaSummaries,
  type AccountModelTab,
} from '../../../domain/quota/types';
import { PoolQuotaAction } from './PoolQuotaRunway';

export { accountPoolStrategyLabel as relayStrategyLabel } from '../../../domain/quota/accountPoolStrategy';

const STRATEGY_BRIEF_KEYS = {
  FAILOVER_RELAY: 'relayDialogStrategyFailoverBrief',
  RESET_FIRST: 'relayDialogStrategyResetFirstBrief',
  STICKY_SESSION: 'relayDialogStrategyStickyBrief',
  ROUND_ROBIN: 'relayDialogStrategyRoundRobinBrief',
} as const satisfies Record<AccountPoolRelayStrategy, string>;

const neutralChipStyle = (isDark: boolean, surfaceMix?: { dark: number; light: number }) => ({
  backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
    isDark ? (surfaceMix?.dark ?? 45) : (surfaceMix?.light ?? 65)
  }%, transparent)`,
  borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 40 : 50}%, transparent)`,
});

/** 显性账号池总开关胶囊：直接暴露开关状态，避免藏进二级菜单 */
const PoolMasterSwitch: React.FC<{
  relayEnabled: boolean;
  insufficientAccounts: boolean;
  disabledTooltip: string;
  onToggleEnabled: (enabled: boolean) => void;
  isDark: boolean;
}> = ({ relayEnabled, insufficientAccounts, disabledTooltip, onToggleEnabled, isDark }) => {
  const { t } = useTranslation();

  const containerStyle = relayEnabled
    ? {
        backgroundColor: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${isDark ? 16 : 10}%, transparent)`,
        borderColor: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${isDark ? 38 : 28}%, transparent)`,
      }
    : neutralChipStyle(isDark);

  return (
    <StudioTooltip text={insufficientAccounts ? disabledTooltip : t('accountsPoolSwitchTooltip')}>
      <div
        className="flex h-7 items-center rounded-md border px-2 transition-colors"
        style={containerStyle}
      >
        <StudioSwitch
          size="sm"
          checked={relayEnabled}
          disabled={insufficientAccounts}
          onCheckedChange={onToggleEnabled}
          className="gap-2"
          label={
            <span
              className="whitespace-nowrap text-[12px] font-semibold"
              style={{
                color: relayEnabled
                  ? 'var(--studio-text-accent, #075985)'
                  : 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              {t('accountsPoolShortLabel')}
            </span>
          }
        />
      </div>
    </StudioTooltip>
  );
};

/** 调度策略切换胶囊：前缀+当前策略名，菜单内附简短策略说明 */
const PoolStrategySelector: React.FC<{
  relayConfig: AccountPoolRelayConfig;
  onSelectStrategy: (strategy: AccountPoolRelayStrategy) => void;
  isDark: boolean;
}> = ({ relayConfig, onSelectStrategy, isDark }) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  const activeStrategy = normalizeAccountPoolStrategy(relayConfig.strategy);
  const strategyName = relayStrategyLabel(activeStrategy, t);

  return (
    <StudioTooltip text={t('accountsPoolStrategyTooltip')} enabled={!menuOpen}>
      <div className="relative">
        <button
          type="button"
          onClick={() => setMenuOpen((v) => !v)}
          aria-expanded={menuOpen}
          aria-label={`${t('accountsPoolStrategyPrefix')}: ${strategyName}`}
          className="flex h-7 cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-md border px-2 transition-colors hover:brightness-[0.98]"
          style={neutralChipStyle(isDark)}
        >
          <span
            className="text-[12px] font-medium"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            {t('accountsPoolStrategyPrefix')}
          </span>
          <span
            className="flex items-center gap-0.5 text-[12px] font-semibold"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          >
            <span className="max-w-[120px] truncate">{strategyName}</span>
            <ChevronDownIcon size={13} />
          </span>
        </button>

        <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={264}>
          {ALL_RELAY_STRATEGIES.map((strategy) => {
            const isSelected = strategy === activeStrategy;
            return (
              <button
                key={strategy}
                type="button"
                role="menuitem"
                onClick={() => {
                  setMenuOpen(false);
                  onSelectStrategy(strategy);
                }}
                className={`mx-1 flex cursor-pointer items-start gap-2 rounded-lg px-2.5 py-1.5 text-left transition-colors ${
                  isSelected
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_16%,transparent)]'
                    : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)]'
                }`}
              >
                <span
                  className="mt-0.5 flex w-3.5 shrink-0 items-center justify-center"
                  style={{ color: 'var(--studio-text-accent, #075985)' }}
                >
                  {isSelected && <Check size={12} strokeWidth={3} />}
                </span>
                <span className="min-w-0 flex-1">
                  <span
                    className={`block text-xs ${isSelected ? 'font-semibold' : 'font-medium'}`}
                    style={{
                      color: isSelected
                        ? 'var(--studio-text-accent, #075985)'
                        : 'var(--studio-text-primary, #0F172A)',
                    }}
                  >
                    {relayStrategyLabel(strategy, t)}
                  </span>
                  <span className="mt-0.5 block whitespace-normal text-[11px] leading-snug text-[var(--studio-text-secondary)]">
                    {t(STRATEGY_BRIEF_KEYS[strategy])}
                  </span>
                </span>
              </button>
            );
          })}
        </StudioDropdownMenu>
      </div>
    </StudioTooltip>
  );
};

/** 换号额度阈值微胶囊 */
const PoolThresholdBadge: React.FC<{
  relayConfig: AccountPoolRelayConfig;
  onUpdateCandidateMinPercent: (percent: number) => void;
  isDark: boolean;
}> = ({ relayConfig, onUpdateCandidateMinPercent, isDark }) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <StudioTooltip text={t('accountsPoolThresholdTooltip', { percent: relayConfig.candidate_min_percent })} enabled={!menuOpen}>
      <div className="relative">
        <button
          type="button"
          onClick={() => setMenuOpen((v) => !v)}
          aria-expanded={menuOpen}
          className="flex h-7 cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-md border px-2 transition-colors hover:brightness-[0.98]"
          style={neutralChipStyle(isDark)}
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

/** 一体化配置与成员人数按钮：点击打开成员与规则弹窗 */
const PoolConfigureButton: React.FC<{
  poolAccountCount: number;
  needsMemberConfig: boolean;
  onOpenSettings: () => void;
  isDark: boolean;
}> = ({ poolAccountCount, needsMemberConfig, onOpenSettings, isDark }) => {
  const { t } = useTranslation();

  const btnStyle = needsMemberConfig
    ? {
        backgroundColor: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${isDark ? 14 : 8}%, transparent)`,
        borderColor: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${isDark ? 45 : 35}%, transparent)`,
        color: 'var(--studio-text-accent, #075985)',
      }
    : {
        ...neutralChipStyle(isDark, { dark: 35, light: 50 }),
        color: 'var(--md-sys-color-on-surface, #0F172A)',
      };

  const iconColor = needsMemberConfig
    ? 'var(--studio-text-accent, #075985)'
    : 'var(--studio-icon-base, #334155)';

  return (
    <StudioAnimatedIcon
      animation={settings}
      fallback={<SettingsIcon size={13} />}
      size={13}
      strokeColor={iconColor}
      interaction="hover"
      render={(events, animatedIcon) => (
        <StudioTooltip text={t('accountsPoolConfigureBtnTooltip')}>
          <button
            type="button"
            {...events}
            onClick={(e) => {
              events.onClick?.(e);
              onOpenSettings();
            }}
            aria-label={`${t('accountsPoolConfigureBtnLabel')} · ${t('accountsPoolQuotaSampleCount', { count: poolAccountCount })}`}
            className="flex h-7 cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-md border px-2 text-[12px] font-medium transition-colors hover:brightness-[0.97]"
            style={btnStyle}
          >
            {animatedIcon}
            <span>{t('accountsPoolConfigureBtnLabel')}</span>
            <span aria-hidden="true" className="opacity-40">·</span>
            <span
              className="tabular-nums"
              style={{
                color: needsMemberConfig
                  ? 'var(--studio-text-accent, #075985)'
                  : 'var(--studio-text-secondary, #475569)',
              }}
            >
              {t('accountsPoolQuotaSampleCount', { count: poolAccountCount })}
            </span>
          </button>
        </StudioTooltip>
      )}
    />
  );
};

function resolveEffectiveDisableReason(
  relayDisableReason: RelayPoolDisableReason | undefined,
  effectiveTotal: number
): RelayPoolDisableReason {
  if (relayDisableReason !== undefined) return relayDisableReason;
  if (effectiveTotal === 0) return 'no_accounts';
  if (effectiveTotal < 2) return 'single_account';
  return null;
}

/** 全局代理出口地区胶囊（点击重新探测） */
const GlobalEgressBadge: React.FC<{
  egress: EgressRegionResult | null;
  isDetecting: boolean;
  onRefresh?: () => void;
  isDark: boolean;
}> = ({ egress, isDetecting, onRefresh, isDark }) => {
  const { t, language } = useTranslation();
  const regions = useEgressRegionStore((st) => st.antigravityRegions);
  const isEn = language === 'en-US';
  const shortCode = egressShortCode(egress);
  const fullRegion = formatEgressCountryDisplay(egress, isEn);
  const availability = egressAvailability(egress, regions?.countries);
  const restricted = availability === 'unlisted';

  const tooltipText = fullRegion
    ? t(
        restricted ? 'accountsGlobalEgressRestrictedTooltip' : 'accountsGlobalEgressTooltip',
        { region: fullRegion },
      ) + (availability === 'unknown' ? t('accountsEgressAvailabilityUnknown') : restricted ? '' : t('accountsEgressAvailabilityListed'))
      + (regions?.error && regions.checked_at ? t('accountsEgressCached') : '')
    : t('accountsGlobalEgressUnknownTooltip');

  const badgeStyle = restricted
    ? {
        backgroundColor: `color-mix(in srgb, var(--studio-status-error-container, #FDECEC) ${isDark ? 42 : 78}%, transparent)`,
        borderColor: `color-mix(in srgb, var(--studio-status-error, #B91C1C) ${isDark ? 45 : 32}%, transparent)`,
        color: 'var(--studio-status-on-error-container, #7F1D1D)',
      }
    : {
        ...neutralChipStyle(isDark, { dark: 35, light: 50 }),
        color: 'var(--md-sys-color-on-surface, #0F172A)',
      };

  return (
    <StudioTooltip text={tooltipText}>
      <button
        type="button"
        onClick={onRefresh}
        disabled={isDetecting || !onRefresh}
        aria-label={tooltipText}
        className="flex h-7 cursor-pointer items-center gap-1 whitespace-nowrap rounded-md border px-2 text-[12px] transition-colors hover:brightness-[0.98] disabled:cursor-wait"
        style={badgeStyle}
      >
        {isDetecting ? (
          <Loader2 size={12} className="shrink-0 animate-spin opacity-75" />
        ) : (
          <Globe size={12} className="shrink-0 opacity-75" />
        )}
        <span
          className="font-medium"
          style={{
            color: restricted
              ? 'var(--studio-status-on-error-container, #7F1D1D)'
              : 'var(--md-sys-color-on-surface-variant, #475569)',
          }}
        >
          {t('accountsGlobalEgressPrefix')}
        </span>
        <span className="font-mono font-bold">
          {isDetecting && !shortCode ? '...' : shortCode || '--'}
        </span>
      </button>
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
  onSelectStrategy: (strategy: AccountPoolRelayStrategy) => void;
  onUpdateCandidateMinPercent: (percent: number) => void;
  modelTab: AccountModelTab;
  onSelectModelTab?: (tab: AccountModelTab) => void;
  geminiCount?: number;
  claudeCount?: number;
  globalEgress?: EgressRegionResult | null;
  isDetectingGlobalEgress?: boolean;
  onRefreshEgress?: () => void;
  isDark: boolean;
  containerWidth?: number;
}

export const AccountPoolDashboard: React.FC<AccountPoolDashboardProps> = (props) => {
  const {
    accounts, totalAccountCount, poolAccountCount, relayDisableReason, quotas, relayConfig,
    onOpenSettings, onToggleEnabled, onSelectStrategy, onUpdateCandidateMinPercent, modelTab,
    onSelectModelTab, geminiCount, claudeCount, globalEgress = null,
    isDetectingGlobalEgress = false, onRefreshEgress, isDark,
  } = props;
  const { t } = useTranslation();

  const summaries = useMemo(
    () =>
      calculatePoolQuotaSummaries(
        accounts,
        quotas,
        normalizeExcludedAccountIDs(relayConfig.excluded_account_ids, accounts)
      ),
    [accounts, quotas, relayConfig.excluded_account_ids]
  );

  const effectiveTotal = totalAccountCount ?? accounts.length;
  const effectiveDisableReason = resolveEffectiveDisableReason(relayDisableReason, effectiveTotal);
  const insufficientAccounts = effectiveDisableReason !== null;
  const relayEnabled = !insufficientAccounts && relayConfig.enabled;
  const hasClaudeAccounts = (claudeCount ?? 0) > 0;
  const needsMemberConfig =
    effectiveDisableReason === 'empty_pool' || effectiveDisableReason === 'host_only_pool';
  const disabledTooltip = effectiveDisableReason
    ? t(relayDisableReasonTooltipKey(effectiveDisableReason))
    : '';
  const offHintText =
    effectiveDisableReason === 'no_accounts' || effectiveDisableReason === 'single_account'
      ? t('accountsPoolNeedMoreAccountsHint')
      : needsMemberConfig
        ? t('accountsPoolNeedConfigMembersHint')
        : t('accountsPoolOffInlineHint');

  return (
    <div className="flex w-full flex-wrap items-center gap-x-1.5 gap-y-1.5 px-4 py-1.5">
      {hasClaudeAccounts && onSelectModelTab && (
        <div className="flex items-center">
          <AccountModelTabBar
            size="xs"
            selectedTab={modelTab}
            onSelectTab={onSelectModelTab}
            geminiCount={geminiCount ?? accounts.length}
            claudeCount={claudeCount ?? 0}
            isDark={isDark}
          />
          <span aria-hidden="true" className="mx-0.5 ml-2 h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]" />
        </div>
      )}

      <PoolMasterSwitch
        relayEnabled={relayEnabled}
        insufficientAccounts={insufficientAccounts}
        disabledTooltip={disabledTooltip}
        onToggleEnabled={onToggleEnabled}
        isDark={isDark}
      />

      {relayEnabled ? (
        <>
          <PoolStrategySelector relayConfig={relayConfig} onSelectStrategy={onSelectStrategy} isDark={isDark} />
          <PoolThresholdBadge
            relayConfig={relayConfig}
            onUpdateCandidateMinPercent={onUpdateCandidateMinPercent}
            isDark={isDark}
          />
          <PoolConfigureButton
            poolAccountCount={poolAccountCount}
            needsMemberConfig={false}
            onOpenSettings={onOpenSettings}
            isDark={isDark}
          />
        </>
      ) : (
        <>
          <PoolConfigureButton
            poolAccountCount={poolAccountCount}
            needsMemberConfig={needsMemberConfig}
            onOpenSettings={onOpenSettings}
            isDark={isDark}
          />
          <span className="whitespace-nowrap pl-0.5 text-[11px] text-[var(--studio-text-secondary)]">
            {offHintText}
          </span>
        </>
      )}

      <div className="ml-auto flex max-w-full items-center gap-1.5">
        <GlobalEgressBadge
          egress={globalEgress}
          isDetecting={isDetectingGlobalEgress}
          onRefresh={onRefreshEgress}
          isDark={isDark}
        />
        <PoolQuotaAction summaries={summaries} modelTab={modelTab} isDark={isDark} />
      </div>
    </div>
  );
};

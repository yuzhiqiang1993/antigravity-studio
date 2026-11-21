import React from 'react';
import { Check } from 'lucide-react';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioSelect } from '../../../components/StudioMenu';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import {
  ALL_RELAY_STRATEGIES,
  PRESET_CANDIDATE_MIN_PERCENTS,
  type AccountPoolRelayStrategy,
} from '../../../domain/quota/types';
import { accountPoolStrategyLabel } from '../../../utils/accountPoolStrategy';

export const STRATEGY_DETAILS = {
  FAILOVER_RELAY: {
    descKey: 'relayDialogStrategyFailoverDesc',
    summaryKey: 'relayDialogStrategyFailoverTooltip',
    briefKey: 'relayDialogStrategyFailoverBrief',
  },
  RESET_FIRST: {
    descKey: 'relayDialogStrategyResetFirstDesc',
    summaryKey: 'relayDialogStrategyResetFirstTooltip',
    briefKey: 'relayDialogStrategyResetFirstBrief',
  },
  STICKY_SESSION: {
    descKey: 'relayDialogStrategyStickyDesc',
    summaryKey: 'relayDialogStrategyStickyTooltip',
    briefKey: 'relayDialogStrategyStickyBrief',
  },
  ROUND_ROBIN: {
    descKey: 'relayDialogStrategyRoundRobinDesc',
    summaryKey: 'relayDialogStrategyRoundRobinTooltip',
    briefKey: 'relayDialogStrategyRoundRobinBrief',
  },
} as const;

export const COOLDOWNS = [15, 30, 60, 120, 300];

export interface RelayStrategySidebarProps {
  isDark: boolean;
  effectiveEnabled: boolean;
  insufficientAccounts: boolean;
  switchDisabledTooltip: string;
  candidateMinPercent: number;
  cooldownSeconds: number;
  modelDispatchEnabled: boolean;
  priorityFallback: boolean;
  strategy: AccountPoolRelayStrategy;
  onEnabledChange: (enabled: boolean) => void;
  onCandidateMinPercentChange: (percent: number) => void;
  onCooldownSecondsChange: (seconds: number) => void;
  onModelDispatchEnabledChange: (enabled: boolean) => void;
  onPriorityFallbackChange: (enabled: boolean) => void;
  onStrategyChange: (strategy: AccountPoolRelayStrategy) => void;
}

export const RelayStrategySidebar: React.FC<RelayStrategySidebarProps> = ({
  isDark,
  effectiveEnabled,
  insufficientAccounts,
  switchDisabledTooltip,
  candidateMinPercent,
  cooldownSeconds,
  modelDispatchEnabled,
  priorityFallback,
  strategy,
  onEnabledChange,
  onCandidateMinPercentChange,
  onCooldownSecondsChange,
  onModelDispatchEnabledChange,
  onPriorityFallbackChange,
  onStrategyChange,
}) => {
  const { t } = useTranslation();

  return (
    <aside
      className="flex min-h-0 flex-col overflow-y-auto overscroll-contain rounded-2xl border p-3 max-md:overflow-visible"
      aria-label={t('relayDialogStrategyLabel')}
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 68%, transparent)'
          : 'var(--md-sys-color-surface-container-low, #F8FAFC)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
      }}
    >
      {renderPoolControls(switchDisabledTooltip, insufficientAccounts, t, effectiveEnabled, onEnabledChange, candidateMinPercent, onCandidateMinPercentChange, cooldownSeconds, onCooldownSecondsChange)}

      {/* 独立高优先级层：模型分流开关与核心分流选项（位于 4 选 1 调度策略之上） */}
      {renderDispatchSettings(modelDispatchEnabled, onModelDispatchEnabledChange, t, priorityFallback, onPriorityFallbackChange)}

      {renderStrategies(t, strategy, onStrategyChange)}
    </aside>
  );
};

function renderPoolControls(switchDisabledTooltip: string, insufficientAccounts: boolean, t: (key: I18nKey, params?: TranslationParams) => string, effectiveEnabled: boolean, onEnabledChange: (enabled: boolean) => void, candidateMinPercent: number, onCandidateMinPercentChange: (percent: number) => void, cooldownSeconds: number, onCooldownSecondsChange: (seconds: number) => void) {
  return <div className="shrink-0 space-y-2">
    <StudioTooltip text={switchDisabledTooltip} enabled={insufficientAccounts}>
      <div title={insufficientAccounts ? undefined : t('accountsRelayEnableHint')}>
        <StudioSwitch
          checked={effectiveEnabled}
          disabled={insufficientAccounts}
          onChange={(val) => {
            if (!insufficientAccounts) onEnabledChange(val);
          }}
          size="sm"
          className="w-full"
          label={<span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
            {t('accountsRelayEnableSwitch')}
          </span>} />
      </div>
    </StudioTooltip>

    <div className="space-y-1.5 pt-0.5">
      <div
        className="flex items-center justify-between gap-2 text-xs text-[var(--studio-text-secondary)]"
        title={t('accountsRelayThresholdHint')}
      >
        <span className="truncate">{t('accountsRelayThresholdLabel')}</span>
        <StudioSelect
          value={candidateMinPercent}
          onChange={onCandidateMinPercentChange}
          size="sm"
          minWidth={80}
          triggerClassName="font-semibold text-[var(--studio-text-accent)]"
          options={Array.from(new Set([...PRESET_CANDIDATE_MIN_PERCENTS, candidateMinPercent]))
            .sort((a, b) => a - b)
            .map((value) => ({
              value,
              label: `${value}%`,
            }))} />
      </div>
      <div className="flex items-center justify-between gap-2 text-xs text-[var(--studio-text-secondary)]">
        <span className="truncate">{t('accountsRelayCooldownLabel')}</span>
        <StudioSelect
          value={cooldownSeconds}
          onChange={onCooldownSecondsChange}
          size="sm"
          minWidth={80}
          triggerClassName="font-semibold text-[var(--studio-text-primary)]"
          options={Array.from(new Set([...COOLDOWNS, cooldownSeconds]))
            .sort((a, b) => a - b)
            .map((value) => ({
              value,
              label: `${value}s`,
            }))} />
      </div>
    </div>
  </div>;
}

function renderDispatchSettings(modelDispatchEnabled: boolean, onModelDispatchEnabledChange: (enabled: boolean) => void, t: (key: I18nKey, params?: TranslationParams) => string, priorityFallback: boolean, onPriorityFallbackChange: (enabled: boolean) => void) {
  return <div
    className="mt-3 shrink-0 rounded-xl border p-2.5 transition-colors"
    style={{
      backgroundColor: modelDispatchEnabled
        ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #DBEAFE) 42%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 35%, transparent)',
      borderColor: modelDispatchEnabled
        ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
    }}
  >
    <StudioSwitch
      checked={modelDispatchEnabled}
      onChange={onModelDispatchEnabledChange}
      size="sm"
      className="w-full"
      label={<span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
        {t('accountsPoolModelDispatchLabel')}
      </span>}
      description={<span className="text-[11px] leading-snug text-[var(--studio-text-muted)]">
        {t('relayDialogModelDispatchSectionDesc')}
      </span>} />

    {modelDispatchEnabled && (
      <div className="mt-2.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] pt-2">
        <StudioSwitch
          checked={priorityFallback}
          onChange={onPriorityFallbackChange}
          size="sm"
          className="w-full"
          label={<span className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {t('relayDialogPriorityFallbackLabel')}
          </span>}
          description={<span className="text-[11px] leading-snug text-[var(--studio-text-muted)]">
            {priorityFallback
              ? t('relayDialogPriorityFallbackOnHint')
              : t('relayDialogPriorityFallbackOffHint')}
          </span>} />
      </div>
    )}
  </div>;
}

function renderStrategies(t: (key: I18nKey, params?: TranslationParams) => string, strategy: string, onStrategyChange: (strategy: AccountPoolRelayStrategy) => void) {
  return <fieldset className="mt-3 shrink-0 border-0 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] p-0 pt-2.5">
    <legend className="sr-only">{t('relayDialogStrategyLabel')}</legend>
    <div className="mb-1.5 px-1 text-[11px] font-semibold text-[var(--studio-text-muted)]">
      {t('relayDialogStrategyLabel')}
    </div>
    <div className="space-y-1">
      {ALL_RELAY_STRATEGIES.map((key) => {
        const selected = key === strategy;
        return (
          <label
            key={key}
            title={t(STRATEGY_DETAILS[key].summaryKey)}
            className={`relative flex cursor-pointer items-center gap-2 rounded-xl px-2 py-1.5 transition-colors motion-reduce:transition-none ${selected
              ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
              : 'text-[var(--studio-text-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)]'}`}
          >
            <input
              type="radio"
              name="account-pool-relay-strategy"
              value={key}
              checked={selected}
              onChange={() => onStrategyChange(key)}
              className="peer sr-only" />
            <span className="pointer-events-none absolute inset-0 rounded-xl peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-[var(--md-sys-color-primary)]" />
            <span
              aria-hidden="true"
              className={`h-4 w-1 shrink-0 rounded-full transition-colors ${selected ? 'bg-[var(--md-sys-color-primary)]' : 'bg-transparent'}`} />
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold leading-snug">
                  {accountPoolStrategyLabel(key, t)}
                </span>
                {selected && (
                  <Check size={13} strokeWidth={2.5} className="shrink-0 text-[var(--md-sys-color-on-primary-container)]" />
                )}
              </div>
              <p
                className={`mt-px truncate text-[11px] leading-snug ${selected
                  ? 'text-[color-mix(in_srgb,var(--md-sys-color-on-primary-container)_80%,transparent)]'
                  : 'text-[var(--studio-text-muted)]'}`}
              >
                {t(STRATEGY_DETAILS[key].briefKey)}
              </p>
            </div>
          </label>
        );
      })}
    </div>
  </fieldset>;
}

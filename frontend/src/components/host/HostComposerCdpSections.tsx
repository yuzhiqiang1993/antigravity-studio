import React, { useMemo } from 'react';
import { FolderOpen, Info, MessageSquareText, Play, Power, RefreshCw, Square, Zap } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig, HostComposerPetPreview, TitleModelOption } from '../../types/ipc';
import { AuxiliaryModelSelector } from '../shared/AuxiliaryModelSelector';
import type { StatusBadgeVariant } from '../ui/StatusBadge';
import { StudioButton } from '../ui/StudioButton';
import { StudioIconButton } from '../ui/StudioIconButton';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  hasCustomOptimizePreferences,
  type HostCdpOverviewSummary,
} from '../../domain/host/cdpLogic';
import type { HostCdpActionKind } from '../../stores/useHostCdpStore';
import { HostOptimizeSettingsTrigger, type SaveComposerConfigPatch } from './HostOptimizeSettingsDialog';
import { HostPetSettingRow } from './HostPetTuningPanel';
import { HostPoolQuotaSettingRow } from './HostPoolQuotaSettingRow';

/** 汇总所有宿主状态并返回顶部/弹窗共用的状态徽章文案与样式变体。 */
export function useSummaryBadgeMeta(summary: HostCdpOverviewSummary) {
  const { s, t } = useTranslation();

  return useMemo<{ variant: StatusBadgeVariant; text: string }>(() => {
    if (summary.hasInjected) {
      return {
        variant: 'active',
        text: t('composerHudBadgeActive', {
          injected: summary.injectedCount,
          total: summary.totalHosts,
        }),
      };
    }
    if (summary.hasReady) {
      return {
        variant: 'info',
        text: t('composerHudBadgeReady', { count: summary.readyCount }),
      };
    }
    return {
      variant: 'neutral',
      text: s.composerHudBadgeIdle,
    };
  }, [summary, s.composerHudBadgeIdle, t]);
}

/** 顶栏状态入口只呈现当前连接状态，不推断启停操作。 */
export function useHeaderControlVisualState(isBusy: boolean, summary: HostCdpOverviewSummary) {
  const { s, t } = useTranslation();

  return useMemo(() => {
    if (isBusy) {
      return {
        wrapperClass:
          'border-[color-mix(in_srgb,var(--md-sys-color-primary)_38%,transparent)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-primary)]',
        hoverClass: 'hover:bg-[var(--md-sys-color-surface-container-high)]',
        statusText: s.composerHudHeaderBusy,
      };
    }

    if (summary.hasInjected) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] shadow-2xs',
        hoverClass: 'hover:bg-[var(--studio-badge-active-hover-bg)]',
        statusText: t('composerHudHeaderActive', { count: summary.injectedCount }),
      };
    }

    if (summary.hasReady) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-active-border)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-primary)] shadow-2xs',
        hoverClass: 'hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)]',
        statusText: t('composerHudHeaderReady', { count: summary.readyCount }),
      };
    }

    if (summary.hasDebugDisabled) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-warning-border)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-primary)]',
        hoverClass: 'hover:bg-[var(--studio-badge-warning-bg)]',
        statusText: s.composerHudHeaderAttention,
      };
    }

    return {
      wrapperClass:
        'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)]',
      hoverClass:
        'hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]',
      statusText: s.composerHudHeaderIdle,
    };
  }, [isBusy, summary, s, t]);
}

interface OptimizeModelSelectorProps {
  activeModel: string;
  optimizeModelOptions: TitleModelOption[] | null;
  isSavingConfig: boolean;
  fullWidth?: boolean;
  menuAlign?: 'left' | 'right';
  onSelectModel: (modelId: string) => void;
}

export const OptimizeModelSelector: React.FC<OptimizeModelSelectorProps> = ({
  activeModel,
  optimizeModelOptions,
  isSavingConfig,
  fullWidth = false,
  menuAlign = 'right',
  onSelectModel,
}) => {
  const { s } = useTranslation();
  return (
    <AuxiliaryModelSelector
      activeModel={activeModel}
      options={optimizeModelOptions}
      disabled={isSavingConfig}
      fullWidth={fullWidth}
      menuAlign={menuAlign}
      ariaLabelPrefix={s.composerHudOptimizeModelLabel}
      onSelectModel={onSelectModel}
    />
  );
};

export const HostCdpAutoInjectControl: React.FC<
  Pick<HostCdpPreferenceRowsProps, 'config' | 'isSavingConfig' | 'onSaveConfigPatch'>
> = ({ config, isSavingConfig, onSaveConfigPatch }) => {
  const { s } = useTranslation();
  return (
    <section
      className={clsx(
        'rounded-xl border px-4 py-3.5 transition-colors duration-200',
        config.auto_inject
          ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]',
      )}
    >
      <StudioSwitch
        label={s.composerHudAutoInjectLabel}
        description={<span className="mt-1 block leading-relaxed">{s.composerHudAutoInjectDesc}</span>}
        className="w-full"
        checked={Boolean(config.auto_inject)}
        disabled={isSavingConfig}
        onChange={(checked) => void onSaveConfigPatch({ auto_inject: checked })}
      />
      <p className="mt-2.5 border-t border-[var(--md-sys-color-outline-variant)] pt-2.5 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {config.auto_inject ? s.composerHudAutoInjectHint : s.composerHudAutoInjectOffHint}
      </p>
    </section>
  );
};

interface HostCdpPreferenceRowsProps {
  config: ComposerHUDConfig;
  activePet?: HostComposerPetPreview | null;
  activePetLoaded?: boolean;
  optimizeModelOptions: TitleModelOption[] | null;
  isSavingConfig: boolean;
  /** 'grid' 用于中枢弹窗，'rows' 用于客户端配置页。 */
  layout?: 'grid' | 'rows';
  onSaveConfigPatch: SaveComposerConfigPatch;
}

function PreferenceRowIcon({
  active = false,
  children,
}: {
  active?: boolean;
  children: React.ReactNode;
}) {
  return (
    <span
      aria-hidden="true"
      className={clsx(
        'mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border transition-colors duration-150',
        active
          ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)]'
          : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-secondary)]',
      )}
    >
      {children}
    </span>
  );
}

function HostCdpAutoInjectRow({
  config,
  isSavingConfig,
  onSaveConfigPatch,
}: Pick<HostCdpPreferenceRowsProps, 'config' | 'isSavingConfig' | 'onSaveConfigPatch'>) {
  const { s } = useTranslation();
  return (
    <div className="flex items-center justify-between gap-4 py-3 first:pt-0">
      <div className="flex min-w-0 flex-1 items-start gap-2.5">
        <PreferenceRowIcon active={Boolean(config.auto_inject)}>
          <Power size={14} />
        </PreferenceRowIcon>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
              {s.composerHudAutoInjectLabel}
            </span>
            <StudioTooltip
              text={config.auto_inject ? s.composerHudAutoInjectHint : s.composerHudAutoInjectOffHint}
              position="above"
              delay={180}
            >
              <span className="inline-flex cursor-help items-center text-[var(--studio-text-muted)] transition-colors hover:text-[var(--studio-text-primary)]">
                <Info size={13} />
              </span>
            </StudioTooltip>
          </div>
          <p className="mt-0.5 text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">
            {s.composerHudAutoInjectDesc}
          </p>
        </div>
      </div>
      <div className="shrink-0">
        <StudioSwitch
          ariaLabel={s.composerHudAutoInjectLabel}
          checked={Boolean(config.auto_inject)}
          disabled={isSavingConfig}
          onChange={(checked) => void onSaveConfigPatch({ auto_inject: checked })}
        />
      </div>
    </div>
  );
}

function HostCdpOptimizeRow({
  config,
  activeModel,
  optimizeModelOptions,
  isSavingConfig,
  onSaveConfigPatch,
}: Pick<
  HostCdpPreferenceRowsProps,
  'config' | 'optimizeModelOptions' | 'isSavingConfig' | 'onSaveConfigPatch'
> & { activeModel: string }) {
  const { s } = useTranslation();
  const hasCustom = hasCustomOptimizePreferences(config);
  return (
    <div className="flex flex-col gap-2.5 py-3 @2xl:flex-row @2xl:items-center @2xl:justify-between @2xl:gap-4">
      <div className="flex min-w-0 flex-1 items-start gap-2.5">
        <PreferenceRowIcon active>
          <Zap size={14} />
        </PreferenceRowIcon>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
              {s.composerHudOptimizeModelLabel}
            </span>
            {!hasCustom && (
              <span className="inline-flex items-center rounded-full border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[var(--md-sys-color-surface-container-low)] px-2 py-0.5 text-[10.5px] font-medium leading-none text-[var(--studio-text-muted)]">
                {s.composerHudConcisePolicyBadge}
              </span>
            )}
          </div>
          <p className="mt-0.5 text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">
            {s.composerHudOptimizeModelDesc}
          </p>
        </div>
      </div>

      <div className="flex shrink-0 flex-wrap items-center gap-2 pl-[38px] @2xl:flex-nowrap @2xl:pl-0">
        <HostOptimizeSettingsTrigger
          config={config}
          isSavingConfig={isSavingConfig}
          onSaveConfigPatch={onSaveConfigPatch}
        />
        <div className="min-w-[196px] flex-1 @2xl:w-[228px] @2xl:flex-none">
          <OptimizeModelSelector
            activeModel={activeModel}
            optimizeModelOptions={optimizeModelOptions}
            isSavingConfig={isSavingConfig}
            fullWidth
            menuAlign="right"
            onSelectModel={(modelId) => void onSaveConfigPatch({ optimize_model: modelId })}
          />
        </div>
      </div>
    </div>
  );
}

function HostCdpPredictionRow({
  config, optimizeModelOptions, isSavingConfig, onSaveConfigPatch, layout,
}: HostCdpPreferenceRowsProps) {
  const { s } = useTranslation();
  const enabled = !config.disable_prompt_prediction;
  const inPanel = layout !== 'grid';
  return (
    <div
      className={clsx(
        'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2.5',
        inPanel ? 'py-3' : 'border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5',
        inPanel && enabled && '@2xl:grid-cols-[minmax(0,1fr)_228px_auto]',
      )}
    >
      <div className="flex min-w-0 items-start gap-2.5">
        {inPanel && (
          <PreferenceRowIcon active={enabled}>
            <MessageSquareText size={14} />
          </PreferenceRowIcon>
        )}
        <div className="min-w-0 flex-1">
          <span className="block text-[13px] font-semibold text-[var(--studio-text-primary)]">
            {s.composerHudPredictionLabel}
          </span>
          <p className="mt-0.5 text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">
            {s.composerHudPredictionDesc}
          </p>
        </div>
      </div>
      <StudioSwitch
        ariaLabel={s.composerHudPredictionLabel}
        checked={enabled}
        disabled={isSavingConfig}
        onChange={(checked) => void onSaveConfigPatch({ disable_prompt_prediction: !checked })}
      />
      {enabled && (
        <div className={clsx('col-span-full min-w-0', inPanel && 'pl-[38px] @2xl:col-start-2 @2xl:col-end-3 @2xl:row-start-1 @2xl:pl-0')}>
          <AuxiliaryModelSelector
            activeModel={config.prediction_model ?? ''}
            options={optimizeModelOptions}
            disabled={isSavingConfig}
            fullWidth
            menuAlign={inPanel ? 'right' : 'left'}
            icon={<MessageSquareText size={12} className="shrink-0 text-[var(--studio-text-accent)]" />}
            ariaLabelPrefix={s.composerHudPredictionModelLabel}
            followLabel={s.composerHudPredictionFollowOptimize}
            onSelectModel={(modelId) => void onSaveConfigPatch({ prediction_model: modelId })}
          />
        </div>
      )}
    </div>
  );
}

function HostCdpFileActionsRow({
  config,
  isSavingConfig,
  onSaveConfigPatch,
}: Pick<HostCdpPreferenceRowsProps, 'config' | 'isSavingConfig' | 'onSaveConfigPatch'>) {
  const { s } = useTranslation();
  const enabled = !config.hide_file_actions;
  return (
    <div className="flex items-center justify-between gap-4 py-3 last:pb-0">
      <div className="flex min-w-0 flex-1 items-start gap-2.5">
        <PreferenceRowIcon active={enabled}>
          <FolderOpen size={14} />
        </PreferenceRowIcon>
        <div className="min-w-0 flex-1">
          <span className="block text-[13px] font-semibold text-[var(--studio-text-primary)]">
            {s.composerHudFileActionsLabel}
          </span>
          <p className="mt-0.5 text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">
            {s.composerHudFileActionsDesc}
          </p>
        </div>
      </div>
      <div className="shrink-0">
        <StudioSwitch
          ariaLabel={s.composerHudFileActionsLabel}
          checked={enabled}
          disabled={isSavingConfig}
          onChange={(checked) => void onSaveConfigPatch({ hide_file_actions: !checked })}
        />
      </div>
    </div>
  );
}

function HostCdpGridPreferences(props: HostCdpPreferenceRowsProps & { activeModel: string }) {
  const { config, activeModel, optimizeModelOptions, isSavingConfig, onSaveConfigPatch } = props;
  const { s } = useTranslation();
  const hasCustomOptimize = hasCustomOptimizePreferences(config);
  return (
    <div className="grid grid-cols-1 gap-2.5">
      <div className="flex flex-col justify-between gap-2.5 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] bg-[var(--md-sys-color-surface)] px-3.5 py-3 dark:bg-[var(--md-sys-color-surface-container)]">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2">
            <span className="shrink-0" style={{ color: 'var(--studio-text-accent)' }}>
              <Zap size={15} />
            </span>
            <span className="truncate text-[12.5px] font-semibold text-[var(--md-sys-color-on-surface)]">
              {s.composerHudOptimizeModelLabel}
            </span>
            {!hasCustomOptimize && (
              <span className="shrink-0 rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-0.5 text-[10.5px] font-medium leading-none text-[var(--studio-text-muted)]">
                {s.composerHudConcisePolicyBadge}
              </span>
            )}
          </div>
          <HostOptimizeSettingsTrigger
            config={config}
            isSavingConfig={isSavingConfig}
            onSaveConfigPatch={onSaveConfigPatch}
          />
        </div>
        <OptimizeModelSelector
          activeModel={activeModel}
          optimizeModelOptions={optimizeModelOptions}
          isSavingConfig={isSavingConfig}
          fullWidth
          menuAlign="left"
          onSelectModel={(modelId) => void onSaveConfigPatch({ optimize_model: modelId })}
        />
        <HostCdpPredictionRow {...props} />
        <HostPoolQuotaSettingRow {...props} />
        <HostPetSettingRow {...props} />
        <StudioSwitch
          label={s.composerHudFileActionsLabel}
          ariaLabel={s.composerHudFileActionsLabel}
          description={s.composerHudFileActionsDesc}
          className="w-full border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5"
          checked={!config.hide_file_actions}
          disabled={isSavingConfig}
          onChange={(checked) => void onSaveConfigPatch({ hide_file_actions: !checked })}
        />
      </div>
    </div>
  );
}

export const HostCdpPreferenceRows: React.FC<HostCdpPreferenceRowsProps> = (props) => {
  const activeModel = (props.config.optimize_model || '').trim();
  if (props.layout === 'grid') return <HostCdpGridPreferences {...props} activeModel={activeModel} />;

  return (
    <div className="flex flex-col divide-y divide-[var(--md-sys-color-outline-variant)]/50 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] px-4 py-3 shadow-2xs">
      <HostCdpAutoInjectRow {...props} />
      <HostCdpOptimizeRow {...props} activeModel={activeModel} />
      <HostCdpPredictionRow {...props} />
      <HostPoolQuotaSettingRow {...props} withLeadingIcon />
      <HostPetSettingRow {...props} withLeadingIcon />
      <HostCdpFileActionsRow {...props} />
    </div>
  );
};

interface HostGlobalCtaButtonsProps {
  summary: HostCdpOverviewSummary;
  isProbing: boolean;
  pendingActionHost: string | null;
  pendingActionKind?: HostCdpActionKind | null;
  onRefresh?: () => void;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
}

export const HostGlobalCtaButtons: React.FC<HostGlobalCtaButtonsProps> = ({
  summary,
  isProbing,
  pendingActionHost,
  pendingActionKind = null,
  onRefresh,
  onInject,
  onStop,
}) => {
  const { s } = useTranslation();
  const isBusy = pendingActionHost !== null;
  const isInjectAllLoading = pendingActionHost === 'all'
    && pendingActionKind !== 'stop'
    && (pendingActionKind === 'inject' || !summary.hasInjected);
  const isStopAllLoading = pendingActionHost === 'all'
    && pendingActionKind !== 'inject'
    && (pendingActionKind === 'stop' || summary.hasInjected);

  const injectAllBtn = (
    <StudioButton
      variant={summary.hasReady ? 'primary' : 'neutral'}
      size="xs"
      icon={<Play size={11} />}
      loading={isInjectAllLoading}
      disabled={isBusy || !summary.hasReady}
      className={isInjectAllLoading ? 'disabled:opacity-80' : undefined}
      onClick={() => void onInject('all')}
    >
      {isInjectAllLoading ? s.composerHudInjectingBtn : s.composerHudInjectAllBtn}
    </StudioButton>
  );

  return (
    <div className="flex shrink-0 items-center gap-2">
      {summary.hasInjected && (
        <StudioButton
          variant="destructive-outline"
          size="xs"
          icon={<Square size={11} />}
          loading={isStopAllLoading}
          disabled={isBusy}
          className={isStopAllLoading ? 'disabled:opacity-80' : undefined}
          onClick={() => void onStop('all')}
        >
          {isStopAllLoading ? s.composerHudStoppingBtn : s.composerHudStopAllBtn}
        </StudioButton>
      )}

      {(!summary.hasInjected || summary.hasReady) &&
        (!summary.hasReady && !summary.hasInjected ? (
          <StudioTooltip text={s.composerHudNoReadyHostsHint} position="above">
            <span className="inline-flex">{injectAllBtn}</span>
          </StudioTooltip>
        ) : (
          injectAllBtn
        ))}

      {onRefresh && (
        <StudioIconButton
          icon={<RefreshCw size={13.5} className={isProbing ? 'animate-spin' : ''} />}
          size="xs"
          variant="outlined"
          className="!h-[26px] !w-[26px]"
          tooltip={s.composerHudRefreshStatus}
          disabled={isProbing || isBusy}
          onClick={onRefresh}
        />
      )}
    </div>
  );
};

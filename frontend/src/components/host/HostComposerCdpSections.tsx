import React, { useEffect, useMemo, useState } from 'react';
import { Info, Play, RefreshCw, Square, Zap } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig, TitleModelOption } from '../../types/ipc';
import { AuxiliaryModelSelector } from '../shared/AuxiliaryModelSelector';
import type { StatusBadgeVariant } from '../ui/StatusBadge';
import { StudioButton } from '../ui/StudioButton';
import { StudioIconButton } from '../ui/StudioIconButton';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import { normalizePetSizeScale, parsePetStageThresholdsInput, type HostCdpOverviewSummary } from '../../domain/host/cdpLogic';
import type { HostCdpActionKind } from '../../stores/useHostCdpStore';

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
  optimizeModelOptions: TitleModelOption[] | null;
  isSavingConfig: boolean;
  /** 'grid' 用于中枢弹窗，'rows' 用于客户端配置页。 */
  layout?: 'grid' | 'rows';
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}

function HostCdpCompactPreferenceBar({
  config,
  activeModel,
  optimizeModelOptions,
  isSavingConfig,
  onSaveConfigPatch,
}: Omit<HostCdpPreferenceRowsProps, 'layout'> & { activeModel: string }) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-3 @3xl:flex-row @3xl:items-center @3xl:gap-4">
      <div className="flex min-w-0 flex-1 items-center justify-between gap-3">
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
              <span className="inline-flex cursor-help items-center text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]">
                <Info size={13} />
              </span>
            </StudioTooltip>
          </div>
          <p className="mt-0.5 truncate text-[11.5px] text-[var(--studio-text-muted)]">
            {s.composerHudAutoInjectDesc}
          </p>
        </div>
        <StudioSwitch
          ariaLabel={s.composerHudAutoInjectLabel}
          checked={Boolean(config.auto_inject)}
          disabled={isSavingConfig}
          onChange={(checked) => void onSaveConfigPatch({ auto_inject: checked })}
        />
      </div>

      <span
        aria-hidden="true"
        className="h-px w-full bg-[var(--md-sys-color-outline-variant)]/55 @3xl:h-8 @3xl:w-px @3xl:shrink-0"
      />

      <div className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-2.5 @lg:flex-nowrap">
        <div className="flex min-w-0 items-center gap-2">
          <span className="shrink-0" style={{ color: 'var(--studio-text-accent)' }}>
            <Zap size={15} />
          </span>
          <div className="min-w-0">
            <div className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">
              {s.composerHudOptimizeModelLabel}
            </div>
            <p className="mt-0.5 truncate text-[11.5px] text-[var(--studio-text-muted)]">
              {s.composerHudOptimizeModelDesc}
            </p>
          </div>
        </div>
        <div className="w-full shrink-0 @lg:w-[232px]">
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

function PetSizeScaleRow({
  scale,
  isSavingConfig,
  onSaveConfigPatch,
}: {
  scale?: number;
  isSavingConfig: boolean;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}) {
  const { s } = useTranslation();
  const savedScale = normalizePetSizeScale(scale) ?? 100;
  const [draftScale, setDraftScale] = useState(savedScale);
  useEffect(() => {
    setDraftScale(savedScale);
  }, [savedScale]);

  const commitScale = (nextRaw: number) => {
    const normalized = normalizePetSizeScale(nextRaw) ?? 100;
    setDraftScale(normalized);
    if (normalized !== savedScale) {
      void onSaveConfigPatch({ pet_size_scale: normalized === 100 ? 0 : normalized });
    }
  };

  return (
    <div className="flex flex-col gap-1.5 border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12px] font-medium text-[var(--md-sys-color-on-surface)]">
          {s.composerHudPetScaleLabel}
        </span>
        <div className="flex items-center gap-2">
          <span className="text-[11px] font-medium tabular-nums text-[var(--studio-text-muted)]">
            {draftScale}%{draftScale === 100 ? ` · ${s.composerHudPetScaleDefault}` : ''}
          </span>
          {savedScale !== 100 && (
            <button
              type="button"
              disabled={isSavingConfig}
              onClick={() => commitScale(100)}
              className="text-[11px] font-medium text-[var(--studio-text-accent)] hover:underline disabled:opacity-50"
            >
              {s.composerHudPetStagesReset}
            </button>
          )}
        </div>
      </div>
      <input
        type="range"
        min={75}
        max={150}
        step={5}
        value={draftScale}
        disabled={isSavingConfig}
        aria-label={s.composerHudPetScaleLabel}
        onChange={(e) => setDraftScale(Number(e.target.value) || 100)}
        onPointerUp={(e) => commitScale(Number(e.currentTarget.value) || 100)}
        onKeyUp={(e) => commitScale(Number(e.currentTarget.value) || 100)}
        onBlur={(e) => commitScale(Number(e.currentTarget.value) || 100)}
        className="h-1.5 w-full cursor-pointer accent-[var(--studio-text-accent)] disabled:opacity-50"
      />
      <p className="text-[11px] leading-4 text-[var(--studio-text-muted)]">
        {s.composerHudPetScaleDesc}
      </p>
    </div>
  );
}

function PetStageThresholdRow({
  thresholds,
  isSavingConfig,
  onSaveConfigPatch,
}: {
  thresholds?: number[];
  isSavingConfig: boolean;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}) {
  const { s } = useTranslation();
  const savedThresholdsText = (thresholds || []).join(', ');
  const [thresholdsDraft, setThresholdsDraft] = useState(savedThresholdsText);
  useEffect(() => {
    setThresholdsDraft(savedThresholdsText);
  }, [savedThresholdsText]);

  const commitThresholds = (rawText: string) => {
    const parsed = parsePetStageThresholdsInput(rawText);
    const nextText = (parsed || []).join(', ');
    setThresholdsDraft(nextText);
    if (nextText !== savedThresholdsText) {
      void onSaveConfigPatch({ pet_stage_thresholds: parsed ?? [] });
    }
  };

  return (
    <div className="flex flex-col gap-1.5 border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12px] font-medium text-[var(--md-sys-color-on-surface)]">
          {s.composerHudPetStagesLabel}
        </span>
        {savedThresholdsText && (
          <button
            type="button"
            disabled={isSavingConfig}
            onClick={() => commitThresholds('')}
            className="text-[11px] font-medium text-[var(--studio-text-accent)] hover:underline disabled:opacity-50"
          >
            {s.composerHudPetStagesReset}
          </button>
        )}
      </div>
      <input
        type="text"
        value={thresholdsDraft}
        disabled={isSavingConfig}
        placeholder={s.composerHudPetStagesPlaceholder}
        onChange={(e) => setThresholdsDraft(e.target.value)}
        onBlur={() => commitThresholds(thresholdsDraft)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.currentTarget.blur();
          }
        }}
        className="h-7 w-full rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] px-2.5 text-[12px] text-[var(--md-sys-color-on-surface)] placeholder:text-[var(--studio-text-muted)] focus:border-[var(--studio-text-accent)] focus:outline-none disabled:opacity-50"
      />
      <p className="text-[11px] leading-4 text-[var(--studio-text-muted)]">
        {s.composerHudPetStagesDesc}
      </p>
    </div>
  );
}

export const HostCdpPreferenceRows: React.FC<HostCdpPreferenceRowsProps> = ({
  config,
  optimizeModelOptions,
  isSavingConfig,
  layout = 'rows',
  onSaveConfigPatch,
}) => {
  const { s } = useTranslation();
  const activeModel = (config.optimize_model || '').trim();

  const octopusSwitch = (
    <StudioSwitch
      label={s.composerHudOctopusLabel}
      ariaLabel={s.composerHudOctopusLabel}
      description={s.composerHudOctopusDesc}
      className="w-full border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5"
      checked={!config.hide_octopus}
      disabled={isSavingConfig}
      onChange={(checked) => void onSaveConfigPatch({ hide_octopus: !checked })}
    />
  );
  const petStageThresholdRow = !config.hide_octopus ? (
    <>
      <PetSizeScaleRow
        scale={config.pet_size_scale}
        isSavingConfig={isSavingConfig}
        onSaveConfigPatch={onSaveConfigPatch}
      />
      <PetStageThresholdRow
        thresholds={config.pet_stage_thresholds}
        isSavingConfig={isSavingConfig}
        onSaveConfigPatch={onSaveConfigPatch}
      />
    </>
  ) : null;
  const fileActionsSwitch = (
    <StudioSwitch
      label={s.composerHudFileActionsLabel}
      ariaLabel={s.composerHudFileActionsLabel}
      description={s.composerHudFileActionsDesc}
      className="w-full border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5"
      checked={!config.hide_file_actions}
      disabled={isSavingConfig}
      onChange={(checked) => void onSaveConfigPatch({ hide_file_actions: !checked })}
    />
  );

  if (layout === 'grid') {
    return (
      <div className="grid grid-cols-1 gap-2.5">
        <div className="flex flex-col justify-between gap-2.5 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] bg-[var(--md-sys-color-surface)] px-3.5 py-3 dark:bg-[var(--md-sys-color-surface-container)]">
          <div className="flex h-6 items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <span className="shrink-0" style={{ color: 'var(--studio-text-accent)' }}>
                <Zap size={15} />
              </span>
              <span className="truncate text-[12.5px] font-semibold text-[var(--md-sys-color-on-surface)]">
                {s.composerHudOptimizeModelLabel}
              </span>
            </div>
            <span className="shrink-0 rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-0.5 text-[11px] font-medium leading-none text-[var(--studio-text-muted)]">
              {s.composerHudConcisePolicyBadge}
            </span>
          </div>
          <OptimizeModelSelector
            activeModel={activeModel}
            optimizeModelOptions={optimizeModelOptions}
            isSavingConfig={isSavingConfig}
            fullWidth
            menuAlign="left"
            onSelectModel={(modelId) => void onSaveConfigPatch({ optimize_model: modelId })}
          />
          {octopusSwitch}
          {petStageThresholdRow}
          {fileActionsSwitch}
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] px-4 py-3 shadow-2xs">
      <HostCdpCompactPreferenceBar
        config={config}
        activeModel={activeModel}
        optimizeModelOptions={optimizeModelOptions}
        isSavingConfig={isSavingConfig}
        onSaveConfigPatch={onSaveConfigPatch}
      />
      {octopusSwitch}
      {petStageThresholdRow}
      {fileActionsSwitch}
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

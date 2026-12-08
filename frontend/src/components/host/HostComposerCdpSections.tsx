import React, { useMemo } from 'react';
import { Play, RefreshCw, Square, Zap } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig, TitleModelOption } from '../../types/ipc';
import { SettingRow } from '../ui/SettingRow';
import { AuxiliaryModelSelector } from '../shared/AuxiliaryModelSelector';
import type { StatusBadgeVariant } from '../ui/StatusBadge';
import { StudioButton } from '../ui/StudioButton';
import { StudioIconButton } from '../ui/StudioIconButton';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import type { HostCdpOverviewSummary } from '../../domain/host/cdpLogic';
import type { HostCdpActionKind } from '../../stores/useHostCdpStore';
import {
  HostCdpEndpointList,
  type HostCdpEndpointListProps,
  type OrderedHostItem,
} from './HostCdpEndpointList';

export { HostCdpEndpointList, type HostCdpEndpointListProps, type OrderedHostItem };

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
          'border-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_38%,transparent)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-primary)]',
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

export interface OptimizeModelSelectorProps {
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

export interface HostCdpPreferenceRowsProps {
  config: ComposerHUDConfig;
  optimizeModelOptions: TitleModelOption[] | null;
  isSavingConfig: boolean;
  /** 'grid'：弹窗底部模型卡片；'rows'：设置页标准双行 */
  layout?: 'grid' | 'rows';
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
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

  if (layout === 'grid') {
    return (
      <div className="grid grid-cols-1 gap-2.5">
        <div className="flex flex-col justify-between gap-2.5 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] bg-[var(--md-sys-color-surface)] px-3.5 py-3 dark:bg-[var(--md-sys-color-surface-container)]">
          <div className="flex h-6 items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <span className="shrink-0" style={{ color: 'var(--studio-text-accent, #075985)' }}>
                <Zap size={15} />
              </span>
              <span className="truncate text-[12.5px] font-semibold text-[var(--md-sys-color-on-surface)]">
                {s.composerHudOptimizeModelLabel}
              </span>
            </div>
            <span className="shrink-0 rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-0.5 text-[11px] font-medium leading-none text-[var(--studio-text-muted,#4B5B70)]">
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
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-2.5">
      <HostCdpAutoInjectControl
        config={config}
        isSavingConfig={isSavingConfig}
        onSaveConfigPatch={onSaveConfigPatch}
      />

      <div className="rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[var(--md-sys-color-surface-container-low)]/50 px-3.5 py-2.5 dark:bg-[var(--md-sys-color-surface-container)]">
        <SettingRow
          icon={<Zap size={18} />}
          title={s.composerHudOptimizeModelLabel}
          description={s.composerHudOptimizeModelDesc}
        >
          <OptimizeModelSelector
            activeModel={activeModel}
            optimizeModelOptions={optimizeModelOptions}
            isSavingConfig={isSavingConfig}
            onSelectModel={(modelId) => void onSaveConfigPatch({ optimize_model: modelId })}
          />
        </SettingRow>
      </div>
    </div>
  );
};

export interface HostGlobalCtaButtonsProps {
  summary: HostCdpOverviewSummary;
  isProbing: boolean;
  pendingActionHost: string | null;
  pendingActionKind?: HostCdpActionKind | null;
  size?: 'xs' | 'sm';
  showRefresh?: boolean;
  onRefresh?: () => void;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
}

export const HostGlobalCtaButtons: React.FC<HostGlobalCtaButtonsProps> = ({
  summary,
  isProbing,
  pendingActionHost,
  pendingActionKind = null,
  size = 'xs',
  showRefresh = true,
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
  const iconSize = size === 'sm' ? 12 : 11;

  const injectAllBtn = (
    <StudioButton
      variant={summary.hasReady ? 'primary' : 'neutral'}
      size={size}
      icon={<Play size={iconSize} />}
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
          size={size}
          icon={<Square size={iconSize} />}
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

      {showRefresh && onRefresh && (
        <StudioIconButton
          icon={<RefreshCw size={13.5} className={isProbing ? 'animate-spin' : ''} />}
          size={size === 'sm' ? 'sm' : 'xs'}
          variant="outlined"
          className={size === 'xs' ? '!h-[26px] !w-[26px]' : undefined}
          tooltip={s.composerHudRefreshStatus}
          disabled={isProbing || isBusy}
          onClick={onRefresh}
        />
      )}
    </div>
  );
};

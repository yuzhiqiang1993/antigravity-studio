import React, { useCallback, useMemo, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  ChevronDown,
  Play,
  RefreshCw,
  Square,
  Wrench,
  Zap,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../i18n';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../mygo';
import { SettingRow } from '../screens/Settings/components/SettingRow';
import { StatusBadge, type StatusBadgeVariant } from './StatusBadge';
import { StudioButton } from './StudioButton';
import { StudioIconButton } from './StudioIconButton';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from './StudioMenu';
import { StudioSwitch } from './StudioSwitch';
import { StudioTooltip } from './StudioTooltip';
import {
  CDP_HOST_ICON_SRC,
  type CdpHostKey,
  type CdpHostState,
  type HostCdpOverviewSummary,
  supportsArgvDebugEnable,
} from './hostCdpLogic';

export type OrderedHostItem = HostCDPStatus & { hostKey: CdpHostKey; resolvedState: CdpHostState };

function useHostBadgeMapper() {
  const { s } = useTranslation();

  return useCallback(
    (state: CdpHostState): { variant: StatusBadgeVariant; label: string; ping?: boolean } => {
      switch (state) {
        case 'injected':
          return { variant: 'active', label: s.composerHudStateInjected, ping: false };
        case 'ready':
          return { variant: 'info', label: s.composerHudStateReady };
        case 'debug_disabled':
          return { variant: 'warning', label: s.composerHudStateDebugDisabled };
        case 'not_installed':
          return { variant: 'neutral', label: s.composerHudStateNotInstalled };
        case 'not_running':
        default:
          return { variant: 'neutral', label: s.composerHudStateNotRunning };
      }
    },
    [
      s.composerHudStateInjected,
      s.composerHudStateReady,
      s.composerHudStateDebugDisabled,
      s.composerHudStateNotInstalled,
      s.composerHudStateNotRunning,
    ],
  );
}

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
          'border-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_38%,transparent)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)]',
        hoverClass: 'hover:bg-[var(--md-sys-color-surface-container-low)] dark:hover:bg-white/[0.06]',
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
          'border-[var(--studio-badge-info-border)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] shadow-2xs',
        hoverClass:
          'hover:bg-[var(--studio-badge-info-bg)]',
        statusText: t('composerHudHeaderReady', { count: summary.readyCount }),
      };
    }

    if (summary.hasDebugDisabled) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-warning-border)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)]',
        hoverClass: 'hover:bg-[var(--studio-badge-warning-bg)]',
        statusText: s.composerHudHeaderAttention,
      };
    }

    return {
      wrapperClass:
        'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]',
      hoverClass:
        'hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container-low)] dark:hover:bg-white/[0.06]',
      statusText: s.composerHudHeaderIdle,
    };
  }, [isBusy, summary, s, t]);
}

export interface OptimizeModelSelectorProps {
  activeModel: string;
  optimizeModelOptions: TitleModelOption[];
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
  const [menuOpen, setModelMenuOpen] = useState(false);

  const normalizedModelOptions = useMemo<TitleModelOption[]>(() => {
    const autoOpt: TitleModelOption = {
      id: '',
      display_name: s.composerHudOptimizeModelAuto,
      group_name: s.composerHudOptimizeModelAutoGroup,
    };
    const seen = new Set<string>(['']);
    const list: TitleModelOption[] = [autoOpt];
    for (const opt of optimizeModelOptions) {
      const id = (opt?.id || '').trim();
      if (!id || seen.has(id)) continue;
      seen.add(id);
      list.push({
        id,
        display_name: opt.display_name?.trim() || id,
        group_name: opt.group_name?.trim() || 'Gemini',
        variant_label: opt.variant_label,
      });
    }
    return list;
  }, [optimizeModelOptions, s.composerHudOptimizeModelAuto, s.composerHudOptimizeModelAutoGroup]);

  const modelGroups = useMemo(() => {
    const groups = new Map<string, TitleModelOption[]>();
    for (const option of normalizedModelOptions) {
      const groupName = option.group_name || 'Gemini';
      const bucket = groups.get(groupName);
      if (bucket) bucket.push(option);
      else groups.set(groupName, [option]);
    }
    return Array.from(groups.entries());
  }, [normalizedModelOptions]);

  const currentModelDisplay = useMemo(() => {
    const matched = normalizedModelOptions.find((option) => option.id === activeModel);
    if (matched) return matched.display_name || matched.id;
    return activeModel || s.composerHudOptimizeModelAuto;
  }, [activeModel, normalizedModelOptions, s.composerHudOptimizeModelAuto]);

  return (
    <div className={clsx('relative', fullWidth ? 'w-full' : 'w-[236px]')}>
      <button
        type="button"
        disabled={isSavingConfig}
        aria-label={s.composerHudOptimizeModelLabel}
        onClick={() => setModelMenuOpen((open) => !open)}
        className={clsx(
          'flex h-8 w-full scroll-mb-4 cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 text-left transition-colors disabled:opacity-60',
          menuOpen
            ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-surface-container-high)]'
            : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container)]',
        )}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <Zap size={12} className="shrink-0 text-[var(--studio-text-accent,#075985)]" />
          <span className="truncate text-xs font-medium text-[var(--md-sys-color-on-surface)]">
            {currentModelDisplay}
          </span>
        </span>
        <ChevronDown
          size={13}
          className={clsx(
            'shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform duration-150',
            menuOpen && 'rotate-180',
          )}
        />
      </button>

      <StudioDropdownMenu
        open={menuOpen}
        onClose={() => setModelMenuOpen(false)}
        align={menuAlign}
        minWidth={236}
        maxHeight={300}
      >
        {modelGroups.map(([groupName, models], groupIndex) => (
          <div key={groupName}>
            {groupIndex > 0 && <StudioMenuDivider />}
            <StudioMenuSectionLabel text={groupName} />
            {models.map((option) => (
              <StudioDropdownMenuItem
                key={option.id || '__auto__'}
                text={option.display_name || option.id}
                isSelected={activeModel === option.id}
                showCheckSlot
                onClick={() => {
                  setModelMenuOpen(false);
                  if (option.id !== activeModel && !isSavingConfig) {
                    onSelectModel(option.id);
                  }
                }}
              />
            ))}
          </div>
        ))}
      </StudioDropdownMenu>
    </div>
  );
};

export interface HostCdpEndpointListProps {
  orderedHosts: OrderedHostItem[];
  pendingActionHost: string | null;
  restartNoticeHosts: Record<string, boolean>;
  reducedMotion: boolean;
  surfaceClassName?: string;
  /** 可选顶部总控条，将总览与宿主轨整合进单一精密控制台容器 */
  headerBar?: React.ReactNode;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
}

export const HostCdpEndpointList: React.FC<HostCdpEndpointListProps> = ({
  orderedHosts,
  pendingActionHost,
  restartNoticeHosts,
  reducedMotion,
  surfaceClassName,
  headerBar,
  onEnableDebug,
  onInject,
  onStop,
}) => {
  const { s, t } = useTranslation();
  const getHostBadgeMeta = useHostBadgeMapper();
  const isBusy = pendingActionHost !== null;

  return (
    <div
      className={clsx(
        'overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)] shadow-2xs',
        surfaceClassName ??
          'bg-[var(--md-sys-color-surface)] dark:bg-[var(--md-sys-color-surface-container)]',
      )}
    >
      {headerBar && (
        <div className="border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_90%,transparent)] px-4 py-3 dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-highest)_42%,transparent)]">
          {headerBar}
        </div>
      )}
      <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
        {orderedHosts.map((host) => {
          const badgeMeta = getHostBadgeMeta(host.resolvedState);
          const hasPendingRestart =
            supportsArgvDebugEnable(host.hostKey) &&
            !host.debug_enabled &&
            !host.is_injected &&
            Boolean(host.needs_restart || restartNoticeHosts[host.hostKey]);
          const showEnableDebugBtn =
            supportsArgvDebugEnable(host.hostKey) &&
            !hasPendingRestart &&
            (host.resolvedState === 'debug_disabled' ||
              (host.resolvedState === 'not_running' && host.is_installed && !host.argv_configured));
          const isRowBusy = pendingActionHost === host.hostKey || pendingActionHost === 'all';
          const showPortMeta =
            (host.debug_enabled || host.resolvedState === 'injected') &&
            (Boolean(host.debug_port) || host.target_count > 0);
          const showAppHint = host.hostKey === 'app' && host.resolvedState === 'debug_disabled';
          const showHostError = Boolean(host.last_error) && host.resolvedState !== 'injected';
          const hasAction =
            showEnableDebugBtn || host.resolvedState === 'ready' || host.resolvedState === 'injected';
          const hasSupportingDetails =
            showPortMeta || hasPendingRestart || showAppHint || showHostError;
          const isInactiveMuted =
            (host.resolvedState === 'not_running' || host.resolvedState === 'not_installed') &&
            !hasAction &&
            !hasSupportingDetails;

          const iconContainerClass =
            host.resolvedState === 'injected'
              ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]'
              : host.resolvedState === 'ready'
                ? 'border-[var(--studio-badge-info-border)] bg-[var(--studio-badge-info-bg)]'
                : host.resolvedState === 'debug_disabled'
                  ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)]'
                  : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container-high)]';

          return (
            <div
              key={host.hostKey}
              data-cdp-host-row={host.hostKey}
              className={clsx(
                'relative flex flex-wrap items-center justify-between gap-3 px-4 transition-colors duration-150 sm:flex-nowrap',
                isInactiveMuted
                  ? 'py-2.5 bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_32%,transparent)]'
                  : 'py-3 hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_55%,transparent)]',
              )}
            >
              {host.resolvedState === 'injected' && (
                <span
                  aria-hidden="true"
                  className="absolute inset-y-2.5 left-0 w-[3px] rounded-r-full bg-[var(--studio-badge-active-dot)]"
                />
              )}

              <div className="flex min-w-0 flex-1 items-center gap-3">
                <span
                  className={clsx(
                    'flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border transition-colors duration-200',
                    iconContainerClass,
                    (host.resolvedState === 'not_installed' || isInactiveMuted) && 'opacity-50 grayscale',
                  )}
                >
                  <img
                    src={CDP_HOST_ICON_SRC[host.hostKey]}
                    alt={host.name}
                    className="h-4 w-4 object-contain opacity-90 dark:invert"
                  />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={clsx(
                        'truncate text-[13px] font-semibold',
                        isInactiveMuted
                          ? 'text-[var(--studio-text-secondary)]'
                          : 'text-[var(--md-sys-color-on-surface)]',
                      )}
                    >
                      {host.name}
                    </span>
                    <StatusBadge
                      size="sm"
                      variant={badgeMeta.variant}
                      label={badgeMeta.label}
                      ping={Boolean(badgeMeta.ping && !reducedMotion)}
                    />
                  </div>

                  {showPortMeta && (
                    <div className="mt-1 flex flex-wrap items-center gap-1.5 font-mono text-[11px] tabular-nums text-[var(--studio-text-muted,#4B5B70)]">
                      {Boolean(host.debug_port) && (
                        <span className="inline-flex items-center rounded bg-[var(--md-sys-color-surface-container-low)] px-1.5 py-0.5 text-[11px] leading-none text-[var(--studio-text-secondary)] dark:bg-[var(--md-sys-color-surface-container-high)]">
                          {t('composerHudPortMeta', { port: host.debug_port ?? 0 })}
                        </span>
                      )}
                      {Boolean(host.debug_port) && host.target_count > 0 && (
                        <span aria-hidden="true" className="opacity-50">
                          ·
                        </span>
                      )}
                      {host.target_count > 0 && (
                        <span title={s.composerHudPagesTooltip}>
                          {t('composerHudPagesMeta', {
                            injected: host.injected_count,
                            targets: host.target_count,
                          })}
                        </span>
                      )}
                    </div>
                  )}

                  {hasPendingRestart && (
                    <div className="mt-1.5 inline-flex items-center gap-1.5 rounded-lg border border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] px-2.5 py-1 text-[11px] font-medium text-[var(--studio-badge-success-fg)]">
                      <CheckCircle2 size={12} className="shrink-0 text-[var(--studio-badge-success-dot)]" />
                      <span>{s.composerHudRestartRequiredHint}</span>
                    </div>
                  )}

                  {showAppHint && (
                    <p className="mt-1 text-[11px] leading-snug text-[var(--studio-text-warning)]">
                      {s.composerHudAppDebugHint}
                    </p>
                  )}

                  {showHostError && (
                    <div
                      title={host.last_error}
                      className="mt-1 flex items-center gap-1 text-[11px] text-[var(--studio-text-error)]"
                    >
                      <AlertCircle size={12} className="shrink-0" />
                      <span className="truncate">{host.last_error}</span>
                    </div>
                  )}
                </div>
              </div>

              {hasAction && (
                <div className="flex shrink-0 items-center justify-end gap-2">
                  {showEnableDebugBtn && (
                    <StudioTooltip text={s.composerHudEnableDebugTooltip} position="above">
                      <StudioButton
                        variant={host.resolvedState === 'debug_disabled' ? 'tonal' : 'outlined'}
                        size="xs"
                        icon={<Wrench size={12} />}
                        loading={isRowBusy}
                        disabled={isBusy}
                        onClick={() => void onEnableDebug(host.hostKey, host.name)}
                      >
                        {s.composerHudEnableDebugBtn}
                      </StudioButton>
                    </StudioTooltip>
                  )}

                  {host.resolvedState === 'ready' && (
                    <StudioButton
                      variant="primary"
                      size="xs"
                      icon={<Play size={11} />}
                      loading={isRowBusy}
                      disabled={isBusy}
                      onClick={() => void onInject(host.hostKey)}
                    >
                      {s.composerHudInjectHostBtn}
                    </StudioButton>
                  )}

                  {host.resolvedState === 'injected' && (
                    <StudioButton
                      variant="destructive-outline"
                      size="xs"
                      icon={<Square size={11} />}
                      loading={isRowBusy}
                      disabled={isBusy}
                      onClick={() => void onStop(host.hostKey)}
                    >
                      {s.composerHudStopHostBtn}
                    </StudioButton>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
};

export const HostCdpAutoInjectControl: React.FC<Pick<HostCdpPreferenceRowsProps, 'config' | 'isSavingConfig' | 'onSaveConfigPatch'>> = ({
  config,
  isSavingConfig,
  onSaveConfigPatch,
}) => {
  const { s } = useTranslation();
  return (
    <section className={clsx(
      'rounded-xl border px-4 py-3.5 transition-colors duration-200',
      config.auto_inject
        ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]'
        : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]',
    )}>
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
  optimizeModelOptions: TitleModelOption[];
  isSavingConfig: boolean;
  /** 'grid'：弹窗底部模型卡片（自动启用独立置顶）；'rows'：设置页标准双行 */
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
              <span
                className="shrink-0"
                style={{ color: 'var(--studio-text-accent, #075985)' }}
              >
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
  size = 'xs',
  showRefresh = true,
  onRefresh,
  onInject,
  onStop,
}) => {
  const { s } = useTranslation();
  const isBusy = pendingActionHost !== null;
  const iconSize = size === 'sm' ? 12 : 11;

  const injectAllBtn = (
    <StudioButton
      variant={summary.hasReady ? 'primary' : 'neutral'}
      size={size}
      icon={<Play size={iconSize} />}
      loading={pendingActionHost === 'all' && !summary.hasInjected}
      disabled={isBusy || !summary.hasReady}
      onClick={() => void onInject('all')}
    >
      {s.composerHudInjectAllBtn}
    </StudioButton>
  );

  return (
    <div className="flex shrink-0 items-center gap-2">
      {summary.hasInjected && (
        <StudioButton
          variant="destructive-outline"
          size={size}
          icon={<Square size={iconSize} />}
          loading={pendingActionHost === 'all'}
          disabled={isBusy}
          onClick={() => void onStop('all')}
        >
          {s.composerHudStopAllBtn}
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

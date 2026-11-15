import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  ChevronDown,
  Loader2,
  Play,
  RefreshCw,
  Settings2,
  Sparkles,
  Square,
  Wrench,
  Zap,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../i18n';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { notify } from '../stores/useNotificationStore';
import { acquireHostCdpSubscription, useHostCdpStore } from '../stores/useHostCdpStore';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../mygo';
import { SettingRow } from '../screens/Settings/components/SettingRow';
import { noDragStyle } from '../utils/windowControls';
import { popElement } from './motion/gsapMotion';
import { StatusBadge, type StatusBadgeVariant } from './StatusBadge';
import { StudioButton } from './StudioButton';
import { StudioDialogScaffold } from './StudioDialogScaffold';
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
  resolveHostCdpToggleIntent,
  resolveOrderedHostCdpStatuses,
  summarizeHostCdpOverview,
  supportsArgvDebugEnable,
} from './hostCdpLogic';

const useIsomorphicLayoutEffect =
  typeof window !== 'undefined' ? React.useLayoutEffect : React.useEffect;

export interface HostComposerCdpPanelProps {
  /** 'overview'：紧凑生态控制卡；'settings'：对齐 SettingRow 的设置分区卡片；'modal'：弹窗内容视图 */
  variant?: 'overview' | 'settings' | 'modal';
  isDark?: boolean;
  onConfigSaved?: (config: ComposerHUDConfig) => void;
  className?: string;
}

export interface HostComposerCdpSharedActionProps {
  statuses: HostCDPStatus[];
  statusesLoaded?: boolean;
  config: ComposerHUDConfig;
  optimizeModelOptions?: TitleModelOption[];
  isProbing?: boolean;
  pendingActionHost?: string | null;
  isSavingConfig?: boolean;
  restartNoticeHosts?: Record<string, boolean>;
  onRefresh: () => void;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}

export interface HostComposerCdpPanelViewProps extends HostComposerCdpSharedActionProps {
  variant?: 'overview' | 'settings' | 'modal';
  isDark?: boolean;
  className?: string;
}

export interface HostComposerCdpHeaderControlViewProps {
  statuses: HostCDPStatus[];
  statusesLoaded?: boolean;
  pendingActionHost?: string | null;
  onInjectAll: () => void | Promise<void>;
  onStopAll: () => void | Promise<void>;
  onOpenDialog: () => void;
  className?: string;
}

export interface HostComposerCdpHeaderControlProps {
  onOpenDialog: () => void;
  className?: string;
}

export interface HostComposerCdpDialogViewProps extends HostComposerCdpSharedActionProps {
  isDark?: boolean;
  onDismiss: () => void;
}

export interface HostComposerCdpDialogProps {
  isDark?: boolean;
  onDismiss: () => void;
  onConfigSaved?: (config: ComposerHUDConfig) => void;
}

type OrderedHostItem = HostCDPStatus & { hostKey: CdpHostKey; resolvedState: CdpHostState };

/**
 * 统一连接 `useHostCdpStore` 与用户操作反馈，避免顶栏入口、配置弹窗与设置卡片重复实现逻辑。
 */
function useHostCdpController(onConfigSaved?: (config: ComposerHUDConfig) => void) {
  const { s, t } = useTranslation();

  const statuses = useHostCdpStore((state) => state.statuses);
  const statusesLoaded = useHostCdpStore((state) => state.statusesLoaded);
  const config = useHostCdpStore((state) => state.config);
  const optimizeModelOptions = useHostCdpStore((state) => state.optimizeModelOptions);
  const isProbing = useHostCdpStore((state) => state.isProbing);
  const pendingActionHost = useHostCdpStore((state) => state.pendingActionHost);
  const isSavingConfig = useHostCdpStore((state) => state.isSavingConfig);
  const restartNoticeHosts = useHostCdpStore((state) => state.restartNoticeHosts);

  useEffect(() => acquireHostCdpSubscription(), []);

  const handleRefresh = useCallback(() => {
    void useHostCdpStore.getState().fetchStatus(false);
  }, []);

  const handleEnableDebug = useCallback(
    async (hostKey: CdpHostKey, hostName: string) => {
      const res = await useHostCdpStore.getState().enableDebug(hostKey);
      if (res.ok) {
        notify.success(t('composerHudEnableDebugSuccess', { name: hostName }));
      } else {
        notify.error(t('composerHudEnableDebugFailed', { error: res.error || 'Unknown error' }));
      }
    },
    [t],
  );

  const handleInject = useCallback(
    async (hostType = 'all') => {
      const res = await useHostCdpStore.getState().injectHost(hostType);
      if (res.ok) {
        notify.success(s.composerHudInjectSuccess);
      } else {
        notify.error(t('composerHudInjectFailed', { error: res.error || 'Unknown error' }));
      }
    },
    [s.composerHudInjectSuccess, t],
  );

  const handleStop = useCallback(
    async (hostType = 'all') => {
      const res = await useHostCdpStore.getState().stopHost(hostType);
      if (res.ok) {
        notify.success(s.composerHudStopSuccess);
      } else {
        notify.error(t('composerHudStopFailed', { error: res.error || 'Unknown error' }));
      }
    },
    [s.composerHudStopSuccess, t],
  );

  const handleSaveConfigPatch = useCallback(
    async (patch: Partial<ComposerHUDConfig>) => {
      const res = await useHostCdpStore.getState().saveConfig(patch);
      if (res.ok) {
        onConfigSaved?.(res.config);
        notify.success(s.composerHudConfigSaved);
      } else {
        notify.error(t('composerHudConfigSaveFailed', { error: res.error || 'Unknown error' }));
      }
    },
    [onConfigSaved, s.composerHudConfigSaved, t],
  );

  return {
    statuses,
    statusesLoaded,
    config,
    optimizeModelOptions,
    isProbing,
    pendingActionHost,
    isSavingConfig,
    restartNoticeHosts,
    handleRefresh,
    handleEnableDebug,
    handleInject,
    handleStop,
    handleSaveConfigPatch,
  };
}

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

function useSummaryBadgeMeta(summary: HostCdpOverviewSummary) {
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

interface OptimizeModelSelectorProps {
  activeModel: string;
  optimizeModelOptions: TitleModelOption[];
  isSavingConfig: boolean;
  fullWidth?: boolean;
  menuAlign?: 'left' | 'right';
  onSelectModel: (modelId: string) => void;
}

const OptimizeModelSelector: React.FC<OptimizeModelSelectorProps> = ({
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
          'flex h-8 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 text-left transition-colors disabled:opacity-60',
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

interface HostCdpEndpointListProps {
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

const HostCdpEndpointList: React.FC<HostCdpEndpointListProps> = ({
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
          const hasAction =
            showEnableDebugBtn || host.resolvedState === 'ready' || host.resolvedState === 'injected';
          const hasSupportingDetails =
            showPortMeta || hasPendingRestart || showAppHint || Boolean(host.last_error);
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
                        <span>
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

                  {host.last_error && (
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

interface HostCdpPreferenceRowsProps {
  config: ComposerHUDConfig;
  optimizeModelOptions: TitleModelOption[];
  isSavingConfig: boolean;
  /** 'grid'：弹窗底部轻量双栏卡片；'rows'：设置页标准 SettingRow 双行 */
  layout?: 'grid' | 'rows';
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}

const HostCdpPreferenceRows: React.FC<HostCdpPreferenceRowsProps> = ({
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
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <div className="flex flex-col justify-between gap-2.5 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_80%,transparent)] bg-[var(--md-sys-color-surface)] px-3.5 py-3 dark:bg-[var(--md-sys-color-surface-container)]">
          <div className="flex h-6 items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <span
                className="shrink-0"
                style={{ color: 'var(--studio-text-accent, #075985)' }}
              >
                <Sparkles size={15} />
              </span>
              <span className="truncate text-[12.5px] font-semibold text-[var(--md-sys-color-on-surface)]">
                {s.composerHudAutoInjectLabel}
              </span>
            </div>
            <StudioSwitch
              checked={Boolean(config.auto_inject)}
              disabled={isSavingConfig}
              onChange={(checked) => void onSaveConfigPatch({ auto_inject: checked })}
            />
          </div>
          <div className="flex min-h-[32px] items-center">
            <p className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
              {s.composerHudAutoInjectDesc}
            </p>
          </div>
        </div>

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
    <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)]">
      <div className="py-2.5">
        <SettingRow
          icon={<Sparkles size={18} />}
          title={s.composerHudAutoInjectLabel}
          description={s.composerHudAutoInjectDesc}
        >
          <StudioSwitch
            checked={Boolean(config.auto_inject)}
            disabled={isSavingConfig}
            onChange={(checked) => void onSaveConfigPatch({ auto_inject: checked })}
          />
        </SettingRow>
      </div>

      <div className="py-2.5">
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

interface HostGlobalCtaButtonsProps {
  summary: HostCdpOverviewSummary;
  isProbing: boolean;
  pendingActionHost: string | null;
  size?: 'xs' | 'sm';
  showRefresh?: boolean;
  onRefresh?: () => void;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
}

const HostGlobalCtaButtons: React.FC<HostGlobalCtaButtonsProps> = ({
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

/**
 * 中枢页右上角组合控制入口：
 * 左半区提供固定宽度的状态胶囊与一键开/关主操作，右半区随时唤起配置与状态弹窗。
 */
export const HostComposerCdpHeaderControlView: React.FC<HostComposerCdpHeaderControlViewProps> = ({
  statuses,
  statusesLoaded = true,
  pendingActionHost = null,
  onInjectAll,
  onStopAll,
  onOpenDialog,
  className,
}) => {
  const { s, t } = useTranslation();
  const reducedMotion = useReducedMotion();
  const summary = useMemo(() => summarizeHostCdpOverview(statuses), [statuses]);
  const intent = useMemo(
    () => resolveHostCdpToggleIntent(summary, statusesLoaded),
    [summary, statusesLoaded],
  );

  const isAllBusy = pendingActionHost === 'all';
  const statusTier = isAllBusy
    ? summary.hasInjected
      ? 'closing'
      : 'opening'
    : summary.hasInjected
      ? 'active'
      : summary.hasReady
        ? 'ready'
        : summary.hasDebugDisabled
          ? 'attention'
          : 'idle';

  const pillBadgeRef = useRef<HTMLSpanElement | null>(null);
  const prevStatusKeyRef = useRef<string>(`${statusTier}:${summary.injectedCount}:${summary.readyCount}`);

  useIsomorphicLayoutEffect(() => {
    const nextKey = `${statusTier}:${summary.injectedCount}:${summary.readyCount}`;
    const prevKey = prevStatusKeyRef.current;
    prevStatusKeyRef.current = nextKey;
    if (nextKey === prevKey || reducedMotion) return;

    const badgeTween = popElement(pillBadgeRef.current, 1.1);
    return () => {
      badgeTween?.kill();
    };
  }, [statusTier, summary.injectedCount, summary.readyCount, reducedMotion]);

  const visualState = useMemo(() => {
    if (isAllBusy) {
      return {
        wrapperClass:
          'border-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_38%,transparent)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)]',
        hoverClass: 'hover:bg-[var(--md-sys-color-surface-container-low)] dark:hover:bg-white/[0.06]',
        dotClass: 'bg-[var(--studio-text-accent,#075985)]',
        chipClass:
          'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_14%,transparent)] text-[var(--studio-text-accent,#075985)]',
        statusText: summary.hasInjected
          ? s.composerHudHeaderBusyClosing
          : s.composerHudHeaderBusyOpening,
        tooltip: summary.hasInjected
          ? s.composerHudHeaderBusyClosing
          : s.composerHudHeaderBusyOpening,
        showDot: false,
        pulse: false,
      };
    }

    if (summary.hasInjected) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] shadow-2xs',
        hoverClass: 'hover:bg-[var(--studio-badge-active-hover-bg)]',
        dotClass: 'bg-[var(--studio-badge-active-dot)]',
        chipClass:
          'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_24%,transparent)] text-[var(--studio-badge-active-fg)]',
        statusText: `${summary.injectedCount}/${summary.totalHosts}`,
        tooltip: t('composerHudHeaderToggleOffTooltip', {
          injected: summary.injectedCount,
          total: summary.totalHosts,
        }),
        showDot: true,
        pulse: false,
      };
    }

    if (summary.hasReady) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-info-border)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] shadow-2xs',
        hoverClass:
          'hover:bg-[var(--studio-badge-info-bg)]',
        dotClass: 'bg-[var(--studio-badge-info-dot)]',
        chipClass:
          'bg-[var(--studio-badge-info-bg)] text-[var(--studio-badge-info-fg)]',
        statusText: t('composerHudHeaderReady', { count: summary.readyCount }),
        tooltip: t('composerHudHeaderToggleOnTooltip', { count: summary.readyCount }),
        showDot: true,
        pulse: false,
      };
    }

    if (summary.hasDebugDisabled) {
      return {
        wrapperClass:
          'border-[var(--studio-badge-warning-border)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)]',
        hoverClass: 'hover:bg-[var(--studio-badge-warning-bg)]',
        dotClass: 'bg-[var(--studio-badge-warning-dot)]',
        chipClass: 'bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
        statusText: s.composerHudHeaderAttention,
        tooltip: s.composerHudHeaderToggleSetupTooltip,
        showDot: true,
        pulse: false,
      };
    }

    return {
      wrapperClass:
        'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]',
      hoverClass:
        'hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container-low)] dark:hover:bg-white/[0.06]',
      dotClass: 'bg-[var(--studio-badge-neutral-dot)]',
      chipClass: 'bg-[var(--studio-badge-neutral-bg)] text-[var(--studio-badge-neutral-fg)]',
      statusText: s.composerHudHeaderIdle,
      tooltip: s.composerHudHeaderToggleSetupTooltip,
      showDot: false,
      pulse: false,
    };
  }, [isAllBusy, summary, s, t]);

  const handlePrimaryClick = useCallback(() => {
    if (isAllBusy) return;
    if (intent === 'stop') {
      void onStopAll();
      return;
    }
    if (intent === 'inject') {
      void onInjectAll();
      return;
    }
    onOpenDialog();
  }, [isAllBusy, intent, onInjectAll, onStopAll, onOpenDialog]);

  return (
    <div
      className={clsx(
        'inline-flex h-[30px] items-center rounded-lg border text-xs font-semibold transition-colors duration-150 select-none',
        visualState.wrapperClass,
        className,
      )}
      data-testid="composer-hud-header-control"
    >
      <StudioTooltip text={visualState.tooltip} position="below" delay={260}>
        <button
          type="button"
          data-app-region="no-drag"
          data-testid="composer-hud-header-toggle"
          style={noDragStyle}
          disabled={isAllBusy}
          aria-pressed={summary.hasInjected}
          aria-label={`${s.composerHudHeaderLabel} ${visualState.statusText}`}
          onClick={handlePrimaryClick}
          className={clsx(
            'inline-flex h-full cursor-pointer items-center gap-1.5 rounded-l-[7px] pl-2.5 pr-2 transition-colors duration-150 active:scale-[0.98] disabled:cursor-wait disabled:opacity-75',
            visualState.hoverClass,
          )}
        >
          {isAllBusy ? (
            <Loader2 size={13} className="shrink-0 animate-spin text-[var(--studio-text-accent,#075985)]" />
          ) : (
            <Sparkles size={13} className="shrink-0" />
          )}
          <span>{s.composerHudHeaderLabel}</span>
          <span
            ref={pillBadgeRef}
            className={clsx(
              'inline-flex w-[60px] shrink-0 items-center justify-center gap-1 rounded px-1 py-[1px] text-[10.5px] leading-tight tabular-nums transition-colors duration-150',
              visualState.chipClass,
            )}
          >
            {visualState.showDot && (
              <span
                className={clsx(
                  'h-1.5 w-1.5 shrink-0 rounded-full',
                  visualState.dotClass,
                  visualState.pulse && !reducedMotion && 'studio-dot-gentle',
                )}
              />
            )}
            <span className="truncate">{visualState.statusText}</span>
          </span>
        </button>
      </StudioTooltip>

      <span aria-hidden="true" className="h-3.5 w-px shrink-0 bg-current opacity-20" />

      <StudioTooltip text={s.composerHudHeaderConfigureTooltip} position="below" delay={260}>
        <button
          type="button"
          data-app-region="no-drag"
          data-testid="composer-hud-header-configure"
          style={noDragStyle}
          aria-label={s.composerHudHeaderConfigureTooltip}
          onClick={onOpenDialog}
          className={clsx(
            'group/cfg inline-flex h-full cursor-pointer items-center justify-center rounded-r-[7px] px-2 transition-colors duration-150 active:scale-95',
            visualState.hoverClass,
          )}
        >
          <Settings2
            size={13}
            className="transition-transform duration-200 group-hover/cfg:rotate-12"
          />
        </button>
      </StudioTooltip>
    </div>
  );
};

/**
 * 中枢页右上角「宿主界面增强」智能入口容器，直连 `useHostCdpStore`。
 */
export const HostComposerCdpHeaderControl: React.FC<HostComposerCdpHeaderControlProps> = ({
  onOpenDialog,
  className,
}) => {
  const {
    statuses,
    statusesLoaded,
    pendingActionHost,
    handleInject,
    handleStop,
  } = useHostCdpController();

  return (
    <HostComposerCdpHeaderControlView
      statuses={statuses}
      statusesLoaded={statusesLoaded}
      pendingActionHost={pendingActionHost}
      onInjectAll={() => handleInject('all')}
      onStopAll={() => handleStop('all')}
      onOpenDialog={onOpenDialog}
      className={className}
    />
  );
};

export interface HostComposerCdpDialogContentProps extends HostComposerCdpSharedActionProps {
  isDark?: boolean;
}

/**
 * 纯受控配置弹窗正文（可在 SSR 与浏览器弹窗中共用）：
 * 单框精密控制台结构：上方整合总控栏与三端宿主状态轨，下方为仅保留 2 项偏好的轻量双栏控制带。
 */
export const HostComposerCdpDialogContent: React.FC<HostComposerCdpDialogContentProps> = ({
  statuses,
  statusesLoaded = true,
  config,
  optimizeModelOptions = [],
  isProbing = false,
  pendingActionHost = null,
  isSavingConfig = false,
  restartNoticeHosts = {},
  onRefresh,
  onEnableDebug,
  onInject,
  onStop,
  onSaveConfigPatch,
}) => {
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const orderedHosts = useMemo(() => resolveOrderedHostCdpStatuses(statuses), [statuses]);
  const summary = useMemo(() => summarizeHostCdpOverview(orderedHosts), [orderedHosts]);
  const summaryBadge = useSummaryBadgeMeta(summary);

  return (
    <div className="space-y-3.5">
      {/* 1. 核心主角区：总控栏 + 三端宿主状态轨（单一一体式控制台容器） */}
      <section aria-label={s.composerHudDialogHostsSection}>
        <HostCdpEndpointList
          orderedHosts={orderedHosts}
          pendingActionHost={pendingActionHost}
          restartNoticeHosts={restartNoticeHosts}
          reducedMotion={reducedMotion}
          headerBar={
            <div className="flex flex-wrap items-center justify-between gap-2.5">
              <div className="flex min-w-0 items-center gap-2">
                <h4 className="text-[12.5px] font-bold tracking-tight text-[var(--md-sys-color-on-surface)]">
                  {s.composerHudDialogHostsSection}
                </h4>
                {statusesLoaded && (
                  <StatusBadge
                    size="sm"
                    variant={summaryBadge.variant}
                    label={summaryBadge.text}
                    ping={Boolean(summary.hasInjected && !reducedMotion)}
                  />
                )}
              </div>
              <HostGlobalCtaButtons
                summary={summary}
                isProbing={isProbing}
                pendingActionHost={pendingActionHost}
                size="xs"
                showRefresh={Boolean(onRefresh)}
                onRefresh={onRefresh}
                onInject={onInject}
                onStop={onStop}
              />
            </div>
          }
          onEnableDebug={onEnableDebug}
          onInject={onInject}
          onStop={onStop}
        />
      </section>

      {/* 2. 轻量偏好带：移除风格选项后收敛为双列紧凑控制卡片 */}
      <section aria-label={s.composerHudDialogPrefsSection}>
        <div className="mb-2 flex items-center justify-between gap-2 px-0.5">
          <h4 className="text-xs font-semibold tracking-tight text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary)]">
            {s.composerHudDialogPrefsSection}
          </h4>
          {isSavingConfig && (
            <div className="flex items-center gap-1.5 text-[11px] text-[var(--studio-text-muted,#4B5B70)]">
              <Loader2 size={12} className="shrink-0 animate-spin" />
              <span>{s.composerHudDialogSavingHint}</span>
            </div>
          )}
        </div>
        <HostCdpPreferenceRows
          config={config}
          optimizeModelOptions={optimizeModelOptions}
          isSavingConfig={isSavingConfig}
          layout="grid"
          onSaveConfigPatch={onSaveConfigPatch}
        />
      </section>
    </div>
  );
};

/**
 * 纯受控配置弹窗（包裹 `StudioDialogScaffold`，支持右上角关闭、Esc 与点击遮罩关闭）。
 */
export const HostComposerCdpDialogView: React.FC<HostComposerCdpDialogViewProps> = ({
  statuses,
  statusesLoaded = true,
  config,
  optimizeModelOptions = [],
  isProbing = false,
  pendingActionHost = null,
  isSavingConfig = false,
  restartNoticeHosts = {},
  isDark = false,
  onRefresh,
  onEnableDebug,
  onInject,
  onStop,
  onSaveConfigPatch,
  onDismiss,
}) => {
  const { s } = useTranslation();

  return (
    <StudioDialogScaffold
      title={s.composerHudDialogTitle}
      subtitle={s.composerHudSubtitle}
      icon={<Sparkles size={18} className="text-[var(--studio-text-accent,#075985)]" />}
      maxWidth={580}
      maxHeight="90vh"
      contentClassName="pb-6"
      onDismiss={onDismiss}
    >
      <HostComposerCdpDialogContent
        isDark={isDark}
        statuses={statuses}
        statusesLoaded={statusesLoaded}
        config={config}
        optimizeModelOptions={optimizeModelOptions}
        isProbing={isProbing}
        pendingActionHost={pendingActionHost}
        isSavingConfig={isSavingConfig}
        restartNoticeHosts={restartNoticeHosts}
        onRefresh={onRefresh}
        onEnableDebug={onEnableDebug}
        onInject={onInject}
        onStop={onStop}
        onSaveConfigPatch={onSaveConfigPatch}
      />
    </StudioDialogScaffold>
  );
};

/**
 * 中枢页弹出的「宿主界面增强」配置与状态对话框，直连 `useHostCdpStore`。
 */
export const HostComposerCdpDialog: React.FC<HostComposerCdpDialogProps> = ({
  isDark = false,
  onDismiss,
  onConfigSaved,
}) => {
  const controller = useHostCdpController(onConfigSaved);

  return (
    <HostComposerCdpDialogView
      isDark={isDark}
      statuses={controller.statuses}
      statusesLoaded={controller.statusesLoaded}
      config={controller.config}
      optimizeModelOptions={controller.optimizeModelOptions}
      isProbing={controller.isProbing}
      pendingActionHost={controller.pendingActionHost}
      isSavingConfig={controller.isSavingConfig}
      restartNoticeHosts={controller.restartNoticeHosts}
      onRefresh={controller.handleRefresh}
      onEnableDebug={controller.handleEnableDebug}
      onInject={controller.handleInject}
      onStop={controller.handleStop}
      onSaveConfigPatch={controller.handleSaveConfigPatch}
      onDismiss={onDismiss}
    />
  );
};

/**
 * 纯受控视图：渲染三端宿主 CDP 调试状态与 Composer HUD 控制卡片（供「设置 -> 常规偏好」及单测使用）。
 */
export const HostComposerCdpPanelView: React.FC<HostComposerCdpPanelViewProps> = ({
  variant = 'settings',
  isDark = false,
  statuses,
  statusesLoaded = true,
  config,
  optimizeModelOptions = [],
  isProbing = false,
  pendingActionHost = null,
  isSavingConfig = false,
  restartNoticeHosts = {},
  onRefresh,
  onEnableDebug,
  onInject,
  onStop,
  onSaveConfigPatch,
  className,
}) => {
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const orderedHosts = useMemo(() => resolveOrderedHostCdpStatuses(statuses), [statuses]);
  const summary = useMemo(() => summarizeHostCdpOverview(orderedHosts), [orderedHosts]);
  const summaryBadge = useSummaryBadgeMeta(summary);

  if (variant === 'modal') {
    return (
      <section aria-label={s.composerHudTitle} className={className}>
        <HostComposerCdpDialogContent
          isDark={isDark}
          statuses={statuses}
          statusesLoaded={statusesLoaded}
          config={config}
          optimizeModelOptions={optimizeModelOptions}
          isProbing={isProbing}
          pendingActionHost={pendingActionHost}
          isSavingConfig={isSavingConfig}
          restartNoticeHosts={restartNoticeHosts}
          onRefresh={onRefresh}
          onEnableDebug={onEnableDebug}
          onInject={onInject}
          onStop={onStop}
          onSaveConfigPatch={onSaveConfigPatch}
        />
      </section>
    );
  }

  return (
    <section
      aria-label={s.composerHudTitle}
      className={clsx(
        'w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-xs',
        className,
      )}
    >
      <div className="flex flex-col gap-3 px-5 py-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 items-center gap-2.5">
            <span
              className="shrink-0"
              style={{ color: 'var(--studio-text-accent, #075985)' }}
            >
              <Sparkles size={18} />
            </span>
            <span className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
              {s.composerHudTitle}
            </span>
            {statusesLoaded && (
              <StatusBadge
                size="sm"
                variant={summaryBadge.variant}
                label={summaryBadge.text}
                ping={Boolean(summary.hasInjected && !reducedMotion)}
              />
            )}
            <span className="inline-flex items-center rounded-full border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[var(--md-sys-color-surface-container-low)] px-2 py-0.5 text-[11px] font-medium text-[var(--studio-text-muted,#4B5B70)]">
              {s.composerHudConcisePolicyBadge}
            </span>
          </div>

          <HostGlobalCtaButtons
            summary={summary}
            isProbing={isProbing}
            pendingActionHost={pendingActionHost}
            size="xs"
            onRefresh={onRefresh}
            onInject={onInject}
            onStop={onStop}
          />
        </div>

        <div
          className="h-px w-full"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
          }}
        />

        <HostCdpPreferenceRows
          config={config}
          optimizeModelOptions={optimizeModelOptions}
          isSavingConfig={isSavingConfig}
          onSaveConfigPatch={onSaveConfigPatch}
        />

        <HostCdpEndpointList
          orderedHosts={orderedHosts}
          pendingActionHost={pendingActionHost}
          restartNoticeHosts={restartNoticeHosts}
          reducedMotion={reducedMotion}
          surfaceClassName="bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)]"
          onEnableDebug={onEnableDebug}
          onInject={onInject}
          onStop={onStop}
        />
      </div>
    </section>
  );
};

/**
 * 宿主 Composer 增强设置卡片，直连 `useHostCdpStore` 与后台状态事件流。
 */
export const HostComposerCdpPanel: React.FC<HostComposerCdpPanelProps> = ({
  variant = 'settings',
  isDark = false,
  onConfigSaved,
  className,
}) => {
  const controller = useHostCdpController(onConfigSaved);

  return (
    <HostComposerCdpPanelView
      variant={variant}
      isDark={isDark}
      statuses={controller.statuses}
      statusesLoaded={controller.statusesLoaded}
      config={controller.config}
      optimizeModelOptions={controller.optimizeModelOptions}
      isProbing={controller.isProbing}
      pendingActionHost={controller.pendingActionHost}
      isSavingConfig={controller.isSavingConfig}
      restartNoticeHosts={controller.restartNoticeHosts}
      onRefresh={controller.handleRefresh}
      onEnableDebug={controller.handleEnableDebug}
      onInject={controller.handleInject}
      onStop={controller.handleStop}
      onSaveConfigPatch={controller.handleSaveConfigPatch}
      className={className}
    />
  );
};

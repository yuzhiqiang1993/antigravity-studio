import React, { useCallback, useEffect, useMemo, useRef } from 'react';
import {
  Loader2,
  Settings2,
  Sparkles,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../i18n';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { notify } from '../stores/useNotificationStore';
import { acquireHostCdpSubscription, useHostCdpStore } from '../stores/useHostCdpStore';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../mygo';
import { noDragStyle } from '../utils/windowControls';
import { popElement } from './motion/gsapMotion';
import { StatusBadge } from './StatusBadge';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioTooltip } from './StudioTooltip';
import {
  type CdpHostKey,
  resolveHostCdpToggleIntent,
  resolveOrderedHostCdpStatuses,
  summarizeHostCdpOverview,
} from './hostCdpLogic';
import {
  HostCdpEndpointList,
  HostCdpPreferenceRows,
  HostGlobalCtaButtons,
  useHeaderControlVisualState,
  useSummaryBadgeMeta,
} from './HostComposerCdpSections';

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
  const { s } = useTranslation();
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

  const visualState = useHeaderControlVisualState(isAllBusy, summary);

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

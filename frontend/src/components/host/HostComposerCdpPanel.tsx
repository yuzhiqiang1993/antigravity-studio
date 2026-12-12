import React, { useMemo } from 'react';
import {
  Loader2,
  ChevronRight,
  Sparkles,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { useHostCdpController, useHostCdpHeaderStatus } from './useHostCdpController';
import type { HostCdpActionKind } from '../../stores/useHostCdpStore';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../../types/ipc';
import { noDragStyle } from '../../utils/windowControls';
import { StatusBadge } from '../ui/StatusBadge';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  type CdpHostKey,
  resolveOrderedHostCdpStatuses,
  summarizeHostCdpOverview,
} from '../../domain/host/cdpLogic';
import {
  HostCdpAutoInjectControl,
  HostCdpEndpointList,
  HostCdpPreferenceRows,
  HostGlobalCtaButtons,
  useHeaderControlVisualState,
  useSummaryBadgeMeta,
} from './HostComposerCdpSections';

export interface HostComposerCdpPanelProps {
  onConfigSaved?: (config: ComposerHUDConfig) => void;
}

export interface HostComposerCdpSharedActionProps {
  statuses: HostCDPStatus[];
  statusesLoaded?: boolean;
  config: ComposerHUDConfig;
  configLoaded?: boolean;
  optimizeModelOptions?: TitleModelOption[] | null;
  isProbing?: boolean;
  pendingActionHost?: string | null;
  pendingActionKind?: HostCdpActionKind | null;
  isSavingConfig?: boolean;
  restartNoticeHosts?: Record<string, boolean>;
  onRefresh: () => void;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}

export interface HostComposerCdpHeaderControlViewProps {
  statuses: HostCDPStatus[];
  statusesLoaded?: boolean;
  pendingActionHost?: string | null;
  onOpenDialog: () => void;
  className?: string;
}

export interface HostComposerCdpHeaderControlProps {
  onOpenDialog: () => void;
  className?: string;
}

export interface HostComposerCdpDialogProps {
  onDismiss: () => void;
}

/** 状态与管理入口使用同一个点击目标，避免查看状态时误停用全部宿主。 */
export const HostComposerCdpHeaderControlView: React.FC<HostComposerCdpHeaderControlViewProps> = ({
  statuses,
  statusesLoaded = true,
  pendingActionHost = null,
  onOpenDialog,
  className,
}) => {
  const { s } = useTranslation();
  const summary = useMemo(() => summarizeHostCdpOverview(statuses), [statuses]);
  const isBusy = pendingActionHost !== null;
  const visualState = useHeaderControlVisualState(isBusy, summary);
  const statusText = statusesLoaded ? visualState.statusText : s.composerHudHeaderLoading;

  return (
    <StudioTooltip text={s.composerHudHeaderConfigureTooltip} position="below" delay={260}>
      <button
        type="button"
        data-app-region="no-drag"
        data-testid="composer-hud-header-control"
        style={noDragStyle}
        aria-haspopup="dialog"
        aria-label={`${s.composerHudHeaderConfigureTooltip} · ${statusText}`}
        onClick={onOpenDialog}
        className={clsx(
          'inline-flex h-[30px] cursor-pointer items-center gap-2 whitespace-nowrap rounded-lg border px-2.5 text-xs font-semibold transition-colors duration-150 select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]',
          visualState.wrapperClass,
          visualState.hoverClass,
          className,
        )}
      >
        {isBusy || !statusesLoaded ? <Loader2 size={13} className="shrink-0 animate-spin" /> : <Sparkles size={13} className="shrink-0" />}
        <span>{s.composerHudHeaderLabel}</span>
        <span aria-hidden="true" className="h-3 w-px bg-current opacity-20" />
        <span className="text-[11px] font-medium tabular-nums">{statusText}</span>
        <ChevronRight size={13} className="shrink-0 opacity-70" />
      </button>
    </StudioTooltip>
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
  } = useHostCdpHeaderStatus();

  return (
    <HostComposerCdpHeaderControlView
      statuses={statuses}
      statusesLoaded={statusesLoaded}
      pendingActionHost={pendingActionHost}
      onOpenDialog={onOpenDialog}
      className={className}
    />
  );
};

/**
 * 纯受控配置弹窗正文（可在 SSR 与浏览器弹窗中共用）：
 * 自动连接优先，其次为实时客户端状态与手动操作，模型偏好置后。
 */
export const HostComposerCdpDialogContent: React.FC<HostComposerCdpSharedActionProps> = ({
  statuses,
  statusesLoaded = true,
  configLoaded = true,
  config,
  optimizeModelOptions = [],
  isProbing = false,
  pendingActionHost = null,
  pendingActionKind = null,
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
      {configLoaded ? (
        <HostCdpAutoInjectControl config={config} isSavingConfig={isSavingConfig} onSaveConfigPatch={onSaveConfigPatch} />
      ) : (
        <p role="status" className="text-xs text-[var(--md-sys-color-on-surface-variant)]">{s.composerHudConfigNotReady}</p>
      )}
      <section aria-label={s.composerHudDialogHostsSection}>
        <HostCdpEndpointList
          orderedHosts={orderedHosts}
          pendingActionHost={pendingActionHost}
          pendingActionKind={pendingActionKind}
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
                pendingActionKind={pendingActionKind}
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

      {configLoaded && config.auto_inject && (
        <p className="px-0.5 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.composerHudManualStopHint}
        </p>
      )}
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
        {configLoaded && (
          <HostCdpPreferenceRows
            config={config}
            optimizeModelOptions={optimizeModelOptions}
            isSavingConfig={isSavingConfig}
            layout="grid"
            onSaveConfigPatch={onSaveConfigPatch}
          />
        )}
      </section>
    </div>
  );
};

/** 中枢页的宿主界面增强弹窗。 */
export const HostComposerCdpDialog: React.FC<HostComposerCdpDialogProps> = ({ onDismiss }) => {
  const { s } = useTranslation();
  const controller = useHostCdpController();

  return (
    <StudioDialogScaffold
      title={s.composerHudDialogTitle}
      subtitle={s.composerHudSubtitle}
      icon={<Sparkles size={18} className="text-[var(--studio-text-accent,#075985)]" />}
      maxWidth={580}
      maxHeight="90vh"
      contentClassName="pb-6 scroll-pb-4"
      onDismiss={onDismiss}
    >
      <HostComposerCdpDialogContent {...controller} />
    </StudioDialogScaffold>
  );
};

/** 宿主设置页的 Composer HUD 控制卡片。 */
export const HostComposerCdpPanelView: React.FC<HostComposerCdpSharedActionProps> = ({
  configLoaded = true,
  statuses,
  statusesLoaded = true,
  config,
  optimizeModelOptions = [],
  isProbing = false,
  pendingActionHost = null,
  pendingActionKind = null,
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
    <section
      aria-label={s.composerHudTitle}
      className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-xs"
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
            pendingActionKind={pendingActionKind}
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

        {configLoaded ? (
          <HostCdpPreferenceRows
            config={config}
            optimizeModelOptions={optimizeModelOptions}
            isSavingConfig={isSavingConfig}
            onSaveConfigPatch={onSaveConfigPatch}
          />
        ) : (
          <p role="status" className="text-xs text-[var(--md-sys-color-on-surface-variant)]">{s.composerHudConfigNotReady}</p>
        )}

        <HostCdpEndpointList
          orderedHosts={orderedHosts}
          pendingActionHost={pendingActionHost}
          pendingActionKind={pendingActionKind}
          restartNoticeHosts={restartNoticeHosts}
          reducedMotion={reducedMotion}
          surfaceClassName="bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)]"
          onEnableDebug={onEnableDebug}
          onInject={onInject}
          onStop={onStop}
        />

        {configLoaded && config.auto_inject && (
          <p className="px-0.5 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
            {s.composerHudManualStopHint}
          </p>
        )}
      </div>
    </section>
  );
};

export const HostComposerCdpPanel: React.FC<HostComposerCdpPanelProps> = ({ onConfigSaved }) => {
  const controller = useHostCdpController(onConfigSaved);
  return <HostComposerCdpPanelView {...controller} />;
};

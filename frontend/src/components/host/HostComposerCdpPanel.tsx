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
import type { AppConfig, ComposerHUDConfig, HostCDPStatus, HostComposerPetPreview, TitleModelOption } from '../../types/ipc';
import { noDragStyle } from '../../utils/windowControls';
import { StatusBadge } from '../ui/StatusBadge';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  type CdpHostKey,
  resolveOrderedHostCdpStatuses,
  summarizeHostCdpOverview,
  summarizeOrderedHostCdpStatuses,
} from '../../domain/host/cdpLogic';
import { HostCdpEndpointList } from './HostCdpEndpointList';
import { ComposerHudPreviewCard } from './ComposerHudPreviewCard';
import { HostClientCardsGrid, type HostPathKey } from './HostClientCardsGrid';
import {
  HostCdpAutoInjectControl,
  HostCdpPreferenceRows,
  HostGlobalCtaButtons,
  useHeaderControlVisualState,
  useSummaryBadgeMeta,
} from './HostComposerCdpSections';

interface HostComposerCdpSharedActionProps {
  statuses: HostCDPStatus[];
  statusesLoaded?: boolean;
  config: ComposerHUDConfig;
  configLoaded?: boolean;
  activePet?: HostComposerPetPreview | null;
  activePetLoaded?: boolean;
  optimizeModelOptions?: TitleModelOption[] | null;
  isProbing?: boolean;
  pendingActionHost?: string | null;
  pendingActionKind?: HostCdpActionKind | null;
  isSavingConfig?: boolean;
  restartNoticeHosts?: Record<string, boolean>;
  lastError?: string | null;
  onRefresh: () => void;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
  appConfig?: AppConfig | null;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}

interface HostComposerCdpHeaderControlViewProps {
  statuses: HostCDPStatus[];
  statusesLoaded?: boolean;
  pendingActionHost?: string | null;
  onOpenDialog: () => void;
  className?: string;
}

interface HostComposerCdpHeaderControlProps {
  onOpenDialog: () => void;
  className?: string;
}

interface HostComposerCdpDialogProps {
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

function useHostCdpSections({
  statuses, statusesLoaded = true, configLoaded = true, config, activePet = null, activePetLoaded = true, optimizeModelOptions = [],
  isProbing = false, pendingActionHost = null, pendingActionKind = null, isSavingConfig = false,
  restartNoticeHosts = {}, lastError = null, onRefresh, onEnableDebug, onInject, onStop, onSaveConfigPatch,
}: HostComposerCdpSharedActionProps) {
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const orderedHosts = useMemo(() => resolveOrderedHostCdpStatuses(statuses), [statuses]);
  const summary = useMemo(() => summarizeOrderedHostCdpStatuses(orderedHosts), [orderedHosts]);
  const summaryBadge = useSummaryBadgeMeta(summary);

  return {
    s,
    endpointProps: {
      orderedHosts, pendingActionHost, pendingActionKind, restartNoticeHosts,
      reducedMotion, onEnableDebug, onInject, onStop,
    },
    preferences: configLoaded ? { config, activePet, activePetLoaded, optimizeModelOptions, isSavingConfig, onSaveConfigPatch } : null,
    errorBanner: lastError && (
      <div
        role="alert"
        className="flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-xs"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-error) 8%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-error) 30%, transparent)',
          color: 'var(--md-sys-color-error)',
        }}
      >
        <span className="min-w-0 flex-1 break-words">{lastError}</span>
        <button
          type="button"
          onClick={onRefresh}
          disabled={isProbing}
          className="shrink-0 cursor-pointer rounded px-2 py-0.5 text-[11px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_12%,transparent)] disabled:opacity-50"
        >
          {s.commonRetry}
        </button>
      </div>
    ),
    configNotReady: !configLoaded && (
      <div role="status" className="flex items-center justify-between gap-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
        <span>{s.composerHudConfigNotReady}</span>
        <button
          type="button"
          onClick={onRefresh}
          disabled={isProbing}
          className="shrink-0 cursor-pointer rounded px-2 py-0.5 text-[11px] font-semibold text-[var(--studio-text-accent)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] disabled:opacity-50"
        >
          {s.commonRetry}
        </button>
      </div>
    ),
    badge: statusesLoaded && (
      <StatusBadge
        size="sm"
        variant={summaryBadge.variant}
        label={summaryBadge.text}
        ping={Boolean(summary.hasInjected && !reducedMotion)}
      />
    ),
    buttons: (
      <HostGlobalCtaButtons
        summary={summary}
        isProbing={isProbing}
        pendingActionHost={pendingActionHost}
        pendingActionKind={pendingActionKind}
        onRefresh={onRefresh}
        onInject={onInject}
        onStop={onStop}
      />
    ),
    manualStopHint: configLoaded && config.auto_inject && (
      <p className="px-0.5 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {s.composerHudManualStopHint}
      </p>
    ),
  };
}

/**
 * 纯受控配置弹窗正文（可在 SSR 与浏览器弹窗中共用）：
 * 自动连接优先，其次为实时客户端状态与手动操作，模型偏好置后。
 */
export const HostComposerCdpDialogContent: React.FC<HostComposerCdpSharedActionProps> = (props) => {
  const { s, endpointProps, preferences, errorBanner, configNotReady, badge, buttons, manualStopHint } = useHostCdpSections(props);
  return (
    <div className="space-y-3.5">
      {errorBanner}
      {preferences ? (
        <HostCdpAutoInjectControl
          config={preferences.config}
          isSavingConfig={preferences.isSavingConfig}
          onSaveConfigPatch={preferences.onSaveConfigPatch}
        />
      ) : configNotReady}

      <section aria-label={s.composerHudDialogHostsSection}>
        <HostCdpEndpointList
          {...endpointProps}
          headerBar={
            <div className="flex flex-wrap items-center justify-between gap-2.5">
              <div className="flex min-w-0 items-center gap-2">
                <h4 className="text-[12.5px] font-bold tracking-tight text-[var(--md-sys-color-on-surface)]">
                  {s.composerHudDialogHostsSection}
                </h4>
                {badge}
              </div>
              {buttons}
            </div>
          }
        />
      </section>

      {manualStopHint}
      {preferences && (
        <section aria-label={s.composerHudDialogPrefsSection}>
          <div className="mb-2 flex items-center justify-between gap-2 px-0.5">
            <h4 className="text-xs font-semibold tracking-tight text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)]">
              {s.composerHudDialogPrefsSection}
            </h4>
            {props.isSavingConfig && (
              <div className="flex items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)]">
                <Loader2 size={12} className="shrink-0 animate-spin" />
                <span>{s.composerHudDialogSavingHint}</span>
              </div>
            )}
          </div>
          <HostCdpPreferenceRows {...preferences} layout="grid" />
        </section>
      )}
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
      icon={<Sparkles size={18} className="text-[var(--studio-text-accent)]" />}
      maxWidth={580}
      maxHeight="90vh"
      contentClassName="pb-6 scroll-pb-4"
      onDismiss={onDismiss}
    >
      <HostComposerCdpDialogContent {...controller} />
    </StudioDialogScaffold>
  );
};

/** 客户端配置页的紧凑控制台：单行标题 + 可折叠效果示例 + 紧凑控制条 + 统一四客户端状态与路径卡片。 */
export const HostComposerCdpPanelView: React.FC<HostComposerCdpSharedActionProps> = (props) => {
  const { s, endpointProps, preferences, errorBanner, configNotReady, badge, buttons, manualStopHint } = useHostCdpSections(props);
  return (
    <section aria-label={s.composerHudTitle} className="flex w-full flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[var(--md-sys-color-outline-variant)]/55 pb-3">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="shrink-0" style={{ color: 'var(--studio-text-accent)' }}>
            <Sparkles size={15} />
          </span>
          <h2 className="text-[14px] font-semibold text-[var(--studio-text-primary)]">
            {s.composerHudTitle}
          </h2>
          {badge}
          <span className="inline-flex items-center rounded-full border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[var(--md-sys-color-surface-container-low)] px-2 py-0.5 text-[11px] font-medium text-[var(--studio-text-muted)]">
            {s.composerHudConcisePolicyBadge}
          </span>
          <span className="hidden text-[12px] text-[var(--studio-text-muted)] @3xl:inline">
            · {s.composerHudSubtitle}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">{buttons}</div>
      </div>

      {errorBanner}
      <ComposerHudPreviewCard />
      {preferences ? <HostCdpPreferenceRows {...preferences} /> : configNotReady}

      <HostClientCardsGrid
        {...endpointProps}
        appConfig={props.appConfig}
        onConfigureHostPath={props.onConfigureHostPath}
      />

      {manualStopHint}
    </section>
  );
};

export const HostComposerCdpPanel: React.FC<{
  appConfig?: AppConfig | null;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}> = ({ appConfig, onConfigureHostPath }) => {
  const controller = useHostCdpController();
  return (
    <HostComposerCdpPanelView
      {...controller}
      appConfig={appConfig}
      onConfigureHostPath={onConfigureHostPath}
    />
  );
};

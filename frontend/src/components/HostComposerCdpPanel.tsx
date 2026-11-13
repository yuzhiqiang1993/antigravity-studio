import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  ChevronDown,
  Play,
  RefreshCw,
  SlidersHorizontal,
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
import { StudioButton } from './StudioButton';
import { StudioIconButton } from './StudioIconButton';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from './StudioMenu';
import { StudioSegmented, type StudioSegmentedOption } from './StudioSegmented';
import { StudioSwitch } from './StudioSwitch';
import { StudioTooltip } from './StudioTooltip';
import {
  CDP_HOST_ICON_SRC,
  type CdpHostKey,
  type CdpHostState,
  type ComposerOptimizeStyle,
  normalizeComposerOptimizeStyle,
  resolveOrderedHostCdpStatuses,
  summarizeHostCdpOverview,
  supportsArgvDebugEnable,
} from './hostCdpLogic';

export interface HostComposerCdpPanelProps {
  /** 'overview'：紧凑生态驾驶舱控制卡；'settings'：对齐 SettingRow 的设置分区卡片 */
  variant?: 'overview' | 'settings';
  isDark?: boolean;
  onConfigSaved?: (config: ComposerHUDConfig) => void;
  className?: string;
}

export interface HostComposerCdpPanelViewProps {
  variant?: 'overview' | 'settings';
  isDark?: boolean;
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
  className?: string;
}

interface StateVisualStyle {
  label: string;
  dotClass: string;
  badgeClass: string;
  pulse?: boolean;
}

/**
 * 纯受控视图：渲染三端宿主 CDP 调试状态与 Composer HUD 控制卡片（可独立用于 SSR/单测）。
 */
export const HostComposerCdpPanelView: React.FC<HostComposerCdpPanelViewProps> = ({
  variant = 'overview',
  isDark = false,
  statuses,
  statusesLoaded = true,
  config,
  optimizeModelOptions = [],
  isProbing = false,
  pendingActionHost = null,
  isSavingConfig = false,
  restartNoticeHosts = {},
  onRefresh: handleRefresh,
  onEnableDebug: handleEnableDebug,
  onInject: handleInject,
  onStop: handleStop,
  onSaveConfigPatch: handleSaveConfigPatch,
  className,
}) => {
  const { s, t } = useTranslation();
  const reducedMotion = useReducedMotion();

  const orderedHosts = useMemo(() => resolveOrderedHostCdpStatuses(statuses), [statuses]);
  const summary = useMemo(() => summarizeHostCdpOverview(orderedHosts), [orderedHosts]);
  const isBusy = pendingActionHost !== null;
  const activeStyle = normalizeComposerOptimizeStyle(config.optimize_style);
  const activeModel = (config.optimize_model || '').trim();
  const [modelMenuOpen, setModelMenuOpen] = useState(false);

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

  const renderOptimizeModelSelector = (compact: boolean) => (
    <div className={clsx('relative', compact ? 'w-[196px]' : 'w-[248px]')}>
      <button
        type="button"
        disabled={isSavingConfig}
        aria-label={s.composerHudOptimizeModelLabel}
        onClick={() => setModelMenuOpen((open) => !open)}
        className={clsx(
          'flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border transition-colors disabled:opacity-60',
          compact ? 'h-7 px-2' : 'h-8 px-2.5',
          modelMenuOpen
            ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-surface-container-high)]'
            : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_55%,transparent)] hover:bg-[var(--md-sys-color-surface-container-high)]',
        )}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <Zap size={compact ? 11 : 12} className="shrink-0 text-[var(--md-sys-color-primary)]" />
          <span className={clsx('truncate text-[var(--md-sys-color-on-surface)]', compact ? 'text-[11px]' : 'text-xs')}>
            {currentModelDisplay}
          </span>
        </span>
        <ChevronDown
          size={13}
          className={clsx(
            'shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform',
            modelMenuOpen && 'rotate-180',
          )}
        />
      </button>

      <StudioDropdownMenu
        open={modelMenuOpen}
        onClose={() => setModelMenuOpen(false)}
        align="right"
        minWidth={compact ? 228 : 248}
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
                    void handleSaveConfigPatch({ optimize_model: option.id });
                  }
                }}
              />
            ))}
          </div>
        ))}
      </StudioDropdownMenu>
    </div>
  );

  const styleOptions = useMemo<StudioSegmentedOption<ComposerOptimizeStyle>[]>(
    () => [
      { value: 'concise', label: s.composerHudStyleConcise },
      { value: 'structured', label: s.composerHudStyleStructured },
      { value: 'coding', label: s.composerHudStyleCoding },
    ],
    [s.composerHudStyleConcise, s.composerHudStyleStructured, s.composerHudStyleCoding],
  );

  const getStateVisual = useCallback(
    (state: CdpHostState): StateVisualStyle => {
      switch (state) {
        case 'injected':
          return {
            label: s.composerHudStateInjected,
            dotClass: 'bg-emerald-500',
            badgeClass:
              'border-emerald-500/35 bg-emerald-500/12 text-emerald-700 dark:text-emerald-300',
            pulse: true,
          };
        case 'ready':
          return {
            label: s.composerHudStateReady,
            dotClass: 'bg-[var(--md-sys-color-primary,#0284C7)]',
            badgeClass:
              'border-[var(--md-sys-color-primary,#0284C7)]/35 bg-[var(--md-sys-color-primary,#0284C7)]/12 text-[var(--md-sys-color-primary,#0284C7)]',
          };
        case 'debug_disabled':
          return {
            label: s.composerHudStateDebugDisabled,
            dotClass: 'bg-amber-500',
            badgeClass:
              'border-amber-500/35 bg-amber-500/12 text-amber-700 dark:text-amber-300',
          };
        case 'not_installed':
          return {
            label: s.composerHudStateNotInstalled,
            dotClass: 'bg-slate-400 dark:bg-slate-500',
            badgeClass:
              'border-[var(--md-sys-color-outline-variant)] bg-black/[0.03] dark:bg-white/[0.04] text-[var(--studio-text-muted,#5A6B80)]',
          };
        case 'not_running':
        default:
          return {
            label: s.composerHudStateNotRunning,
            dotClass: 'bg-slate-400 dark:bg-slate-500',
            badgeClass:
              'border-[var(--md-sys-color-outline-variant)] bg-black/[0.04] dark:bg-white/[0.05] text-[var(--studio-text-secondary,#475569)]',
          };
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

  const headerSummaryBadge = useMemo(() => {
    if (summary.hasInjected) {
      return {
        text: t('composerHudBadgeActive', {
          injected: summary.injectedCount,
          total: summary.totalHosts,
        }),
        className:
          'border-emerald-500/35 bg-emerald-500/12 text-emerald-700 dark:text-emerald-300',
      };
    }
    if (summary.hasReady) {
      return {
        text: t('composerHudBadgeReady', { count: summary.readyCount }),
        className:
          'border-[var(--md-sys-color-primary,#0284C7)]/35 bg-[var(--md-sys-color-primary,#0284C7)]/12 text-[var(--md-sys-color-primary,#0284C7)]',
      };
    }
    return {
      text: s.composerHudBadgeIdle,
      className:
        'border-[var(--md-sys-color-outline-variant)] bg-black/[0.03] dark:bg-white/[0.05] text-[var(--studio-text-muted,#5A6B80)]',
    };
  }, [summary, s.composerHudBadgeIdle, t]);

  const renderGlobalCtaButtons = () => {
    const injectAllBtn = (
      <StudioButton
        variant="primary"
        size="xs"
        icon={<Play size={12} />}
        loading={pendingActionHost === 'all' && !summary.hasInjected}
        disabled={isBusy || !summary.hasReady}
        onClick={() => void handleInject('all')}
      >
        {s.composerHudInjectAllBtn}
      </StudioButton>
    );

    return (
      <div className="flex items-center gap-2 shrink-0">
        {summary.hasInjected && (
          <StudioButton
            variant="destructive-outline"
            size="xs"
            icon={<Square size={11} />}
            loading={pendingActionHost === 'all'}
            disabled={isBusy}
            onClick={() => void handleStop('all')}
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

        <StudioIconButton
          icon={<RefreshCw size={14} className={isProbing ? 'animate-spin' : ''} />}
          size="xs"
          variant="outlined"
          tooltip={s.composerHudRefreshStatus}
          disabled={isProbing || isBusy}
          onClick={handleRefresh}
        />
      </div>
    );
  };

  const renderHostCard = (
    host: HostCDPStatus & { hostKey: CdpHostKey; resolvedState: CdpHostState },
  ) => {
    const visual = getStateVisual(host.resolvedState);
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
    const isCardBusy = pendingActionHost === host.hostKey || pendingActionHost === 'all';

    return (
      <div
        key={host.hostKey}
        className={clsx(
          'flex flex-col justify-between gap-2.5 rounded-xl border p-3 transition-colors duration-150',
          host.resolvedState === 'injected'
            ? 'border-emerald-500/35 bg-emerald-500/[0.04]'
            : host.resolvedState === 'ready'
              ? 'border-[var(--md-sys-color-primary,#0284C7)]/30 bg-[var(--md-sys-color-primary,#0284C7)]/[0.03]'
              : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-lowest,var(--md-sys-color-surface))]',
        )}
      >
        {/* 第一行：宿主图标 + 名称 + 状态标签 */}
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 min-w-0">
            <img
              src={CDP_HOST_ICON_SRC[host.hostKey]}
              alt={host.name}
              className={clsx(
                'h-5 w-5 shrink-0 object-contain',
                host.resolvedState === 'not_installed' && 'opacity-50 grayscale',
              )}
            />
            <span className="truncate text-[12.5px] font-semibold text-[var(--md-sys-color-on-surface)]">
              {host.name}
            </span>
          </div>

          <span
            className={clsx(
              'inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold leading-none',
              visual.badgeClass,
            )}
          >
            <span
              className={clsx(
                'h-1.5 w-1.5 rounded-full shrink-0',
                visual.dotClass,
                visual.pulse && !reducedMotion && 'animate-pulse',
              )}
            />
            <span>{visual.label}</span>
          </span>
        </div>

        {/* 第二行：端口/注入页数元数据、错误或配置重启友好提示 */}
        <div className="min-h-[18px] space-y-1">
          {(host.debug_enabled || host.resolvedState === 'injected') && (
            <div className="flex items-center gap-2 flex-wrap text-[11px] font-mono text-[var(--studio-text-muted,#5A6B80)]">
              {Boolean(host.debug_port) && (
                <span>{t('composerHudPortMeta', { port: host.debug_port ?? 0 })}</span>
              )}
              {host.target_count > 0 && (
                <span>
                  ·{' '}
                  {t('composerHudPagesMeta', {
                    injected: host.injected_count,
                    targets: host.target_count,
                  })}
                </span>
              )}
            </div>
          )}

          {hasPendingRestart && (
            <div className="flex items-start gap-1.5 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-1.5 text-[11px] font-medium leading-snug text-emerald-800 dark:text-emerald-200">
              <CheckCircle2 size={13} className="mt-0.5 shrink-0 text-emerald-500" />
              <span>{s.composerHudRestartRequiredHint}</span>
            </div>
          )}

          {host.hostKey === 'app' && host.resolvedState === 'debug_disabled' && (
            <p className="text-[11px] leading-snug text-amber-700 dark:text-amber-300/90">
              {s.composerHudAppDebugHint}
            </p>
          )}

          {host.last_error && (
            <div
              title={host.last_error}
              className="flex items-center gap-1 text-[11px] text-[var(--md-sys-color-error)]"
            >
              <AlertCircle size={12} className="shrink-0" />
              <span className="truncate">{host.last_error}</span>
            </div>
          )}
        </div>

        {/* 第三行：单端直达动作按钮 */}
        {(showEnableDebugBtn ||
          host.resolvedState === 'ready' ||
          host.resolvedState === 'injected') && (
          <div className="flex items-center justify-end gap-2 pt-0.5">
            {showEnableDebugBtn && (
              <StudioButton
                variant="tonal"
                size="xs"
                className="w-full justify-center"
                icon={<Wrench size={12} />}
                loading={isCardBusy}
                disabled={isBusy}
                onClick={() => void handleEnableDebug(host.hostKey, host.name)}
              >
                {s.composerHudEnableDebugBtn}
              </StudioButton>
            )}

            {host.resolvedState === 'ready' && (
              <StudioButton
                variant="primary"
                size="xs"
                className="w-full justify-center"
                icon={<Play size={11} />}
                loading={isCardBusy}
                disabled={isBusy}
                onClick={() => void handleInject(host.hostKey)}
              >
                {s.composerHudInjectHostBtn}
              </StudioButton>
            )}

            {host.resolvedState === 'injected' && (
              <StudioButton
                variant="destructive-outline"
                size="xs"
                className="w-full justify-center"
                icon={<Square size={11} />}
                loading={isCardBusy}
                disabled={isBusy}
                onClick={() => void handleStop(host.hostKey)}
              >
                {s.composerHudStopHostBtn}
              </StudioButton>
            )}
          </div>
        )}
      </div>
    );
  };

  if (variant === 'settings') {
    return (
      <section
        aria-label={s.composerHudTitle}
        className={clsx(
          'w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-xs',
          className,
        )}
      >
        <div className="flex flex-col gap-1 px-5 py-4">
          {/* 卡片标题栏（对齐 SettingsCard） */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 min-w-0">
              <span
                className="shrink-0"
                style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
              >
                <Sparkles size={18} />
              </span>
              <span className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
                {s.composerHudTitle}
              </span>
              {statusesLoaded && (
                <span
                  className={clsx(
                    'rounded-full border px-2 py-0.5 text-[10.5px] font-semibold leading-none',
                    headerSummaryBadge.className,
                  )}
                >
                  {headerSummaryBadge.text}
                </span>
              )}
            </div>
            {renderGlobalCtaButtons()}
          </div>

          <div className="h-0.5" />
          <div
            className="h-px w-full"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
            }}
          />

          <div className="flex flex-col gap-2 pt-2">
            {/* 设置行 1：启动 Studio 时自动挂载 */}
            <div className="flex w-full items-center justify-between gap-4 py-1">
              <div className="flex min-w-[220px] flex-1 items-center gap-4">
                <span
                  className="shrink-0"
                  style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                >
                  <Sparkles size={18} />
                </span>
                <div className="flex flex-col gap-0.5">
                  <span className="text-[13px] font-semibold leading-tight text-[var(--md-sys-color-on-surface)]">
                    {s.composerHudAutoInjectLabel}
                  </span>
                  <span className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
                    {s.composerHudAutoInjectDesc}
                  </span>
                </div>
              </div>
              <StudioSwitch
                checked={Boolean(config.auto_inject)}
                disabled={isSavingConfig}
                onChange={(checked) => void handleSaveConfigPatch({ auto_inject: checked })}
              />
            </div>

            <div
              className="my-1 h-px w-full"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
              }}
            />

            {/* 设置行 2：增强提示词优化风格 */}
            <div className="flex w-full flex-wrap items-center justify-between gap-4 py-1">
              <div className="flex min-w-[220px] flex-1 items-center gap-4">
                <span
                  className="shrink-0"
                  style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                >
                  <SlidersHorizontal size={18} />
                </span>
                <div className="flex flex-col gap-0.5">
                  <span className="text-[13px] font-semibold leading-tight text-[var(--md-sys-color-on-surface)]">
                    {s.composerHudOptimizeStyleLabel}
                  </span>
                  <span className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
                    {s.composerHudOptimizeStyleDesc}
                  </span>
                </div>
              </div>
              <StudioSegmented<ComposerOptimizeStyle>
                size="sm"
                options={styleOptions}
                value={activeStyle}
                onChange={(nextStyle) => {
                  if (nextStyle !== activeStyle && !isSavingConfig) {
                    void handleSaveConfigPatch({ optimize_style: nextStyle });
                  }
                }}
              />
            </div>

            <div
              className="my-1 h-px w-full"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
              }}
            />

            {/* 设置行 3：提示词优化模型（默认优先 Gemini Flash 极速） */}
            <div className="flex w-full flex-wrap items-center justify-between gap-4 py-1">
              <div className="flex min-w-[220px] flex-1 items-center gap-4">
                <span
                  className="shrink-0"
                  style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
                >
                  <Zap size={18} />
                </span>
                <div className="flex flex-col gap-0.5">
                  <span className="text-[13px] font-semibold leading-tight text-[var(--md-sys-color-on-surface)]">
                    {s.composerHudOptimizeModelLabel}
                  </span>
                  <span className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
                    {s.composerHudOptimizeModelDesc}
                  </span>
                </div>
              </div>
              {renderOptimizeModelSelector(false)}
            </div>

            <div
              className="my-1 h-px w-full"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
              }}
            />

            {/* 三端宿主实时状态与开启调试入口 */}
            <div className="grid grid-cols-1 gap-3 pt-1 md:grid-cols-3">
              {orderedHosts.map(renderHostCard)}
            </div>
          </div>
        </div>
      </section>
    );
  }

  // Overview 紧凑生态控制面板模式
  return (
    <section
      aria-label={s.composerHudTitle}
      className={clsx(
        'w-full rounded-2xl border p-4 transition-colors duration-200',
        isDark
          ? 'border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container,var(--md-sys-color-surface))_84%,transparent)]'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface)_92%,transparent)]',
        'shadow-xs backdrop-blur-md',
        className,
      )}
    >
      {/* 顶栏：标题摘要 + 风格分段 + 自动挂载开关 + 一键注入/停止主控 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5 min-w-0">
          <div
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl"
            style={{
              background:
                'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)',
              color: 'var(--md-sys-color-primary, #0284C7)',
            }}
          >
            <Sparkles size={16} />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <h3 className="text-[13.5px] font-bold tracking-tight text-[var(--md-sys-color-on-surface)]">
                {s.composerHudTitle}
              </h3>
              {statusesLoaded && (
                <span
                  className={clsx(
                    'rounded-full border px-2 py-0.5 text-[10.5px] font-semibold leading-none',
                    headerSummaryBadge.className,
                  )}
                >
                  {headerSummaryBadge.text}
                </span>
              )}
            </div>
            <p className="mt-0.5 truncate text-[11px] text-[var(--studio-text-muted,#5A6B80)]">
              {s.composerHudSubtitle}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-2">
            <span className="text-[11px] font-medium text-[var(--studio-text-muted,#5A6B80)]">
              {s.composerHudOptimizeStyleLabel}
            </span>
            <StudioSegmented<ComposerOptimizeStyle>
              size="xs"
              options={styleOptions}
              value={activeStyle}
              onChange={(nextStyle) => {
                if (nextStyle !== activeStyle && !isSavingConfig) {
                  void handleSaveConfigPatch({ optimize_style: nextStyle });
                }
              }}
            />
          </div>

          <div className="flex items-center gap-2">
            <span className="text-[11px] font-medium text-[var(--studio-text-muted,#5A6B80)]">
              {s.composerHudOptimizeModelLabel}
            </span>
            {renderOptimizeModelSelector(true)}
          </div>

          <div className="h-4 w-px bg-[var(--md-sys-color-outline-variant)]/60 hidden sm:block" />

          <label className="flex cursor-pointer items-center gap-2 text-[11.5px] font-medium text-[var(--md-sys-color-on-surface-variant)] select-none">
            <StudioSwitch
              size="sm"
              checked={Boolean(config.auto_inject)}
              disabled={isSavingConfig}
              onChange={(checked) => void handleSaveConfigPatch({ auto_inject: checked })}
            />
            <span>{s.composerHudAutoInjectLabel}</span>
          </label>

          {renderGlobalCtaButtons()}
        </div>
      </div>

      {/* 三端宿主状态卡片条（App / IDE / VS Code） */}
      <div className="mt-3 grid grid-cols-1 gap-2.5 md:grid-cols-3">
        {orderedHosts.map(renderHostCard)}
      </div>
    </section>
  );
};

/**
 * 宿主 Composer 增强中枢 (CDP 一键注入控制面板)
 *
 * 共用于「总览」与「设置 -> 常规偏好」，连接 `useHostCdpStore` 与后台状态事件流。
 */
export const HostComposerCdpPanel: React.FC<HostComposerCdpPanelProps> = ({
  variant = 'overview',
  isDark = false,
  onConfigSaved,
  className,
}) => {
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

  return (
    <HostComposerCdpPanelView
      variant={variant}
      isDark={isDark}
      statuses={statuses}
      statusesLoaded={statusesLoaded}
      config={config}
      optimizeModelOptions={optimizeModelOptions}
      isProbing={isProbing}
      pendingActionHost={pendingActionHost}
      isSavingConfig={isSavingConfig}
      restartNoticeHosts={restartNoticeHosts}
      onRefresh={handleRefresh}
      onEnableDebug={handleEnableDebug}
      onInject={handleInject}
      onStop={handleStop}
      onSaveConfigPatch={handleSaveConfigPatch}
      className={className}
    />
  );
};

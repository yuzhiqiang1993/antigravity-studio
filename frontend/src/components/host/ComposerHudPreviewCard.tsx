import React, { useState } from 'react';
import {
  ArrowLeftRight,
  ArrowRight,
  ChevronDown,
  ChevronUp,
  Eye,
  Mic,
  Plus,
  Settings,
  Shield,
  Sparkles,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig } from '../../types/ipc';
import { hasAnySidebarContent, resolvePoolSidebarConfig } from '../../domain/host/cdpLogic';
import { SidebarPanelPreview } from './HostPoolQuotaPreview';

type HudSpotlightId = 'all' | 'quota' | 'usage' | 'perf' | 'polish';

function zoneFrameClass(active: boolean, dimmed: boolean): string {
  return clsx(
    'relative rounded-xl border border-dashed transition-[border-color,background-color,box-shadow,opacity] duration-200',
    active
      ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)] shadow-[0_0_0_2px_color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)]'
      : dimmed
        ? 'border-[var(--md-sys-color-outline-variant)]/45 opacity-45'
        : 'border-[var(--md-sys-color-primary)]/55 bg-[color-mix(in_srgb,var(--md-sys-color-primary)_3%,transparent)]',
  );
}

function focusPillClass(focused: boolean): string {
  return clsx(
    'transition-[background-color,box-shadow] duration-150',
    focused && 'rounded-md ring-1.5 ring-[var(--md-sys-color-primary)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]',
  );
}

function TopHudRouteBar({
  focusQuota,
  focusUsage,
  onToggleTopFold,
}: {
  focusQuota: boolean;
  focusUsage: boolean;
  onToggleTopFold: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 px-1 text-[11px] tabular-nums">
      <div className={clsx('flex flex-wrap items-center gap-1.5 py-0.5', focusPillClass(focusQuota), focusUsage && 'opacity-50')}>
        <span className="inline-flex items-center gap-1 font-normal text-[var(--studio-text-muted)]">
          <span className="h-1.5 w-1.5 rounded-full bg-slate-400/80" />
          <span>{s.composerHudPreviewStatusIdle}</span>
        </span>
        <span className="opacity-40 text-[var(--studio-text-muted)]">·</span>
        <span className="text-[10.5px] font-medium text-[var(--studio-text-accent)]">
          {s.composerHudPreviewStrategy}
        </span>
        <span className="opacity-40 text-[var(--studio-text-muted)]">·</span>
        <span className="inline-flex items-center gap-1 font-semibold text-[var(--studio-text-primary)]">
          <ArrowLeftRight size={10.5} className="text-[var(--studio-text-accent)]" />
          <span className="font-mono text-[10.5px]">studio.demo@gmail.com</span>
        </span>
        <span className="opacity-45 text-[var(--studio-text-muted)]">›</span>
        <span className="rounded-md bg-[color-mix(in_srgb,var(--md-sys-color-primary)_11%,transparent)] px-1.5 py-0.5 font-mono text-[10.5px] font-medium text-[var(--studio-text-accent)]">
          gemini-4-neon-xhigh
        </span>
      </div>
      <div className="flex items-center gap-1.5">
        <span className={clsx('inline-flex items-center gap-1 rounded-md px-1 py-0.5 text-[10.5px]', focusPillClass(focusQuota), focusUsage && 'opacity-50')}>
          <span className="font-semibold text-[var(--studio-status-warning)]">{s.composerHudPreviewQuotaFiveHour}</span>
          <span className="opacity-45 text-[var(--studio-text-muted)]">·</span>
          <span className="font-semibold text-[var(--studio-status-success)]">{s.composerHudPreviewQuotaWeekly}</span>
        </span>
        <span aria-hidden="true" className="h-2.5 w-px bg-[var(--md-sys-color-outline-variant)]/80" />
        <div className="flex items-center gap-1 text-[var(--studio-text-muted)]">
          <Eye size={12} />
          <button
            type="button"
            onClick={onToggleTopFold}
            aria-label={s.composerHudPreviewCollapse}
            className="inline-flex cursor-pointer items-center rounded p-0.5 transition-colors hover:bg-[var(--md-sys-color-surface-container)] hover:text-[var(--studio-text-primary)]"
          >
            <ChevronDown size={12} />
          </button>
        </div>
      </div>
    </div>
  );
}

function TopHudPreviewBand({
  spotlight,
  topFolded,
  onToggleTopFold,
}: {
  spotlight: HudSpotlightId;
  topFolded: boolean;
  onToggleTopFold: () => void;
}) {
  const { s } = useTranslation();
  const topActive = spotlight === 'quota' || spotlight === 'usage';
  const topDimmed = spotlight === 'perf' || spotlight === 'polish';
  const focusQuota = spotlight === 'quota';
  const focusUsage = spotlight === 'usage';

  if (topFolded) {
    return (
      <div className="flex items-center justify-end gap-1.5 px-1 pb-1">
        <button
          type="button"
          onClick={onToggleTopFold}
          className="inline-flex h-5 cursor-pointer items-center gap-1 rounded-md border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] px-1.5 text-[10.5px] text-[var(--studio-text-muted)] transition-colors hover:text-[var(--studio-text-primary)]"
        >
          <ChevronUp size={11} />
        </button>
      </div>
    );
  }

  return (
    <div className={clsx(zoneFrameClass(topActive, topDimmed), 'px-3 py-2')}>
      <span className="pointer-events-none absolute -top-2.5 left-2.5 rounded-full border border-[var(--md-sys-color-primary)]/35 bg-[var(--md-sys-color-surface)] px-1.5 py-0 text-[9.5px] font-semibold leading-[16px] text-[var(--studio-text-accent)]">
        {s.composerHudPreviewTopTag}
      </span>
      <TopHudRouteBar
        focusQuota={focusQuota}
        focusUsage={focusUsage}
        onToggleTopFold={onToggleTopFold}
      />
      <div className={clsx('mt-1 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-1 py-0.5 text-[10.5px] text-[var(--studio-text-muted)] tabular-nums', focusPillClass(focusUsage))}>
        <div className={clsx('flex flex-wrap items-center gap-x-2.5 gap-y-0.5', focusQuota && 'opacity-50')}>
          <span>{s.composerHudPreviewInputLabel} <span className="font-medium text-[var(--studio-text-primary)]">386K</span></span>
          <span>{s.composerHudPreviewOutputLabel} <span className="font-medium text-[var(--studio-text-primary)]">1.2K</span></span>
          <span>{s.composerHudPreviewCacheLabel} <span className="font-semibold text-[var(--studio-status-success)]">96%·370K</span></span>
          <span aria-hidden="true" className="h-2.5 w-px bg-[var(--md-sys-color-outline-variant)]" />
          <span>{s.composerHudPreviewSpeedLabel} <span className="font-medium text-[var(--studio-text-primary)]">≈218 t/s</span></span>
        </div>
        <div className={clsx('flex items-center gap-2 text-[10.5px] leading-none', focusQuota && 'opacity-50')}>
          <span className="inline-flex items-center gap-1.5">
            <span title={s.composerHudPreviewUsageLabel} className="font-medium text-[var(--studio-text-primary)]">12.4M</span>
            <span className="opacity-45">·</span>
            <strong title={s.composerHudPreviewCostLabel} className="font-semibold text-[var(--studio-text-primary)]">$4.28</strong>
          </span>
          <span aria-hidden="true" className="h-2.5 w-px bg-[var(--md-sys-color-outline-variant)]" />
          <span className="text-[var(--studio-text-secondary)]">{s.composerHudPreviewTurnsSummary}</span>
        </div>
      </div>
    </div>
  );
}

function ContextProgressRing() {
  const r = 5.5;
  const circumference = 2 * Math.PI * r;
  const offset = circumference * (1 - 0.75);
  return (
    <svg viewBox="0 0 16 16" className="h-3.5 w-3.5 -rotate-90 shrink-0" aria-hidden="true">
      <circle cx="8" cy="8" r={r} fill="none" stroke="currentColor" strokeOpacity="0.18" strokeWidth="2" />
      <circle
        cx="8"
        cy="8"
        r={r}
        fill="none"
        stroke="#d97706"
        strokeWidth="2"
        strokeLinecap="round"
        strokeDasharray={circumference.toFixed(2)}
        strokeDashoffset={offset.toFixed(2)}
      />
    </svg>
  );
}

function BottomToolbarPreviewRow({
  spotlight,
  polished,
  onTogglePolish,
}: {
  spotlight: HudSpotlightId;
  polished: boolean;
  onTogglePolish: () => void;
}) {
  const { s } = useTranslation();
  const bottomActive = spotlight === 'perf' || spotlight === 'polish';
  const bottomDimmed = spotlight === 'quota' || spotlight === 'usage';
  const focusPerf = spotlight === 'perf';
  const focusPolish = spotlight === 'polish';

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 px-2.5 pt-3 pb-2">
      <div className="flex items-center gap-2 text-[11.5px] text-[var(--studio-text-muted)] opacity-75">
        <Plus size={14} />
        <span className="inline-flex items-center gap-1 font-medium">
          <Sparkles size={11} className="opacity-70" />
          <span>Gemini Neon Extra High</span>
          <ChevronDown size={11} />
        </span>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className={clsx(zoneFrameClass(bottomActive, bottomDimmed), 'flex flex-wrap items-center gap-1.5 px-2 py-1 text-[11px] tabular-nums')}>
          <span className="pointer-events-none absolute -top-2.5 right-2 rounded-full border border-[var(--md-sys-color-primary)]/35 bg-[var(--md-sys-color-surface)] px-1.5 py-0 text-[9.5px] font-semibold leading-[16px] text-[var(--studio-text-accent)]">
            {s.composerHudPreviewBottomTag}
          </span>

          <div
            className={clsx(
              'flex flex-wrap items-center gap-x-2 gap-y-0.5 px-1 py-0.5',
              focusPillClass(focusPerf),
              focusPolish && 'opacity-45',
            )}
          >
            <span className="text-[var(--studio-text-muted)]">
              {s.composerHudPreviewTtftLabel}{' '}
              <span className="font-medium text-[var(--studio-text-primary)]">1.42 s</span>
            </span>
            <span className="text-[var(--studio-text-muted)]">
              {s.composerHudPreviewDurationLabel}{' '}
              <span className="font-medium text-[var(--studio-text-primary)]">8.65 s</span>
            </span>
            <span className="text-[var(--studio-text-muted)]">
              {s.composerHudPreviewSpeedLabel}{' '}
              <span className="font-medium text-[var(--studio-text-primary)]">≈191 t/s</span>
            </span>
            <span aria-hidden="true" className="h-3 w-px bg-[var(--md-sys-color-outline-variant)]" />
            <span className="inline-flex items-center gap-1 text-[var(--studio-text-primary)]">
              <ContextProgressRing />
              <span className="font-medium">75%</span>
              <span className="text-[10.5px] text-[var(--studio-text-muted)]">· 386K/512K</span>
            </span>
          </div>

          <span aria-hidden="true" className="h-3 w-px bg-[var(--md-sys-color-outline-variant)]" />

          <button
            type="button"
            onClick={onTogglePolish}
            title={s.composerHudPreviewPolishBtnTitle}
            aria-pressed={polished}
            className={clsx(
              'inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-md transition-all duration-150',
              polished
                ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] shadow-2xs'
                : 'text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)]',
              focusPolish && !polished && 'ring-1.5 ring-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)]',
            )}
          >
            <Sparkles size={13} />
          </button>
        </div>

        <div className="hidden items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)] opacity-70 @xl:flex">
          <span className="inline-flex items-center gap-1">
            <Shield size={12} />
            <span>{s.composerHudPreviewModeFast}</span>
            <ChevronDown size={10} />
          </span>
          <Mic size={13} />
          <span className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-[var(--md-sys-color-primary)]/85 text-[var(--md-sys-color-on-primary)]">
            <ArrowRight size={13} />
          </span>
        </div>
      </div>
    </div>
  );
}

function PreviewHeaderBar({
  spotlight,
  collapsed,
  onSelectSpot,
  onToggleCollapse,
}: {
  spotlight: HudSpotlightId;
  collapsed: boolean;
  onSelectSpot: (id: HudSpotlightId) => void;
  onToggleCollapse: () => void;
}) {
  const { s } = useTranslation();
  const spots: Array<{ id: HudSpotlightId; label: string }> = [
    { id: 'all', label: s.composerHudPreviewSpotAll },
    { id: 'quota', label: s.composerHudPreviewSpotQuota },
    { id: 'usage', label: s.composerHudPreviewSpotUsage },
    { id: 'perf', label: s.composerHudPreviewSpotPerf },
    { id: 'polish', label: s.composerHudPreviewSpotPolish },
  ];

  return (
    <div className={clsx('flex flex-wrap items-center justify-between gap-2', !collapsed && 'mb-2.5')}>
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[var(--md-sys-color-primary-container)] px-2 py-0.5 text-[10.5px] font-semibold text-[var(--md-sys-color-on-primary-container)]">
          <Sparkles size={10.5} />
          {s.composerHudPreviewBadge}
        </span>
        <span className="text-[11.5px] text-[var(--studio-text-muted)]">{s.composerHudPreviewHint}</span>
      </div>

      <div className="flex flex-wrap items-center gap-1">
        {!collapsed &&
          spots.map((spot) => (
            <button
              key={spot.id}
              type="button"
              onClick={() => onSelectSpot(spot.id)}
              className={clsx(
                'cursor-pointer rounded-full border px-2 py-0.5 text-[11px] font-medium transition-colors duration-150',
                spotlight === spot.id
                  ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
                  : 'border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-primary)]/60 hover:text-[var(--studio-text-primary)]',
              )}
            >
              {spot.label}
            </button>
          ))}
        <button
          type="button"
          onClick={onToggleCollapse}
          className="ml-0.5 inline-flex cursor-pointer items-center gap-0.5 rounded-full px-2 py-0.5 text-[11px] font-medium text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface)] hover:text-[var(--studio-text-primary)]"
        >
          <span>{collapsed ? s.composerHudPreviewExpand : s.composerHudPreviewCollapse}</span>
          {collapsed ? <ChevronDown size={12} /> : <ChevronUp size={12} />}
        </button>
      </div>
    </div>
  );
}

/**
 * 客户端输入框 HUD 交互式效果示例：实时映射左侧边栏信息卡与输入框顶部状态栏、底部性能/润色条。
 */
export const ComposerHudPreviewCard: React.FC<{ config: ComposerHUDConfig }> = ({ config }) => {
  const { s } = useTranslation();
  const [spotlight, setSpotlight] = useState<HudSpotlightId>('all');
  const [polished, setPolished] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const [topFolded, setTopFolded] = useState(false);

  const enabled = !config.hide_pool_quota;
  const sidebar = resolvePoolSidebarConfig(config);
  const showSidebar = enabled && sidebar.enabled && hasAnySidebarContent(sidebar);

  const handleSelectSpot = (id: HudSpotlightId) => {
    setSpotlight(id);
    if (id === 'polish') setPolished(true);
    else if (id === 'all') setPolished(false);
  };

  return (
    <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)]/60 px-3.5 py-2.5">
      <PreviewHeaderBar
        spotlight={spotlight}
        collapsed={collapsed}
        onSelectSpot={handleSelectSpot}
        onToggleCollapse={() => setCollapsed((prev) => !prev)}
      />

      {!collapsed && (
        <div className={clsx('grid grid-cols-1 gap-2.5', showSidebar && 'lg:grid-cols-[224px_minmax(0,1fr)]')}>
          {showSidebar && (
            <div className={clsx(zoneFrameClass(spotlight === 'quota', spotlight === 'perf' || spotlight === 'polish'), 'flex flex-col justify-between gap-2 bg-[var(--md-sys-color-surface)]/80 p-2')}>
              <span className="pointer-events-none absolute -top-2.5 left-2.5 rounded-full border border-[var(--md-sys-color-primary)]/35 bg-[var(--md-sys-color-surface)] px-1.5 py-0 text-[9.5px] font-semibold leading-[16px] text-[var(--studio-text-accent)]">
                {s.composerHudPoolSidebarShort}
              </span>
              <div className="flex flex-col gap-1.5 px-0.5 pt-1 opacity-40">
                <div className="h-2 w-16 rounded bg-[var(--md-sys-color-outline-variant)]/60" />
                <div className="h-2 w-28 rounded bg-[var(--md-sys-color-outline-variant)]/45" />
              </div>
              <div className="flex flex-col gap-1.5">
                <SidebarPanelPreview sidebar={sidebar} highlighted={spotlight === 'quota'} />
                <div className="flex items-center gap-1.5 px-1 text-[10.5px] text-[var(--studio-text-muted)]">
                  <Settings size={11} />
                  <span>{s.composerHudPoolSettingsMock}</span>
                </div>
              </div>
            </div>
          )}

          <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)]/90 bg-[var(--md-sys-color-surface)] px-2.5 pt-3.5 pb-1.5 shadow-xs">
            <TopHudPreviewBand
              spotlight={spotlight}
              topFolded={topFolded}
              onToggleTopFold={() => setTopFolded((prev) => !prev)}
            />

            <div className="mx-1 mt-2 border-t border-[var(--md-sys-color-outline-variant)]/55 px-2.5 pt-2.5 pb-2">
              <div className="flex items-start justify-between gap-2">
                <p className="text-[12.5px] leading-relaxed text-[var(--studio-text-primary)]">
                  <span>{polished ? s.composerHudPreviewPolishedPrompt : s.composerHudPreviewDraftPrompt}</span>
                  <span
                    aria-hidden="true"
                    className="ml-0.5 inline-block h-3.5 w-[1.5px] translate-y-[2px] bg-[var(--studio-text-accent)]/80"
                  />
                </p>
                {polished && (
                  <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-emerald-500/12 px-2 py-0.5 text-[10.5px] font-semibold text-emerald-700 dark:text-emerald-300">
                    <Sparkles size={10} />
                    {s.composerHudPreviewPolishedTag}
                  </span>
                )}
              </div>
            </div>

            <BottomToolbarPreviewRow
              spotlight={spotlight}
              polished={polished}
              onTogglePolish={() => {
                setSpotlight('polish');
                setPolished((prev) => !prev);
              }}
            />
          </div>
        </div>
      )}
    </div>
  );
};

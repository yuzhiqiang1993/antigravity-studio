import React, { useCallback, useMemo, useState } from 'react';
import { Activity, Cpu, Feather, MemoryStick, RefreshCw, Settings2, Timer } from 'lucide-react';
import type { RuntimePerformanceSnapshot } from '../../../types/ipc';
import { SESSION_REFRESH_DEFAULT_SECONDS, SESSION_REFRESH_INTERVALS } from '../../../domain/session/autoRefresh';
import { StudioApi } from '../../../ipc/bindings';
import { usePageVisibility, useVisibilityAwarePolling } from '../../../hooks/usePageVisibility';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

const PERF_SAMPLE_INTERVAL_MS = 2_000;

interface PerformanceSettingsSectionProps {
  enabled: boolean;
}

const SessionAutoRefreshRow = React.memo(function SessionAutoRefreshRow() {
  const { s, t } = useTranslation();
  const [isSaving, setIsSaving] = useState(false);
  const rawSeconds = useConfigStore((st) => st.config?.session_auto_refresh_seconds);
  const currentSeconds = typeof rawSeconds === 'number' && rawSeconds >= 0 ? rawSeconds : SESSION_REFRESH_DEFAULT_SECONDS;

  const options = useMemo(() => {
    const intervals = SESSION_REFRESH_INTERVALS.includes(currentSeconds)
      ? SESSION_REFRESH_INTERVALS
      : [...SESSION_REFRESH_INTERVALS, currentSeconds].sort((a, b) => a - b);
    return intervals.map((sec) => ({
      value: sec,
      label: sec === 0 ? s.settingsSessionAutoRefreshOff : t('sessionsAutoRefreshSeconds', { seconds: sec }),
      disabled: isSaving,
    }));
  }, [currentSeconds, isSaving, s.settingsSessionAutoRefreshOff, t]);

  const handleChange = async (nextSeconds: number) => {
    if (isSaving || nextSeconds === currentSeconds) return;
    setIsSaving(true);
    try {
      await useConfigStore.getState().patchAndSave({ session_auto_refresh_seconds: nextSeconds });
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || s.sessionsAutoRefreshSaveFailed);
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <div className="py-1">
      <SettingRow
        icon={<Timer size={18} />}
        title={s.settingsSessionAutoRefreshTitle}
        description={s.settingsSessionAutoRefreshDesc}
      >
        <StudioSegmented<number>
          size="sm"
          value={currentSeconds}
          onChange={(value) => void handleChange(value)}
          options={options}
        />
      </SettingRow>
    </div>
  );
});

const LightweightModeRow = React.memo(function LightweightModeRow() {
  const { s } = useTranslation();
  const [isTogglingLightweight, setIsTogglingLightweight] = useState(false);
  const lightweightMode = useConfigStore((st) => Boolean(st.config?.lightweight_mode));
  const handleToggleLightweight = async (nextEnabled: boolean) => {
    if (isTogglingLightweight) return;
    setIsTogglingLightweight(true);
    try {
      await useConfigStore.getState().patchAndSave({ lightweight_mode: nextEnabled });
      notify.success(
        nextEnabled ? s.settingsLightweightModeEnabledNotice : s.settingsLightweightModeDisabledNotice,
      );
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || s.commonError);
    } finally {
      setIsTogglingLightweight(false);
    }
  };

  return (
    <div className="py-1">
      <SettingRow
        icon={<Feather size={18} />}
        title={s.settingsLightweightModeTitle}
        description={s.settingsLightweightModeDesc}
      >
        <StudioSwitch
          checked={lightweightMode}
          disabled={isTogglingLightweight}
          onChange={(checked) => void handleToggleLightweight(checked)}
        />
      </SettingRow>
    </div>
  );
});

/** 性能与资源分区。 */
export const PerformanceSettingsSection: React.FC<PerformanceSettingsSectionProps> = ({ enabled }) => {
  const { s } = useTranslation();
  const [snapshot, setSnapshot] = useState<RuntimePerformanceSnapshot | null>(null);
  const [isTrimming, setIsTrimming] = useState(false);
  const isPageVisible = usePageVisibility();

  const loadSnapshot = useCallback(async () => {
    try {
      const next = await StudioApi.getRuntimePerformanceSnapshot();
      setSnapshot(next);
    } catch {
      // 旧帧不能继续冒充实时采样；失败时显示不可用而非零或空闲。
      setSnapshot(null);
    }
  }, []);

  // 页面不可见时停止 2s 轮询，恢复可见时先补一次快照。
  useVisibilityAwarePolling(isPageVisible, loadSnapshot, PERF_SAMPLE_INTERVAL_MS, {
    enabled,
    pollOnMount: true,
  });

  const handleTrim = async () => {
    setIsTrimming(true);
    try {
      const stats = await StudioApi.triggerGC();
      await loadSnapshot();
      notify.success(
        stats && stats.freed_alloc_bytes > 0
          ? s.settingsMemoryTrimSuccessWithFreed.replace('$freedMb', formatMB(stats.freed_alloc_bytes))
          : s.settingsMemoryTrimSuccess,
      );
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || s.commonError);
    } finally {
      setIsTrimming(false);
    }
  };

  return (
    <SettingsCard title={s.settingsPerfRealtimeTitle} icon={<Activity size={18} />}>
      <PerformanceResourcePanels snapshot={snapshot} />

      <SettingsDivider />
      <LightweightModeRow />

      <SettingsDivider />
      <SessionAutoRefreshRow />

      <SettingsDivider />
      <div className="py-1">
        <SettingRow
          icon={<Settings2 size={18} />}
          title={s.settingsMemoryStrategyLabel}
          description={s.settingsMemoryStrategyDesc}
        >
          <button
            type="button"
            onClick={() => void handleTrim()}
            disabled={isTrimming}
            className="flex h-8 items-center gap-1.5 rounded-lg border px-3 text-xs font-semibold transition-colors disabled:opacity-60"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant)',
              color: 'var(--md-sys-color-on-surface)',
            }}
          >
            <RefreshCw size={13} className={isTrimming ? 'animate-spin' : ''} />
            {isTrimming ? s.settingsPerfGcRunning : s.settingsMemoryTrimBtn}
          </button>
        </SettingRow>
      </div>

      {/* 原生轻量优势说明：解释 Go + MyGo 相比 JVM 版本的常驻内存差异 */}
      <SettingsDivider />
      <div
        className="mx-1 mb-1 rounded-xl px-3.5 py-2.5"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)',
          border: '1px solid color-mix(in srgb, var(--md-sys-color-primary) 22%, transparent)',
        }}
      >
        <div className="text-xs font-semibold text-[var(--studio-text-accent)]">
          {s.settingsPerfAdvantageTitle}
        </div>
        <p className="mt-1 text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
          {s.settingsPerfAdvantageDesc}
        </p>
      </div>
    </SettingsCard>
  );
};

export const PerformanceResourcePanels: React.FC<{ snapshot: RuntimePerformanceSnapshot | null }> = ({ snapshot }) => {
  const { s } = useTranslation();
  const processCPU = snapshot?.normalized_cpu_percent;
  const isCpuIdle = processCPU != null && processCPU < 1;

  return (
    <div className="grid grid-cols-1 gap-3 py-1 md:grid-cols-2">
      <ResourcePanel
        icon={<Cpu size={16} />}
        title={s.settingsProcessCpuLabel}
        subtitle={s.settingsProcessCpuDesc}
        value={formatPercent(processCPU)}
        detail={`${s.settingsSystemCpuLabel}: ${formatPercent(snapshot?.system_cpu_percent)}`}
        meta={`${s.settingsProcessCpuPerCoreLabel}: ${formatPercent(snapshot?.process_cpu_percent)} · ${snapshot?.available_processors ?? '—'} ${s.settingsPerfCoreCountLabel}`}
        progress={processCPU == null ? null : Math.min(1, processCPU / 100)}
        badge={processCPU == null ? undefined : isCpuIdle ? s.settingsCpuStatusIdle : s.settingsCpuStatusActive}
        badgeTone={isCpuIdle ? 'success' : 'info'}
      />
      <ResourcePanel
        icon={<MemoryStick size={16} />}
        title={s.settingsProcessRssLabel}
        subtitle={s.settingsProcessRssGoDesc}
        value={snapshot?.physical_rss_bytes == null ? '—' : `${bytesToMB(snapshot.physical_rss_bytes)} MB`}
        detail={`${s.settingsGoHeapLabel}: ${snapshot ? `${bytesToMB(snapshot.heap_alloc_bytes)} MB` : '—'}`}
        meta={`${s.settingsGoHeapReservedLabel}: ${snapshot ? `${bytesToMB(snapshot.heap_sys_bytes)} MB` : '—'} · ${s.settingsGoRuntimeSysLabel}: ${snapshot ? `${bytesToMB(snapshot.sys_bytes)} MB` : '—'}`}
        progress={snapshot && snapshot.sys_bytes > 0 ? Math.min(1, snapshot.heap_alloc_bytes / snapshot.sys_bytes) : null}
      />
    </div>
  );
};

const ResourcePanel: React.FC<{
  icon: React.ReactNode;
  title: string;
  subtitle: string;
  value: string;
  detail: string;
  meta: string;
  progress: number | null;
  badge?: string;
  badgeTone?: 'success' | 'info';
}> = ({ icon, title, subtitle, value, detail, meta, progress, badge, badgeTone }) => (
  <div
    className="rounded-xl border p-3.5"
    style={{
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)',
    }}
  >
    <div className="flex items-start justify-between gap-2">
      <div className="flex min-w-0 items-center gap-2.5">
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--md-sys-color-primary)]/10 text-[var(--md-sys-color-primary)]">
          {icon}
        </span>
        <div className="min-w-0">
          <div className="truncate text-xs font-semibold">{title}</div>
          <div className="truncate text-[10px] text-[var(--md-sys-color-on-surface-variant)]">{subtitle}</div>
        </div>
      </div>
      {badge && (
        <span
          className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${
            badgeTone === 'success' ? 'studio-badge-success' : 'studio-badge-active'
          }`}
        >
          {badge}
        </span>
      )}
    </div>
    <div className="mt-3 flex items-baseline gap-2">
      <span className="font-mono text-2xl font-bold">{value}</span>
      <span className="text-[10px] text-[var(--md-sys-color-on-surface-variant)]">{detail}</span>
    </div>
    {progress != null && (
      <div className="mt-2 h-1 overflow-hidden rounded-full bg-[var(--md-sys-color-surface-variant)]">
        <div className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-300" style={{ width: `${Math.max(0, Math.min(1, progress)) * 100}%` }} />
      </div>
    )}
    <div className="mt-2 text-[10px] text-[var(--md-sys-color-on-surface-variant)]">{meta}</div>
  </div>
);

function formatPercent(value: number | null | undefined): string {
  return value == null ? '—' : `${value.toFixed(1)}%`;
}

function bytesToMB(bytes: number): number {
  return Math.round(bytes / 1024 / 1024);
}

function formatMB(bytes: number): string {
  return String(Math.max(0, Math.round(bytes / 1024 / 1024)));
}

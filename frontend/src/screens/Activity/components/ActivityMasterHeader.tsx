import React, { useMemo } from 'react';
import filterAnim from 'react-useanimations/lib/filter';
import { ArrowUpRight, Calendar, ChevronDown, Database, Filter, Search, X, Zap } from 'lucide-react';
import { StudioAnimatedIcon } from '../../../components/ui/StudioAnimatedIcon';
import { StudioGlassSurface } from '../../../components/ui/StudioGlassSurface';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { I18nDictionary } from '../../../i18n';
import type { CustomDateRange } from '../../../types/ipc';
import type { ActivityFilterState } from '../dialogs/ActivityFilterDialog';
import type { ActivityListDensity, ActivityListMode } from '../../../domain/activity/activityCluster';
import { ActivityViewMenuButton } from '../../../components/activity/ActivityViewMenuButton';

/** 统计当前生效的筛选项数量（用于按钮徽标）。 */
function totalActiveFilterCount(f: ActivityFilterState): number {
  return (
    f.clients.length +
    f.endpoints.length +
    f.routes.length +
    f.statuses.length +
    f.compressionStates.length +
    (f.models?.length || 0) +
    (f.sessions?.length || 0) +
    (f.onlyAiChat ? 1 : 0)
  );
}

export interface ActivityMasterHeaderProps {
  timeRange: string;
  customRange: CustomDateRange | null;
  onTimeRangeChange: (value: string) => void;
  searchTerm: string;
  onSearchTermChange: (val: string) => void;
  filter: ActivityFilterState;
  onOpenFilterDialog: () => void;
  autoScroll: boolean;
  canAutoScroll?: boolean;
  isFirstPage?: boolean;
  onToggleAutoScroll: () => void;
  latencyStrip?: React.ReactNode;
  stats: {
    total_count: number;
    failed_count: number;
    average_first_token_ms?: number;
    first_token_samples?: number;
    average_tps?: number;
    tps_samples?: number;
    average_e2e_tps?: number;
    e2e_tps_samples?: number;
    average_duration?: number;
    duration_samples?: number;
    cache_hit_rate?: number;
    cache_samples?: number;
  };
  setFilter: React.Dispatch<React.SetStateAction<ActivityFilterState>>;
  density: ActivityListDensity;
  onDensityChange: (density: ActivityListDensity) => void;
  listMode: ActivityListMode;
  onListModeChange: (mode: ActivityListMode) => void;
  s: I18nDictionary;
}

export interface ActivityLatencyStripProps {
  stats: {
    cache_hit_rate: number;
    cache_samples: number;
  };
  ttftSplit: { value: string; unit: string } | null;
  tpsValue: number | null;
  tpsIsEstimated?: boolean;
  tpsSampleCount?: number;
  exactP50?: number | null;
  exactSamples?: number;
  estimatedP50?: number | null;
  estimatedSamples?: number;
  e2eTps: number | null;
  e2eSamples?: number;
  durationSplit: { value: string; unit: string } | null;
  cacheAvailable: boolean;
  onOpenLatencyStats: () => void;
  s: I18nDictionary;
}

function roundTps1(val: number): number {
  return Math.round(val * 10) / 10;
}

function buildLatencyStripTooltip(props: ActivityLatencyStripProps): string {
  const { exactP50, exactSamples = 0, estimatedP50, estimatedSamples = 0, e2eTps, e2eSamples = 0, s } = props;
  const lines: string[] = [];
  if (exactP50 != null && exactSamples > 0) {
    lines.push(`${s.activitySplitP50ExactLabel}: ${roundTps1(exactP50)} t/s (${exactSamples})`);
  }
  if (estimatedP50 != null && estimatedSamples > 0) {
    lines.push(`${s.activitySplitP50EstimatedLabel}: ≈${roundTps1(estimatedP50)} t/s (${estimatedSamples})`);
  }
  if (lines.length === 0 && e2eTps != null && e2eSamples > 0) {
    lines.push(`${s.activitySplitP50E2eLabel}: ${roundTps1(e2eTps)} t/s (${e2eSamples})`);
  }
  lines.push(s.activityMetricLatencyDrillTitle);
  return lines.join('\n');
}

function LatencyStripTpsSegment(props: ActivityLatencyStripProps) {
  const {
    tpsValue,
    tpsIsEstimated = false,
    tpsSampleCount = 0,
    exactP50 = null,
    exactSamples = 0,
    estimatedP50 = null,
    estimatedSamples = 0,
    e2eTps,
    e2eSamples = 0,
    s,
  } = props;
  const hasDualSplit =
    exactP50 != null && exactSamples > 0 && estimatedP50 != null && estimatedSamples > 0;
  const displaySampleCount = e2eTps != null ? e2eSamples : tpsSampleCount;

  return (
    <div className="flex items-center gap-1">
      <span className="text-[var(--studio-text-tertiary)] font-medium text-xs">
        {s.activityMetricTps}
      </span>
      {hasDualSplit ? (
        <>
          <span className="hidden 2xl:inline-flex items-center gap-1 font-mono tabular-nums">
            <span className="font-bold text-[12.5px] text-[var(--studio-text-primary)]">
              {roundTps1(exactP50!)}
            </span>
            <span className="text-[11px] text-[var(--studio-text-muted)]">({exactSamples})</span>
            <span className="text-[var(--studio-text-muted)]">·</span>
            <span className="font-bold text-[12.5px] text-[var(--studio-text-primary)]">
              ≈{roundTps1(estimatedP50!)}
            </span>
            <span className="text-[11px] text-[var(--studio-text-muted)]">t/s ({estimatedSamples})</span>
          </span>
          <span className="inline-flex 2xl:hidden items-center gap-1 font-mono tabular-nums">
            <span className="font-bold text-[12.5px] text-[var(--studio-text-primary)]">
              {tpsIsEstimated ? '≈' : ''}{tpsValue != null ? roundTps1(tpsValue) : '--'}
            </span>
            <span className="text-[11px] text-[var(--studio-text-muted)]">
              t/s{displaySampleCount > 0 ? ` (${displaySampleCount})` : ''}
            </span>
          </span>
        </>
      ) : (
        <>
          <span className="font-mono font-bold text-[12.5px] tabular-nums text-[var(--studio-text-primary)]">
            {tpsValue != null ? `${tpsIsEstimated && e2eTps == null ? '≈' : ''}${roundTps1(tpsValue)}` : '--'}
          </span>
          {tpsValue != null && (
            <span className="font-mono text-[11px] text-[var(--studio-text-muted)]">
              t/s{displaySampleCount > 0 ? ` (${displaySampleCount})` : ''}
            </span>
          )}
          {e2eTps != null && (
            <span className="text-[11px] font-mono font-semibold px-1 rounded bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)] leading-tight">
              E2E
            </span>
          )}
        </>
      )}
    </div>
  );
}

/**
 * 集成在控制台下行中间的一体化性能摘要条（首字 / 输出速率 P50 / 会话耗时点击下钻 + 缓存命中率展示）。
 */
export const ActivityLatencyStrip: React.FC<ActivityLatencyStripProps> = (props) => {
  const { stats, ttftSplit, durationSplit, cacheAvailable, onOpenLatencyStats, s } = props;
  const tooltipText = buildLatencyStripTooltip(props);

  return (
    <div className="inline-flex h-8 items-center rounded-xl border border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden text-xs max-w-full">
      <StudioTooltip position="below" text={tooltipText} className="h-full flex items-center">
        <button
          type="button"
          onClick={onOpenLatencyStats}
          className="group flex h-full items-center gap-1.5 px-2.5 cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,var(--md-sys-color-surface))] transition-colors whitespace-nowrap"
        >
          <div className="flex items-center gap-1">
            <Zap size={12} className="text-[var(--studio-badge-warning-dot)] shrink-0" />
            <span className="text-[var(--studio-text-tertiary)] font-medium text-xs">
              {s.activityMetricFirstToken}
            </span>
            <span className="font-mono font-bold text-[12.5px] tabular-nums text-[var(--studio-text-primary)]">
              {ttftSplit ? `${ttftSplit.value}${ttftSplit.unit}` : '--'}
            </span>
          </div>

          <span className="w-px h-3 bg-[var(--md-sys-color-outline-variant)]/70 shrink-0" />
          <LatencyStripTpsSegment {...props} />
          <span className="w-px h-3 bg-[var(--md-sys-color-outline-variant)]/70 shrink-0" />

          <div className="flex items-center gap-1">
            <span className="text-[var(--studio-text-tertiary)] font-medium text-xs">
              {s.activityMetricDuration}
            </span>
            <span className="font-mono font-bold text-[12.5px] tabular-nums text-[var(--studio-text-primary)]">
              {durationSplit ? `${durationSplit.value}${durationSplit.unit}` : '--'}
            </span>
          </div>

          <ArrowUpRight
            size={12}
            className="text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-accent)] transition-all group-hover:translate-x-0.5 group-hover:-translate-y-0.5 shrink-0"
          />
        </button>
      </StudioTooltip>

      <span className="w-px h-4 bg-[var(--md-sys-color-outline-variant)]/80 shrink-0" />

      <StudioTooltip
        position="below"
        text={s.activityMetricCacheHitTooltip}
        className="h-full flex items-center"
      >
        <div className="flex h-full items-center gap-1.5 px-2.5 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_35%,transparent)] shrink-0 whitespace-nowrap">
          <Database size={12} className="text-[var(--studio-badge-success-dot)] shrink-0" />
          <span className="text-[var(--studio-text-tertiary)] font-medium text-xs">
            {s.activityMetricCacheHit}
          </span>
          <span className="font-mono font-bold text-[12.5px] tabular-nums text-[var(--studio-status-success)]">
            {cacheAvailable ? `${stats.cache_hit_rate.toFixed(1)}%` : '--'}
          </span>
          {cacheAvailable && (
            <span className="hidden xl:inline font-mono text-[11px] text-[var(--studio-text-muted)]">
              ({stats.cache_samples})
            </span>
          )}
        </div>
      </StudioTooltip>
    </div>
  );
};

function TimeRangeControl({ timeRange, customRange, onTimeRangeChange, s }: ActivityMasterHeaderProps) {
  const customEnd = customRange?.follow_now || !customRange?.end_date
    ? s.activityTimeNow : customRange.end_date;
  const customLabel = customRange
    ? customRange.start_date === customEnd ? customRange.start_date : `${customRange.start_date} ~ ${customEnd}`
    : s.usageTimeRangeCustom;
  const customTitle = customRange
    ? `${customRange.start_date} ${customRange.start_time || '00:00'} — ${customEnd}${customRange.follow_now || !customRange.end_date ? '' : ` ${customRange.end_time || '23:59'}`}`
    : s.usageSupportDateAndTime;

  const timeRangeOptions = useMemo(
    () => [
      { value: 'today', label: s.usagePresetToday, title: s.activityTimeTodayHint },
      { value: '1d', label: s.usagePreset1Day, title: s.activityTimeDayHint },
      { value: '7d', label: s.usagePreset7Days },
      { value: '14d', label: s.usagePreset14Days },
      { value: '30d', label: s.usagePreset30Days },
      {
        value: 'custom',
        label: <span className="max-w-[200px] truncate">{customLabel}</span>,
        title: customTitle,
        icon: <Calendar size={13} />,
        trailingIcon: <ChevronDown size={12} />,
      },
      { value: 'all', label: s.activityTimeAll, title: s.activityRetentionHint },
    ],
    [s, customLabel, customTitle]
  );

  return (
    <div className="min-w-0 max-w-full overflow-x-auto shrink-0">
      <StudioSegmented<string>
        size="md"
        value={timeRange}
        onChange={onTimeRangeChange}
        aria-label={s.activityTimeRangeLabel}
        className="whitespace-nowrap"
        options={timeRangeOptions}
      />
    </div>
  );
}

function LogSearch({ searchTerm, onSearchTermChange, s }: ActivityMasterHeaderProps) {
  return (
    <div
      className={`flex h-9 flex-1 min-w-[145px] max-w-[240px] items-center gap-2 rounded-xl border bg-[var(--md-sys-color-surface)] px-3 transition-colors focus-within:border-[var(--md-sys-color-primary)] ${
        searchTerm.trim()
          ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_48%,transparent)]'
          : 'border-[var(--md-sys-color-outline-variant)]'
      }`}
    >
      <Search size={14} className="shrink-0 text-[var(--studio-text-tertiary)]" />
      <input
        type="text"
        value={searchTerm}
        onChange={(e) => onSearchTermChange(e.target.value)}
        placeholder={s.activitySearchPlaceholder}
        className="flex-1 min-w-0 bg-transparent text-[13px] font-medium outline-none text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)]"
      />
      {searchTerm !== "" && (
        <button
          type="button"
          onClick={() => onSearchTermChange("")}
          className="rounded p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] transition-colors cursor-pointer"
        >
          <X size={13.5} />
        </button>
      )}
    </div>
  );
}

function FilterButton({ filter, onOpenFilterDialog, s }: ActivityMasterHeaderProps) {
  const filterCount = totalActiveFilterCount(filter);
  const hasModalFilter = filterCount > 0;
  return (
    <StudioAnimatedIcon
      animation={filterAnim}
      fallback={<Filter size={13.5} />}
      size={14}
      strokeColor={
        hasModalFilter
          ? "var(--studio-text-accent, #075985)"
          : "var(--studio-text-secondary, #334155)"
      }
      render={(events, animatedIcon) => (
        <button
          type="button"
          {...events}
          onClick={(e) => {
            events.onClick?.(e);
            onOpenFilterDialog();
          }}
          className={`flex h-9 items-center gap-1.5 rounded-xl border px-3 text-xs font-semibold transition-colors cursor-pointer shrink-0 ${
            hasModalFilter
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_48%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,var(--md-sys-color-surface))] text-[var(--studio-text-accent)]'
              : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/55'
          }`}
        >
          {animatedIcon}
          <span>{s.activityFilterButton}</span>
          {hasModalFilter && (
            <span className="rounded-full px-1.5 py-0.5 text-[11px] font-mono font-bold leading-none bg-[color-mix(in_srgb,var(--md-sys-color-primary)_16%,transparent)] text-[var(--studio-text-accent)]">
              {filterCount}
            </span>
          )}
        </button>
      )}
    />
  );
}

function AutoScrollButton({ canAutoScroll = true, isFirstPage = true, autoScroll, onToggleAutoScroll, s }: ActivityMasterHeaderProps) {
  return (
    <StudioTooltip
      position="below"
      text={
        !canAutoScroll
          ? s.activityAutoScrollTimeHint
          : !isFirstPage
            ? (s.activityAutoScrollFirstPageHint || '当前正在查看历史页码，点击回到第 1 页并恢复自动跟随最新日志')
            : autoScroll
              ? (s.activityAutoScrollOnHint || '有新日志时自动置顶跟随（点击暂停）')
              : (s.activityAutoScrollOffHint || '已暂停自动滚动（点击恢复实时跟随）')
      }
    >
      <button
        type="button"
        disabled={!canAutoScroll}
        aria-pressed={canAutoScroll && isFirstPage && autoScroll}
        onClick={onToggleAutoScroll}
        className={`flex h-9 items-center gap-2 rounded-xl border px-3 text-xs font-semibold transition-colors shrink-0 ${
          !canAutoScroll
            ? 'opacity-45 cursor-not-allowed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-tertiary)]'
            : !isFirstPage
              ? 'cursor-pointer border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)] hover:brightness-95'
              : autoScroll
                ? 'cursor-pointer border-[color-mix(in_srgb,var(--md-sys-color-primary)_48%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,var(--md-sys-color-surface))] text-[var(--studio-text-accent)]'
                : 'cursor-pointer border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/55'
        }`}
      >
        <span
          className={`size-2 rounded-full shrink-0 ${
            !canAutoScroll
              ? 'bg-[var(--studio-text-muted)]/50'
              : !isFirstPage
                ? 'bg-[var(--studio-badge-warning-dot)]'
                : autoScroll
                  ? 'bg-[var(--studio-badge-active-dot)] ring-4 ring-[color-mix(in_srgb,var(--md-sys-color-primary)_16%,transparent)] studio-dot-gentle'
                  : 'bg-[var(--studio-text-muted)]/60'
          }`}
        />
        <span>
          {!canAutoScroll
            ? s.activityAutoScrollButton
            : !isFirstPage
              ? s.activityAutoScrollResumeFirstPage
              : autoScroll
                ? s.activityAutoScrollButton
                : s.activityAutoScrollPaused}
        </span>
      </button>
    </StudioTooltip>
  );
}

function ViewControls({ filter, stats, setFilter, density, onDensityChange, listMode, onListModeChange, latencyStrip, s }: ActivityMasterHeaderProps) {
  const isFailedSelected = filter.statuses.length === 1 && filter.statuses.includes("failed");
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 px-3.5 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_18%,transparent)]">
      {/* 左侧：数据状态筛选 | 统一「视图 ▾」菜单 */}
      <div className="flex flex-wrap items-center gap-2 min-w-0">
        <StudioSegmented<string>
          size="sm"
          value={isFailedSelected ? "failed" : "all"}
          onChange={(val) => {
            if (val === "failed") {
              setFilter((prev) => ({ ...prev, statuses: ["failed"] }));
            } else {
              setFilter((prev) => ({ ...prev, statuses: [] }));
            }
          }}
          options={[
            {
              value: "all",
              label: s.activityStatusAll,
              count: stats.total_count,
            },
            {
              value: "failed",
              label: s.activityStatusFailed,
              count: stats.failed_count,
              disabled: stats.failed_count === 0 && !isFailedSelected,
              title:
                stats.failed_count === 0 && !isFailedSelected
                  ? (s.activityNoErrorsHint || '当前筛选范围暂无异常记录')
                  : undefined,
              activeColor: stats.failed_count > 0 ? "var(--studio-text-error, #7F1D1D)" : undefined,
              badge:
                stats.failed_count > 0 ? (
                  <span className="inline-block size-1.5 rounded-full bg-[var(--studio-badge-error-dot)]" />
                ) : undefined,
            },
          ]}
        />

        <span className="h-4 w-px bg-[var(--md-sys-color-outline-variant)]/65 mx-0.5 shrink-0" />

        {/* 方案 3：将低频展示密度与组织方式收口进单一「视图」弹出菜单 */}
        <ActivityViewMenuButton
          density={density}
          onDensityChange={onDensityChange}
          listMode={listMode}
          onListModeChange={onListModeChange}
          align="left"
          s={s}
        />
      </div>

      {/* 右侧耗时 / 速率 / 缓存统计条 */}
      {latencyStrip && (
        <div className="min-w-0 max-w-full flex items-center ml-auto overflow-x-auto">
          {latencyStrip}
        </div>
      )}
    </div>
  );
}

/**
 * 调用日志顶栏控制台（磨砂玻璃卡片）：
 * 1. 上行（查询作用域与流运维）：时间范围切片 + 紧凑搜索框 + 筛选触发 + 实时滚动开关 + 隐私/清空图标键
 * 2. 下行（统计与视图交互）：全部/异常状态切片 + 耗时/速率/缓存摘要条 + 精简/完整 & 按会话/流水切换
 */
export const ActivityMasterHeader: React.FC<ActivityMasterHeaderProps> = (props) => (
  <StudioGlassSurface variant="card" className="flex min-w-0 flex-col overflow-visible select-none shrink-0">
    {/* 1. 上行：时间范围分段器 + 紧凑搜索框 + 筛选与数据流操作 */}
    <div className="flex flex-wrap items-center gap-2.5 px-3.5 py-2.5">
      <TimeRangeControl {...props} />
      <LogSearch {...props} />
      <div className="flex items-center gap-2 shrink-0 ml-auto">
        <FilterButton {...props} />
        <span className="h-4 w-px bg-[var(--md-sys-color-outline-variant)]/65 mx-0.5 shrink-0" />
        <AutoScrollButton {...props} />
      </div>
    </div>

    {/* 极细中隔水平分割线 */}
    <div className="h-px w-full bg-[var(--md-sys-color-outline-variant)]/45" />

    {/* 2. 下行：状态快切 | 视图下拉菜单（左） + 耗时与缓存统计摘要条（右） */}
    <ViewControls {...props} />
  </StudioGlassSurface>
);

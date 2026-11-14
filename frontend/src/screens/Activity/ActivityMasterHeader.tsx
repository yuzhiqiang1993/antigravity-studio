import React, { useMemo } from 'react';
import filterAnim from 'react-useanimations/lib/filter';
import playPause from 'react-useanimations/lib/playPause';
import trash2 from 'react-useanimations/lib/trash2';
import { ArrowUpRight, Calendar, ChevronDown, Clock, Database, Eye, EyeOff, Filter, Pause, Play, Search, Trash2, X, Zap } from 'lucide-react';
import { StudioAnimatedIcon } from '../../components/StudioAnimatedIcon';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { StudioSegmented } from '../../components/StudioSegmented';
import type { CustomDateRange } from '../../mygo';
import { isFilterActive, type ActivityFilterState } from './ActivityFilterDialog';
import type { ActivityListMode } from './activityCluster';
import { usePrivacyStore } from '../../stores/usePrivacyStore';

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

interface ActivityMasterHeaderProps {
  timeRange: string;
  customRange: CustomDateRange | null;
  onTimeRangeChange: (value: string) => void;
  retentionHint: string;
  searchTerm: string;
  onSearchTermChange: (val: string) => void;
  filter: ActivityFilterState;
  onOpenFilterDialog: () => void;
  autoScroll: boolean;
  onToggleAutoScroll: () => void;
  onClearLogs: () => void;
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
  listMode: ActivityListMode;
  onListModeChange: (mode: ActivityListMode) => void;
  s: any;
}

export interface ActivityLatencyStripProps {
  stats: {
    cache_hit_rate: number;
    cache_samples: number;
  };
  ttftSplit: { value: string; unit: string } | null;
  tpsValue: number | null;
  e2eTps: number | null;
  durationSplit: { value: string; unit: string } | null;
  cacheAvailable: boolean;
  onOpenLatencyStats: () => void;
  s: any;
}

/**
 * 标题栏右侧轻量性能摘要条（首字 / 速率 / 会话耗时 + 缓存命中率，支持点击下钻）。
 */
export const ActivityLatencyStrip: React.FC<ActivityLatencyStripProps> = ({
  stats,
  ttftSplit,
  tpsValue,
  e2eTps,
  durationSplit,
  cacheAvailable,
  onOpenLatencyStats,
  s,
}) => (
  <div className="flex flex-wrap items-center justify-end gap-2">
    {/* 性能指标组合微胶囊 */}
    <button
      type="button"
      onClick={onOpenLatencyStats}
      title={(s as any).activityMetricLatencyDrillTitle || "点击查看模型延迟统计下钻"}
      className="group flex h-[30px] items-center gap-2 px-2.5 rounded-lg cursor-pointer bg-[var(--md-sys-color-surface-container-low)] border border-[var(--md-sys-color-outline-variant)]/80 hover:border-[var(--md-sys-color-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,var(--md-sys-color-surface))] transition-all text-xs shadow-2xs"
    >
      <div className="flex items-center gap-1">
        <Zap size={12} className="text-[var(--studio-badge-warning-dot)] shrink-0" />
        <span className="text-[var(--studio-text-secondary)] font-medium text-[11.5px]">
          {(s as any).activityMetricFirstToken || "首字"}
        </span>
        <span className="font-mono font-bold text-xs tabular-nums text-[var(--studio-text-primary)]">
          {ttftSplit ? `${ttftSplit.value}${ttftSplit.unit}` : "--"}
        </span>
      </div>

      <span className="w-px h-3 bg-[var(--md-sys-color-outline-variant)]/70 shrink-0" />

      <div className="flex items-center gap-1">
        <span className="text-[var(--studio-text-secondary)] font-medium text-[11.5px]">
          {(s as any).activityMetricTps || "速率"}
        </span>
        <span className="font-mono font-bold text-xs tabular-nums text-[var(--studio-text-primary)]">
          {tpsValue != null ? `${Math.round(tpsValue * 10) / 10}` : "--"}
        </span>
        {tpsValue != null && (
          <span className="font-mono text-[11px] text-[var(--studio-text-muted)]">t/s</span>
        )}
        {e2eTps != null && (
          <span className="text-[10px] font-mono font-bold px-1 py-0.2 rounded bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)]">
            E2E
          </span>
        )}
      </div>

      <span className="w-px h-3 bg-[var(--md-sys-color-outline-variant)]/70 shrink-0" />

      <div className="flex items-center gap-1">
        <span className="text-[var(--studio-text-secondary)] font-medium text-[11.5px]">
          {(s as any).activityMetricDuration || "耗时"}
        </span>
        <span className="font-mono font-bold text-xs tabular-nums text-[var(--studio-text-primary)]">
          {durationSplit ? `${durationSplit.value}${durationSplit.unit}` : "--"}
        </span>
      </div>

      <ArrowUpRight
        size={12}
        className="text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-accent)] transition-all group-hover:translate-x-0.5 group-hover:-translate-y-0.5 shrink-0"
      />
    </button>

    {/* 缓存命中率 */}
    <div
      className="flex h-[30px] items-center gap-1.5 px-2.5 rounded-lg bg-[var(--md-sys-color-surface-container-low)] border border-[var(--md-sys-color-outline-variant)]/80 text-xs shrink-0"
      title={(s as any).activityMetricCacheHitTooltip || "缓存读取占总输入的比例（含缓存写入）"}
    >
      <Database size={12} className="text-[var(--studio-badge-success-dot)] shrink-0" />
      <span className="text-[var(--studio-text-secondary)] font-medium text-[11.5px]">
        {(s as any).activityMetricCacheHit || "缓存"}
      </span>
      <span className="font-mono font-bold text-xs tabular-nums text-[var(--studio-text-success)]">
        {cacheAvailable ? `${stats.cache_hit_rate.toFixed(1)}%` : "--"}
      </span>
      {cacheAvailable && (
        <span className="hidden xl:inline font-mono text-[11px] text-[var(--studio-text-muted)]">
          ({stats.cache_samples}次)
        </span>
      )}
    </div>
  </div>
);

/**
 * 调用日志顶栏控制台（磨砂玻璃卡片）。
 * 轻量双行布局（性能/缓存大盘上移至 PageHeader 动作区，控制台聚焦时间、筛选与检索）：
 * 1. 上行：时间维度切片 + 视口运维（筛选 / 自动滚动 / 清空 / 隐私模式 / 保留周期）
 * 2. 下行：状态分段器（全部 / 异常）+ 全宽关键词搜索框
 */
export const ActivityMasterHeader: React.FC<ActivityMasterHeaderProps> = ({
  timeRange,
  customRange,
  onTimeRangeChange,
  retentionHint,
  searchTerm,
  onSearchTermChange,
  filter,
  onOpenFilterDialog,
  autoScroll,
  onToggleAutoScroll,
  onClearLogs,
  stats,
  setFilter,
  listMode,
  onListModeChange,
  s,
}) => {
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isFailedSelected = filter.statuses.length === 1 && filter.statuses.includes("failed");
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
        label: <span className="max-w-[230px] truncate">{customLabel}</span>,
        title: customTitle,
        icon: <Calendar size={13} />,
        trailingIcon: <ChevronDown size={12} />,
      },
      { value: 'all', label: s.activityTimeAll, title: s.activityRetentionHint },
    ],
    [s, customLabel, customTitle]
  );

  return (
    <StudioGlassSurface variant="card" className="flex min-w-0 flex-col overflow-visible select-none shrink-0">
      {/* 1. 第一行：时间范围分段器 + 视口运维（自动滚动 / 清空 / 保留说明） */}
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-2.5">
        <div className="min-w-0 flex-1 overflow-x-auto">
          <StudioSegmented<string>
            size="md"
            value={timeRange}
            onChange={onTimeRangeChange}
            aria-label={s.activityTimeRangeLabel}
            className="whitespace-nowrap"
            options={timeRangeOptions}
          />
        </div>

        {/* 右侧：日志筛选 + 自动滚动 + 清空日志 + 保留说明 */}
        <div className="flex items-center gap-2 shrink-0">
          {/* 日志筛选 */}
          <StudioAnimatedIcon
            animation={filterAnim}
            fallback={<Filter size={13} />}
            size={14}
            strokeColor={
              isFilterActive(filter)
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
                className="flex h-[32px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer shrink-0"
                style={{
                  borderColor: isFilterActive(filter)
                    ? "color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 50%, transparent)"
                    : "var(--md-sys-color-outline-variant, #CBD5E1)",
                  backgroundColor: isFilterActive(filter)
                    ? "color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, var(--md-sys-color-surface,#FFFFFF))"
                    : "var(--md-sys-color-surface, #FFFFFF)",
                  color: isFilterActive(filter)
                    ? "var(--studio-text-accent, #075985)"
                    : "var(--studio-text-secondary, #334155)",
                }}
              >
                {animatedIcon}
                <span>
                  {((s as any).activityFilterButton || "日志筛选") +
                    (isFilterActive(filter) ? ` (${totalActiveFilterCount(filter)})` : "")}
                </span>
              </button>
            )}
          />

          {/* 自动滚动切换 */}
          <StudioAnimatedIcon
            animation={playPause}
            fallback={autoScroll ? <Play size={13} /> : <Pause size={13} />}
            size={14}
            interaction="click-toggle"
            active={!autoScroll}
            strokeColor={
              autoScroll
                ? "var(--studio-text-accent, #075985)"
                : "var(--studio-text-secondary, #334155)"
            }
            render={(events, animatedIcon) => (
              <button
                type="button"
                {...events}
                onClick={(e) => {
                  events.onClick?.(e);
                  onToggleAutoScroll();
                }}
                className="flex h-[32px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer"
                title={s.activityAutoScrollTimeHint}
                style={{
                  borderColor: autoScroll
                    ? "color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 50%, transparent)"
                    : "var(--md-sys-color-outline-variant, #CBD5E1)",
                  backgroundColor: autoScroll
                    ? "color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, var(--md-sys-color-surface,#FFFFFF))"
                    : "var(--md-sys-color-surface, #FFFFFF)",
                  color: autoScroll
                    ? "var(--studio-text-accent, #075985)"
                    : "var(--studio-text-secondary, #334155)",
                }}
              >
                {autoScroll && <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-active-dot)] shrink-0" />}
                {animatedIcon}
                <span>{(s as any).activityAutoScrollButton || "自动滚动"}</span>
              </button>
            )}
          />

          {/* 清空日志 */}
          <StudioAnimatedIcon
            animation={trash2}
            fallback={<Trash2 size={13} />}
            size={14}
            interaction="hover"
            strokeColor="var(--studio-text-secondary, #334155)"
            render={(events, animatedIcon) => (
              <button
                type="button"
                {...events}
                onClick={(e) => {
                  events.onClick?.(e);
                  onClearLogs();
                }}
                className="flex h-[32px] items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] px-2.5 text-xs font-medium transition-colors hover:bg-[var(--md-sys-color-surface-variant)] cursor-pointer"
              >
                {animatedIcon}
                <span>{(s as any).activityClearLogsButton || "清空全部日志"}</span>
              </button>
            )}
          />

          {/* 隐私脱敏模式切换 */}
          <button
            type="button"
            onClick={togglePrivacyMode}
            className="flex h-[32px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer active:scale-95"
            title={isPrivacyMode ? (s.privacyModeTooltipOn || '退出隐私模式（显示完整项目、会话与账号）') : (s.privacyModeTooltipOff || '开启隐私脱敏模式（脱敏项目、会话与账号，方便截图分享）')}
            style={{
              borderColor: isPrivacyMode
                ? "color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 50%, transparent)"
                : "var(--md-sys-color-outline-variant, #CBD5E1)",
              backgroundColor: isPrivacyMode
                ? "color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, var(--md-sys-color-surface,#FFFFFF))"
                : "var(--md-sys-color-surface, #FFFFFF)",
              color: isPrivacyMode
                ? "var(--studio-text-accent, #075985)"
                : "var(--studio-text-secondary, #334155)",
            }}
          >
            {isPrivacyMode ? <EyeOff size={13} /> : <Eye size={13} />}
            <span>{isPrivacyMode ? (s.privacyModeOn || '隐私模式已开') : (s.privacyModeOff || '隐私模式')}</span>
          </button>

          <span className="h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]/60 mx-1 shrink-0" />

          {/* 保留天数说明 */}
          <span
            className="flex shrink-0 items-center gap-1.5 text-xs text-[var(--studio-text-secondary)]"
            title={s.activityRetentionHint}
          >
            <Clock size={13} className="text-[var(--studio-text-muted)]" />
            {retentionHint}
          </span>
        </div>
      </div>

      {/* 极细中隔水平分割线 */}
      <div className="h-px w-full bg-[var(--md-sys-color-outline-variant)]/40" />

      {/* 2. 第二行：状态维度 + 搜索框 */}
      <div className="flex flex-wrap items-center gap-2.5 px-4 py-2">
        {/* 状态滑动分段器 */}
        <div className="flex items-center shrink-0">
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
                activeColor: stats.failed_count > 0 ? "var(--studio-text-error, #7F1D1D)" : undefined,
              },
            ]}
          />
        </div>

        <span className="h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]/60 shrink-0" />

        {/* 搜索框：自适应填满剩余空间 */}
        <div
          className="flex h-[32px] flex-1 min-w-[180px] items-center gap-2 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
        >
          <Search size={14} className="shrink-0 text-[var(--studio-text-secondary)]" />
          <input
            type="text"
            value={searchTerm}
            onChange={(e) => onSearchTermChange(e.target.value)}
            placeholder={(s as any).activitySearchPlaceholder || "搜索接口、模型或错误..."}
            className="flex-1 min-w-0 bg-transparent text-[13px] font-medium outline-none text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)]"
          />
          {searchTerm !== "" && (
            <button
              type="button"
              onClick={() => onSearchTermChange("")}
              className="rounded p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] transition-colors cursor-pointer"
            >
              <X size={13} />
            </button>
          )}
        </div>

        {/* 视图模式切换：按会话聚合 / 时间流水 */}
        <div className="flex items-center shrink-0">
          <StudioSegmented<ActivityListMode>
            size="sm"
            value={listMode}
            onChange={onListModeChange}
            options={[
              {
                value: 'cluster',
                label: (s as any).activityModeCluster || '按会话聚合',
              },
              {
                value: 'timeline',
                label: (s as any).activityModeTimeline || '时间流水',
              },
            ]}
          />
        </div>
      </div>
    </StudioGlassSurface>
  );
};

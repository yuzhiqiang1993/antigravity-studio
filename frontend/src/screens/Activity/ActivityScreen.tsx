import React, { useState, useEffect, useCallback, useMemo } from 'react';
import filterAnim from 'react-useanimations/lib/filter';
import playPause from 'react-useanimations/lib/playPause';
import trash2 from 'react-useanimations/lib/trash2';
import { StudioAnimatedIcon } from '../../components/StudioAnimatedIcon';
import {
  Search,
  Filter,
  Play,
  Pause,
  Trash2,
  Copy,
  ChevronLeft,
  ChevronRight,
  Activity,
  Zap,
  Check,
  Clock,
  Bolt,
  Database,
  ArrowUpRight,
  MessageSquare,
  Terminal,
  FileText,
  Pencil,
  Globe,
  Bot,
  Puzzle,
  Wand2,
  Minimize2,
  Braces,
  RefreshCw,
  Link2,
  AppWindow,
  Code2,
  Monitor,
  X,
  SearchX,
  Calendar,
  ChevronDown,
  Loader2,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { StudioApi } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';
import {
  resolveEndpointPhaseLabel,
  resolveEndpointVisualCategory,
  type ActivityEndpointVisualCategory,
} from './endpointClassifier';
import { classifyClientSource } from './clientClassifier';
import { MUTED_BADGE_CLASS } from '../../theme/mutedBadge';
import { displayActivityEmail } from './displayPrivacy';
import { PageHeader } from '../../components/PageHeader';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { StudioSegmented } from '../../components/StudioSegmented';
import { StudioDateRangePicker } from '../../components/StudioDateRangePicker';
import type { ActivityLogFilter, CustomDateRange } from '../../mygo';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { ActivityFilterDialog, EMPTY_FILTER, isFilterActive, type ActivityFilterState } from './ActivityFilterDialog';
import { ActivityDetailDialog } from './ActivityDetailDialog';
import { ModelLatencyStatsDialog } from '../Models/dialogs/ModelLatencyStatsDialog';
import type { ActivityLog, ActivityLogPage, ActivityPayload } from '../../types';
import gsap from 'gsap';
import { MOTION } from '../../components/motion/gsapMotion';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useModelStore } from '../../stores/useModelStore';
import {
  activityCost, activityDuration, activityModelSubtitle, activityResponseModel,
  activityTimeParts, activityTokenLabel, activityTokenTooltip, activityTotalTokens, activityFirstOutputMs,
  activityAccountTooltip
} from './activityRow';

interface ActivityScreenProps {
  onRefresh: () => void;
  onOpenNetworkSettings?: () => void;
}

/** 统计当前生效的筛选项数量（用于按钮徽标）。 */
function totalActiveFilterCount(f: ActivityFilterState): number {
  return (
    f.clients.length +
    f.endpoints.length +
    f.routes.length +
    f.statuses.length +
    f.compressionStates.length +
    (f.onlyAiChat ? 1 : 0)
  );
}

/**
 * 调度策略微标解析（统一对齐账号模块的 4 个全局策略）：
 * FAILOVER_RELAY 故障转移 / STICKY_SESSION 粘性会话 /
 * ROUND_ROBIN 负载均衡 / RESET_FIRST 重置优先。
 *
 * 后端未落 strategy 时（历史数据或 BYOK 链路）不渲染徽标，
 * 避免像旧版那样把所有行都错误标注为"重置优先"。
 */
function resolveStrategyBadge(
  routingStrategy?: string | null,
  isRelayed?: boolean | null,
  labels?: Record<string, string>
): { label: string; className: string } | null {
  const raw = (routingStrategy || '').trim().toUpperCase();
  const strategy = raw === 'SWRR' ? 'ROUND_ROBIN' : raw;
  const relay = labels?.relay ?? '故障转移';
  const sticky = labels?.sticky ?? '粘性会话';
  const roundRobin = labels?.roundRobin ?? '负载均衡';
  const resetFirst = labels?.resetFirst ?? '重置优先';
  // 策略属于调度元信息，不承担语义状态，统一用低饱和中性徽标。
  const className = MUTED_BADGE_CLASS;
  if (strategy) {
    switch (strategy) {
      case 'FAILOVER_RELAY':
        return { label: relay, className };
      case 'STICKY_SESSION':
        return { label: sticky, className };
      case 'ROUND_ROBIN':
        return { label: roundRobin, className };
      case 'RESET_FIRST':
        return { label: resetFirst, className };
      default:
        return null;
    }
  }
  if (isRelayed) {
    return { label: relay, className };
  }
  return null;
}



/** 端点视觉样式（分类语义轻着色与图标，提升扫视识别度，完美适配当前主题色）。 */
const ENDPOINT_VISUAL_STYLES: Record<
  ActivityEndpointVisualCategory,
  { icon: LucideIcon; className: string; bold?: boolean }
> = {
  compression_task: {
    icon: Minimize2,
    className: 'bg-teal-50 dark:bg-teal-950/40 text-teal-800 dark:text-teal-300 border-teal-200/80 dark:border-teal-800/60',
    bold: true,
  },
  title_generation: {
    icon: Wand2,
    className: 'bg-purple-50 dark:bg-purple-950/40 text-purple-800 dark:text-purple-300 border-purple-200/80 dark:border-purple-800/60',
    bold: true,
  },
  terminal_classifier: {
    icon: Braces,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] text-[var(--studio-text-primary)] border-[var(--md-sys-color-outline-variant)]',
    bold: true,
  },
  web_search: {
    icon: Globe,
    className: 'bg-indigo-50 dark:bg-indigo-950/40 text-indigo-800 dark:text-indigo-300 border-indigo-200/80 dark:border-indigo-800/60',
    bold: true,
  },
  command_exec: {
    icon: Terminal,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] text-[var(--studio-text-primary)] border-[var(--md-sys-color-outline-variant)]',
    bold: true,
  },
  code_edit: {
    icon: Pencil,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-tertiary-container)_30%,var(--md-sys-color-surface))] text-[var(--md-sys-color-on-tertiary-container,#7C2D12)] border-[color-mix(in_srgb,var(--md-sys-color-tertiary)_30%,transparent)]',
  },
  code_search: {
    icon: Search,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-tertiary-container)_30%,var(--md-sys-color-surface))] text-[var(--md-sys-color-on-tertiary-container,#7C2D12)] border-[color-mix(in_srgb,var(--md-sys-color-tertiary)_30%,transparent)]',
  },
  file_read: {
    icon: FileText,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-tertiary-container)_30%,var(--md-sys-color-surface))] text-[var(--md-sys-color-on-tertiary-container,#7C2D12)] border-[color-mix(in_srgb,var(--md-sys-color-tertiary)_30%,transparent)]',
  },
  subagent: {
    icon: Bot,
    className: 'bg-fuchsia-50 dark:bg-fuchsia-950/40 text-fuchsia-800 dark:text-fuchsia-300 border-fuchsia-200/80 dark:border-fuchsia-800/60',
    bold: true,
  },
  custom_tool: {
    icon: Puzzle,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-tertiary-container)_30%,var(--md-sys-color-surface))] text-[var(--md-sys-color-on-tertiary-container,#7C2D12)] border-[color-mix(in_srgb,var(--md-sys-color-tertiary)_30%,transparent)]',
  },
  ai_chat: {
    icon: MessageSquare,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,var(--md-sys-color-surface))] text-[var(--studio-text-accent)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)]',
    bold: true,
  },
  default: {
    icon: Globe,
    className: 'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] text-[var(--studio-text-primary)] border-[var(--md-sys-color-outline-variant)]',
  },
};

function EndpointBadge({
  label,
  category,
  retryCount,
  retryLabel,
}: {
  label: string;
  category: ActivityEndpointVisualCategory;
  retryCount?: number;
  retryLabel?: string;
}) {
  const style = ENDPOINT_VISUAL_STYLES[category] || ENDPOINT_VISUAL_STYLES.default;
  const Icon = style.icon;
  return (
    <div className="flex items-center gap-1.5 shrink-0">
      <span
        className={`inline-flex items-center gap-1 px-2.5 py-0.5 rounded-md border text-xs ${style.bold ? 'font-bold' : 'font-semibold'} ${style.className}`}
      >
        <Icon size={12.5} />
        {label}
      </span>
      {(retryCount ?? 0) > 0 && (
        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-xs font-bold bg-teal-50 text-teal-800 border-teal-300 dark:bg-teal-950/50 dark:text-teal-300 dark:border-teal-700">
          <RefreshCw size={12} />
          {retryLabel ?? `重试 ${retryCount}`}
        </span>
      )}
    </div>
  );
}

/** 客户端来源徽章图标（1:1 对齐 CMP `ClientSourceBadge` 的图标分配）。 */
function clientSourceIcon(kind: string): LucideIcon {
  switch (kind) {
    case 'vscode':
      return Braces;
    case 'jetbrains':
    case 'ide':
      return Code2;
    case 'zed':
      return Zap;
    case 'xcode':
      return Monitor;
    case 'app':
      return AppWindow;
    case 'cli':
      return Terminal;
    default:
      return Code2;
  }
}

/** 路由策略徽章图标（统一对齐 4 大调度策略）。 */
function strategyIcon(strategy?: string | null, isRelayed?: boolean | null): LucideIcon {
  const raw = (strategy || '').trim().toUpperCase();
  const normalized = raw === 'SWRR' ? 'ROUND_ROBIN' : raw;
  switch (normalized) {
    case 'RESET_FIRST':
      return Clock;
    case 'ROUND_ROBIN':
      return RefreshCw;
    case 'STICKY_SESSION':
      return Link2;
    case 'FAILOVER_RELAY':
      return Bolt;
    default:
      return isRelayed ? Bolt : Activity;
  }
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
    average_first_token_ms: number;
    first_token_samples: number;
    average_tps: number;
    tps_samples: number;
    average_e2e_tps: number;
    e2e_tps_samples: number;
    average_duration: number;
    duration_samples: number;
    cache_hit_rate: number;
    cache_samples: number;
  };
  setFilter: React.Dispatch<React.SetStateAction<ActivityFilterState>>;
  ttftSplit: { value: string; unit: string } | null;
  tpsValue: number | null;
  e2eTps: number | null;
  durationSplit: { value: string; unit: string } | null;
  cacheAvailable: boolean;
  onOpenLatencyStats: () => void;
  s: any;
}

/**
 * 调用日志顶栏控制台（磨砂玻璃卡片）。
 * 优化为双行紧凑布局：
 * 1. 上行：时间维度切片 + 视口运维（自动滚动 + 清空日志 + 保留周期）
 * 2. 下行：极细中隔线 + 状态切换分段器 + 关键词检索 + 多维筛选 + 性能延迟大盘(支持下钻) + 缓存命中率
 */
const ActivityMasterHeader: React.FC<ActivityMasterHeaderProps> = ({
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
  ttftSplit,
  tpsValue,
  e2eTps,
  durationSplit,
  cacheAvailable,
  onOpenLatencyStats,
  s,
}) => {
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
                ? "var(--md-sys-color-primary, #0284C7)"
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
                    ? "var(--md-sys-color-primary, #0284C7)"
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
                ? "var(--md-sys-color-primary, #0284C7)"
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
                    ? "var(--md-sys-color-primary, #0284C7)"
                    : "var(--studio-text-secondary, #334155)",
                }}
              >
                {autoScroll && <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-pulse shrink-0" />}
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

      {/* 2. 第二行：状态维度 + 搜索 + 性能/缓存指标流 */}
      <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2">
        {/* 左侧控制组：状态分段器 + 搜索框 */}
        <div className="flex flex-1 items-center gap-2.5 min-w-[280px]">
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
                  activeColor: stats.failed_count > 0 ? "#E11D48" : undefined,
                },
              ]}
            />
          </div>

          <span className="h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]/60 shrink-0" />

          {/* 搜索框 */}
          <div
            className="flex h-[32px] flex-1 max-w-[340px] items-center gap-2 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
          >
            <Search size={14} className="shrink-0 text-[var(--studio-text-secondary)]" />
            <input
              type="text"
              value={searchTerm}
              onChange={(e) => onSearchTermChange(e.target.value)}
              placeholder={(s as any).activitySearchPlaceholder || "搜索接口、模型、账号或错误..."}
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
        </div>

        {/* 右侧：性能延迟指标 (支持下钻微卡片) + 缓存命中率 */}
        <div className="flex items-center gap-2.5 shrink-0">
          {/* 性能指标组合微卡片 */}
          <div
            onClick={onOpenLatencyStats}
            title={(s as any).activityMetricLatencyDrillTitle || "点击查看模型延迟统计下钻"}
            className="group flex items-center gap-2.5 px-3 py-1.5 rounded-lg cursor-pointer bg-[var(--md-sys-color-surface-container-low)] border border-[var(--md-sys-color-outline-variant)] hover:border-[var(--md-sys-color-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,var(--md-sys-color-surface))] transition-all text-xs shadow-2xs"
          >
            {/* 首字耗时 */}
            <div className="flex items-center gap-1.5">
              <Zap size={13} className="text-amber-500 shrink-0" />
              <span className="text-[var(--studio-text-secondary)] font-medium text-xs">
                {(s as any).activityMetricFirstToken || "首字"}
              </span>
              <span className="font-mono font-bold text-xs text-[var(--studio-text-primary)]">
                {ttftSplit ? `${ttftSplit.value}${ttftSplit.unit}` : "--"}
              </span>
            </div>

            <span className="w-px h-3 bg-[var(--md-sys-color-outline-variant)] shrink-0" />

            {/* 输出速率 */}
            <div className="flex items-center gap-1.5">
              <span className="text-[var(--studio-text-secondary)] font-medium text-xs">
                {(s as any).activityMetricTps || "速率"}
              </span>
              <div className="flex items-baseline gap-0.5">
                <span className="font-mono font-bold text-xs text-[var(--studio-text-primary)]">
                  {tpsValue != null ? `${Math.round(tpsValue * 10) / 10}` : "--"}
                </span>
                {tpsValue != null && (
                  <span className="font-mono text-[11.5px] text-[var(--studio-text-muted)]">t/s</span>
                )}
              </div>
              {e2eTps != null && (
                <span className="text-[10px] font-mono font-bold px-1.5 py-0.5 rounded bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)]">
                  E2E
                </span>
              )}
            </div>

            <span className="w-px h-3 bg-[var(--md-sys-color-outline-variant)] shrink-0" />

            {/* 会话耗时 */}
            <div className="flex items-center gap-1.5">
              <span className="text-[var(--studio-text-secondary)] font-medium text-xs">
                {(s as any).activityMetricDuration || "耗时"}
              </span>
              <span className="font-mono font-bold text-xs text-[var(--studio-text-primary)]">
                {durationSplit ? `${durationSplit.value}${durationSplit.unit}` : "--"}
              </span>
            </div>

            {/* 下钻箭头 */}
            <ArrowUpRight
              size={13}
              className="text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-accent)] transition-all group-hover:translate-x-0.5 group-hover:-translate-y-0.5 shrink-0"
            />
          </div>

          {/* 细竖分割线 */}
          <div className="h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]/60 shrink-0" />

          {/* 缓存命中率 */}
          <div
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[var(--md-sys-color-surface-container-low)] border border-[var(--md-sys-color-outline-variant)] text-xs shrink-0"
            title={(s as any).activityMetricCacheHitTooltip || "缓存读取占总输入的比例（含缓存写入）"}
          >
            <Database size={13} className="text-emerald-500 shrink-0" />
            <span className="text-[var(--studio-text-secondary)] font-medium text-xs">
              {(s as any).activityMetricCacheHit || "缓存"}
            </span>
            <span className="font-mono font-bold text-xs text-emerald-600 dark:text-emerald-400">
              {cacheAvailable ? `${stats.cache_hit_rate.toFixed(1)}%` : "--"}
            </span>
            {cacheAvailable && (
              <span className="hidden xl:inline font-mono text-[11.5px] text-[var(--studio-text-muted)]">
                ({stats.cache_samples}次)
              </span>
            )}
          </div>
        </div>
      </div>
    </StudioGlassSurface>
  );
};



/** 搜索命中高亮：把命中片段包上 <mark>（1:1 对齐 CMP HighlightedText）。 */
function highlightMatch(text: string, keyword: string): React.ReactNode {
  const kw = keyword.trim();
  if (!kw || !text) return text;
  const idx = text.toLowerCase().indexOf(kw.toLowerCase());
  if (idx < 0) return text;
  return (
    <>
      {text.slice(0, idx)}
      <mark className="bg-amber-100 text-amber-800 rounded px-0.5">{text.slice(idx, idx + kw.length)}</mark>
      {text.slice(idx + kw.length)}
    </>
  );
}

// 仅用于无筛选首页；筛选结果始终由后端判定。
function upsertActivityLogs(page: ActivityLogPage, updates: Iterable<ActivityLog>, pageSize: number): ActivityLogPage {
  const items = [...(page.items || [])];
  let total = page.total;
  for (const incoming of updates) {
    const index = items.findIndex((item) => item.id === incoming.id);
    if (index >= 0) {
      // 查询也可能已读到终态，较早的 pending 增量不能将它覆盖回去。
      if (items[index].status_code !== 0 && incoming.status_code === 0) continue;
      items[index] = { ...items[index], ...incoming };
    } else {
      items.unshift(incoming);
      total++;
    }
  }
  return { ...page, items: items.slice(0, pageSize), total };
}

export const ActivityScreen: React.FC<ActivityScreenProps> = ({ onOpenNetworkSettings }) => {
  const { t, s, language } = useTranslation();
  const [pageData, setPageData] = useState<ActivityLogPage | null>(null);
  const [timeRange, setTimeRange] = useState('today');
  const [customRange, setCustomRange] = useState<CustomDateRange | null>(null);
  const [showDatePicker, setShowDatePicker] = useState(false);
  const [retentionDays, setRetentionDays] = useState<number | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const isPageVisible = usePageVisibility();
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [searchTerm, setSearchTerm] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [autoScroll, setAutoScroll] = useState(true);
  const [selectedLog, setSelectedLog] = useState<ActivityLog | null>(null);
  const [payloadState, setPayloadState] = useState<{
    logId: string;
    payload: ActivityPayload | null;
    loading: boolean;
  } | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  // 多维筛选（1:1 对齐 CMP ActivityLogFilter 六维度）
  const [filter, setFilter] = useState<ActivityFilterState>(EMPTY_FILTER);
  const [showFilterDialog, setShowFilterDialog] = useState(false);
  const [showLatencyStats, setShowLatencyStats] = useState(false);
  const [collectNonChatLogs, setCollectNonChatLogs] = useState(false);

  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const modelConfig = useModelStore((state) => state.config);

  const selectedLogId = selectedLog?.id;
  const developerMode = Boolean(modelConfig?.developer_mode);
  const selectedPayload = developerMode && selectedLogId && payloadState?.logId === selectedLogId
    ? payloadState.payload : null;
  const loadingPayload = Boolean(developerMode && selectedLogId &&
    (payloadState?.logId !== selectedLogId || payloadState.loading));

  useEffect(() => {
    setPayloadState(null);
    if (!selectedLogId || !developerMode) return;
    let cancelled = false;
    setPayloadState({ logId: selectedLogId, payload: null, loading: true });
    void (async () => {
      let payload: ActivityPayload | null = null;
      try {
        payload = await StudioApi.getLogPayload(selectedLogId);
      } catch (err) {
        console.warn('[ActivityScreen] failed to load payload:', err);
      }
      if (!cancelled) setPayloadState({ logId: selectedLogId, payload, loading: false });
    })();
    return () => { cancelled = true; };
  }, [selectedLogId, developerMode]);

  const query = useMemo<ActivityLogFilter>(() => ({
    page: currentPage,
    page_size: pageSize,
    search: debouncedSearch,
    time_range: timeRange,
    custom_range: timeRange === 'custom' ? customRange ?? undefined : undefined,
    clients: filter.clients.length ? filter.clients : undefined,
    endpoints: filter.endpoints.length ? filter.endpoints : undefined,
    routes: filter.routes.length ? filter.routes : undefined,
    statuses: filter.statuses.length ? filter.statuses : undefined,
    compression_states: filter.compressionStates.length ? filter.compressionStates : undefined,
    only_ai_chat: filter.onlyAiChat || undefined,
  }), [currentPage, pageSize, debouncedSearch, timeRange, customRange, filter]);
  const followsNow = timeRange !== 'custom' || !customRange?.end_date || customRange.follow_now;
  // 时间筛选也走后端匹配，不能把范围外的新事件直接插入当前列表。
  const canUpsert = timeRange === 'all' && currentPage === 1 && !debouncedSearch && !isFilterActive(filter);
  const requestSequence = React.useRef(0);
  const pendingQuery = React.useRef<{
    updates: Map<string, ActivityLog>;
    refresh: boolean;
  } | null>(null);
  const fetchLogs = useCallback(async () => {
    // 同一查询在途时只记一次后续刷新，不让连续事件饿死初始加载。
    if (pendingQuery.current) {
      pendingQuery.current.refresh = true;
      return;
    }
    const sequence = ++requestSequence.current;
    const pending = { updates: new Map<string, ActivityLog>(), refresh: false };
    pendingQuery.current = pending;
    setIsLoading(true);
    setLoadError(false);
    try {
      const res = await StudioApi.queryLogsFiltered(query);
      if (sequence === requestSequence.current) {
        if (res) {
          // 查询快照可能早于终态事件；重放在途增量，不能把终态退回 pending。
          setPageData(canUpsert ? upsertActivityLogs(res, pending.updates.values(), pageSize) : res);
        } else {
          setLoadError(true);
        }
      }
    } catch (err) {
      console.error('[ActivityScreen] failed to query logs:', err);
      if (sequence === requestSequence.current) setLoadError(true);
    } finally {
      if (sequence === requestSequence.current) {
        setIsLoading(false);
        pendingQuery.current = null;
        if (pending.refresh) void fetchLogsRef.current();
      }
    }
  }, [query, pageSize, canUpsert]);

  const fetchLogsRef = React.useRef(fetchLogs);
  const liveRefreshTimer = React.useRef<number | null>(null);
  useEffect(() => {
    fetchLogsRef.current = fetchLogs;
  }, [fetchLogs]);

  // 即使没有新日志，滚动范围也会过期或跨越午夜；仅在可见时刷新本地查询。
  useVisibilityAwarePolling(isPageVisible, () => fetchLogsRef.current(), 60_000, { enabled: followsNow });

  const changeTimeRange = (next: string, custom: CustomDateRange | null = null) => {
    if (next === timeRange && custom === customRange) return;
    requestSequence.current++;
    pendingQuery.current = null;
    // 保留上一批 pageData，不强行将 pageData 置为 null，
    // 避免整张列表瞬间卸载导致页面高度塌陷、白屏跳动与主线程 GC 卡顿，确保分段器滑块与列表内容满帧流畅过渡
    setIsLoading(true);
    setLoadError(false);
    setSelectedLog(null);
    setTimeRange(next);
    setCustomRange(custom);
    setCurrentPage(1);
  };

  // 搜索防抖 200ms（1:1 对齐 CMP ActivityScreen 的 debouncedQuery）
  useEffect(() => {
    const timer = setTimeout(() => setDebouncedSearch(searchTerm.trim()), 200);
    return () => clearTimeout(timer);
  }, [searchTerm]);

  // 搜索条件变化后回到第 1 页，避免停留在旧页码的空结果上
  useEffect(() => {
    setCurrentPage(1);
  }, [debouncedSearch]);

  useEffect(() => {
    void fetchLogs();
    return () => {
      requestSequence.current++;
      pendingQuery.current = null;
    };
  }, [fetchLogs]);

  const handleCopy = (text: string, e: React.MouseEvent) => {
    e.stopPropagation();
    void navigator.clipboard.writeText(text).then(() => {
      setCopiedId(text);
      notify.success(language === 'en-US' ? 'Copied' : '已复制');
      setTimeout(() => setCopiedId(null), 1500);
    }).catch(() => notify.error(language === 'en-US' ? 'Copy failed' : '复制失败'));
  };

  const handleClearLogs = () => {
    notify.confirm({
      title: t('activityClearConfirmTitle' as never) || '清空日志记录',
      message: t('activityClearAllConfirmMessage'),
      confirmLabel: t('commonClear' as never) || '确认清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          requestSequence.current++;
          pendingQuery.current = null;
          setPageData(null);
          setTimeRange('today');
          setCustomRange(null);
          if (liveRefreshTimer.current !== null) {
            window.clearTimeout(liveRefreshTimer.current);
            liveRefreshTimer.current = null;
          }
          notify.success(t('activityClearSuccess' as never) || '调用日志已清空');
          setSelectedLog(null);
          setPayloadState(null);
          setFilter(EMPTY_FILTER);
          setSearchTerm('');
          setDebouncedSearch('');
          setCurrentPage(1);
          void fetchLogsRef.current();
        } catch (err: any) {
          notify.error(err?.message || '清空日志失败');
        }
      },
    });
  };

  const logs = pageData?.items || [];
  const total = pageData?.total || 0;
  const totalPages = pageData?.total_pages || 1;
  const listTopRef = React.useRef<HTMLDivElement>(null);
  const listContainerRef = React.useRef<HTMLDivElement>(null);
  const isFirstMountRef = React.useRef(true);
  const reducedMotion = useReducedMotion();

  // 列表入场编排：1:1 严格对齐会话列表 useSessionListReveal 动效逻辑与参数
  // 纯垂直微位移 (y: 8 -> 0) + 透明度淡入，无水平偏差，统一全局卡片列表过渡体感
  React.useLayoutEffect(() => {
    const container = listContainerRef.current;
    if (!container) return;

    if (isFirstMountRef.current) {
      isFirstMountRef.current = false;
      return;
    }

    if (reducedMotion) return;

    const items = Array.from(container.children).filter(
      (child): child is HTMLElement => child instanceof HTMLElement && child.getAttribute('data-log-item') === 'true'
    );
    if (items.length === 0) return;

    // 一次性读取几何，只挑视口内的前 14 项条目（1:1 对齐 MAX_REVEAL_ITEMS / VIEWPORT_BUFFER_PX）
    const scrollerRect = container.parentElement?.getBoundingClientRect();
    const targets = items
      .filter((el) => {
        if (!scrollerRect) return true;
        const rect = el.getBoundingClientRect();
        return rect.bottom > scrollerRect.top - 48 && rect.top < scrollerRect.bottom + 48;
      })
      .slice(0, 14);

    if (targets.length === 0) return;

    gsap.killTweensOf(targets);
    const tween = gsap.fromTo(
      targets,
      { y: 8, opacity: 0 },
      {
        y: 0,
        opacity: 1,
        duration: MOTION.entrance.duration, // 0.26s
        ease: MOTION.entrance.ease,         // power2.out
        stagger: { amount: 0.1 },           // 0.1s 均匀交错
        overwrite: 'auto',
        clearProps: 'transform,opacity',
      }
    );

    return () => {
      tween.kill();
      gsap.set(targets, { clearProps: 'transform,opacity' });
    };
  }, [pageData, timeRange, reducedMotion]);

  // 翻页或改页大小后回到列表顶部，避免停在上一页的滚动位置。
  useEffect(() => {
    listTopRef.current?.scrollIntoView({ block: 'start' });
  }, [currentPage, pageSize, timeRange, customRange]);

  // 选中的日志会被终态覆写：抽屉跟随列表里的同 id 最新对象，避免一直显示在途快照。
  useEffect(() => {
    if (!selectedLog) return;
    const fresh = logs.find((item) => item.id === selectedLog.id);
    if (fresh && fresh !== selectedLog) setSelectedLog(fresh);
  }, [logs, selectedLog]);

  // 自动滚动开关持久化：初始值取后端配置，切换即写回
  // （1:1 对齐 CMP ActivityScreen 的 autoScroll 状态机）
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const cfg = (await StudioApi.getConfig()) as any;
        if (!cancelled && cfg && typeof cfg.activity_auto_scroll === 'boolean') {
          setAutoScroll(cfg.activity_auto_scroll);
        }
        if (!cancelled && cfg) {
          setCollectNonChatLogs(cfg.collect_non_chat_logs === true);
          setRetentionDays(cfg.activity_retention_days > 0 ? Math.min(cfg.activity_retention_days, 30) : 30);
        }
      } catch (err) {
        console.warn('[ActivityScreen] failed to load autoScroll config:', err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const handleToggleAutoScroll = useCallback((next: boolean) => {
    setAutoScroll(next);
    void StudioApi.setActivityAutoScroll(next);
  }, []);

  // 无筛选首页即时 upsert；搜索、筛选和历史页只触发后端重查，不复制匹配规则。
  useEffect(() => {
    const unsubscribe = StudioEvents.onActivityLogAppended((incoming) => {
      if (!incoming || !incoming.id) return;
      if (canUpsert) {
        pendingQuery.current?.updates.set(incoming.id, incoming);
        setPageData((prev) => prev ? upsertActivityLogs(prev, [incoming], pageSize) : prev);
      }
      // 固定窗口合并刷新，持续事件不能像尾沿防抖一样让时间筛选页一直等不到重查。
      if (liveRefreshTimer.current === null) {
        liveRefreshTimer.current = window.setTimeout(() => {
          liveRefreshTimer.current = null;
          void fetchLogsRef.current();
        }, 400);
      }
    });
    return () => {
      unsubscribe();
      if (liveRefreshTimer.current !== null) {
        window.clearTimeout(liveRefreshTimer.current);
        liveRefreshTimer.current = null;
      }
    };
  }, [canUpsert, pageSize]);

  // 1:1 对齐 CMP ActivityScreen autoScroll 状态机：第一页有新日志到达自动平滑滚顶
  useEffect(() => {
    if (autoScroll && followsNow && currentPage === 1 && logs.length > 0) {
      listTopRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [logs[0]?.id, autoScroll, followsNow, currentPage]);
  const stats = (pageData as any)?.statistics || {
    total_count: total,
    failed_count: 0,
    average_first_token_ms: 0,
    first_token_samples: 0,
    average_tps: 0,
    tps_samples: 0,
    average_e2e_tps: 0,
    e2e_tps_samples: 0,
    average_duration: 0,
    duration_samples: 0,
    cache_hit_rate: 0,
    cache_samples: 0,
  };

  // 时长拆分；无有效样本时返回 null，由卡片显示“--”，不能用 0 冒充真实测量值。
  const splitDuration = (ms?: number | null): { value: string; unit: string } | null => {
    if (ms == null || !Number.isFinite(ms) || ms <= 0) return null;
    if (ms < 1000) return { value: `${Math.round(ms)}`, unit: 'ms' };
    return { value: (ms / 1000).toFixed(1), unit: 's' };
  };


  // 账号展示（无账号时展示本地化兜底文案；隐私模式才脱敏）
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, (s as any).activityDefaultAccount || '默认账号');

  const ttftSplit = stats.first_token_samples > 0 ? splitDuration(stats.average_first_token_ms) : null;
  const durationSplit = stats.duration_samples > 0 ? splitDuration(stats.average_duration) : null;
  const generationTps = stats.tps_samples > 0 && stats.average_tps > 0 ? stats.average_tps : null;
  const e2eTps =
    generationTps == null && stats.e2e_tps_samples > 0 && stats.average_e2e_tps > 0
      ? stats.average_e2e_tps
      : null;
  const tpsValue = generationTps ?? e2eTps;
  const cacheAvailable = stats.cache_samples > 0;

  const statusLabels: Record<string, string> = {
    success: (s as any).activityFilterSuccess || '成功',
    failed: (s as any).activityFilterFailedStatus || '失败',
    pending: (s as any).activityPending || '请求中',
    retried: (s as any).activityFilterRetried || '有重试',
  };
  const routeLabel = (key: string) =>
    key === '__official_passthrough__'
      ? (s as any).activityPassthrough || '官方直连'
      : key === '__unknown_provider__'
        ? (s as any).activityUnknownProvider || '未知服务商'
        : key;
  const renderFilterChip = (label: string, onClear: () => void) => (
    <button
      key={label}
      onClick={onClear}
      className="inline-flex items-center gap-1 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--md-sys-color-on-surface-variant)] cursor-pointer transition-all duration-150 active:scale-[0.98] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)]"
    >
      {label}
      <X size={10} />
    </button>
  );
  const hasActiveQuery = isFilterActive(filter) || searchTerm.trim().length > 0;

  return (
    <div className="flex h-full w-full flex-col gap-3.5 overflow-hidden p-6 select-none">
      {/* 1. 顶部大标题与 Badge 计数 (统一使用 PageHeader，与 Sessions / Usage 完全对齐) */}
      <PageHeader
        title={(s as any).activityPageTitle || "调用日志"}
        badge={
          <span className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] px-2.5 py-0.5 text-sm font-semibold tabular-nums text-[var(--studio-text-accent)] font-mono">
            {pageData ? stats.total_count : isLoading || loadError ? '—' : 0}
          </span>
        }
        className="pb-0"
      />

      {/* 2. 顶栏控制台（磨砂玻璃卡片，1:1 对齐会话管理 SessionMasterHeader） */}
      <ActivityMasterHeader
        timeRange={timeRange}
        customRange={customRange}
        onTimeRangeChange={(next) => next === 'custom' ? setShowDatePicker(true) : changeTimeRange(next)}
        retentionHint={retentionDays == null ? s.activityRetainedLogsOnly : t('activityRetentionDays', { days: retentionDays })}
        searchTerm={searchTerm}
        onSearchTermChange={setSearchTerm}
        filter={filter}
        onOpenFilterDialog={() => setShowFilterDialog(true)}
        autoScroll={autoScroll}
        onToggleAutoScroll={() => handleToggleAutoScroll(!autoScroll)}
        onClearLogs={handleClearLogs}
        stats={stats}
        setFilter={(next) => {
          setFilter(next);
          setCurrentPage(1);
        }}
        ttftSplit={ttftSplit}
        tpsValue={tpsValue}
        e2eTps={e2eTps}
        durationSplit={durationSplit}
        cacheAvailable={cacheAvailable}
        onOpenLatencyStats={() => setShowLatencyStats(true)}
        s={s}
      />

      {/* 3. 活跃筛选标签栏（若有筛选条件时展示） */}
      {hasActiveQuery && (
        <div className="flex items-center justify-between gap-3 shrink-0">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            {searchTerm.trim() &&
              renderFilterChip(`搜索: ${searchTerm.trim()}`, () => setSearchTerm(""))}
            {filter.onlyAiChat &&
              renderFilterChip("仅 AI 对话", () => setFilter((prev) => ({ ...prev, onlyAiChat: false })))}
            {filter.clients.length > 0 &&
              renderFilterChip(
                filter.clients.length === 1
                  ? classifyClientSource(filter.clients[0]).label
                  : `客户端 (${filter.clients.length})`,
                () => setFilter((prev) => ({ ...prev, clients: [] }))
              )}
            {filter.statuses.length > 0 &&
              renderFilterChip(
                filter.statuses.length === 1
                  ? statusLabels[filter.statuses[0]] || filter.statuses[0]
                  : `状态 (${filter.statuses.length})`,
                () => setFilter((prev) => ({ ...prev, statuses: [] }))
              )}
            {filter.routes.length > 0 &&
              renderFilterChip(
                filter.routes.length === 1 ? routeLabel(filter.routes[0]) : `路由 (${filter.routes.length})`,
                () => setFilter((prev) => ({ ...prev, routes: [] }))
              )}
            {filter.endpoints.length > 0 &&
              renderFilterChip(
                filter.endpoints.length === 1
                  ? filter.endpoints[0]
                  : `接口 (${filter.endpoints.length})`,
                () => setFilter((prev) => ({ ...prev, endpoints: [] }))
              )}
          </div>
          <div className="flex shrink-0 items-center gap-3 text-xs text-[var(--md-sys-color-on-surface-variant)]">
            <span>匹配 {total} 条</span>
            <button
              onClick={() => {
                setFilter(EMPTY_FILTER);
                setSearchTerm("");
                changeTimeRange('today');
                setCurrentPage(1);
              }}
              className="font-semibold text-[var(--studio-text-accent)] cursor-pointer"
            >
              重置全部
            </button>
          </div>
        </div>
      )}

      {loadError && (
        <div role="alert" className="flex shrink-0 items-center justify-between gap-3 rounded-lg border border-[var(--md-sys-color-error)]/30 bg-[var(--md-sys-color-error-container)]/40 px-4 py-2 text-xs text-[var(--md-sys-color-on-error-container)]">
          <span>{s.activityLoadFailed}</span>
          <button type="button" onClick={() => void fetchLogs()} className="shrink-0 cursor-pointer font-semibold underline">
            {s.activityRetryQuery}
          </button>
        </div>
      )}

      <div className="relative flex-1 min-h-0 overflow-y-auto pr-1" aria-busy={isLoading}>
        {/* 有数据时的刷新指示：细进度条，不挤占布局（1:1 对齐会话列表 SessionMasterList） */}
        {isLoading && pageData && (
          <div className="pointer-events-none sticky top-0 inset-x-0 z-10 h-[2px] overflow-hidden">
            <div className="studio-progress-indeterminate h-full w-1/3 rounded-full bg-[var(--md-sys-color-primary)]" />
          </div>
        )}
        {/* 日志条目列表 */}
        <div ref={listTopRef} />
        <div
          ref={listContainerRef}
          className={`flex flex-col space-y-3 pb-4 transition-opacity duration-200 ${
            isLoading && pageData ? 'opacity-70 pointer-events-none' : 'opacity-100'
          }`}
        >
          {logs.length === 0 && !loadError && (
            <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] py-16 text-[var(--md-sys-color-on-surface-variant)]">
              {isLoading ? <Loader2 size={32} className="animate-spin motion-reduce:animate-none opacity-60" />
                : hasActiveQuery ? <SearchX size={36} className="stroke-[1.5] opacity-60" />
                  : <Clock size={36} className="stroke-[1.5] opacity-60" />}
              <div className="text-sm font-medium" role="status">
                {isLoading ? s.activityLoadingLogs
                  : hasActiveQuery ? s.activityNoMatchingLogs
                    : timeRange !== 'all' ? s.activityTimeRangeEmpty : s.activityEmpty}
              </div>
              {!isLoading && (
                <div className="text-xs opacity-70">
                  {hasActiveQuery || timeRange !== 'all' ? s.activityTimeRangeEmptyDesc : s.activityEmptyDesc}
                </div>
              )}
            </div>
          )}
          {logs.map((log) => {

            const { time: mainTime, millis: millisPart } = activityTimeParts(log.timestamp, timeRange !== 'today');

            // 端点语义按真实路径与工具名解析
            const phaseLabel = log.status_code === 0 && !log.path?.trim()
              ? (language === 'en-US' ? 'Request in progress' : '请求处理中')
              : resolveEndpointPhaseLabel(log, language === 'en-US');
            const visualCategory = resolveEndpointVisualCategory(log);
            const modelDisplay = activityModelSubtitle(log, modelConfig, language === 'en-US');
            const upstream = activityResponseModel(log);
            const tokenTotal = activityTotalTokens(log);
            const cost = activityCost(log, language === 'en-US');

            // 状态语义 1:1 对齐 CMP ActivityLogRow，适配主题系统
            const code = log.status_code || 0;
            const isCancelled = log.error_source === 'REQUEST_CANCELLED';
            const isZero = code === 0 && !isCancelled;
            const statusClass = isCancelled
              ? 'bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)] border-[var(--md-sys-color-outline-variant)]'
              : isZero
                ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_35%,var(--md-sys-color-surface))] text-[var(--studio-text-accent)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,transparent)]'
                : code < 300
                  ? 'bg-emerald-50 dark:bg-emerald-950/40 text-emerald-800 dark:text-emerald-300 border-emerald-300 dark:border-emerald-800/80'
                  : code < 500
                    ? 'bg-amber-50 dark:bg-amber-950/40 text-amber-900 dark:text-amber-300 border-amber-300 dark:border-amber-800/80'
                    : 'bg-[color-mix(in_srgb,var(--md-sys-color-error-container)_45%,var(--md-sys-color-surface))] text-[var(--md-sys-color-error)] border-[color-mix(in_srgb,var(--md-sys-color-error)_45%,transparent)]';
            const en = language === 'en-US';
            const statusText = isZero ? (en ? 'Pending' : '请求中') : isCancelled ? (en ? 'Cancelled' : '请求已取消') : String(code);

            const strategyBadge = resolveStrategyBadge(log.routing_strategy, log.is_relayed, {
              relay: s.accountsPoolStrategyRelay || (s as any).activityStrategyRelay,
              sticky: s.accountsPoolStrategySticky || (s as any).activityStrategySticky,
              roundRobin: s.accountsPoolStrategyRoundRobin || (s as any).activityStrategyRoundRobin,
              resetFirst: s.accountsPoolStrategyResetFirst || (s as any).activityStrategyResetFirst,
            });
            const accountTooltip = activityAccountTooltip(
              log,
              strategyBadge?.label,
              en,
              displayEmail,
              isPrivacyMode,
            );
            const StrategyIcon = strategyIcon(log.routing_strategy, log.is_relayed);
            const clientInfo = classifyClientSource(log.client_source);
            const ClientIcon = clientSourceIcon(clientInfo.kind);
            const firstTokenMs = activityFirstOutputMs(log);
            // 优化首字与总耗时阈值：避免大模型正常思考与长输入生成（如 5s~8s）被误标为错误红
            const firstTone = firstTokenMs === null || firstTokenMs === 0
              ? 'text-[var(--studio-text-muted)]'
              : firstTokenMs <= 3000
                ? 'text-emerald-600 dark:text-emerald-400'
                : firstTokenMs <= 8000
                  ? 'text-[var(--studio-text-primary)]'
                  : firstTokenMs <= 15000
                    ? 'text-amber-600 dark:text-amber-400'
                    : 'text-rose-600 dark:text-rose-400';

            const durationTone = log.duration_ms <= 0
              ? 'text-[var(--studio-text-muted)]'
              : log.duration_ms <= 6000
                ? 'text-[var(--studio-text-primary)]'
                : log.duration_ms <= 18000
                  ? 'text-amber-600 dark:text-amber-400'
                  : 'text-rose-600 dark:text-rose-400';

            const latencyIconTone =
              (firstTokenMs !== null && firstTokenMs > 15000) || log.duration_ms > 18000
                ? 'text-rose-500'
                : (firstTokenMs !== null && firstTokenMs > 8000) || log.duration_ms > 6000
                  ? 'text-amber-500'
                  : 'text-emerald-500';

            const isSelected = selectedLog?.id === log.id;

            return (
              <div
                key={log.id}
                data-log-item="true"
                onClick={() => setSelectedLog(log)}
                className={`group relative min-h-[72px] overflow-hidden rounded-xl border cursor-pointer transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md ${isSelected
                    ? 'border-[var(--md-sys-color-primary)] ring-1 ring-[var(--md-sys-color-primary)]/20 shadow-xs'
                    : code >= 500
                      ? 'border-rose-300/80 dark:border-rose-900/60 shadow-2xs hover:border-rose-400'
                      : code >= 400
                        ? 'border-amber-300/80 dark:border-amber-900/60 shadow-2xs hover:border-amber-400'
                        : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)] shadow-2xs'
                  }`}
                style={{
                  contentVisibility: 'auto',
                  containIntrinsicSize: '96px',
                  backgroundColor: isSelected
                    ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 25%, var(--md-sys-color-surface))'
                    : code >= 500
                      ? 'color-mix(in srgb, var(--md-sys-color-error-container) 8%, var(--md-sys-color-surface))'
                      : 'var(--md-sys-color-surface)',
                }}
              >
                <div className="flex flex-col gap-2 px-4.5 py-3">
                  {/* 首行：端点徽章 + 模型 + 上游 + 时间 + 状态码 */}
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2">
                      <EndpointBadge
                        label={phaseLabel}
                        category={visualCategory}
                        retryCount={log.retry_count}
                        retryLabel={`${en ? 'Retry' : '重试'} ${log.retry_count}`}
                      />

                      {searchTerm.trim() &&
                        log.path.toLowerCase().includes(searchTerm.trim().toLowerCase()) && (
                          <span className="truncate text-xs font-mono text-[var(--studio-text-tertiary)]">
                            {highlightMatch(log.path, searchTerm)}
                          </span>
                        )}
                      {modelDisplay && (
                        <span className="truncate text-[14px] font-bold text-[var(--studio-text-primary)]">
                          {highlightMatch(modelDisplay, searchTerm)}
                        </span>
                      )}
                      {upstream && (
                        <button
                          onClick={(e) => handleCopy(upstream, e)}
                          className="inline-flex shrink-0 items-center gap-1 rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] px-2 py-0.5 text-xs font-mono font-medium text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-primary)] transition-colors cursor-pointer"
                          title={`${(s as any).topologyTickerUpstreamModelTooltip || '上游实际模型'}: ${upstream}`}
                        >
                          {en ? 'Upstream' : '上游'} {upstream}
                        </button>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center gap-3">
                      <div className="inline-flex items-baseline font-mono text-xs">
                        <span className="text-[12.5px] font-semibold text-[var(--studio-text-secondary)]">
                          {mainTime}
                        </span>
                        {millisPart && (
                          <span className="text-[11.5px] text-[var(--studio-text-muted)]">
                            {millisPart}
                          </span>
                        )}
                      </div>
                      <span className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-md text-xs font-bold font-mono border shadow-2xs ${statusClass}`}>
                        <span
                          className={`size-1.5 rounded-full shrink-0 ${
                            isCancelled
                              ? 'bg-slate-400 dark:bg-slate-500'
                              : isZero
                                ? 'bg-current animate-pulse'
                                : code < 300
                                  ? 'bg-emerald-500 dark:bg-emerald-400'
                                  : code < 500
                                    ? 'bg-amber-500 dark:bg-amber-400'
                                    : 'bg-rose-500 dark:bg-rose-400'
                          }`}
                        />
                        {statusText}
                      </span>
                    </div>
                  </div>

                  {/* 次行：宿主 + 策略 + 会话 + 账号 + 请求 ID + 右侧性能链条 */}
                  <div className="flex items-center justify-between gap-3 text-xs text-[var(--studio-text-secondary)]">
                    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1.5">
                      {log.is_subagent && (
                        <span
                          className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-fuchsia-200 dark:border-fuchsia-800/60 bg-fuchsia-50 dark:bg-fuchsia-950/40 px-2.5 py-0.5 text-xs font-semibold text-fuchsia-800 dark:text-fuchsia-300"
                          title={(s as any).activityBadgeSubagentTitle || '该请求来自子代理（Subagent）会话'}
                        >
                          <Bot size={12} />
                          {(s as any).activityBadgeSubagent || '子代理'}
                        </span>
                      )}
                      <span
                        className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] px-2.5 py-0.5 text-xs font-medium text-[var(--studio-text-secondary)]"
                        title={clientInfo.kind}
                      >
                        <ClientIcon size={12} />
                        {clientInfo.label}
                      </span>
                      {log.routed_account_email?.trim() && (
                        <StudioTooltip
                          position="above"
                          maxWidth={480}
                          text={accountTooltip}
                        >
                          <span
                            className="inline-flex max-w-[260px] items-center gap-1.5 rounded-full border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_40%,transparent)] px-2.5 py-0.5 text-xs text-[var(--studio-text-secondary)]"
                          >
                            <StrategyIcon size={12} className="shrink-0" />
                            <span className={`truncate ${(log.is_relayed || (log.host_account_email && log.routed_account_email !== log.host_account_email)) ? 'font-bold' : 'font-medium'}`}>
                              {strategyBadge && `${strategyBadge.label} · `}{displayEmail(log.routed_account_email)}
                            </span>
                          </span>
                        </StudioTooltip>
                      )}
                      {log.session_id && (
                        <button
                          onClick={(e) => handleCopy(log.session_id!, e)}
                          className="inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 font-mono text-xs text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer"
                          title={en ? 'Copy full session ID' : '点击复制完整会话 ID'}
                        >
                          <span>ID: {log.session_id.slice(0, 8)}</span>
                          {copiedId === log.session_id ? <Check size={12} className="text-emerald-600" /> : <Copy size={12} />}
                        </button>
                      )}
                    </div>

                    {/* 指标微胶囊组（方案 A：指标解构与微容器聚合） */}
                    {(firstTokenMs !== null || !isZero || tokenTotal !== null || cost) && (
                      <div className="flex shrink-0 items-center gap-1.5 font-mono text-xs">
                        {/* 耗时链路胶囊 */}
                        {(firstTokenMs !== null || !isZero) && (
                          <div
                            className="inline-flex items-center gap-1.5 rounded-md border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] px-2 py-0.5 shadow-2xs"
                            title={
                              firstTokenMs !== null
                                ? (en ? `TTFT: ${activityDuration(firstTokenMs)}, Total: ${activityDuration(log.duration_ms)}` : `首字耗时: ${activityDuration(firstTokenMs)} · 总耗时: ${activityDuration(log.duration_ms)}`)
                                : (en ? `Duration: ${activityDuration(log.duration_ms)}` : `总耗时: ${activityDuration(log.duration_ms)}`)
                            }
                          >
                            <Zap size={11} className={`shrink-0 ${latencyIconTone}`} />
                            {firstTokenMs !== null && (
                              <span className="inline-flex items-center gap-1">
                                <span className="text-[var(--studio-text-secondary)] font-medium">
                                  {en ? 'TTFT' : '首字'}
                                </span>
                                <span className={`font-bold ${firstTone}`}>
                                  {activityDuration(firstTokenMs).replace(' s', 's').replace(' ms', 'ms')}
                                </span>
                              </span>
                            )}
                            {firstTokenMs !== null && !isZero && (
                              <span className="text-[var(--studio-text-muted)] opacity-40 select-none">·</span>
                            )}
                            {!isZero && (
                              <span className="inline-flex items-center gap-1">
                                <span className="text-[var(--studio-text-secondary)] font-medium">
                                  {en ? 'Total' : '总耗'}
                                </span>
                                <span className={`font-bold ${durationTone}`}>
                                  {activityDuration(log.duration_ms).replace(' s', 's').replace(' ms', 'ms')}
                                </span>
                              </span>
                            )}
                          </div>
                        )}

                        {/* 资源账单胶囊 */}
                        {(tokenTotal !== null || cost) && (
                          <div className="inline-flex items-center gap-1.5 rounded-md border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] px-2 py-0.5 shadow-2xs">
                            {tokenTotal !== null && (
                              <span
                                className="text-[var(--studio-text-primary)] font-semibold cursor-help"
                                title={activityTokenTooltip(log, tokenTotal, language === 'en-US')}
                              >
                                {activityTokenLabel(tokenTotal)} tokens
                              </span>
                            )}
                            {tokenTotal !== null && cost && (
                              <span className="text-[var(--studio-text-muted)] opacity-40 select-none">·</span>
                            )}
                            {cost && (
                              <span
                                className="font-bold text-[var(--studio-text-accent)] cursor-help"
                                title={cost.tooltip}
                              >
                                {cost.label}
                              </span>
                            )}
                          </div>
                        )}
                      </div>
                    )}
                  </div>

                  {/* 错误原因：带微容器高亮展示 */}
                  {log.error_message?.trim() && (
                    <div className="line-clamp-3 break-all font-mono text-xs leading-relaxed text-[var(--md-sys-color-error)] rounded-lg bg-[color-mix(in_srgb,var(--md-sys-color-error-container)_35%,var(--md-sys-color-surface))] border border-[color-mix(in_srgb,var(--md-sys-color-error)_30%,transparent)] px-3 py-1.5">
                      {highlightMatch(log.error_message, searchTerm)}
                    </div>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      {/* 底部完整分页器栏 */}
      <div className="flex items-center justify-between pt-2.5 pb-6 border-t border-[var(--md-sys-color-outline-variant)]/70 text-xs text-[var(--studio-text-secondary)] font-medium">
        <div>
          共 <strong className="text-[var(--studio-text-primary)] font-mono font-bold">{total}</strong> 条
          {currentPage > 1 && (
            <button
              onClick={() => setCurrentPage(1)}
              className="ml-2.5 inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-semibold text-[var(--studio-text-accent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)] cursor-pointer transition-colors"
            >
              <Zap size={12} />
              {followsNow ? (s as any).activityBackToLive || '回到实时' : s.activityBackToFirstPage}
            </button>
          )}
        </div>

        <div className="flex items-center space-x-4">
          <div className="flex items-center space-x-1.5">
            {[20, 50, 100].map((sz) => (
              <button
                key={sz}
                onClick={() => {
                  setPageSize(sz);
                  setCurrentPage(1);
                }}
                className={`px-2.5 py-0.5 rounded-md text-xs font-mono transition-colors cursor-pointer ${pageSize === sz
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_70%,transparent)] text-[var(--studio-text-accent)] font-bold border border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)]'
                    : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]'
                  }`}
              >
                {sz}
              </button>
            ))}
            <span className="text-[var(--studio-text-muted)] text-xs">条/页</span>
          </div>

          <div className="flex items-center space-x-2">
            <button
              disabled={currentPage <= 1}
              onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
              className="p-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer transition-colors"
            >
              <ChevronLeft size={14} />
            </button>
            <span className="font-mono text-[var(--studio-text-primary)] font-semibold text-xs">
              {currentPage} / {totalPages}
            </span>
            <button
              disabled={currentPage >= totalPages}
              onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
              className="p-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer transition-colors"
            >
              <ChevronRight size={14} />
            </button>
          </div>
        </div>
      </div>

      <StudioDateRangePicker
        open={showDatePicker}
        initial={customRange}
        onSelectPreset={(next) => {
          changeTimeRange(next);
          setShowDatePicker(false);
        }}
        onConfirm={(range) => {
          changeTimeRange('custom', range);
          setShowDatePicker(false);
        }}
        onDismiss={() => setShowDatePicker(false)}
      />

      {/* 日志筛选弹窗 */}
      <ActivityFilterDialog
        open={showFilterDialog}
        filter={filter}
        query={query}
        totalCount={pageData?.statistics?.total_count ?? pageData?.total ?? 0}
        matchingCount={pageData?.total ?? 0}
        showEndpointsFilter={collectNonChatLogs}
        onChange={(next) => {
          setFilter(next);
          setCurrentPage(1);
          setShowFilterDialog(false);
        }}
        onResetAll={() => {
          setFilter(EMPTY_FILTER);
          setCurrentPage(1);
          setShowFilterDialog(false);
        }}
        onDismiss={() => setShowFilterDialog(false)}
      />

      {/* 下钻继承同一时间与筛选上下文，聚合不受当前页切片限制。 */}
      {showLatencyStats && (
        <ModelLatencyStatsDialog
          query={query}
          onDismiss={() => setShowLatencyStats(false)}
        />
      )}

      <ActivityDetailDialog
        log={selectedLog}
        payload={selectedPayload}
        loadingPayload={loadingPayload}
        isPrivacyMode={isPrivacyMode}
        onOpenNetworkSettings={onOpenNetworkSettings}
        onClose={() => {
          setSelectedLog(null);
          setPayloadState(null);
        }}
      />
    </div>
  );
};

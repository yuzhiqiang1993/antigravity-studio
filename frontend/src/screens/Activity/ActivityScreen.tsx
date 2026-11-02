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



/** 端点视觉样式（1:1 对齐 CMP `ActivityEndpointBadge` 的分类着色与图标）。 */
const ENDPOINT_VISUAL_STYLES: Record<
  ActivityEndpointVisualCategory,
  { icon: LucideIcon; className: string; bold?: boolean }
> = {
  compression_task: { icon: Minimize2, className: MUTED_BADGE_CLASS, bold: true },
  title_generation: { icon: Wand2, className: MUTED_BADGE_CLASS, bold: true },
  terminal_classifier: { icon: Braces, className: MUTED_BADGE_CLASS, bold: true },
  web_search: { icon: Globe, className: MUTED_BADGE_CLASS, bold: true },
  command_exec: { icon: Terminal, className: MUTED_BADGE_CLASS },
  code_edit: { icon: Pencil, className: MUTED_BADGE_CLASS },
  code_search: { icon: Search, className: MUTED_BADGE_CLASS },
  file_read: { icon: FileText, className: MUTED_BADGE_CLASS },
  subagent: { icon: Bot, className: MUTED_BADGE_CLASS },
  custom_tool: { icon: Puzzle, className: MUTED_BADGE_CLASS },
  ai_chat: { icon: MessageSquare, className: MUTED_BADGE_CLASS, bold: true },
  default: { icon: Globe, className: MUTED_BADGE_CLASS },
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
  const style = ENDPOINT_VISUAL_STYLES[category];
  const Icon = style.icon;
  return (
    <div className="flex items-center gap-1.5 shrink-0">
      <span
        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-[11px] ${style.bold ? 'font-bold' : 'font-semibold'} ${style.className}`}
      >
        <Icon size={12} />
        {label}
      </span>
      {(retryCount ?? 0) > 0 && (
        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-[11px] font-bold bg-teal-50 text-teal-700 border-teal-200">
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
            options={[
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
            ]}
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
                className="flex h-[32px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer"
                style={{
                  borderColor: "var(--md-sys-color-outline-variant, #CBD5E1)",
                  backgroundColor: "var(--md-sys-color-surface, #FFFFFF)",
                  color: "var(--studio-text-secondary, #334155)",
                }}
              >
                {animatedIcon}
                <span>{(s as any).activityClearLogsButton || "清空全部日志"}</span>
              </button>
            )}
          />

          <span className="h-3.5 w-px bg-[var(--md-sys-color-outline-variant)]/60 mx-1 shrink-0" />

          {/* 保留天数说明 */}
          <span
            className="flex shrink-0 items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)]"
            title={s.activityRetentionHint}
          >
            <Clock size={12} />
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
            className="flex h-[32px] flex-1 max-w-[340px] items-center gap-2 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
            style={{
              borderColor: "var(--md-sys-color-outline-variant, #CBD5E1)",
              backgroundColor: "var(--md-sys-color-surface, #FFFFFF)",
            }}
          >
            <Search size={13} className="shrink-0 text-[var(--studio-text-muted,#64748B)]" />
            <input
              type="text"
              value={searchTerm}
              onChange={(e) => onSearchTermChange(e.target.value)}
              placeholder={(s as any).activitySearchPlaceholder || "搜索接口、模型、账号或错误..."}
              className="flex-1 min-w-0 bg-transparent text-xs outline-none text-[var(--studio-text-primary,#0F172A)] placeholder:text-[var(--studio-text-muted,#94A3B8)]"
            />
            {searchTerm !== "" && (
              <button
                type="button"
                onClick={() => onSearchTermChange("")}
                className="rounded p-0.5 opacity-60 transition-opacity hover:opacity-100 cursor-pointer"
              >
                <X size={12} />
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
            className="group flex items-center gap-2.5 px-3 py-1.5 rounded-lg cursor-pointer bg-[var(--md-sys-color-surface-container-low,#F8FAFC)]/70 dark:bg-white/5 border border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 hover:border-[var(--md-sys-color-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,var(--md-sys-color-surface))] transition-all text-xs shadow-2xs"
          >
            {/* 首字耗时 */}
            <div className="flex items-center gap-1">
              <Zap size={12} className="text-amber-500 shrink-0" />
              <span className="text-[var(--studio-text-secondary,#475569)] text-[11px]">
                {(s as any).activityMetricFirstToken || "首字"}
              </span>
              <span className="font-mono font-semibold text-[var(--studio-text-primary,#0F172A)]">
                {ttftSplit ? `${ttftSplit.value}${ttftSplit.unit}` : "--"}
              </span>
            </div>

            <span className="w-px h-2.5 bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 shrink-0" />

            {/* 输出速率 */}
            <div className="flex items-center gap-1">
              <span className="text-[var(--studio-text-secondary,#475569)] text-[11px]">
                {(s as any).activityMetricTps || "速率"}
              </span>
              <div className="flex items-baseline gap-0.5">
                <span className="font-mono font-semibold text-[var(--studio-text-primary,#0F172A)]">
                  {tpsValue != null ? `${Math.round(tpsValue * 10) / 10}` : "--"}
                </span>
                {tpsValue != null && (
                  <span className="font-mono text-[10px] text-[var(--studio-text-muted,#94A3B8)]">t/s</span>
                )}
              </div>
              {e2eTps != null && (
                <span className="text-[9px] font-mono font-bold px-1 py-0.2 rounded bg-slate-200 dark:bg-slate-700 text-slate-700 dark:text-slate-300">
                  E2E
                </span>
              )}
            </div>

            <span className="w-px h-2.5 bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 shrink-0" />

            {/* 会话耗时 */}
            <div className="flex items-center gap-1">
              <span className="text-[var(--studio-text-secondary,#475569)] text-[11px]">
                {(s as any).activityMetricDuration || "耗时"}
              </span>
              <span className="font-mono font-semibold text-[var(--studio-text-primary,#0F172A)]">
                {durationSplit ? `${durationSplit.value}${durationSplit.unit}` : "--"}
              </span>
            </div>

            {/* 下钻箭头 */}
            <ArrowUpRight
              size={12}
              className="text-[var(--studio-text-muted,#94A3B8)] group-hover:text-[var(--studio-text-accent)] transition-all group-hover:translate-x-0.5 group-hover:-translate-y-0.5 shrink-0"
            />
          </div>

          {/* 细竖分割线 */}
          <div className="h-3.5 w-px bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 shrink-0" />

          {/* 缓存命中率 */}
          <div
            className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-[var(--md-sys-color-surface-container-low,#F8FAFC)]/40 dark:bg-white/5 border border-[var(--md-sys-color-outline-variant,#CBD5E1)]/40 text-xs shrink-0"
            title={(s as any).activityMetricCacheHitTooltip || "缓存读取占总输入的比例（含缓存写入）"}
          >
            <Database size={12} className="text-emerald-500 shrink-0" />
            <span className="text-[var(--studio-text-secondary,#475569)] text-[11px]">
              {(s as any).activityMetricCacheHit || "缓存"}
            </span>
            <span className="font-mono font-bold text-emerald-600 dark:text-emerald-400">
              {cacheAvailable ? `${stats.cache_hit_rate.toFixed(1)}%` : "--"}
            </span>
            {cacheAvailable && (
              <span className="hidden xl:inline font-mono text-[10.5px] text-[var(--studio-text-muted,#94A3B8)]">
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
    setPageData(null);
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

      <div className="flex-1 min-h-0 overflow-y-auto pr-1" aria-busy={isLoading}>
        {/* 日志条目列表 */}
        <div ref={listTopRef} />
        <div className="flex flex-col space-y-3 pb-4">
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

            // 状态语义 1:1 对齐 CMP ActivityLogRow：
            // 3xx/4xx 徽章 warning；5xx error；取消态中性。
            const code = log.status_code || 0;
            const isCancelled = log.error_source === 'REQUEST_CANCELLED';
            const isZero = code === 0 && !isCancelled;
            const statusClass = isCancelled
              ? 'bg-slate-100 dark:bg-slate-800/60 text-slate-600 dark:text-slate-400 border-slate-200 dark:border-slate-700'
              : isZero
                ? 'bg-sky-50 dark:bg-sky-950/40 text-sky-700 dark:text-sky-400 border-sky-200 dark:border-sky-800/60'
                : code < 300
                  ? 'bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-400 border-emerald-200 dark:border-emerald-800/60'
                  : code < 500
                    ? 'bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-400 border-amber-200 dark:border-amber-800/60'
                    : 'bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-400 border-rose-200 dark:border-rose-800/60';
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
            const firstTone = firstTokenMs === null || firstTokenMs === 0 ? 'text-[var(--studio-text-secondary,#64748B)]'
              : firstTokenMs <= 2000 ? 'text-emerald-600 dark:text-emerald-400'
                : firstTokenMs <= 5000 ? 'text-amber-600 dark:text-amber-400' : 'text-rose-600 dark:text-rose-400';
            const durationTone = log.duration_ms <= 0 ? 'text-[var(--studio-text-secondary,#64748B)]'
              : log.duration_ms <= 5000 ? 'text-[var(--studio-text-primary,#0F172A)]'
                : log.duration_ms <= 15000 ? 'text-amber-600 dark:text-amber-400' : 'text-rose-600 dark:text-rose-400';

            const isSelected = selectedLog?.id === log.id;

            return (
              <div
                key={log.id}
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
                {/* 状态指示侧边条 */}
                <div
                  className={`absolute left-0 top-0 bottom-0 w-[3px] transition-colors ${
                    isCancelled
                      ? 'bg-slate-400 dark:bg-slate-500'
                      : isZero
                        ? 'bg-sky-400 animate-pulse'
                        : code >= 500
                          ? 'bg-rose-500'
                          : code >= 400
                            ? 'bg-amber-500'
                            : 'bg-emerald-500/30 group-hover:bg-emerald-500'
                  }`}
                />

                <div className="flex flex-col gap-2.5 px-4 py-3.5">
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
                          <span className="truncate text-[11px] font-mono text-[var(--studio-text-tertiary)]">
                            {highlightMatch(log.path, searchTerm)}
                          </span>
                        )}
                      {modelDisplay && (
                        <span className="truncate text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
                          {highlightMatch(modelDisplay, searchTerm)}
                        </span>
                      )}
                      {upstream && (
                        <button
                          onClick={(e) => handleCopy(upstream, e)}
                          className="inline-flex shrink-0 items-center gap-1 rounded-md border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_40%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] px-1.5 py-0.5 text-[11px] font-mono font-medium text-[var(--md-sys-color-on-surface-variant)] cursor-pointer"
                          title={`${(s as any).topologyTickerUpstreamModelTooltip || '上游实际模型'}: ${upstream}`}
                        >
                          {en ? 'Upstream' : '上游'} {upstream}
                        </button>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center gap-2.5">
                      <span className="text-xs font-mono font-medium text-[var(--studio-text-tertiary)]">
                        {mainTime}
                      </span>
                      {millisPart && <span className="text-[11px] font-mono text-[var(--studio-text-muted)]">{millisPart}</span>}
                      <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs font-bold font-mono border ${statusClass}`}>
                        {isZero && <span className="size-1.5 rounded-full bg-sky-500 animate-pulse" />}
                        {statusText}
                      </span>
                    </div>
                  </div>

                  {/* 次行：宿主 + 策略 + 会话 + 账号 + 请求 ID + 右侧性能链条 */}
                  <div className="flex items-center justify-between gap-3 text-xs text-[var(--md-sys-color-on-surface-variant)]">
                    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1.5">
                      {log.is_subagent && (
                        <span
                          className="inline-flex shrink-0 items-center gap-1 rounded-full border border-fuchsia-200 dark:border-fuchsia-800/60 bg-fuchsia-50 dark:bg-fuchsia-950/40 px-2 py-0.5 text-[11px] font-semibold text-fuchsia-700 dark:text-fuchsia-300"
                          title={(s as any).activityBadgeSubagentTitle || '该请求来自子代理（Subagent）会话'}
                        >
                          <Bot size={11} />
                          {(s as any).activityBadgeSubagent || '子代理'}
                        </span>
                      )}
                      <span
                        className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold ${clientInfo.badgeClass}`}
                        title={clientInfo.kind}
                      >
                        <ClientIcon size={11} />
                        {clientInfo.label}
                      </span>
                      {log.routed_account_email?.trim() && (
                        <StudioTooltip
                          position="above"
                          maxWidth={480}
                          text={accountTooltip}
                        >
                          <span
                            className={`inline-flex max-w-[260px] items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] ${strategyBadge?.className ?? 'border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface)]'}`}
                          >
                            <StrategyIcon size={11} className="shrink-0" />
                            <span className={`truncate ${(log.is_relayed || (log.host_account_email && log.routed_account_email !== log.host_account_email)) ? 'font-bold' : 'font-medium'}`}>
                              {strategyBadge && `${strategyBadge.label} · `}{displayEmail(log.routed_account_email)}
                            </span>
                          </span>
                        </StudioTooltip>
                      )}
                      {log.session_id && (
                        <button
                          onClick={(e) => handleCopy(log.session_id!, e)}
                          className="inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 font-mono text-[11px] text-[var(--studio-text-muted,#94A3B8)] hover:text-[var(--md-sys-color-on-surface)] hover:bg-black/5 dark:hover:bg-white/5 transition-colors cursor-pointer"
                          title={en ? 'Copy full session ID' : '点击复制完整会话 ID'}
                        >
                          <span>ID: {log.session_id.slice(0, 8)}</span>
                          {copiedId === log.session_id ? <Check size={11} className="text-emerald-600" /> : <Copy size={11} />}
                        </button>
                      )}
                    </div>

                    {/* 指标仅显示已观测到的值，1:1 对齐 CMP ActivityLogRow 的标签弱化与数值高亮分组 */}
                    {(firstTokenMs !== null || !isZero || tokenTotal !== null || cost) && (
                      <div className="flex min-w-0 flex-wrap items-center justify-end gap-x-2 gap-y-1 font-mono text-[11px]">
                        {firstTokenMs !== null && (
                          <span
                            className="inline-flex items-center gap-1 font-mono text-[11px]"
                            title={en ? 'Time from request to first meaningful output' : '从请求开始到首个有效输出的耗时'}
                          >
                            <span className="text-[var(--studio-text-muted,#94A3B8)] font-normal">
                              {en ? 'TTFT' : '首字'}
                            </span>
                            <span className={`font-semibold ${firstTone}`}>
                              {activityDuration(firstTokenMs).replace(' s', 's').replace(' ms', 'ms')}
                            </span>
                          </span>
                        )}
                        {firstTokenMs !== null && (!isZero || tokenTotal !== null || cost) && (
                          <span className="text-[var(--md-sys-color-outline-variant)]/60 select-none">·</span>
                        )}
                        {!isZero && (
                          <span
                            className="inline-flex items-center gap-1 font-mono text-[11px]"
                            title={en ? 'Total request duration' : '请求端到端总耗时'}
                          >
                            <span className="text-[var(--studio-text-muted,#94A3B8)] font-normal">
                              {en ? 'Duration' : '总耗时'}
                            </span>
                            <span className={`font-semibold ${durationTone}`}>
                              {activityDuration(log.duration_ms).replace(' s', 's').replace(' ms', 'ms')}
                            </span>
                          </span>
                        )}
                        {!isZero && (tokenTotal !== null || cost) && (
                          <span className="text-[var(--md-sys-color-outline-variant)]/60 select-none">·</span>
                        )}
                        {(tokenTotal !== null || cost) && (
                          <span className="inline-flex items-center gap-1.5 font-mono text-[11px]">
                            {tokenTotal !== null && (
                              <span
                                className="text-[var(--md-sys-color-on-surface-variant)]"
                                title={activityTokenTooltip(log, tokenTotal, language === 'en-US')}
                              >
                                {activityTokenLabel(tokenTotal)} tokens
                              </span>
                            )}
                            {cost && (
                              <span
                                className="font-medium text-[var(--studio-text-accent)]"
                                title={cost.tooltip}
                              >
                                {cost.label}
                              </span>
                            )}
                          </span>
                        )}
                      </div>
                    )}
                  </div>

                  {/* 错误原因：带微容器高亮展示 */}
                  {log.error_message?.trim() && (
                    <div className="line-clamp-3 break-all font-mono text-[11.5px] leading-relaxed text-[var(--md-sys-color-error)] rounded-lg bg-[var(--md-sys-color-error-container)]/25 border border-[var(--md-sys-color-error)]/20 px-2.5 py-1.5">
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
      <div className="flex items-center justify-between pt-2 pb-6 border-t border-[var(--md-sys-color-outline-variant)]/70 text-xs text-[var(--md-sys-color-on-surface-variant)]">
        <div>
          共 <strong className="text-[var(--md-sys-color-on-surface)] font-mono">{total}</strong> 条
          {currentPage > 1 && (
            <button
              onClick={() => setCurrentPage(1)}
              className="ml-2 inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-medium text-[var(--studio-text-accent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] cursor-pointer"
            >
              <Zap size={11} />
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
                className={`px-2 py-0.5 rounded-md text-xs font-mono font-medium transition-colors cursor-pointer ${pageSize === sz
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_60%,transparent)] text-[var(--studio-text-accent)] font-bold border border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)]'
                    : 'text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]'
                  }`}
              >
                {sz}
              </button>
            ))}
            <span className="text-[var(--studio-text-muted)]">条/页</span>
          </div>

          <div className="flex items-center space-x-2">
            <button
              disabled={currentPage <= 1}
              onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
              className="p-1 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--md-sys-color-on-surface-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
            >
              <ChevronLeft size={14} />
            </button>
            <span className="font-mono text-[var(--md-sys-color-on-surface)] font-medium">
              {currentPage} / {totalPages}
            </span>
            <button
              disabled={currentPage >= totalPages}
              onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
              className="p-1 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--md-sys-color-on-surface-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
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

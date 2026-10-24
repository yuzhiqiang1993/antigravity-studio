import React, { useState, useEffect, useCallback } from 'react';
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
  Gauge,
  Check,
  Clock,
  BarChart3,
  Layers,
  CircleAlert,
  Bolt,
  Timer,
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
import { displayActivityEmail, maskActivityTextEmails } from './displayPrivacy';
import { ActivityFilterDialog, EMPTY_FILTER, isFilterActive, type ActivityFilterState } from './ActivityFilterDialog';
import { ActivityDetailDialog } from './ActivityDetailDialog';
import { ModelLatencyStatsDialog } from '../Models/dialogs/ModelLatencyStatsDialog';
import type { ActivityLog, ActivityLogPage, ActivityPayload } from '../../types';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useModelStore } from '../../stores/useModelStore';
import { activityCost, activityDuration, activityModelSubtitle, activityResponseModel, activityRoutingReason,
  activityTimeParts, activityTokenLabel, activityTokenTooltip, activityTotalTokens, activityFirstOutputMs } from './activityRow';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';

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
  if (strategy) {
    switch (strategy) {
      case 'FAILOVER_RELAY':
        return { label: relay, className: 'bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-400 border-amber-200 dark:border-amber-800/60' };
      case 'STICKY_SESSION':
        return { label: sticky, className: 'bg-sky-50 dark:bg-sky-950/40 text-sky-700 dark:text-sky-400 border-sky-200 dark:border-sky-800/60' };
      case 'ROUND_ROBIN':
        return { label: roundRobin, className: 'bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-400 border-indigo-200 dark:border-indigo-800/60' };
      case 'RESET_FIRST':
        return { label: resetFirst, className: 'bg-teal-50 dark:bg-teal-950/40 text-teal-700 dark:text-teal-400 border-teal-200 dark:border-teal-800/60' };
      default:
        return null;
    }
  }
  if (isRelayed) {
    return { label: relay, className: 'bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-400 border-amber-200 dark:border-amber-800/60' };
  }
  return null;
}



/** 端点视觉样式（1:1 对齐 CMP `ActivityEndpointBadge` 的分类着色与图标）。 */
const ENDPOINT_VISUAL_STYLES: Record<
  ActivityEndpointVisualCategory,
  { icon: LucideIcon; className: string; bold?: boolean }
> = {
  compression_task: { icon: Minimize2, className: 'bg-teal-50 dark:bg-teal-950/40 text-teal-700 dark:text-teal-400 border-teal-200 dark:border-teal-800/60', bold: true },
  title_generation: { icon: Wand2, className: 'bg-violet-50 dark:bg-violet-950/40 text-violet-700 dark:text-violet-400 border-violet-200 dark:border-violet-800/60', bold: true },
  terminal_classifier: { icon: Braces, className: 'bg-slate-100 dark:bg-slate-800/70 text-slate-600 dark:text-slate-400 border-slate-200 dark:border-slate-700', bold: true },
  web_search: { icon: Globe, className: 'bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-400 border-indigo-200 dark:border-indigo-800/60', bold: true },
  command_exec: { icon: Terminal, className: 'bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-400 border-amber-200 dark:border-amber-800/60' },
  code_edit: { icon: Pencil, className: 'bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-400 border-emerald-200 dark:border-emerald-800/60' },
  code_search: { icon: Search, className: 'bg-sky-50 dark:bg-sky-950/40 text-sky-700 dark:text-sky-400 border-sky-200 dark:border-sky-800/60' },
  file_read: { icon: FileText, className: 'bg-slate-100 dark:bg-slate-800/70 text-slate-600 dark:text-slate-400 border-slate-200 dark:border-slate-700' },
  subagent: { icon: Bot, className: 'bg-fuchsia-50 dark:bg-fuchsia-950/40 text-fuchsia-700 dark:text-fuchsia-400 border-fuchsia-200 dark:border-fuchsia-800/60' },
  custom_tool: { icon: Puzzle, className: 'bg-violet-50 dark:bg-violet-950/40 text-violet-700 dark:text-violet-400 border-violet-200 dark:border-violet-800/60' },
  ai_chat: { icon: MessageSquare, className: 'bg-sky-50 dark:bg-sky-950/40 text-sky-700 dark:text-sky-400 border-sky-200 dark:border-sky-800/60', bold: true },
  default: { icon: Globe, className: 'bg-slate-100 dark:bg-slate-800/70 text-slate-600 dark:text-slate-400 border-slate-200 dark:border-slate-700' },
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

interface MetricCardProps {
  icon: LucideIcon;
  label: string;
  value: string;
  unit?: string;
  tone?: string;
  warning?: boolean;
  selected?: boolean;
  drillDown?: boolean;
  badge?: string;
  title?: string;
  onClick?: () => void;
}

/** 指标卡（1:1 对齐 CMP `ActivityMetricCard` 的容器、选中态与悬停抬升）。 */
const MetricCard: React.FC<MetricCardProps> = ({
  icon: Icon,
  label,
  value,
  unit,
  tone,
  warning,
  selected,
  drillDown,
  badge,
  title,
  onClick,
}) => {
  const [hovered, setHovered] = useState(false);
  const labelColor = selected
    ? warning
      ? 'var(--md-sys-color-error)'
      : 'var(--md-sys-color-primary)'
    : warning
      ? 'var(--md-sys-color-error)'
      : 'var(--md-sys-color-on-surface-variant)';
  const valueColor = selected
    ? warning
      ? 'var(--md-sys-color-error)'
      : 'var(--md-sys-color-primary)'
    : tone ?? (warning ? 'var(--md-sys-color-error)' : 'var(--md-sys-color-on-surface)');
  const containerColor = selected
    ? warning
      ? 'color-mix(in srgb, var(--md-sys-color-error-container) 45%, transparent)'
      : 'color-mix(in srgb, var(--md-sys-color-primary-container) 45%, transparent)'
    : warning
      ? 'color-mix(in srgb, var(--md-sys-color-error-container) 12%, transparent)'
      : hovered
        ? 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)';
  const borderColor = selected
    ? warning
      ? 'var(--md-sys-color-error)'
      : 'var(--md-sys-color-primary)'
    : warning
      ? 'color-mix(in srgb, var(--md-sys-color-error) 35%, transparent)'
      : hovered
        ? 'color-mix(in srgb, var(--md-sys-color-primary) 45%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)';

  return (
    <div
      onClick={onClick}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      title={title}
      className={`flex flex-col gap-1.5 rounded-[10px] border px-3.5 py-2.5 transition-all duration-200 ${
        onClick ? 'cursor-pointer' : ''
      } ${hovered && onClick ? '-translate-y-0.5 shadow-md' : ''}`}
      style={{
        backgroundColor: containerColor,
        borderColor,
        borderWidth: selected ? 2 : 1,
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span
          className="flex min-w-0 items-center gap-1.5 text-xs font-medium"
          style={{ color: labelColor }}
        >
          <Icon size={16} style={{ color: labelColor, opacity: 0.85 }} className="shrink-0" />
          <span className="truncate">{label}</span>
        </span>
        {badge && (
          <span
            className="shrink-0 rounded px-1 py-0.5 text-[10px] font-bold"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-secondary-container) 80%, transparent)',
              color: 'var(--md-sys-color-on-secondary-container)',
            }}
          >
            {badge}
          </span>
        )}
        {drillDown && (
          <ArrowUpRight
            size={12}
            className="shrink-0"
            style={{ color: labelColor, opacity: hovered ? 0.85 : 0.32 }}
          />
        )}
      </div>
      <div className="flex items-baseline gap-1">
        <span className="text-lg font-bold leading-none" style={{ color: valueColor }}>
          {value}
        </span>
        {unit && (
          <span className="text-xs font-medium" style={{ color: valueColor, opacity: 0.72 }}>
            {unit}
          </span>
        )}
      </div>
    </div>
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

export const ActivityScreen: React.FC<ActivityScreenProps> = ({ onOpenNetworkSettings }) => {
  const { t, s, language } = useTranslation();
  const [pageData, setPageData] = useState<ActivityLogPage | null>(null);
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [searchTerm, setSearchTerm] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [autoScroll, setAutoScroll] = useState(true);
  const [selectedLog, setSelectedLog] = useState<ActivityLog | null>(null);
  const [selectedPayload, setSelectedPayload] = useState<ActivityPayload | null>(null);
  const [loadingPayload, setLoadingPayload] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  // 多维筛选（1:1 对齐 CMP ActivityLogFilter 六维度）
  const [filter, setFilter] = useState<ActivityFilterState>(EMPTY_FILTER);
  const [showFilterDialog, setShowFilterDialog] = useState(false);
  const [showLatencyStats, setShowLatencyStats] = useState(false);
  const [collectNonChatLogs, setCollectNonChatLogs] = useState(false);
  const [liveTick, setLiveTick] = useState(0);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const modelConfig = useModelStore((state) => state.config);

  const handleSelectLog = async (log: ActivityLog) => {
    setSelectedLog(log);
    setSelectedPayload(null);
    // 调试报文只在开发者模式下展示，关闭时不发起无意义的 IPC 查询。
    if (!modelConfig?.developer_mode) {
      setLoadingPayload(false);
      return;
    }
    setLoadingPayload(true);
    try {
      const p = await StudioApi.getLogPayload(log.id);
      setSelectedPayload(p);
    } catch (err) {
      console.warn('[ActivityScreen] failed to load payload:', err);
    } finally {
      setLoadingPayload(false);
    }
  };

  const fetchLogs = useCallback(async () => {
    try {
      const res = await StudioApi.queryLogsFiltered({
        page: currentPage,
        page_size: pageSize,
        search: debouncedSearch,
        clients: filter.clients.length ? filter.clients : undefined,
        endpoints: filter.endpoints.length ? filter.endpoints : undefined,
        routes: filter.routes.length ? filter.routes : undefined,
        statuses: filter.statuses.length ? filter.statuses : undefined,
        compression_states: filter.compressionStates.length ? filter.compressionStates : undefined,
        only_ai_chat: filter.onlyAiChat || undefined,
      });
      if (res) setPageData(res as any);
    } catch (err) {
      console.error('[ActivityScreen] failed to query logs:', err);
    }
  }, [currentPage, pageSize, debouncedSearch, filter]);

  // 实时事件只负责即时 upsert；聚合指标与总数需要重新取一次，用短防抖合并突发写入。
  const fetchLogsRef = React.useRef(fetchLogs);
  useEffect(() => {
    fetchLogsRef.current = fetchLogs;
  }, [fetchLogs]);
  useEffect(() => {
    if (liveTick === 0) return;
    const timer = window.setTimeout(() => {
      void fetchLogsRef.current();
    }, 400);
    return () => window.clearTimeout(timer);
  }, [liveTick]);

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
    fetchLogs();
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
      message: t('activityClearConfirmMessage' as never) || '确定要清空全部调用历史日志吗？此操作将彻底删除数据库中的全部请求历史与 Payload 报文。',
      confirmLabel: t('commonClear' as never) || '确认清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success(t('activityClearSuccess' as never) || '调用日志已清空');
          setSelectedLog(null);
          setSelectedPayload(null);
          setFilter(EMPTY_FILTER);
          setSearchTerm('');
          setCurrentPage(1);
          fetchLogs();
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
  }, [currentPage, pageSize]);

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

  // 实时日志链路（1:1 对齐 CMP ActivityRecorder → StateFlow 的实时发布）：
  // 后端落库成功后广播 activity_log_recorded，前端按日志 id 在首页列表内 upsert
  // （pending 半成品插顶展示，终态由同一 id 覆盖替换）。
  useEffect(() => {
    const unsubscribe = StudioEvents.onActivityLogAppended((incoming: any) => {
      if (!incoming || !incoming.id) return;
      setPageData((prev) => {
        if (!prev) return prev;
        const items = [...(prev.items || [])];
        const idx = items.findIndex((l: any) => l.id === incoming.id);
        if (idx >= 0) {
          items[idx] = { ...items[idx], ...incoming };
        } else {
          // pending 或首页之外的实时记录：仅第 1 页插入，避免打乱用户翻阅历史的分页
          if (currentPage === 1) {
            items.unshift(incoming);
            if (items.length > pageSize) items.length = pageSize;
          } else {
            return prev;
          }
        }
        return { ...prev, items, total: Math.max(prev.total, prev.total + (idx >= 0 ? 0 : 1)) };
      });
      setLiveTick((tick) => tick + 1);
    });
    return () => unsubscribe();
  }, [currentPage, pageSize]);

  // 1:1 对齐 CMP ActivityScreen autoScroll 状态机：第一页有新日志到达自动平滑滚顶
  useEffect(() => {
    if (autoScroll && currentPage === 1 && logs.length > 0) {
      listTopRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [logs[0]?.id, autoScroll, currentPage]);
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
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 顶部 Header 行 (固定在顶部，不参与上下滚动，1:1 对齐 CMP) */}
      <div className="shrink-0 px-8 pt-7 pb-3 z-20">
        <div
          className="flex items-center justify-between min-h-[36px] app-region-drag"
          data-app-region="drag"
          style={dragRegionStyle}
        >
          <div className="flex items-center space-x-2.5">
            <h1 className="text-2xl font-bold text-[var(--md-sys-color-primary)] tracking-tight">{(s as any).activityPageTitle || '调用日志'}</h1>
            <span className="px-1.5 py-0.5 rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,transparent)] text-[var(--md-sys-color-primary)] text-xs font-bold border border-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)] font-mono">
              {total}
            </span>
          </div>

          {/* 顶部搜索与操作条 (交互区域阻断拖拽拦截) */}
          <div className="flex items-center space-x-2.5 app-region-no-drag" data-app-region="no-drag" style={noDragStyle}>
            <div className="relative w-[280px]">
              <Search size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--md-sys-color-on-surface-variant)]/60" />
              <input
                type="text"
                placeholder={(s as any).activitySearchPlaceholder || '搜索接口、模型、账号或错误...'}
                value={searchTerm}
                onChange={(e) => setSearchTerm(e.target.value)}
                className="w-full h-8 pl-8 pr-3 bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-lg text-xs text-[var(--md-sys-color-on-surface)] placeholder:text-[var(--md-sys-color-on-surface-variant)]/60 focus:outline-none focus:border-[var(--md-sys-color-primary)]"
              />
            </div>

            <button
              onClick={() => setShowFilterDialog(true)}
              className={`flex h-8 items-center gap-1.5 px-3 rounded-lg border text-xs transition-colors cursor-pointer ${
                isFilterActive(filter)
                  ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_60%,transparent)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)] text-[var(--md-sys-color-primary)] font-semibold'
                  : 'bg-[var(--md-sys-color-surface)] border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface-variant)] font-medium hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)]'
              }`}
            >
              <Filter size={13} />
              <span>{((s as any).activityFilterButton || '日志筛选') + (isFilterActive(filter) ? ` (${totalActiveFilterCount(filter)})` : '')}</span>
            </button>

            <button
              onClick={() => setShowLatencyStats(true)}
              className="flex h-8 items-center gap-1.5 px-3 bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-lg text-xs text-[var(--md-sys-color-on-surface-variant)] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)] font-medium cursor-pointer transition-colors"
              title={(s as any).activityLatencyStatsButton || '延迟统计'}
            >
              <BarChart3 size={13} />
              <span>{(s as any).activityLatencyStatsButton || '延迟统计'}</span>
            </button>

            <button
              onClick={() => handleToggleAutoScroll(!autoScroll)}
              className={`flex h-8 items-center gap-1.5 px-3 rounded-lg border text-xs cursor-pointer transition-colors ${
                autoScroll
                  ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_60%,transparent)] text-[var(--md-sys-color-primary)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)] font-semibold'
                  : 'bg-[var(--md-sys-color-surface)] text-[var(--md-sys-color-on-surface-variant)] border-[var(--md-sys-color-outline-variant)] font-medium'
              }`}
            >
              {autoScroll && <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0" />}
              {autoScroll ? <Play size={13} /> : <Pause size={13} />}
              <span>{(s as any).activityAutoScrollButton || '自动滚动'}</span>
            </button>

            <button
              onClick={handleClearLogs}
              className="flex h-8 items-center gap-1.5 px-3 bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-lg text-xs text-[var(--md-sys-color-on-surface-variant)] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)] font-medium cursor-pointer transition-colors"
            >
              <Trash2 size={13} />
              <span>{(s as any).activityClearLogsButton || '清空日志'}</span>
            </button>
          </div>
        </div>
      </div>

      {/* 滚动区域：KPI 与分页固定，仅日志列表滚动（1:1 对齐 CMP LazyColumn 布局） */}
      <div className="flex flex-1 min-h-0 flex-col gap-5 px-8 pb-6">

      {hasActiveQuery && (
        <div className="flex items-center justify-between gap-3">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            {searchTerm.trim() &&
              renderFilterChip(`搜索: ${searchTerm.trim()}`, () => setSearchTerm(''))}
            {filter.onlyAiChat &&
              renderFilterChip('仅 AI 对话', () => setFilter((prev) => ({ ...prev, onlyAiChat: false })))}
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
                setSearchTerm('');
                setCurrentPage(1);
              }}
              className="font-semibold text-[var(--md-sys-color-primary)] cursor-pointer"
            >
              重置全部
            </button>
          </div>
        </div>
      )}

      {/* 6 大指标卡片看板 (100% 真实统计数据驱动)
          点击联动（1:1 对齐 CMP ActivityMetrics）：总数/异常卡切换状态筛选，
          首字/TPS/时长卡打开模型延迟统计下钻 */}
      <div className="grid grid-cols-6 gap-2">
        <MetricCard
          icon={Layers}
          label={(s as any).activityMetricTotal || '筛选内请求'}
          value={String(stats.total_count)}
          selected={filter.statuses.length === 0}
          onClick={() => setFilter((prev) => ({ ...prev, statuses: [] }))}
          title={(s as any).activityMetricScopeTooltip || '统计当前筛选条件下的全部日志，不受分页影响'}
        />
        <MetricCard
          icon={CircleAlert}
          label={(s as any).activityMetricFailed || '异常请求'}
          value={String(stats.failed_count)}
          warning
          selected={filter.statuses.length === 1 && filter.statuses.includes('failed')}
          onClick={() => setFilter((prev) => ({ ...prev, statuses: ['failed'] }))}
          title={(s as any).activityMetricFailedFilterTitle || '点击筛选失败请求 (4xx / 5xx)'}
        />
        <MetricCard
          icon={Bolt}
          label={(s as any).activityMetricFirstToken || '首字耗时'}
          value={ttftSplit?.value ?? '--'}
          unit={ttftSplit?.unit}
          tone="#E11D48"
          drillDown
          onClick={() => setShowLatencyStats(true)}
          title={(s as any).activityMetricLatencyDrillTitle || '点击查看模型延迟统计下钻'}
        />
        <MetricCard
          icon={Gauge}
          label={(s as any).activityMetricTps || '输出速率'}
          value={tpsValue != null ? `${Math.round(tpsValue * 10) / 10}` : '--'}
          unit={tpsValue != null ? 't/s' : undefined}
          badge={e2eTps != null ? (s as any).activityE2eBadge || 'E2E' : undefined}
          tone="var(--md-sys-color-primary)"
          drillDown
          onClick={() => setShowLatencyStats(true)}
          title={
            e2eTps != null
              ? (s as any).activityAvgE2eTpsTooltip || '无可测生成速率时展示端到端吞吐（输出 Token ÷ 总耗时）'
              : (s as any).activityMetricLatencyDrillTitle || '点击查看模型延迟统计下钻'
          }
        />
        <MetricCard
          icon={Timer}
          label={(s as any).activityMetricDuration || '会话耗时'}
          value={durationSplit?.value ?? '--'}
          unit={durationSplit?.unit}
          tone="#D97706"
          drillDown
          onClick={() => setShowLatencyStats(true)}
          title={(s as any).activityMetricLatencyDrillTitle || '点击查看模型延迟统计下钻'}
        />
        <MetricCard
          icon={Database}
          label={(s as any).activityMetricCacheHit || '缓存命中率'}
          value={cacheAvailable ? stats.cache_hit_rate.toFixed(1) : '--'}
          unit={cacheAvailable ? '%' : undefined}
          tone="#059669"
          title={(s as any).activityMetricCacheHitTooltip || '缓存读取占总输入的比例（含缓存写入）'}
        />
      </div>

      <div className="flex-1 min-h-0 overflow-y-auto pr-1">
      {/* 日志条目列表 */}
      <div ref={listTopRef} />
      <div className="flex flex-col space-y-3 pb-4">
        {logs.length === 0 && (
          <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] py-16 text-[var(--md-sys-color-on-surface-variant)]">
            {hasActiveQuery ? <SearchX size={36} className="stroke-[1.5] opacity-60" /> : <Clock size={36} className="stroke-[1.5] opacity-60" />}
            <div className="text-sm font-medium">
              {hasActiveQuery
                ? (s as any).activityNoMatchingLogs || '未找到匹配日志'
                : (s as any).activityEmpty || '暂无请求日志'}
            </div>
            <div className="text-xs opacity-70">
              {hasActiveQuery
                ? (s as any).activityNoMatchingDesc || '尝试调整关键词或清除筛选条件'
                : (s as any).activityEmptyDesc || '模型调用发生后将在此实时归档'}
            </div>
          </div>
        )}
        {logs.map((log) => {

          const { time: mainTime, millis: millisPart } = activityTimeParts(log.timestamp);

          // 端点语义按真实路径与工具名解析
          const phaseLabel = log.status_code === 0 && !log.path?.trim()
            ? (language === 'en-US' ? 'Request in progress' : '请求处理中')
            : resolveEndpointPhaseLabel(log, language === 'en-US');
          const visualCategory = resolveEndpointVisualCategory(log);
          const modelDisplay = activityModelSubtitle(log, modelConfig, language === 'en-US');
          const upstream = activityResponseModel(log);
          const tokenTotal = activityTotalTokens(log);
          const cost = activityCost(log, language === 'en-US');
          const routeReason = maskActivityTextEmails(activityRoutingReason(log), isPrivacyMode);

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
          const statusBorder = isZero ? 'border-l-sky-500' : isCancelled ? 'border-l-slate-400'
            : code >= 200 && code < 400 ? 'border-l-emerald-500' : 'border-l-rose-500';

          const strategyBadge = resolveStrategyBadge(log.routing_strategy, log.is_relayed, {
            relay: s.accountsPoolStrategyRelay || (s as any).activityStrategyRelay,
            sticky: s.accountsPoolStrategySticky || (s as any).activityStrategySticky,
            roundRobin: s.accountsPoolStrategyRoundRobin || (s as any).activityStrategyRoundRobin,
            resetFirst: s.accountsPoolStrategyResetFirst || (s as any).activityStrategyResetFirst,
          });
          const StrategyIcon = strategyIcon(log.routing_strategy, log.is_relayed);
          const clientInfo = classifyClientSource(log.client_source);
          const ClientIcon = clientSourceIcon(clientInfo.kind);
          const firstTokenMs = activityFirstOutputMs(log);
          const firstTone = firstTokenMs === null || firstTokenMs === 0 ? 'text-[var(--md-sys-color-on-surface)]'
            : firstTokenMs <= 2000 ? 'text-emerald-600 dark:text-emerald-400'
            : firstTokenMs <= 5000 ? 'text-amber-600 dark:text-amber-400' : 'text-rose-600 dark:text-rose-400';
          const durationTone = log.duration_ms <= 0 ? 'text-[var(--md-sys-color-on-surface)]'
            : log.duration_ms <= 5000 ? 'text-emerald-600 dark:text-emerald-400'
            : log.duration_ms <= 15000 ? 'text-amber-600 dark:text-amber-400' : 'text-rose-600 dark:text-rose-400';

          const isSelected = selectedLog?.id === log.id;

          return (
            <div
              key={log.id}
              onClick={() => handleSelectLog(log)}
              className={`group relative min-h-[72px] overflow-hidden rounded-[10px] border border-l-4 ${statusBorder} cursor-pointer transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md ${
                isSelected
                  ? 'border-[var(--md-sys-color-primary)]'
                  : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_60%,transparent)]'
              }`}
              style={{
                contentVisibility: 'auto',
                containIntrinsicSize: '96px',
                backgroundColor: isSelected
                  ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 25%, var(--md-sys-color-surface))'
                  : 'var(--md-sys-color-surface)',
              }}
            >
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
                        <span className="truncate text-[11px] font-mono text-[var(--md-sys-color-on-surface-variant)]/70">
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
                    <span className="text-xs font-mono font-medium text-[var(--md-sys-color-on-surface-variant)]/85">
                      {mainTime}
                    </span>
                    {millisPart && <span className="text-[11px] font-mono text-[var(--md-sys-color-on-surface-variant)]/40">{millisPart}</span>}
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
                      <span
                        className={`inline-flex max-w-[260px] items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] ${strategyBadge?.className ?? 'border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface)]'}`}
                        title={[clientInfo.label, modelDisplay, strategyBadge?.label, displayEmail(log.routed_account_email), routeReason].filter(Boolean).join(' · ')}
                      >
                        <StrategyIcon size={11} className="shrink-0" />
                        <span className={`truncate ${(log.is_relayed || (log.host_account_email && log.routed_account_email !== log.host_account_email)) ? 'font-bold' : 'font-medium'}`}>
                          {strategyBadge && `${strategyBadge.label} · `}{displayEmail(log.routed_account_email)}
                        </span>
                      </span>
                    )}
                    {log.session_id && (
                      <button
                        onClick={(e) => handleCopy(log.session_id!, e)}
                        className="inline-flex shrink-0 items-center gap-1 rounded-full border border-[var(--md-sys-color-outline-variant)] px-2 py-0.5 font-mono text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)] cursor-pointer"
                        title={en ? 'Copy full session ID' : '点击复制完整会话 ID' }
                      >
                        <span>ID: {log.session_id.slice(0, 8)}</span>
                        {copiedId === log.session_id ? <Check size={11} className="text-emerald-600" /> : <Copy size={11} />}
                      </button>
                    )}
                  </div>

                  {/* 指标仅显示已观测到的值，按 CMP 的首字 · 总耗时 ·〔Token 费用〕分组。 */}
                  {(firstTokenMs !== null || !isZero || tokenTotal !== null || cost) && (
                    <div className="flex min-w-0 flex-wrap items-center justify-end gap-x-1.5 gap-y-1 font-mono text-[11px]">
                      {firstTokenMs !== null && (
                        <span className={`font-semibold ${firstTone}`} title={en ? 'Time from request to first meaningful output' : '从请求开始到首个有效输出的耗时'}>
                          {en ? 'TTFT' : '首字'} {activityDuration(firstTokenMs)}
                        </span>
                      )}
                      {firstTokenMs !== null && (!isZero || tokenTotal !== null || cost) && <span className="opacity-40">·</span>}
                      {!isZero && <span className={`font-semibold ${durationTone}`}>{en ? 'Duration' : '总耗时'} {activityDuration(log.duration_ms)}</span>}
                      {!isZero && (tokenTotal !== null || cost) && <span className="opacity-40">·</span>}
                      {(tokenTotal !== null || cost) && (
                        <span className="inline-flex items-center gap-1.5">
                          {tokenTotal !== null && (
                            <span className="text-[var(--md-sys-color-on-surface-variant)]" title={activityTokenTooltip(log, tokenTotal, language === 'en-US')}>
                              {activityTokenLabel(tokenTotal)}
                            </span>
                          )}
                          {cost && <span className="font-semibold text-[var(--md-sys-color-primary)]" title={cost.tooltip}>{cost.label}</span>}
                        </span>
                      )}
                    </div>
                  )}
                </div>

                {/* 错误原因：1:1 对齐 CMP ActivityLogRow 的行内错误展示 */}
                {log.error_message?.trim() && (
                  <div className="line-clamp-3 break-all font-mono text-xs leading-relaxed text-[var(--md-sys-color-error)]">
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
              className="ml-2 inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-medium text-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] cursor-pointer"
            >
              <Zap size={11} />
              {(s as any).activityBackToLive || '回到实时'}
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
                className={`px-2 py-0.5 rounded-md text-xs font-mono font-medium transition-colors cursor-pointer ${
                  pageSize === sz
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_60%,transparent)] text-[var(--md-sys-color-primary)] font-bold border border-[color-mix(in_srgb,var(--md-sys-color-primary)_45%,transparent)]'
                    : 'text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]'
                }`}
              >
                {sz}
              </button>
            ))}
            <span className="text-[var(--md-sys-color-on-surface-variant)]/70">条/页</span>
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
      </div>

      {/* 报文详情抽屉 (Inspector) */}
            <ActivityFilterDialog
        open={showFilterDialog}
        filter={filter}
        totalCount={pageData?.statistics?.total_count ?? pageData?.total ?? 0}
        matchingCount={pageData?.statistics?.total_count ?? pageData?.total ?? 0}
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

      {/* 报文详情弹窗（1:1 对齐 CMP ActivityDetailDialog） */}
      {showLatencyStats && (
        <ModelLatencyStatsDialog
          logs={pageData?.items ?? []}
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
          setSelectedPayload(null);
        }}
      />
    </div>
  );
};

import React from 'react';
import { ChevronLeft, ChevronRight, Clock, Eye, EyeOff, SearchX, Trash2, X, Zap } from 'lucide-react';
import { PageHeader } from '../../../components/layout/PageHeader';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { I18nDictionary } from '../../../i18n';
import type { CustomDateRange } from '../../../types/ipc';
import { ActivityFilterState } from '../dialogs/ActivityFilterDialog';
import { ActivityLatencyStrip, ActivityMasterHeader } from './ActivityMasterHeader';
import type { ActivityListDensity, ActivityListMode } from '../../../domain/activity/activityCluster';
import { classifyClientSource } from '../../../domain/activity/clientClassifier';
import { buildCompressionFilterLabels } from '../../../domain/activity/endpointClassifier';
import { type ActivityStatsSnapshot, resolveActivitySummaryMetrics } from '../../../domain/activity/activitySummary';

export interface ActivityTopHeaderProps {
  hasPageData: boolean;
  totalCount: number;
  isLoading: boolean;
  loadError: boolean;
  retentionLabel: string;
  isAllLogsConfirmedEmpty: boolean;
  isPrivacyMode: boolean;
  s: I18nDictionary;
  onClearLogs: () => void;
  onTogglePrivacyMode: () => void;
}

/** 1. 顶部大标题、保留期元信息与全局操作 */
export const ActivityTopHeader: React.FC<ActivityTopHeaderProps> = ({
  hasPageData,
  totalCount,
  isLoading,
  loadError,
  retentionLabel,
  isAllLogsConfirmedEmpty,
  isPrivacyMode,
  s,
  onClearLogs,
  onTogglePrivacyMode,
}) => (
  <PageHeader
    title={s.activityPageTitle}
    badge={
      <div className="flex items-center gap-2.5 shrink-0">
        <span className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] px-2.5 py-0.5 text-sm font-semibold tabular-nums text-[var(--studio-text-accent)] font-mono">
          {hasPageData ? totalCount : isLoading || loadError ? '—' : 0}
        </span>
        <StudioTooltip position="below" text={s.activityRetentionHint}>
          <span className="hidden md:inline-flex items-center gap-1 text-xs font-medium text-[var(--studio-text-tertiary)] whitespace-nowrap cursor-help">
            <Clock size={12.5} className="text-[var(--studio-text-muted)] shrink-0" />
            <span>{retentionLabel}</span>
          </span>
        </StudioTooltip>
      </div>
    }
    actions={
      <>
        <StudioTooltip
          position="below"
          text={isAllLogsConfirmedEmpty ? s.activityClearLogsEmptyHint : s.activityClearLogsButton}
        >
          <button
            type="button"
            disabled={isAllLogsConfirmedEmpty}
            onClick={onClearLogs}
            className={`flex h-8 items-center gap-1.5 rounded-xl border border-transparent px-2.5 text-xs font-medium transition-colors ${
              isAllLogsConfirmedEmpty
                ? 'opacity-40 cursor-not-allowed text-[var(--studio-text-muted)]'
                : 'cursor-pointer text-[var(--studio-text-tertiary)] hover:border-[var(--studio-badge-error-border)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-text-error)] active:scale-95'
            }`}
          >
            <Trash2 size={13.5} className="shrink-0" />
            <span>{s.activityClearLogsButton}</span>
          </button>
        </StudioTooltip>

        <StudioTooltip
          position="below"
          text={
            isPrivacyMode
              ? (s.privacyModeTooltipOn || '退出隐私模式（显示完整项目、会话与账号）')
              : (s.privacyModeTooltipOff || '开启隐私脱敏模式（脱敏项目、会话与账号，方便截图分享）')
          }
        >
          <button
            type="button"
            onClick={onTogglePrivacyMode}
            className={`flex h-8 items-center gap-1.5 rounded-xl border px-2.5 text-xs font-semibold transition-all cursor-pointer active:scale-95 ${
              isPrivacyMode
                ? 'bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] border-[var(--studio-badge-active-border)] shadow-2xs hover:bg-[var(--studio-badge-active-hover-bg)]'
                : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]'
            }`}
          >
            {isPrivacyMode ? (
              <EyeOff size={14} className="text-[var(--studio-badge-active-fg)] shrink-0" />
            ) : (
              <Eye size={14} className="shrink-0" />
            )}
            <span>{isPrivacyMode ? (s.privacyModeOn || '隐私模式已开') : (s.privacyModeOff || '开启隐私模式')}</span>
          </button>
        </StudioTooltip>
      </>
    }
    className="-mx-4 px-4 pt-4 pb-0 sm:-mx-5 sm:px-5"
  />
);

export interface ActivitySummaryStripProps {
  stats: ActivityStatsSnapshot;
  timeRange: string;
  customRange: CustomDateRange | null;
  searchTerm: string;
  filter: ActivityFilterState;
  autoScroll: boolean;
  followsNow: boolean;
  currentPage: number;
  density: ActivityListDensity;
  listMode: ActivityListMode;
  s: I18nDictionary;
  onTimeRangeChange: (next: string) => void;
  onSearchTermChange: (val: string) => void;
  onOpenFilterDialog: () => void;
  onToggleAutoScroll: () => void;
  onOpenLatencyStats: () => void;
  setFilter: React.Dispatch<React.SetStateAction<ActivityFilterState>>;
  onDensityChange: (density: ActivityListDensity) => void;
  onListModeChange: (mode: ActivityListMode) => void;
}

/** 2. 顶栏控制台与延迟/缓存汇总条 */
export const ActivitySummaryStrip: React.FC<ActivitySummaryStripProps> = ({
  stats,
  timeRange,
  customRange,
  searchTerm,
  filter,
  autoScroll,
  followsNow,
  currentPage,
  density,
  listMode,
  s,
  onTimeRangeChange,
  onSearchTermChange,
  onOpenFilterDialog,
  onToggleAutoScroll,
  onOpenLatencyStats,
  setFilter,
  onDensityChange,
  onListModeChange,
}) => {
  const {
    ttftSplit,
    durationSplit,
    exactP50,
    exactSamples,
    estimatedP50,
    estimatedSamples,
    tpsIsEstimated,
    tpsSampleCount,
    e2eTps,
    e2eSamples,
    tpsValue,
    cacheAvailable,
  } = resolveActivitySummaryMetrics(stats);

  return (
    <ActivityMasterHeader
      timeRange={timeRange}
      customRange={customRange}
      onTimeRangeChange={onTimeRangeChange}
      searchTerm={searchTerm}
      onSearchTermChange={onSearchTermChange}
      filter={filter}
      onOpenFilterDialog={onOpenFilterDialog}
      autoScroll={autoScroll}
      canAutoScroll={followsNow}
      isFirstPage={currentPage === 1}
      onToggleAutoScroll={onToggleAutoScroll}
      latencyStrip={
        <ActivityLatencyStrip
          stats={stats}
          ttftSplit={ttftSplit}
          tpsValue={tpsValue}
          tpsIsEstimated={tpsIsEstimated}
          tpsSampleCount={tpsSampleCount}
          exactP50={exactP50}
          exactSamples={exactSamples}
          estimatedP50={estimatedP50}
          estimatedSamples={estimatedSamples}
          e2eTps={e2eTps}
          e2eSamples={e2eSamples}
          durationSplit={durationSplit}
          cacheAvailable={cacheAvailable}
          onOpenLatencyStats={onOpenLatencyStats}
          s={s}
        />
      }
      stats={stats}
      setFilter={setFilter}
      density={density}
      onDensityChange={onDensityChange}
      listMode={listMode}
      onListModeChange={onListModeChange}
      s={s}
    />
  );
};

export interface ActivityActiveFilterChipsProps {
  searchTerm: string;
  filter: ActivityFilterState;
  total: number;
  language: string;
  s: I18nDictionary;
  onClearSearch: () => void;
  setFilter: React.Dispatch<React.SetStateAction<ActivityFilterState>>;
  onResetAll: () => void;
}

const FilterChip: React.FC<{ label: string; onClear: () => void }> = ({ label, onClear }) => (
  <button
    onClick={onClear}
    className="inline-flex items-center gap-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-primary)_32%,var(--md-sys-color-outline-variant))] bg-[var(--md-sys-color-surface)] px-2.5 py-0.5 text-xs font-medium text-[var(--studio-text-secondary)] cursor-pointer transition-all duration-150 active:scale-[0.98] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_55%,transparent)] hover:text-[var(--studio-text-primary)]"
  >
    <span>{label}</span>
    <X size={11} className="text-[var(--studio-text-tertiary)]" />
  </button>
);

/** 3. 活跃筛选标签栏 */
export const ActivityActiveFilterChips: React.FC<ActivityActiveFilterChipsProps> = ({
  searchTerm,
  filter,
  total,
  language,
  s,
  onClearSearch,
  setFilter,
  onResetAll,
}) => {
  const statusLabels: Record<string, string> = {
    success: s.activityFilterSuccess,
    failed: s.activityFilterFailedStatus,
    pending: s.activityPending,
    retried: s.activityFilterRetried,
  };
  const routeLabel = (key: string) =>
    key === '__official_passthrough__'
      ? s.activityPassthrough
      : key === '__unknown_provider__'
        ? s.activityUnknownProvider
        : key;

  const compLabels = buildCompressionFilterLabels(language === 'en-US');

  return (
    <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--md-sys-color-outline-variant)]/65 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_26%,var(--md-sys-color-surface))] px-3.5 py-1.5 shrink-0">
      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
        {searchTerm.trim() && (
          <FilterChip label={`搜索: ${searchTerm.trim()}`} onClear={onClearSearch} />
        )}
        {filter.onlyAiChat && (
          <FilterChip
            label="仅 AI 对话"
            onClear={() => setFilter((prev) => ({ ...prev, onlyAiChat: false }))}
          />
        )}
        {filter.clients.length > 0 && (
          <FilterChip
            label={
              filter.clients.length === 1
                ? classifyClientSource(filter.clients[0]).label
                : `客户端 (${filter.clients.length})`
            }
            onClear={() => setFilter((prev) => ({ ...prev, clients: [] }))}
          />
        )}
        {filter.statuses.length > 0 && (
          <FilterChip
            label={
              filter.statuses.length === 1
                ? statusLabels[filter.statuses[0]] || filter.statuses[0]
                : `状态 (${filter.statuses.length})`
            }
            onClear={() => setFilter((prev) => ({ ...prev, statuses: [] }))}
          />
        )}
        {filter.routes.length > 0 && (
          <FilterChip
            label={
              filter.routes.length === 1 ? routeLabel(filter.routes[0]) : `路由 (${filter.routes.length})`
            }
            onClear={() => setFilter((prev) => ({ ...prev, routes: [] }))}
          />
        )}
        {filter.endpoints.length > 0 && (
          <FilterChip
            label={
              filter.endpoints.length === 1
                ? filter.endpoints[0]
                : `接口 (${filter.endpoints.length})`
            }
            onClear={() => setFilter((prev) => ({ ...prev, endpoints: [] }))}
          />
        )}
        {filter.compressionStates.length > 0 && (
          <FilterChip
            label={
              filter.compressionStates.length === 1
                ? compLabels[filter.compressionStates[0]] || filter.compressionStates[0]
                : `${s.activityFilterCompressionStates} (${filter.compressionStates.length})`
            }
            onClear={() => setFilter((prev) => ({ ...prev, compressionStates: [] }))}
          />
        )}
      </div>
      <div className="flex shrink-0 items-center gap-3 text-xs text-[var(--md-sys-color-on-surface-variant)]">
        <span>匹配 {total} 条</span>
        <button
          onClick={onResetAll}
          className="font-semibold text-[var(--studio-text-accent)] cursor-pointer"
        >
          重置全部
        </button>
      </div>
    </div>
  );
};

export interface ActivityPaginationBarProps {
  total: number;
  currentPage: number;
  totalPages: number;
  pageSize: number;
  followsNow: boolean;
  s: I18nDictionary;
  onPageChange: (nextPage: number) => void;
  onPageSizeChange: (nextSize: number) => void;
}

/** 底部完整分页器栏 */
export const ActivityPaginationBar: React.FC<ActivityPaginationBarProps> = ({
  total,
  currentPage,
  totalPages,
  pageSize,
  followsNow,
  s,
  onPageChange,
  onPageSizeChange,
}) => (
  <div className="flex items-center justify-between pt-2.5 pb-6 border-t border-[var(--md-sys-color-outline-variant)]/70 text-xs text-[var(--studio-text-secondary)] font-medium">
    <div>
      共 <strong className="text-[var(--studio-text-primary)] font-mono font-bold">{total}</strong> 条
      {currentPage > 1 && (
        <button
          onClick={() => onPageChange(1)}
          className="ml-2.5 inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-semibold text-[var(--studio-text-accent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)] cursor-pointer transition-colors"
        >
          <Zap size={12} />
          {followsNow ? s.activityBackToLive : s.activityBackToFirstPage}
        </button>
      )}
    </div>

    <div className="flex items-center space-x-4">
      <div className="flex items-center space-x-1.5">
        {[20, 50, 100].map((sz) => (
          <button
            key={sz}
            onClick={() => onPageSizeChange(sz)}
            className={`px-2.5 py-0.5 rounded-md text-xs font-mono transition-colors cursor-pointer ${
              pageSize === sz
                ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_70%,transparent)] text-[var(--md-sys-color-on-primary-container)] font-bold border border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)]'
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
          onClick={() => onPageChange(Math.max(1, currentPage - 1))}
          className="p-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer transition-colors"
        >
          <ChevronLeft size={14} />
        </button>
        <span className="font-mono text-[var(--studio-text-primary)] font-semibold text-xs">
          {currentPage} / {totalPages}
        </span>
        <button
          disabled={currentPage >= totalPages}
          onClick={() => onPageChange(Math.min(totalPages, currentPage + 1))}
          className="p-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer transition-colors"
        >
          <ChevronRight size={14} />
        </button>
      </div>
    </div>
  </div>
);

/** 加载失败告警条 */
export const ActivityLoadErrorBanner: React.FC<{
  s: I18nDictionary;
  onRetry: () => void;
}> = ({ s, onRetry }) => (
  <div
    role="alert"
    className="flex shrink-0 items-center justify-between gap-3 rounded-lg border border-[var(--md-sys-color-error)]/30 bg-[var(--md-sys-color-error-container)]/40 px-4 py-2 text-xs text-[var(--md-sys-color-on-error-container)]"
  >
    <span>{s.activityLoadFailed}</span>
    <button
      type="button"
      onClick={onRetry}
      className="shrink-0 cursor-pointer font-semibold underline"
    >
      {s.activityRetryQuery}
    </button>
  </div>
);

/** 空列表与加载中骨架占位状态 */
export const ActivityEmptyState: React.FC<{
  isLoading: boolean;
  hasActiveQuery: boolean;
  timeRange: string;
  s: I18nDictionary;
}> = ({ isLoading, hasActiveQuery, timeRange, s }) => {
  if (isLoading) {
    return (
      <div
        role="status"
        aria-label={s.activityLoadingLogs}
        className="rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[var(--md-sys-color-surface)] shadow-2xs overflow-hidden"
      >
        <div className="flex items-center px-4 py-2 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_34%,var(--md-sys-color-surface))] border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] text-xs font-medium text-[var(--studio-text-tertiary)]">
          <span>{s.activityLoadingLogs}</span>
        </div>
        <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]">
          {Array.from({ length: 6 }, (_, idx) => (
            <div key={idx} className="flex items-center justify-between gap-4 px-4 h-[46px]">
              <div className="flex items-center gap-3 min-w-0 flex-1">
                <div className="studio-skeleton-shimmer h-3.5 w-14 rounded-full shrink-0" />
                <div className="studio-skeleton-shimmer h-5 w-20 rounded-md shrink-0" />
                <div className="studio-skeleton-shimmer h-3.5 w-44 max-w-[35%] rounded-full" />
                <div className="studio-skeleton-shimmer hidden sm:block h-3.5 w-32 rounded-full" />
              </div>
              <div className="flex items-center gap-4 shrink-0">
                <div className="studio-skeleton-shimmer h-3.5 w-12 rounded-full" />
                <div className="studio-skeleton-shimmer h-3.5 w-14 rounded-full" />
                <div className="studio-skeleton-shimmer h-4 w-12 rounded-full" />
              </div>
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] py-16 text-[var(--md-sys-color-on-surface-variant)]">
      {hasActiveQuery ? (
        <SearchX size={36} className="stroke-[1.5] opacity-60" />
      ) : (
        <Clock size={36} className="stroke-[1.5] opacity-60" />
      )}
      <div className="text-sm font-medium" role="status">
        {hasActiveQuery
          ? s.activityNoMatchingLogs
          : timeRange !== 'all'
            ? s.activityTimeRangeEmpty
            : s.activityEmpty}
      </div>
      <div className="text-xs text-[var(--studio-text-muted)]">
        {hasActiveQuery || timeRange !== 'all'
          ? s.activityTimeRangeEmptyDesc
          : s.activityEmptyDesc}
      </div>
    </div>
  );
};

export * from '../../../domain/activity/activitySummary';

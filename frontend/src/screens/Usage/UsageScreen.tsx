import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import refresh from 'react-useanimations/lib/refresh';
import { StudioIconButton } from '../../components/StudioIconButton';
import { Calendar, ChevronDown, RefreshCw } from 'lucide-react';
import { StudioApi } from '../../ipc/bindings';
import { UsageTrendChart } from './components/UsageTrendChart';
import { UsageHeatmapCard } from './components/UsageHeatmapCard';
import { UsageKpiGrid } from './components/UsageKpiGrid';
import { UsageDashboardSkeleton } from './components/UsageDashboardSkeleton';
import { StudioDateRangePicker } from '../../components/StudioDateRangePicker';
import { TopModelsBreakdownCard } from './components/TopModelsBreakdownCard';
import { UsageMultiFilterMenu } from './components/UsageMultiFilterMenu';
import type { UsageStats, DailyUsageBucket } from '../../types';
import { formatLocalDateISO, getHeatmapStartDate } from './lib/heatmapGrid';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { StudioSegmented } from '../../components/StudioSegmented';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioChipTrigger,
} from '../../components/StudioMenu';
import { StudioTooltip } from '../../components/StudioTooltip';
import { useTranslation, type I18nDictionary } from '../../i18n';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';
import { useUsageStore } from '../../stores/useUsageStore';
import { formatShortDate } from './lib/usageNumberFormatter';
import {
  UsageStatsController,
  usageQueryKey,
  resolveUsageDisplayState,
  type UsageDisplaySnapshot,
} from './lib/usageStatsController';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';

/**
 * 后端 GetUsageStats 返回的扩展统计。
 *
 * mygo 绑定（src/mygo.ts）的 `UsageStats` 已含成本下界、命中率、
 * 模型/来源聚合与 CNY 汇率等全部扩展字段，这里直接复用同一类型，
 * 避免与生成类型产生可选性冲突（旧写法曾继承自 wails legacy 绑定）。
 */
type UsageStatsExt = UsageStats;

// 来源客户端选项（不含 'all'，全部态由 UsageMultiFilterMenu 头部统一承载）
const SOURCE_OPTIONS = [
  { key: 'standalone', labelKey: 'usageSourceApp', defaultLabel: 'Antigravity App' },
  { key: 'ide', labelKey: 'usageSourceIde', defaultLabel: 'Antigravity IDE' },
  { key: 'cli', labelKey: 'usageSourceCli', defaultLabel: 'Antigravity CLI' },
  { key: 'vscode', labelKey: 'usageSourceVsCode', defaultLabel: 'VS Code' },
] as const;

const AUTO_REFRESH_INTERVALS = [0, 5, 10, 30, 60];

const sharedUsageStatsController = new UsageStatsController((query, force) =>
  force
    ? StudioApi.refreshUsageStats(query.timeRange, query.custom, query.filter)
    : StudioApi.getUsageStats(query.timeRange, query.custom, query.filter)
);

// 52 周热力图独立控制器：仅调用 getUsageStats（不重复触发全盘 refresh），随筛选条件自动拉取日级桶
const sharedHeatmapStatsController = new UsageStatsController((query) =>
  StudioApi.getUsageStats(query.timeRange, query.custom, query.filter)
);

export function preloadDefaultUsageStats(): void {
  if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
  const st = useUsageStore.getState();
  const sourcesAll = st.selectedSources.includes('all') || st.selectedSources.length === 0;
  const modelsAll = st.selectedModels.includes('all') || st.selectedModels.length === 0;
  const filter =
    sourcesAll && modelsAll
      ? null
      : {
          sources: sourcesAll ? [] : st.selectedSources,
          models: modelsAll ? [] : st.selectedModels,
        };
  void sharedUsageStatsController
    .preload({ timeRange: st.timeRange, custom: st.customRange, filter })
    .finally(() => {
      useUsageStore.getState().setLastFinishedAt(Date.now());
    });
}

function formatAutoRefreshOption(sec: number, isEnglish: boolean, s: I18nDictionary): string {
  if (sec === 0) return s.usageAutoRefreshOff || '停用';
  if (sec < 60) return isEnglish ? `${sec}s` : `${sec} 秒`;
  const mins = Math.round(sec / 60);
  return isEnglish ? `${mins}m` : `${mins} 分钟`;
}

export const UsageScreen: React.FC = () => {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';

  // 当前暗色模式（实时感知系统 prefers-color-scheme 切换）
  const isDark = useIsDarkTheme();

  // 时间区间与模型/来源多选筛选条件（提升至 useUsageStore，切页期间保留）
  const timeRange = useUsageStore((st) => st.timeRange);
  const setTimeRange = useUsageStore((st) => st.setTimeRange);
  const customRange = useUsageStore((st) => st.customRange);
  const setCustomRange = useUsageStore((st) => st.setCustomRange);
  const selectedModels = useUsageStore((st) => st.selectedModels);
  const setSelectedModels = useUsageStore((st) => st.setSelectedModels);
  const toggleModel = useUsageStore((st) => st.toggleModel);
  const toggleModelsBatch = useUsageStore((st) => st.toggleModelsBatch);
  const selectedSources = useUsageStore((st) => st.selectedSources);
  const setSelectedSources = useUsageStore((st) => st.setSelectedSources);
  const toggleSource = useUsageStore((st) => st.toggleSource);
  const knownModelNames = useUsageStore((st) => st.knownModelNames);
  const rememberModels = useUsageStore((st) => st.rememberModels);

  const [showDatePicker, setShowDatePicker] = useState<boolean>(false);
  const [showModelDropdown, setShowModelDropdown] = useState<boolean>(false);
  const [showSourceDropdown, setShowSourceDropdown] = useState<boolean>(false);

  const statsController = sharedUsageStatsController;
  const [usageView, setUsageView] = useState(() => statsController.getView());
  const heatmapController = sharedHeatmapStatsController;
  const [heatmapView, setHeatmapView] = useState(() => heatmapController.getView());
  const [localDayKey, setLocalDayKey] = useState(() => formatLocalDateISO(new Date()));
  const isPageVisible = usePageVisibility();

  // 定时自动刷新状态机（默认 60 秒，状态提升至 useUsageStore 避免切页后被重置）
  const autoRefreshInterval = useUsageStore((st) => st.autoRefreshInterval);
  const setAutoRefreshInterval = useUsageStore((st) => st.setAutoRefreshInterval);
  const setLastFinishedAt = useUsageStore((st) => st.setLastFinishedAt);
  const [showAutoRefreshDropdown, setShowAutoRefreshDropdown] = useState<boolean>(false);

  // 一体化滑动时间切换指示器
  const timePresets = useMemo(() => {
    let customLabel: string = s.usageTimeRangeCustom || '日期选择';
    if (customRange?.start_date) {
      const startFmt = formatShortDate(customRange.start_date, isEnglish);
      const endFmt =
        customRange.follow_now || !customRange.end_date
          ? s.usagePresetToday || '今天'
          : formatShortDate(customRange.end_date, isEnglish);
      customLabel = `${startFmt}~${endFmt}`;
    }
    return [
      { value: 'today', label: s.usagePresetToday || '今天' },
      { value: '1d', label: s.usagePreset1Day || '1 天' },
      { value: '7d', label: s.usagePreset7Days || '7 天' },
      { value: '14d', label: s.usagePreset14Days || '14 天' },
      { value: '30d', label: s.usagePreset30Days || '30 天' },
      {
        value: 'custom',
        label: customLabel,
        icon: <Calendar size={13} />,
        trailingIcon: <ChevronDown size={12} />,
      },
    ];
  }, [customRange, s, isEnglish]);

  // 组装后端筛选条件：全部来源 & 全部模型时传 null（后端不过滤）
  const usageFilter = useMemo(() => {
    const sourcesAll = selectedSources.includes('all') || selectedSources.length === 0;
    const modelsAll = selectedModels.includes('all') || selectedModels.length === 0;
    if (sourcesAll && modelsAll) return null;
    return {
      sources: sourcesAll ? [] : selectedSources,
      models: modelsAll ? [] : selectedModels,
    };
  }, [selectedSources, selectedModels]);

  const query = useMemo(
    () => ({ timeRange, custom: customRange, filter: usageFilter }),
    [timeRange, customRange, usageFilter]
  );
  const queryKey = usageQueryKey(query);
  const lastDisplayRef = useRef<UsageDisplaySnapshot | null>(null);
  const { stats, chartTimeRange, loadError, isLoading, nextDisplay } = resolveUsageDisplayState(
    queryKey,
    timeRange,
    usageView,
    statsController.peek(queryKey),
    isPageVisible,
    lastDisplayRef.current
  );
  lastDisplayRef.current = nextDisplay;

  useEffect(() => {
    if (stats?.available_models && stats.available_models.length > 0) {
      rememberModels(stats.available_models);
    }
  }, [stats?.available_models, rememberModels]);

  const heatmapAnchorDate = useMemo(() => new Date(`${localDayKey}T12:00:00`), [localDayKey]);
  const heatmapStartDate = useMemo(
    () => getHeatmapStartDate(heatmapAnchorDate, 52),
    [heatmapAnchorDate]
  );
  const heatmapQuery = useMemo(
    () => ({
      timeRange: 'custom',
      custom: {
        start_date: heatmapStartDate,
        end_date: '',
        start_time: '00:00',
        end_time: '',
        follow_now: true,
      },
      filter: usageFilter,
    }),
    [heatmapStartDate, usageFilter]
  );
  const heatmapQueryKey = usageQueryKey(heatmapQuery);
  const lastHeatmapDisplayRef = useRef<UsageDisplaySnapshot | null>(null);
  const {
    stats: heatmapStats,
    loadError: heatmapLoadError,
    isLoading: isHeatmapLoading,
    nextDisplay: nextHeatmapDisplay,
  } = resolveUsageDisplayState(
    heatmapQueryKey,
    'custom',
    heatmapView,
    heatmapController.peek(heatmapQueryKey),
    isPageVisible,
    lastHeatmapDisplayRef.current
  );
  lastHeatmapDisplayRef.current = nextHeatmapDisplay;

  const fetchStats = useCallback(
    async (force = false) => {
      try {
        const today = formatLocalDateISO(new Date());
        setLocalDayKey((prev) => (prev === today ? prev : today));
        await statsController.request(query, force);
        if (force && isPageVisible) {
          await heatmapController.request(heatmapQuery, true);
        }
      } finally {
        setLastFinishedAt(Date.now());
      }
    },
    [statsController, heatmapController, query, heatmapQuery, isPageVisible, setLastFinishedAt]
  );

  const retryHeatmap = useCallback(() => {
    void heatmapController.request(heatmapQuery, true);
  }, [heatmapController, heatmapQuery]);

  useEffect(() => {
    statsController.connect(setUsageView);
    heatmapController.connect(setHeatmapView);
    return () => {
      statsController.disconnect(setUsageView);
      heatmapController.disconnect(setHeatmapView);
    };
  }, [statsController, heatmapController]);

  useEffect(() => {
    statsController.setVisible(isPageVisible);
    heatmapController.setVisible(isPageVisible);
    if (isPageVisible) {
      const today = formatLocalDateISO(new Date());
      setLocalDayKey((prev) => (prev === today ? prev : today));
    } else {
      setShowModelDropdown(false);
      setShowSourceDropdown(false);
      setShowAutoRefreshDropdown(false);
    }
  }, [statsController, heatmapController, isPageVisible]);

  useEffect(() => {
    if (isPageVisible) void fetchStats();
  }, [fetchStats, queryKey, isPageVisible]);

  useEffect(() => {
    if (isPageVisible) void heatmapController.request(heatmapQuery);
  }, [heatmapController, heatmapQuery, heatmapQueryKey, isPageVisible]);

  // Cached summaries still validate prices on every entry/switch; hidden pages stop polling.
  // 定时自动刷新时传入 force=true，调用 refreshUsageStats 绕过 60s 内存缓存与扫描间隔以获取真实增量。
  // 必须返回 Promise 确保在上一轮刷新完成后才开始计时；可见时智能对比上次完成时刻，不足周期时计算剩余时间补齐。
  useVisibilityAwarePolling(
    isPageVisible,
    () => fetchStats(true),
    autoRefreshInterval * 1000,
    {
      getLastFinishedAt: () =>
        statsController.isBusy() ? Date.now() : useUsageStore.getState().lastFinishedAt,
      onPollFinished: (ts) => setLastFinishedAt(ts),
    }
  );

  // 模型筛选项（保留已选但在当前区间暂为 0 calls 的模型，避免切时间段后无法单独取消）
  const modelFilterOptions = useMemo(() => {
    const avail = stats?.available_models ?? [];
    const availIds = new Set(avail.map((m) => m.id));
    const missingSelected = selectedModels
      .filter((id) => id !== 'all' && !availIds.has(id))
      .map((id) => ({
        id,
        label: knownModelNames[id] || id,
        trailingText: '0 calls',
      }));
    const current = avail.map((m) => ({
      id: m.id,
      label: m.display_name || m.id,
      trailingText: m.call_count > 0 ? `${m.call_count} calls` : '0 calls',
    }));
    return [...missingSelected, ...current];
  }, [stats?.available_models, selectedModels, knownModelNames]);

  const allModelsTrailingText = useMemo(() => {
    const total = (stats?.available_models ?? []).reduce((sum, m) => sum + (m.call_count || 0), 0);
    return total > 0 ? `${total} calls` : null;
  }, [stats?.available_models]);

  const sourceFilterOptions = useMemo(
    () =>
      SOURCE_OPTIONS.map((opt) => ({
        id: opt.key,
        label: s[opt.labelKey] || opt.defaultLabel,
      })),
    [s]
  );

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 1. 顶部固定吸顶区（PageHeader + 一体化浮岛顶栏，支持原生窗口拖拽与双击最大化） */}
      <div className="shrink-0 px-8 pt-5 pb-2 space-y-3 z-20">
        {/* A. 顶部主标题行 */}
        <div
          className="flex items-center justify-between app-region-drag cursor-default"
          data-app-region="drag"
          style={dragRegionStyle}
        >
          <h1
            className="text-2xl font-bold tracking-tight"
            style={{ color: 'var(--studio-text-accent, #075985)' }}
          >
            {s.navUsage || '用量'}
          </h1>
        </div>

        {/* B. 现代毛玻璃浮岛顶栏操作栏 (与 AccountsScreen、ModelsScreen 统一使用 StudioGlassSurface) */}
        <StudioGlassSurface
          className="flex items-center justify-between p-1.5"
          style={noDragStyle}
        >
          {/* 左侧：一体化平滑滑动时间选择器 (StudioSegmented) */}
          <StudioSegmented<string>
            size="md"
            value={timeRange}
            onChange={(key) => {
              if (key === 'custom') {
                setShowDatePicker(true);
              } else {
                setTimeRange(key);
                setCustomRange(null);
              }
            }}
            options={timePresets}
          />

          {/* 右侧控制组：模型多选筛选 + 来源多选筛选 + 自动刷新 + 刷新按钮 */}
          <div className="flex items-center gap-2">
            {/* 1. 模型多选筛选下拉 */}
            <UsageMultiFilterMenu
              allLabel={s.usageModelAll || '全部模型'}
              allTrailingText={allModelsTrailingText}
              tooltip={s.usageFilterModelTooltip || '按调用的 AI 模型筛选用量'}
              options={modelFilterOptions}
              selectedIds={selectedModels}
              onToggle={toggleModel}
              onToggleBatch={toggleModelsBatch}
              onReset={() => setSelectedModels(['all'])}
              open={showModelDropdown}
              onOpenChange={(next) => {
                setShowModelDropdown(next);
                if (next) {
                  setShowSourceDropdown(false);
                  setShowAutoRefreshDropdown(false);
                }
              }}
              minWidth={260}
            />

            {/* 2. 来源多选筛选下拉 */}
            <UsageMultiFilterMenu
              allLabel={s.usageSourceAll || '全部来源'}
              tooltip={s.usageFilterSourceTooltip || '按客户端来源筛选用量'}
              options={sourceFilterOptions}
              selectedIds={selectedSources}
              onToggle={toggleSource}
              onReset={() => setSelectedSources(['all'])}
              open={showSourceDropdown}
              onOpenChange={(next) => {
                setShowSourceDropdown(next);
                if (next) {
                  setShowModelDropdown(false);
                  setShowAutoRefreshDropdown(false);
                }
              }}
              minWidth={196}
            />

            {/* 3. 定时自动刷新下拉 */}
            <div className="relative">
              <StudioTooltip text={s.usageAutoRefreshTooltip || '设置用量大盘自动刷新频率'}>
                <StudioChipTrigger
                  height={32}
                  active={autoRefreshInterval > 0}
                  onClick={() => {
                    setShowAutoRefreshDropdown((v) => {
                      const next = !v;
                      if (next) {
                        setShowModelDropdown(false);
                        setShowSourceDropdown(false);
                      }
                      return next;
                    });
                  }}
                >
                  <span className="flex items-center gap-1.5">
                    {autoRefreshInterval > 0 && (
                      <RefreshCw
                        size={12}
                        className={`shrink-0 ${isLoading ? 'animate-spin text-[var(--md-sys-color-primary,#0284C7)]' : ''}`}
                      />
                    )}
                    <span>
                      {formatAutoRefreshOption(autoRefreshInterval, isEnglish, s)}
                    </span>
                  </span>
                </StudioChipTrigger>
              </StudioTooltip>

              <StudioDropdownMenu
                open={showAutoRefreshDropdown}
                onClose={() => setShowAutoRefreshDropdown(false)}
                align="right"
                minWidth={130}
              >
                {AUTO_REFRESH_INTERVALS.map((sec) => (
                  <StudioDropdownMenuItem
                    key={sec}
                    text={formatAutoRefreshOption(sec, isEnglish, s)}
                    isSelected={autoRefreshInterval === sec}
                    onClick={() => {
                      setAutoRefreshInterval(sec);
                      setShowAutoRefreshDropdown(false);
                      if (sec > 0) void fetchStats(true);
                    }}
                  />
                ))}
              </StudioDropdownMenu>
            </div>

            {/* 4. 手动即时刷新按钮 */}
            <StudioIconButton
              variant="outlined"
              size={32}
              animationSize={16}
              animation={refresh}
              playing={isLoading}
              disabled={isLoading}
              tooltip={s.usageRefreshAction}
              onClick={() => {
                if (!isLoading) void fetchStats(true);
              }}
              strokeColor={
                isLoading
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--studio-icon-base, #334155)'
              }
              icon={
                <RefreshCw
                  size={14}
                  className={`shrink-0 ${isLoading ? 'animate-spin text-[var(--md-sys-color-primary,#0284C7)]' : ''}`}
                />
              }
              className="rounded-lg transition-all duration-150 hover:border-[var(--md-sys-color-primary,#0284C7)] hover:text-[var(--md-sys-color-primary,#0284C7)]"
              style={{
                height: 32,
                width: 32,
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 80%, transparent)',
                borderColor: isLoading
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--md-sys-color-outline-variant, #CBD5E1)',
              }}
            />
          </div>
        </StudioGlassSurface>
        {loadError !== null && (
          <div role="alert" className="rounded-xl border border-[var(--md-sys-color-error)] bg-[var(--md-sys-color-error-container)] p-3 text-sm text-[var(--md-sys-color-on-error-container)]">
            <p className="font-semibold">{s.usageRefreshFailedNotice}</p>
            <p className="mt-1 text-xs">{s.usageRefreshFailedHint}</p>
            {loadError && <p className="mt-1 max-h-24 overflow-y-auto break-words whitespace-pre-wrap text-xs select-text">{loadError}</p>}
          </div>
        )}
      </div>

      {/* 2. 独立内部平滑滚动区 (仅滚动大盘卡片列表，下滑时卡片穿入吸顶栏下方) */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0 space-y-4" aria-busy={isLoading}>
        {isLoading && !stats ? (
          <UsageDashboardSkeleton />
        ) : stats ? (
          <>
            {/* A. Hero KPI 看板 (总 Token / total tokens、副面板、三指标卡、多维色彩构成条与图例) */}
            <UsageKpiGrid stats={stats} isDark={isDark} />

            {/* B. 每日/每小时消耗走势平滑面积图 */}
            <UsageTrendChart
              buckets={((stats?.daily_buckets ?? []) as DailyUsageBucket[])}
              isDark={isDark}
              timeRange={chartTimeRange}
              costsIncomplete={!stats || stats.cost_lower_bound || stats.unpriced_calls > 0 || stats.unpriced_tokens > 0 || stats.uncertain_calls > 0}
            />

            {/* B2. 过去 52 周 GitHub 风格日历热力图 */}
            <UsageHeatmapCard
              buckets={((heatmapStats?.daily_buckets ?? []) as DailyUsageBucket[])}
              isDark={isDark}
              isLoading={isHeatmapLoading && !heatmapStats}
              error={heatmapLoadError}
              isFiltered={Boolean(usageFilter?.models?.length || usageFilter?.sources?.length)}
              onRetry={retryHeatmap}
              now={heatmapAnchorDate}
            />

            {/* C. 热门模型消耗排行榜 */}
            <TopModelsBreakdownCard
              buckets={stats?.model_buckets ?? []}
              cnyRate={(stats as UsageStatsExt | null)?.cny_rate ?? 7.25}
              isDark={isDark}
            />
          </>
        ) : null}
      </div>

      {/* 3. 复合型日期与时间范围选择面板弹窗 (1:1 对齐 CMP UsageScreen.kt:385 根节点弹窗) */}
      <StudioDateRangePicker
        open={showDatePicker}
        initial={customRange}
        onSelectPreset={(key) => {
          setTimeRange(key);
          setCustomRange(null);
          setShowDatePicker(false);
        }}
        onConfirm={(range) => {
          setCustomRange(range);
          setTimeRange('custom');
          setShowDatePicker(false);
        }}
        onDismiss={() => setShowDatePicker(false)}
      />
    </div>
  );
};

import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import refresh from 'react-useanimations/lib/refresh';
import { StudioIconButton } from '../../components/StudioIconButton';
import { Calendar, ChevronDown, RefreshCw } from 'lucide-react';
import { StudioApi } from '../../ipc/bindings';
import type { CustomDateRange } from '../../mygo';
import { UsageTrendChart } from './components/UsageTrendChart';
import { UsageKpiGrid } from './components/UsageKpiGrid';
import { UsageDashboardSkeleton } from './components/UsageDashboardSkeleton';
import { UsageDateRangePicker } from './components/UsageDateRangePicker';
import { TopModelsBreakdownCard } from './components/TopModelsBreakdownCard';
import type { UsageStats, DailyUsageBucket } from '../../types';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { StudioSegmented } from '../../components/StudioSegmented';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioChipTrigger,
} from '../Accounts/StudioMenu';
import { StudioTooltip } from '../../components/StudioTooltip';
import { useTranslation } from '../../i18n';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { useThemeStore } from '../../stores/useThemeStore';
import { useUsageStore } from '../../stores/useUsageStore';
import { formatShortDate } from './lib/usageNumberFormatter';
import { UsageStatsController, usageQueryKey } from './lib/usageStatsController';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';

/**
 * 后端 GetUsageStats 返回的扩展统计。
 *
 * mygo 绑定（src/mygo.ts）的 `UsageStats` 已含成本下界、命中率、
 * 模型/来源聚合与 CNY 汇率等全部扩展字段，这里直接复用同一类型，
 * 避免与生成类型产生可选性冲突（旧写法曾继承自 wails legacy 绑定）。
 */
type UsageStatsExt = UsageStats;

// 来源客户端配置（1:1 对齐 CMP usageSourceXxx 词条）
const SOURCE_OPTIONS = [
  { key: 'all', labelKey: 'usageSourceAll', defaultLabel: '全部来源' },
  { key: 'standalone', labelKey: 'usageSourceApp', defaultLabel: 'Antigravity App' },
  { key: 'ide', labelKey: 'usageSourceIde', defaultLabel: 'Antigravity IDE' },
  { key: 'cli', labelKey: 'usageSourceCli', defaultLabel: 'Antigravity CLI' },
  { key: 'vscode', labelKey: 'usageSourceVsCode', defaultLabel: 'VS Code' },
];

const AUTO_REFRESH_INTERVALS = [0, 5, 10, 30, 60];

const sharedUsageStatsController = new UsageStatsController((query, force) =>
  force
    ? StudioApi.refreshUsageStats(query.timeRange, query.custom, query.filter)
    : StudioApi.getUsageStats(query.timeRange, query.custom, query.filter)
);

export function preloadDefaultUsageStats(): void {
  if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
  void sharedUsageStatsController
    .preload({ timeRange: 'today', custom: null, filter: null })
    .finally(() => {
      useUsageStore.getState().setLastFinishedAt(Date.now());
    });
}

function formatAutoRefreshOption(sec: number, isEnglish: boolean, s: any): string {
  if (sec === 0) return (s as any).usageAutoRefreshOff || '停用';
  if (sec < 60) return isEnglish ? `${sec}s` : `${sec} 秒`;
  const mins = Math.round(sec / 60);
  return isEnglish ? `${mins}m` : `${mins} 分钟`;
}

export const UsageScreen: React.FC = () => {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';

  // 当前暗色模式（对齐 OverviewScreen 的推导方式，替换原 isDark={false} 硬编码）
  const themeMode = useThemeStore((st) => st.themeMode);
  const isDark =
    themeMode === 'dark' ||
    (themeMode === 'system' &&
      typeof window !== 'undefined' &&
      Boolean(window.matchMedia?.('(prefers-color-scheme: dark)').matches));

  // 初始默认选项为"今天"（1:1 对齐 CMP UsageModels.kt:335 `UsageTimeRange.CALENDAR_TODAY`）
  const [timeRange, setTimeRange] = useState<string>('today');
  const [customRange, setCustomRange] = useState<CustomDateRange | null>(null);
  const [showDatePicker, setShowDatePicker] = useState<boolean>(false);
  const statsController = sharedUsageStatsController;
  const [usageView, setUsageView] = useState(() => statsController.getView());
  const isPageVisible = usePageVisibility();

  // 模型与来源筛选
  const [selectedModel, setSelectedModel] = useState<string>('all');
  const [selectedSources, setSelectedSources] = useState<string[]>(['all']);
  const [showModelDropdown, setShowModelDropdown] = useState<boolean>(false);
  const [showSourceDropdown, setShowSourceDropdown] = useState<boolean>(false);

  // 定时自动刷新状态机（默认 60 秒，状态提升至 useUsageStore 避免切页后被重置）
  const autoRefreshInterval = useUsageStore((st) => st.autoRefreshInterval);
  const setAutoRefreshInterval = useUsageStore((st) => st.setAutoRefreshInterval);
  const setLastFinishedAt = useUsageStore((st) => st.setLastFinishedAt);
  const [showAutoRefreshDropdown, setShowAutoRefreshDropdown] = useState<boolean>(false);

  // 一体化滑动时间切换指示器
  const timePresets = useMemo(() => {
    let customLabel = (s as any).usageTimeRangeCustom || '日期选择';
    if (customRange?.start_date) {
      const startFmt = formatShortDate(customRange.start_date, isEnglish);
      const endFmt =
        customRange.follow_now || !customRange.end_date
          ? (s as any).usagePresetToday || '今天'
          : formatShortDate(customRange.end_date, isEnglish);
      customLabel = `${startFmt}~${endFmt}`;
    }
    return [
      { value: 'today', label: (s as any).usagePresetToday || '今天' },
      { value: '1d', label: (s as any).usagePreset1Day || '1 天' },
      { value: '7d', label: (s as any).usagePreset7Days || '7 天' },
      { value: '14d', label: (s as any).usagePreset14Days || '14 天' },
      { value: '30d', label: (s as any).usagePreset30Days || '30 天' },
      {
        value: 'custom',
        label: customLabel,
        icon: <Calendar size={13} />,
        trailingIcon: <ChevronDown size={12} />,
      },
    ];
  }, [customRange, s, isEnglish]);

  // 来源多选切换（含"全部"互斥语义）
  const toggleSource = (key: string) => {
    setSelectedSources((prev) => {
      if (key === 'all') return ['all'];
      const withoutAll = prev.filter((k) => k !== 'all');
      if (withoutAll.includes(key)) {
        const next = withoutAll.filter((k) => k !== key);
        return next.length === 0 ? ['all'] : next;
      }
      return [...withoutAll, key];
    });
  };

  // 组装后端筛选条件：全部来源 / 全部模型时传 null（后端不过滤）
  // （1:1 对齐 Kotlin UsageRepository.setSelectedSources/setSelectedModel）
  const usageFilter = useMemo(() => {
    const sourcesAll = selectedSources.includes('all') || selectedSources.length === 0;
    const modelAll = selectedModel === 'all' || !selectedModel;
    if (sourcesAll && modelAll) return null;
    return {
      sources: sourcesAll ? [] : selectedSources,
      model: modelAll ? '' : selectedModel,
    };
  }, [selectedSources, selectedModel]);

  const query = useMemo(() => ({ timeRange, custom: customRange, filter: usageFilter }),
    [timeRange, customRange, usageFilter]);
  const queryKey = usageQueryKey(query);
  const matchesQuery = usageView.key === queryKey;
  const exactStats = matchesQuery ? usageView.stats : statsController.peek(queryKey);
  const lastDisplayRef = useRef<{ stats: UsageStatsExt; timeRange: string } | null>(null);
  if (exactStats) {
    lastDisplayRef.current = { stats: exactStats, timeRange };
  } else if (!isPageVisible && !usageView.loading && usageView.key === '') {
    lastDisplayRef.current = null;
  }
  const stats = exactStats ?? lastDisplayRef.current?.stats ?? null;
  const chartTimeRange = exactStats ? timeRange : (lastDisplayRef.current?.timeRange ?? timeRange);
  const loadError = matchesQuery ? usageView.error : null;
  const isLoading = !matchesQuery || usageView.loading;

  const fetchStats = useCallback(
    async (force = false) => {
      try {
        await statsController.request(query, force);
      } finally {
        setLastFinishedAt(Date.now());
      }
    },
    [statsController, query, setLastFinishedAt]
  );

  useEffect(() => {
    statsController.connect(setUsageView);
    return () => statsController.disconnect(setUsageView);
  }, [statsController]);

  useEffect(() => {
    statsController.setVisible(isPageVisible);
    if (!isPageVisible) setShowModelDropdown(false);
  }, [statsController, isPageVisible]);

  useEffect(() => {
    if (isPageVisible) void fetchStats();
  }, [fetchStats, queryKey, isPageVisible]);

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

  // 来源展示名映射
  const currentSourceLabel = useMemo(() => {
    if (selectedSources.includes('all') || selectedSources.length === 0) {
      return (s as any).usageSourceAll || '全部来源';
    }
    if (selectedSources.length === 1) {
      const match = SOURCE_OPTIONS.find((opt) => opt.key === selectedSources[0]);
      return match ? (s as any)[match.labelKey] || match.defaultLabel : selectedSources[0];
    }
    return `${(s as any).usageSourceAll || '全部来源'} (${selectedSources.length})`;
  }, [selectedSources, s]);

  // 模型展示名
  const currentModelLabel = useMemo(() => {
    if (selectedModel === 'all') return (s as any).usageModelAll || '全部模型';
    const hit = (stats?.available_models ?? []).find((m) => m.id === selectedModel);
    return hit?.display_name || selectedModel;
  }, [selectedModel, stats?.available_models, s]);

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
            style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
          >
            {(s as any).navUsage || '用量'}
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

          {/* 右侧控制组：模型筛选 + 来源筛选 + 自动刷新 + 刷新按钮 */}
          <div className="flex items-center gap-2">
            {/* 1. 模型筛选下拉 */}
            <div className="relative">
              <StudioTooltip text={(s as any).usageFilterModelTooltip || '按调用的 AI 模型筛选用量'}>
                <StudioChipTrigger
                  height={32}
                  active={selectedModel !== 'all'}
                  onClick={() => setShowModelDropdown((v) => !v)}
                >
                  <span className="max-w-[140px] truncate">{currentModelLabel}</span>
                </StudioChipTrigger>
              </StudioTooltip>

              <StudioDropdownMenu
                open={showModelDropdown}
                onClose={() => setShowModelDropdown(false)}
                align="right"
                minWidth={220}
                maxHeight={320}
              >
                <StudioDropdownMenuItem
                  text={(s as any).usageModelAll || '全部模型'}
                  isSelected={selectedModel === 'all'}
                  onClick={() => {
                    setSelectedModel('all');
                    setShowModelDropdown(false);
                  }}
                />
                {(stats?.available_models ?? []).length > 0 && <StudioMenuDivider />}
                {(stats?.available_models ?? []).map((m) => (
                  <StudioDropdownMenuItem
                    key={m.id}
                    text={m.display_name}
                    trailingText={m.call_count > 0 ? `${m.call_count} calls` : null}
                    isSelected={selectedModel === m.id}
                    onClick={() => {
                      setSelectedModel(m.id);
                      setShowModelDropdown(false);
                    }}
                  />
                ))}
              </StudioDropdownMenu>
            </div>

            {/* 2. 来源多选下拉 */}
            <div className="relative">
              <StudioTooltip text={(s as any).usageFilterSourceTooltip || '按客户端来源筛选用量'}>
                <StudioChipTrigger
                  height={32}
                  active={!selectedSources.includes('all')}
                  onClick={() => setShowSourceDropdown((v) => !v)}
                >
                  <span className="max-w-[140px] truncate">{currentSourceLabel}</span>
                </StudioChipTrigger>
              </StudioTooltip>

              <StudioDropdownMenu
                open={showSourceDropdown}
                onClose={() => setShowSourceDropdown(false)}
                align="right"
                minWidth={180}
              >
                {SOURCE_OPTIONS.map((opt, idx) => {
                  const isChecked =
                    opt.key === 'all'
                      ? selectedSources.includes('all') || selectedSources.length === 0
                      : selectedSources.includes(opt.key) && !selectedSources.includes('all');
                  return (
                    <React.Fragment key={opt.key}>
                      {idx === 1 && <StudioMenuDivider />}
                      <StudioDropdownMenuItem
                        text={(s as any)[opt.labelKey] || opt.defaultLabel}
                        showCheckSlot
                        isSelected={isChecked}
                        onClick={() => toggleSource(opt.key)}
                      />
                    </React.Fragment>
                  );
                })}
              </StudioDropdownMenu>
            </div>

            {/* 3. 定时自动刷新下拉 */}
            <div className="relative">
              <StudioTooltip text={(s as any).usageAutoRefreshTooltip || '设置用量大盘自动刷新频率'}>
                <StudioChipTrigger
                  height={32}
                  active={autoRefreshInterval > 0}
                  onClick={() => setShowAutoRefreshDropdown((v) => !v)}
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
              animationSize={14}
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
      <UsageDateRangePicker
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

import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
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
import { formatShortDate } from './lib/usageNumberFormatter';
import { dragRegionStyle, noDragStyle, handleTitleBarDoubleClick } from '../../utils/windowControls';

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
  { key: 'standalone', labelKey: 'usageSourceApp', defaultLabel: 'Antigravity 2.0' },
  { key: 'ide', labelKey: 'usageSourceIde', defaultLabel: 'Antigravity IDE' },
  { key: 'cli', labelKey: 'usageSourceCli', defaultLabel: 'Antigravity CLI' },
  { key: 'vscode', labelKey: 'usageSourceVsCode', defaultLabel: 'VS Code' },
];

const AUTO_REFRESH_INTERVALS = [0, 5, 10, 30, 60];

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
  const [stats, setStats] = useState<UsageStatsExt | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(false);
  const [isInitialLoading, setIsInitialLoading] = useState<boolean>(true);
  const statsRequest = useRef(0);
  const isPageVisible = usePageVisibility();

  // 滑动药丸指示器位置跟踪（1:1 对齐 CMP StudioSlidingTabLayout）
  const tabRefs = useRef<{ [key: string]: HTMLButtonElement | null }>({});
  const [indicatorStyle, setIndicatorStyle] = useState<{ left: number; width: number; opacity: number }>({
    left: 0,
    width: 0,
    opacity: 0,
  });

  // 模型与来源筛选
  const [selectedModel, setSelectedModel] = useState<string>('all');
  const [selectedSources, setSelectedSources] = useState<string[]>(['all']);
  const [showModelDropdown, setShowModelDropdown] = useState<boolean>(false);
  const [showSourceDropdown, setShowSourceDropdown] = useState<boolean>(false);

  // 定时自动刷新状态机（默认 60 秒，选项与 CMP 保持一致）
  const [autoRefreshInterval, setAutoRefreshInterval] = useState<number>(60);
  const [showAutoRefreshDropdown, setShowAutoRefreshDropdown] = useState<boolean>(false);

  // 一体化滑动时间切换指示器
  const timePresets = useMemo(() => {
    let customLabel = (s as any).usageTimeRangeCustom || '日期选择';
    if (timeRange === 'custom' && customRange?.start_date) {
      const startFmt = formatShortDate(customRange.start_date, isEnglish);
      const endFmt =
        customRange.follow_now || !customRange.end_date
          ? (s as any).usagePresetToday || '今天'
          : formatShortDate(customRange.end_date, isEnglish);
      customLabel = `${startFmt}~${endFmt}`;
    }
    return [
      { key: 'today', label: (s as any).usagePresetToday || '今天' },
      { key: '1d', label: (s as any).usagePreset1Day || '1 天' },
      { key: '7d', label: (s as any).usagePreset7Days || '7 天' },
      { key: '14d', label: (s as any).usagePreset14Days || '14 天' },
      { key: '30d', label: (s as any).usagePreset30Days || '30 天' },
      { key: 'custom', label: customLabel, isCustom: true },
    ];
  }, [timeRange, customRange, s, isEnglish]);

  // 监听选中的 Tab 节点几何位置，平滑移动指示器药丸（1:1 对齐 CMP StudioSlidingTabLayout）
  useEffect(() => {
    const el = tabRefs.current[timeRange];
    if (el) {
      setIndicatorStyle({
        left: el.offsetLeft,
        width: el.offsetWidth,
        opacity: 1,
      });
    }
  }, [timeRange, timePresets]);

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

  // 数据拉取核心函数（筛选变化即重新拉取，对齐 CMP 筛选态即时重聚合）
  const fetchStats = useCallback(
    async (isSilent = false) => {
      const requestId = ++statsRequest.current;
      if (!isSilent) setIsLoading(true);
      try {
        const data = await StudioApi.getUsageStats(timeRange, customRange, usageFilter);
        if (requestId !== statsRequest.current) return;
        if (data) {
          setStats(data);
        }
      } catch (err) {
        if (requestId === statsRequest.current) {
          console.error('[UsageScreen] failed to fetch usage stats:', err);
        }
      } finally {
        if (requestId === statsRequest.current) {
          setIsLoading(false);
          setIsInitialLoading(false);
        }
      }
    },
    [timeRange, customRange, usageFilter]
  );

  useEffect(() => {
    void fetchStats();
    // 筛选切换或卸载后，旧请求不能再发布数据或结束新请求的加载状态。
    return () => { statsRequest.current++; };
  }, [fetchStats]);

  // 真实运行的后台轮询定时器；页面不可见时暂停，恢复可见时先补一次。
  useVisibilityAwarePolling(isPageVisible, () => {
    void fetchStats(true);
  }, autoRefreshInterval * 1000);

  // 窗口不可见时释放聚合结果；恢复可见后由轮询 Hook 立即重拉。
  useEffect(() => {
    if (isPageVisible) return;

    statsRequest.current++;
    setStats(null);
    setIsLoading(false);
    // 保证恢复可见后的第一帧直接展示骨架屏。
    setIsInitialLoading(true);
    // 模型下拉依赖 stats.available_models，释放后必须收起，其余弹层保持原状。
    setShowModelDropdown(false);
  }, [isPageVisible]);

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
          onDoubleClick={handleTitleBarDoubleClick}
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
          {/* 左侧：一体化平滑滑动时间选择器 (1:1 对齐 CMP Material 3 StudioSlidingTabLayout) */}
          <div className="relative flex items-center p-1 rounded-xl bg-slate-100/80 dark:bg-slate-800/80 select-none">
            {/* 滑动药丸指示器 (Sliding Tab Pill) */}
            <div
              className="absolute top-1 bottom-1 rounded-lg transition-all duration-200 ease-out pointer-events-none shadow-xs"
              style={{
                left: `${indicatorStyle.left}px`,
                width: `${indicatorStyle.width}px`,
                opacity: indicatorStyle.opacity,
                backgroundColor: 'var(--md-sys-color-primary-container)',
              }}
            />

            {timePresets.map((item) => {
              const isSelected = timeRange === item.key;
              if (item.isCustom) {
                return (
                  <button
                    key={item.key}
                    ref={(el) => { tabRefs.current[item.key] = el; }}
                    type="button"
                    onClick={() => setShowDatePicker(true)}
                    className={`relative z-10 inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs transition-colors duration-200 cursor-pointer ${
                      isSelected
                        ? 'font-bold'
                        : 'font-medium text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                    }`}
                    style={
                      isSelected
                        ? { color: 'var(--md-sys-color-primary)' }
                        : undefined
                    }
                  >
                    <Calendar size={13} />
                    <span>{item.label}</span>
                    <ChevronDown size={12} />
                  </button>
                );
              }

              return (
                <button
                  key={item.key}
                  ref={(el) => { tabRefs.current[item.key] = el; }}
                  type="button"
                  onClick={() => {
                    setTimeRange(item.key);
                    setCustomRange(null);
                  }}
                  className={`relative z-10 inline-flex h-8 items-center rounded-lg px-3 text-xs transition-colors duration-200 cursor-pointer ${
                    isSelected
                      ? 'font-bold'
                      : 'font-medium text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                  }`}
                  style={
                    isSelected
                      ? { color: 'var(--md-sys-color-primary)' }
                      : undefined
                  }
                >
                  {item.label}
                </button>
              );
            })}
          </div>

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
                      <RefreshCw size={12} className="shrink-0" />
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
                    }}
                  />
                ))}
              </StudioDropdownMenu>
            </div>

            {/* 4. 手动即时刷新按钮 */}
            <StudioTooltip text="立即刷新用量统计">
              <button
                type="button"
                disabled={isLoading}
                onClick={() => fetchStats(false)}
                className={`flex h-8 w-8 items-center justify-center rounded-lg border border-slate-200/90 dark:border-slate-800 bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-300 transition-all hover:bg-black/5 dark:hover:bg-white/10 active:scale-95 cursor-pointer`}
              >
                <RefreshCw size={14} className={isLoading ? 'animate-spin text-sky-600' : ''} />
              </button>
            </StudioTooltip>
          </div>
        </StudioGlassSurface>
      </div>

      {/* 2. 独立内部平滑滚动区 (仅滚动大盘卡片列表，下滑时卡片穿入吸顶栏下方) */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0 space-y-4">
        {isInitialLoading && !stats ? (
          <UsageDashboardSkeleton />
        ) : (
          <>
            {/* A. Hero KPI 看板 (总 Token / total tokens、副面板、三指标卡、多维色彩构成条与图例) */}
            <UsageKpiGrid stats={(stats ?? undefined) as any} isDark={isDark} />

            {/* B. 每日/每小时消耗走势平滑面积图 */}
            <UsageTrendChart
              buckets={((stats?.daily_buckets ?? []) as DailyUsageBucket[])}
              isDark={isDark}
              timeRange={timeRange}
            />

            {/* C. 热门模型消耗排行榜 */}
            <TopModelsBreakdownCard
              buckets={((stats as UsageStatsExt | null)?.model_buckets ?? []) as any}
              cnyRate={(stats as UsageStatsExt | null)?.cny_rate ?? 7.25}
              isDark={isDark}
            />
          </>
        )}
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

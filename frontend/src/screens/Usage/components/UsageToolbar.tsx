import { readableModelName } from '../../../domain/model/modelDisplayName';
import type { useUsageQuery } from '../hooks/useUsageQuery';
import type { CustomDateRange } from '../../../types/ipc';
import React, { useState, useEffect, useMemo } from 'react';
import refresh from 'react-useanimations/lib/refresh';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { Calendar, ChevronDown, RefreshCw } from 'lucide-react';
import { UsageMultiFilterMenu } from './UsageMultiFilterMenu';
import type { UsageStats } from '../../../types';
import { StudioGlassSurface } from '../../../components/ui/StudioGlassSurface';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioChipTrigger,
} from '../../../components/ui/StudioMenu';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { useUsageStore } from '../../../stores/useUsageStore';
import { formatShortDate } from '../../../domain/usage/usageNumberFormatter';
import { dragRegionStyle, noDragStyle } from '../../../utils/windowControls';

// 来源客户端选项（不含 'all'，全部态由 UsageMultiFilterMenu 头部统一承载）
const SOURCE_OPTIONS = [
  { key: 'standalone', labelKey: 'usageSourceApp', defaultLabel: 'Antigravity App' },
  { key: 'ide', labelKey: 'usageSourceIde', defaultLabel: 'Antigravity IDE' },
  { key: 'cli', labelKey: 'usageSourceCli', defaultLabel: 'Antigravity CLI' },
  { key: 'vscode', labelKey: 'usageSourceVsCode', defaultLabel: 'VS Code' },
] as const;

const AUTO_REFRESH_INTERVALS = [0, 5, 10, 30, 60];

function formatAutoRefreshOption(sec: number, isEnglish: boolean, s: I18nDictionary): string {
  if (sec === 0) return s.usageAutoRefreshOff || '停用';
  if (sec < 60) return isEnglish ? `${sec}s` : `${sec} 秒`;
  const mins = Math.round(sec / 60);
  return isEnglish ? `${mins}m` : `${mins} 分钟`;
}

interface UsageTimePresetsProps {
  customRange: CustomDateRange | null;
  isEnglish: boolean;
  timeRange: string;
  setShowDatePicker: (open: boolean) => void;
  setTimeRange: (timeRange: string) => void;
  setCustomRange: (customRange: CustomDateRange | null) => void;
}

function UsageTimePresets({
  customRange,
  isEnglish,
  timeRange,
  setShowDatePicker,
  setTimeRange,
  setCustomRange,
}: UsageTimePresetsProps) {
  const { s } = useTranslation();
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

  return (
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
  );
}

interface UsageModelFilterProps {
  stats: UsageStats | null;
  selectedModels: string[];
  showModelDropdown: boolean;
  setShowModelDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  setShowSourceDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  setShowAutoRefreshDropdown: React.Dispatch<React.SetStateAction<boolean>>;
}

function UsageModelFilter({
  stats,
  selectedModels,
  showModelDropdown,
  setShowModelDropdown,
  setShowSourceDropdown,
  setShowAutoRefreshDropdown,
}: UsageModelFilterProps) {
  const { s } = useTranslation();
  const setSelectedModels = useUsageStore((st) => st.setSelectedModels);
  const toggleModel = useUsageStore((st) => st.toggleModel);
  const toggleModelsBatch = useUsageStore((st) => st.toggleModelsBatch);

  const knownModelNames = useUsageStore((st) => st.knownModelNames);

  // 模型筛选项（保留已选但在当前区间暂为 0 calls 的模型，避免切时间段后无法单独取消）
  const modelFilterOptions = useMemo(() => {
    const avail = stats?.available_models ?? [];
    const availIds = new Set(avail.map((m) => m.id));
    const missingSelected = selectedModels
      .filter((id) => id !== 'all' && !availIds.has(id))
      .map((id) => ({
        id,
        label: readableModelName(id, knownModelNames[id] || '', null) || '—',
        trailingText: '0 calls',
      }));
    const current = avail.map((m) => ({
      id: m.id,
      label: readableModelName(m.id, m.display_name, null) || '—',
      trailingText: m.call_count > 0 ? `${m.call_count} calls` : '0 calls',
    }));
    return [...missingSelected, ...current];
  }, [stats?.available_models, selectedModels, knownModelNames]);

  const allModelsTrailingText = useMemo(() => {
    const total = (stats?.available_models ?? []).reduce((sum, m) => sum + (m.call_count || 0), 0);
    return total > 0 ? `${total} calls` : null;
  }, [stats?.available_models]);

  return (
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
  );
}

interface UsageSourceFilterProps {
  selectedSources: string[];
  showSourceDropdown: boolean;
  setShowSourceDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  setShowModelDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  setShowAutoRefreshDropdown: React.Dispatch<React.SetStateAction<boolean>>;
}

function UsageSourceFilter({
  selectedSources,
  showSourceDropdown,
  setShowSourceDropdown,
  setShowModelDropdown,
  setShowAutoRefreshDropdown,
}: UsageSourceFilterProps) {
  const { s } = useTranslation();
  const setSelectedSources = useUsageStore((st) => st.setSelectedSources);
  const toggleSource = useUsageStore((st) => st.toggleSource);

  const sourceFilterOptions = useMemo(
    () =>
      SOURCE_OPTIONS.map((opt) => ({
        id: opt.key,
        label: s[opt.labelKey] || opt.defaultLabel,
      })),
    [s]
  );

  return (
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
  );
}

interface UsageRefreshMenuProps {
  autoRefreshInterval: number;
  setShowAutoRefreshDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  setShowModelDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  setShowSourceDropdown: React.Dispatch<React.SetStateAction<boolean>>;
  isLoading: boolean;
  isEnglish: boolean;
  showAutoRefreshDropdown: boolean;
  fetchStats: (force?: boolean) => Promise<void>;
}

function UsageRefreshMenu({
  autoRefreshInterval,
  setShowAutoRefreshDropdown,
  setShowModelDropdown,
  setShowSourceDropdown,
  isLoading,
  isEnglish,
  showAutoRefreshDropdown,
  fetchStats,
}: UsageRefreshMenuProps) {
  const { s } = useTranslation();
  const setAutoRefreshInterval = useUsageStore((st) => st.setAutoRefreshInterval);

  return (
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
  );
}

interface UsageRefreshButtonProps {
  isLoading: boolean;
  fetchStats: (force?: boolean) => Promise<void>;
}

function UsageRefreshButton({ isLoading, fetchStats }: UsageRefreshButtonProps) {
  const { s } = useTranslation();

  return (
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
  );
}

interface UsageToolbarProps {
  query: ReturnType<typeof useUsageQuery>;
  isEnglish: boolean;
  setShowDatePicker: (open: boolean) => void;
  setTimeRange: (timeRange: string) => void;
  setCustomRange: (customRange: CustomDateRange | null) => void;
}

export function UsageToolbar({
  query,
  isEnglish,
  setShowDatePicker,
  setTimeRange,
  setCustomRange,
}: UsageToolbarProps) {
  const {
    isPageVisible, customRange, timeRange, stats, selectedModels, selectedSources,
    autoRefreshInterval, isLoading, fetchStats, loadError,
  } = query;
  const { s } = useTranslation();
  const [showModelDropdown, setShowModelDropdown] = useState<boolean>(false);
  const [showSourceDropdown, setShowSourceDropdown] = useState<boolean>(false);

  const [showAutoRefreshDropdown, setShowAutoRefreshDropdown] = useState(false);

  useEffect(() => {
    if (!isPageVisible) {
      setShowModelDropdown(false);
      setShowSourceDropdown(false);
      setShowAutoRefreshDropdown(false);
    }
  }, [isPageVisible]);

  return (
    <div className="shrink-0 px-8 pb-2 space-y-3 z-20">
      {/* A. 顶部主标题行 */}
      <div
        className="-mx-8 flex items-center justify-between px-8 pt-5 app-region-drag cursor-default"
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
        <UsageTimePresets
          customRange={customRange}
          isEnglish={isEnglish}
          timeRange={timeRange}
          setShowDatePicker={setShowDatePicker}
          setTimeRange={setTimeRange}
          setCustomRange={setCustomRange}
        />

        {/* 右侧控制组：模型多选筛选 + 来源多选筛选 + 自动刷新 + 刷新按钮 */}
        <div className="flex items-center gap-2">
          {/* 1. 模型多选筛选下拉 */}
          <UsageModelFilter
            stats={stats}
            selectedModels={selectedModels}
            showModelDropdown={showModelDropdown}
            setShowModelDropdown={setShowModelDropdown}
            setShowSourceDropdown={setShowSourceDropdown}
            setShowAutoRefreshDropdown={setShowAutoRefreshDropdown}
          />

          {/* 2. 来源多选筛选下拉 */}
          <UsageSourceFilter
            selectedSources={selectedSources}
            showSourceDropdown={showSourceDropdown}
            setShowSourceDropdown={setShowSourceDropdown}
            setShowModelDropdown={setShowModelDropdown}
            setShowAutoRefreshDropdown={setShowAutoRefreshDropdown}
          />

          {/* 3. 定时自动刷新下拉 */}
          <UsageRefreshMenu
            autoRefreshInterval={autoRefreshInterval}
            setShowAutoRefreshDropdown={setShowAutoRefreshDropdown}
            setShowModelDropdown={setShowModelDropdown}
            setShowSourceDropdown={setShowSourceDropdown}
            isLoading={isLoading}
            isEnglish={isEnglish}
            showAutoRefreshDropdown={showAutoRefreshDropdown}
            fetchStats={fetchStats}
          />

          {/* 4. 手动即时刷新按钮 */}
          <UsageRefreshButton isLoading={isLoading} fetchStats={fetchStats} />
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
  );
}

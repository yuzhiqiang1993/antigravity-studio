import { readableModelName } from '../../../domain/model/modelDisplayName';
import type { useUsageQuery } from '../hooks/useUsageQuery';
import type { CustomDateRange } from '../../../types/ipc';
import { useState, useEffect, useMemo } from 'react';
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
import { useTranslation } from '../../../i18n';
import { useUsageStore } from '../../../stores/useUsageStore';
import { formatShortDate } from '../../../domain/usage/usageNumberFormatter';
import {
  resolveDisplayCurrency,
  type UsageCurrency,
} from '../../../domain/usage/usageWorkbench';
import { dragRegionStyle, noDragStyle } from '../../../utils/windowControls';

// 来源客户端选项（不含 'all'，全部态由 UsageMultiFilterMenu 头部统一承载）
const SOURCE_OPTIONS = [
  { key: 'standalone', labelKey: 'usageSourceApp' },
  { key: 'ide', labelKey: 'usageSourceIde' },
  { key: 'cli', labelKey: 'usageSourceCli' },
  { key: 'vscode', labelKey: 'usageSourceVsCode' },
] as const;

const AUTO_REFRESH_INTERVALS = [0, 5, 10, 30, 60];

interface UsageTimePresetsProps {
  customRange: CustomDateRange | null;
  timeRange: string;
  setShowDatePicker: (open: boolean) => void;
  setTimeRange: (timeRange: string) => void;
  setCustomRange: (customRange: CustomDateRange | null) => void;
}

function UsageTimePresets({
  customRange,
  timeRange,
  setShowDatePicker,
  setTimeRange,
  setCustomRange,
}: UsageTimePresetsProps) {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  // 一体化滑动时间切换指示器
  const timePresets = useMemo(() => {
    let customLabel: string = s.usageTimeRangeCustom;
    if (customRange?.start_date) {
      const startFmt = formatShortDate(customRange.start_date, isEnglish);
      const endFmt =
        customRange.follow_now || !customRange.end_date
          ? s.usagePresetToday
          : formatShortDate(customRange.end_date, isEnglish);
      customLabel = `${startFmt}~${endFmt}`;
    }
    return [
      { value: 'today', label: s.usagePresetToday },
      { value: '1d', label: s.usagePreset1Day },
      { value: '7d', label: s.usagePreset7Days },
      { value: '14d', label: s.usagePreset14Days },
      { value: '30d', label: s.usagePreset30Days },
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

type UsageFilter = 'model' | 'source';

interface MenuProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

interface UsageModelFilterProps extends MenuProps {
  stats: UsageStats | null;
  selectedModels: string[];
}

function UsageModelFilter({
  stats,
  selectedModels,
  open,
  onOpenChange,
}: UsageModelFilterProps) {
  const { s, t } = useTranslation();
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
        trailingText: t('usageFilterCallCount', { count: 0 }),
      }));
    const current = avail.map((m) => ({
      id: m.id,
      label: readableModelName(m.id, m.display_name, null) || '—',
      trailingText: t('usageFilterCallCount', { count: m.call_count > 0 ? m.call_count : 0 }),
    }));
    return [...missingSelected, ...current];
  }, [stats?.available_models, selectedModels, knownModelNames, t]);

  const allModelsTrailingText = useMemo(() => {
    const total = (stats?.available_models ?? []).reduce((sum, m) => sum + (m.call_count || 0), 0);
    return total > 0 ? t('usageFilterCallCount', { count: total }) : null;
  }, [stats?.available_models, t]);

  return (
    <UsageMultiFilterMenu
      allLabel={s.usageModelAll}
      allTrailingText={allModelsTrailingText}
      tooltip={s.usageFilterModelTooltip}
      options={modelFilterOptions}
      selectedIds={selectedModels}
      onToggle={toggleModel}
      onToggleBatch={toggleModelsBatch}
      onReset={() => setSelectedModels(['all'])}
      open={open}
      onOpenChange={onOpenChange}
      minWidth={260}
    />
  );
}

interface UsageSourceFilterProps extends MenuProps {
  selectedSources: string[];
}

function UsageSourceFilter({
  selectedSources,
  open,
  onOpenChange,
}: UsageSourceFilterProps) {
  const { s } = useTranslation();
  const setSelectedSources = useUsageStore((st) => st.setSelectedSources);
  const toggleSource = useUsageStore((st) => st.toggleSource);

  const sourceFilterOptions = useMemo(
    () =>
      SOURCE_OPTIONS.map((opt) => ({
        id: opt.key,
        label: s[opt.labelKey],
      })),
    [s]
  );

  return (
    <UsageMultiFilterMenu
      allLabel={s.usageSourceAll}
      tooltip={s.usageFilterSourceTooltip}
      options={sourceFilterOptions}
      selectedIds={selectedSources}
      onToggle={toggleSource}
      onReset={() => setSelectedSources(['all'])}
      open={open}
      onOpenChange={onOpenChange}
      minWidth={196}
    />
  );
}

interface UsageRefreshMenuProps {
  open: boolean;
  onToggle: () => void;
  onClose: () => void;
  autoRefreshInterval: number;
  isLoading: boolean;
  fetchStats: (force?: boolean) => Promise<void>;
}

function UsageRefreshMenu({
  autoRefreshInterval,
  isLoading,
  open,
  onToggle,
  onClose,
  fetchStats,
}: UsageRefreshMenuProps) {
  const { s, t } = useTranslation();
  const setAutoRefreshInterval = useUsageStore((st) => st.setAutoRefreshInterval);
  const formatAutoRefreshOption = (sec: number) => {
    if (sec === 0) return s.usageAutoRefreshOff;
    return sec < 60
      ? t('usageRefreshSeconds', { count: sec })
      : t('usageRefreshMinutes', { count: Math.round(sec / 60) });
  };

  return (
    <div className="relative">
      <StudioTooltip text={s.usageAutoRefreshTooltip}>
        <StudioChipTrigger
          height={32}
          active={autoRefreshInterval > 0}
          onClick={onToggle}
        >
          <span className="flex items-center gap-1.5">
            {autoRefreshInterval > 0 && (
              <RefreshCw
                size={12}
                className={`shrink-0 ${isLoading ? 'animate-spin text-[var(--md-sys-color-primary)]' : ''}`}
              />
            )}
            <span>
              {formatAutoRefreshOption(autoRefreshInterval)}
            </span>
          </span>
        </StudioChipTrigger>
      </StudioTooltip>

      <StudioDropdownMenu
        open={open}
        onClose={onClose}
        align="right"
        minWidth={130}
      >
        {AUTO_REFRESH_INTERVALS.map((sec) => (
          <StudioDropdownMenuItem
            key={sec}
            text={formatAutoRefreshOption(sec)}
            isSelected={autoRefreshInterval === sec}
            onClick={() => {
              setAutoRefreshInterval(sec);
              onClose();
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
          ? 'var(--md-sys-color-primary)'
          : 'var(--studio-icon-base)'
      }
      icon={
        <RefreshCw
          size={14}
          className={`shrink-0 ${isLoading ? 'animate-spin text-[var(--md-sys-color-primary)]' : ''}`}
        />
      }
      className="rounded-lg transition-all duration-150 hover:border-[var(--md-sys-color-primary)] hover:text-[var(--md-sys-color-primary)]"
      style={{
        height: 32,
        width: 32,
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 80%, transparent)',
        borderColor: isLoading
          ? 'var(--md-sys-color-primary)'
          : 'var(--md-sys-color-outline-variant)',
      }}
    />
  );
}

interface UsageToolbarProps {
  query: ReturnType<typeof useUsageQuery>;
  setShowDatePicker: (open: boolean) => void;
  setTimeRange: (timeRange: string) => void;
  setCustomRange: (customRange: CustomDateRange | null) => void;
  onForceRefresh?: () => void;
}

function UsageCurrencySwitch() {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const displayCurrency = useUsageStore((st) => st.displayCurrency);
  const setDisplayCurrency = useUsageStore((st) => st.setDisplayCurrency);
  const activeCurrency: UsageCurrency = resolveDisplayCurrency(displayCurrency, isEnglish);

  return (
    <StudioTooltip text={s.usageWbCurrencyToggleTooltip}>
      <div
        className="inline-flex items-center rounded-lg border p-0.5 app-region-no-drag"
        data-app-region="no-drag"
        style={{
          ...noDragStyle,
          backgroundColor: 'var(--md-sys-color-surface-variant)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        }}
      >
        {(['cny', 'usd'] as const).map((code) => {
          const isSelected = activeCurrency === code;
          return (
            <button
              key={code}
              type="button"
              onClick={() => setDisplayCurrency(code)}
              aria-pressed={isSelected}
              aria-label={code === 'cny' ? s.usageWbCurrencyCny : s.usageWbCurrencyUsd}
              className="rounded-md px-2 py-0.5 text-[11px] font-mono font-bold transition-all cursor-pointer"
              style={
                isSelected
                  ? {
                      backgroundColor: 'var(--md-sys-color-surface-container-lowest)',
                      color: 'var(--studio-text-accent)',
                      boxShadow: '0 1px 2px rgba(15, 23, 42, 0.08)',
                    }
                  : { color: 'var(--studio-text-secondary)' }
              }
            >
              {code === 'cny' ? '¥' : '$'}
            </button>
          );
        })}
      </div>
    </StudioTooltip>
  );
}

export function UsageToolbar({
  query,
  setShowDatePicker,
  setTimeRange,
  setCustomRange,
  onForceRefresh,
}: UsageToolbarProps) {
  const {
    isPageVisible, customRange, timeRange, stats, selectedModels, selectedSources,
    autoRefreshInterval, isLoading, fetchStats, loadError,
  } = query;
  const { s } = useTranslation();
  const [openFilter, setOpenFilter] = useState<UsageFilter | null>(null);
  const [refreshOpen, setRefreshOpen] = useState(false);

  const handleManualRefresh = async (force = true) => {
    if (force) onForceRefresh?.();
    await fetchStats(force);
  };

  useEffect(() => {
    if (!isPageVisible) {
      setOpenFilter(null);
      setRefreshOpen(false);
    }
  }, [isPageVisible]);

  const filterProps = (name: UsageFilter): MenuProps => ({
    open: openFilter === name,
    onOpenChange: (open) => {
      if (open) {
        setOpenFilter(name);
        setRefreshOpen(false);
      } else {
        // 旧菜单关闭时，保留已切换到的新筛选菜单。
        setOpenFilter((current) => current === name ? null : current);
      }
    },
  });

  const toggleRefresh = () => setRefreshOpen((open) => {
    if (!open) setOpenFilter(null);
    return !open;
  });

  return (
    <div className="shrink-0 px-6 pb-1.5 space-y-2 z-20">
      {/* A. 顶部主标题行（保留大面积原生窗口拖拽区 + 最右端轻量币种切换） */}
      <div
        className="-mx-6 flex items-center justify-between px-6 pt-3.5 app-region-drag cursor-default"
        data-app-region="drag"
        style={dragRegionStyle}
      >
        <h1
          className="text-2xl font-bold tracking-tight"
          style={{ color: 'var(--studio-text-accent)' }}
        >
          {s.navUsage}
        </h1>
        <UsageCurrencySwitch />
      </div>

      {/* B. 现代毛玻璃浮岛顶栏操作栏 (与 AccountsScreen、ModelsScreen 统一使用 StudioGlassSurface) */}
      <StudioGlassSurface
        className="flex items-center justify-between gap-2 p-1.5"
        style={noDragStyle}
      >
        {/* 左侧：一体化平滑滑动时间选择器 (StudioSegmented) */}
        <UsageTimePresets
          customRange={customRange}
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
            {...filterProps('model')}
          />

          {/* 2. 来源多选筛选下拉 */}
          <UsageSourceFilter
            selectedSources={selectedSources}
            {...filterProps('source')}
          />

          {/* 3. 定时自动刷新下拉 */}
          <UsageRefreshMenu
            autoRefreshInterval={autoRefreshInterval}
            isLoading={isLoading}
            open={refreshOpen}
            onToggle={toggleRefresh}
            onClose={() => setRefreshOpen(false)}
            fetchStats={handleManualRefresh}
          />

          {/* 4. 手动即时刷新按钮 */}
          <UsageRefreshButton isLoading={isLoading} fetchStats={handleManualRefresh} />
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

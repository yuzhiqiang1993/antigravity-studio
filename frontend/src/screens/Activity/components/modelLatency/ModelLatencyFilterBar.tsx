import React, { useMemo, useRef, useState } from 'react';
import { Check, Filter, Search, X } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { StudioSegmented } from '../../../../components/ui/StudioSegmented';
import { StudioTextField } from '../../../../components/ui/StudioTextField';
import { StudioChipTrigger, StudioDropdownMenu } from '../../../../components/ui/StudioMenu';
import { StudioTooltip } from '../../../../components/ui/StudioTooltip';
import { fillTemplate } from '../../../../domain/model/providerUtils';
import {
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  getDurationLatencyTier,
  getFirstTokenLatencyTier,
  latencyTierColor,
  type LatencyAggregates,
  type ModelLatencySortKey,
  type ModelLatencyStat,
  type SplitTpsOverview,
} from '../../../../domain/model/latencyStats';

function formatTpsNum(val: number): string {
  return String(Math.round(val * 10) / 10);
}

function buildSplitSummaryTexts(
  summaryHidden: boolean,
  visibleSummary: LatencyAggregates,
  splitTpsSummary: SplitTpsOverview,
  s: ReturnType<typeof useTranslation>['s'],
) {
  const primaryTps = splitTpsSummary.primary;
  const hasDualSplit =
    splitTpsSummary.exactP50 != null &&
    splitTpsSummary.exactSamples > 0 &&
    splitTpsSummary.estimatedP50 != null &&
    splitTpsSummary.estimatedSamples > 0;
  const tpsValue = summaryHidden
    ? '--'
    : primaryTps != null
      ? formatLatencyTps(primaryTps.value, primaryTps.isEstimated)
      : visibleSummary.overallAvgTps !== null
        ? formatLatencyTps(visibleSummary.overallAvgTps)
        : '--';
  const tpsTooltip = !summaryHidden
    ? [
        splitTpsSummary.exactP50 != null && splitTpsSummary.exactSamples > 0
          ? `${s.activitySplitP50ExactLabel}: ${formatLatencyTps(splitTpsSummary.exactP50, false)} (${splitTpsSummary.exactSamples})`
          : null,
        splitTpsSummary.estimatedP50 != null && splitTpsSummary.estimatedSamples > 0
          ? `${s.activitySplitP50EstimatedLabel}: ${formatLatencyTps(splitTpsSummary.estimatedP50, true)} (${splitTpsSummary.estimatedSamples})`
          : null,
      ]
        .filter(Boolean)
        .join('\n') || undefined
    : undefined;
  const splitDetail =
    !summaryHidden && hasDualSplit
      ? `${s.activitySplitP50ExactLabel.replace(/\s*P50$/i, '')} ${formatTpsNum(splitTpsSummary.exactP50!)} (${splitTpsSummary.exactSamples}) · ${s.activitySplitP50EstimatedLabel.replace(/\s*P50$/i, '')} ≈${formatTpsNum(splitTpsSummary.estimatedP50!)} (${splitTpsSummary.estimatedSamples})`
      : null;

  return {
    tpsValue,
    tpsSampleCount: primaryTps?.sampleCount ?? 0,
    tpsTooltip,
    splitDetail,
    hasTps: !summaryHidden && (primaryTps !== null || visibleSummary.overallAvgTps !== null),
  };
}

const SummaryDivider: React.FC = () => (
  <span
    className="hidden h-7 w-px shrink-0 sm:block"
    style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)' }}
  />
);

const SummaryInlineMetric: React.FC<{ label: string; value: string; valueColor?: string }> = ({
  label,
  value,
  valueColor,
}) => (
  <div className="flex flex-col gap-0.5">
    <span className="text-[11px] font-medium" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
      {label}
    </span>
    <span
      className="font-mono text-[18px] font-bold leading-none tabular-nums"
      style={{ color: valueColor ?? 'var(--studio-text-primary, #0F172A)' }}
    >
      {value}
    </span>
  </div>
);

/**
 * 顶部单条汇总带：把模型数、输出速率 P50、首字均值、总耗时均值收口进一条轻量指标带，
 * 突出核心数字与分桶样本，不再占一整排 4 张独立大卡。
 */
export function ComparisonSummary({
  summaryHidden,
  isFiltered,
  visibleSummary,
  splitTpsSummary,
  allStats,
}: {
  summaryHidden: boolean;
  isFiltered: boolean;
  visibleSummary: LatencyAggregates;
  splitTpsSummary: SplitTpsOverview;
  allStats: ModelLatencyStat[];
}) {
  const { s } = useTranslation();
  const tps = buildSplitSummaryTexts(summaryHidden, visibleSummary, splitTpsSummary, s);
  const modelsBadge = summaryHidden
    ? '--'
    : isFiltered
      ? fillTemplate(s.activityModelLatencyModelsFilteredBadge, {
          selected: visibleSummary.activeModelCount,
          total: allStats.length,
        })
      : fillTemplate(s.activityModelLatencyModelsCountBadge, { count: visibleSummary.activeModelCount });

  return (
    <div
      className="mb-3 flex shrink-0 flex-wrap items-center gap-x-5 gap-y-2 rounded-xl border px-4 py-2.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 28%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
      }}
    >
      <StudioTooltip position="below" text={tps.tpsTooltip} className="min-w-0">
        <div className="flex flex-col gap-0.5">
          <div className="flex items-center gap-1.5">
            <span className="text-[11px] font-medium" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
              {s.activityModelLatencyOverallAvgTps}
            </span>
            {!summaryHidden && tps.tpsSampleCount > 0 && (
              <span className="font-mono text-[11px] tabular-nums" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
                ({tps.tpsSampleCount})
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
            <span
              className="font-mono text-[20px] font-bold leading-none tabular-nums"
              style={{
                color: tps.hasTps
                  ? 'var(--studio-text-accent, #0369A1)'
                  : 'var(--studio-text-primary, #0F172A)',
              }}
            >
              {tps.tpsValue}
            </span>
            {tps.splitDetail && (
              <span
                className="whitespace-nowrap font-mono text-[11px] tabular-nums"
                style={{ color: 'var(--studio-text-muted, #64748B)' }}
              >
                {tps.splitDetail}
              </span>
            )}
          </div>
        </div>
      </StudioTooltip>

      <SummaryDivider />
      <SummaryInlineMetric
        label={s.activityModelLatencyOverallAvg}
        value={summaryHidden ? '--' : formatLatencyDuration(visibleSummary.overallAvgTtft)}
        valueColor={summaryHidden ? undefined : latencyTierColor(getFirstTokenLatencyTier(visibleSummary.overallAvgTtft))}
      />
      <SummaryDivider />
      <SummaryInlineMetric
        label={s.activityModelLatencyOverallAvgDuration}
        value={summaryHidden ? '--' : visibleSummary.overallAvgDuration > 0 ? formatLatencyDuration(visibleSummary.overallAvgDuration) : '--'}
        valueColor={
          !summaryHidden && visibleSummary.overallAvgDuration > 0
            ? latencyTierColor(getDurationLatencyTier(visibleSummary.overallAvgDuration))
            : undefined
        }
      />

      <div className="ml-auto flex shrink-0 items-center">
        <span
          className="rounded-md px-2 py-0.5 font-mono text-[11px] font-semibold tabular-nums"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 82%, transparent)',
            border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
            color: 'var(--studio-text-secondary, #334155)',
          }}
        >
          {modelsBadge}
        </span>
      </div>
    </div>
  );
}

export interface ComparisonFiltersProps {
  modelQuery: string;
  setModelQuery: (next: string) => void;
  sortKey: ModelLatencySortKey;
  setSortKey: (next: ModelLatencySortKey) => void;
  setExcludedModels: React.Dispatch<React.SetStateAction<Set<string>>>;
  isFiltered: boolean;
  allStats: ModelLatencyStat[];
  visibleStats: ModelLatencyStat[];
  excludedModels: Set<string>;
  hoveredModelId: string | null;
  setHoveredModelId: (modelId: string | null) => void;
  toggleModel: (modelId: string) => void;
}

/** 单行工具栏：左搜索、中「模型多选下拉」、右排序分段控件。 */
export function ComparisonFilters({
  modelQuery,
  setModelQuery,
  sortKey,
  setSortKey,
  setExcludedModels,
  isFiltered,
  allStats,
  visibleStats,
  excludedModels,
  hoveredModelId,
  setHoveredModelId,
  toggleModel,
}: ComparisonFiltersProps) {
  const { s } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div className="mb-3 flex shrink-0 flex-wrap items-center gap-2">
      <StudioTextField
        value={modelQuery}
        onValueChange={setModelQuery}
        height={30}
        fontSize={12}
        className="min-w-[168px] max-w-[240px] flex-1"
        leadingIcon={<Search size={13} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
        placeholder={s.activityModelLatencyFilterSearch}
        ariaLabel={s.activityModelLatencyFilterSearch}
        clearable
        onClear={() => setModelQuery('')}
      />

      <ModelSelectDropdown
        open={menuOpen}
        onOpenChange={setMenuOpen}
        allStats={allStats}
        selectedCount={allStats.length - excludedModels.size}
        isFiltered={isFiltered}
        excludedModels={excludedModels}
        hoveredModelId={hoveredModelId}
        setHoveredModelId={setHoveredModelId}
        toggleModel={toggleModel}
        onSelectAll={() => setExcludedModels(new Set())}
        onClearAll={() => setExcludedModels(new Set(allStats.map((stat) => stat.modelId)))}
        visibleEmpty={visibleStats.length === 0}
      />

      <div className="ml-auto flex items-center">
        <StudioSegmented<ModelLatencySortKey>
          size="xs"
          height={30}
          value={sortKey}
          onChange={setSortKey}
          options={[
            { value: 'requests', label: s.activityModelLatencySortRequests, title: s.activityModelLatencySortRequestsTitle },
            { value: 'ttft', label: s.activityModelLatencySortTtft, title: s.activityModelLatencySortTtftTitle },
            { value: 'tps', label: s.activityModelLatencySortTps, title: s.activityModelLatencySortTpsTitle },
            { value: 'duration', label: s.activityModelLatencySortDuration, title: s.activityModelLatencySortDurationTitle },
          ]}
        />
      </div>
    </div>
  );
}

interface ModelSelectDropdownProps {
  open: boolean;
  onOpenChange: (next: boolean) => void;
  allStats: ModelLatencyStat[];
  selectedCount: number;
  isFiltered: boolean;
  excludedModels: Set<string>;
  hoveredModelId: string | null;
  setHoveredModelId: (modelId: string | null) => void;
  toggleModel: (modelId: string) => void;
  onSelectAll: () => void;
  onClearAll: () => void;
  visibleEmpty: boolean;
}

function ModelSelectOptionRow({
  stat,
  selected,
  highlighted,
  onHover,
  onToggle,
}: {
  stat: ModelLatencyStat;
  selected: boolean;
  highlighted: boolean;
  onHover: (hovering: boolean) => void;
  onToggle: () => void;
}) {
  const cleanedId = cleanModelId(stat.modelId);
  const label = stat.displayName?.trim() || cleanedId;
  return (
    <button
      type="button"
      role="menuitemcheckbox"
      aria-checked={selected}
      onMouseEnter={() => onHover(true)}
      onMouseLeave={() => onHover(false)}
      onClick={onToggle}
      className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors"
      style={{
        backgroundColor: highlighted
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)'
          : selected
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 6%, transparent)'
            : 'transparent',
        color: selected ? 'var(--studio-text-primary, #0F172A)' : 'var(--studio-text-muted, #64748B)',
        fontWeight: selected ? 600 : 500,
      }}
    >
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <span
          aria-hidden="true"
          className="flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[4px]"
          style={{
            backgroundColor: selected ? 'var(--md-sys-color-primary, #0284C7)' : 'transparent',
            border: selected
              ? '1px solid var(--md-sys-color-primary, #0284C7)'
              : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 95%, transparent)',
          }}
        >
          {selected && <Check size={9.5} strokeWidth={3.2} color="#FFFFFF" />}
        </span>
        <span className="truncate" title={label !== cleanedId ? `${label} · ${cleanedId}` : label}>
          {label}
        </span>
      </span>
      <span className="shrink-0 font-mono text-[11px] tabular-nums" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
        {stat.completedCount}
      </span>
    </button>
  );
}

function ModelSelectMenuHeader({
  showSearch,
  inputRef,
  innerQuery,
  setInnerQuery,
  triggerLabel,
  isFiltered,
  visibleEmpty,
  onSelectAll,
  onClearAll,
}: {
  showSearch: boolean;
  inputRef: React.RefObject<HTMLInputElement | null>;
  innerQuery: string;
  setInnerQuery: (val: string) => void;
  triggerLabel: string;
  isFiltered: boolean;
  visibleEmpty: boolean;
  onSelectAll: () => void;
  onClearAll: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="shrink-0 space-y-1.5 border-b p-2"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)' }}
    >
      {showSearch && (
        <div
          className="flex items-center gap-1.5 rounded-lg border px-2 py-1"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 85%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 75%, transparent)',
          }}
        >
          <Search size={12} style={{ color: 'var(--studio-text-muted, #64748B)' }} />
          <input
            ref={inputRef}
            type="text"
            value={innerQuery}
            onChange={(e) => setInnerQuery(e.target.value)}
            placeholder={s.activityModelLatencyFilterSearch}
            className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
          />
        </div>
      )}
      <div className="flex items-center justify-between px-1 text-[11px]">
        <span style={{ color: 'var(--studio-text-muted, #64748B)' }}>{triggerLabel}</span>
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            disabled={!isFiltered}
            onClick={onSelectAll}
            className="cursor-pointer font-semibold disabled:cursor-not-allowed disabled:opacity-40"
            style={{ color: 'var(--studio-text-accent, #075985)' }}
          >
            {s.activityModelLatencyFilterSelectAll}
          </button>
          <button
            type="button"
            disabled={visibleEmpty}
            onClick={onClearAll}
            className="cursor-pointer font-medium disabled:cursor-not-allowed disabled:opacity-40"
            style={{ color: 'var(--studio-text-tertiary, #475569)' }}
          >
            {s.activityModelLatencyFilterClear}
          </button>
        </div>
      </div>
    </div>
  );
}

function ModelSelectDropdown({
  open,
  onOpenChange,
  allStats,
  selectedCount,
  isFiltered,
  excludedModels,
  hoveredModelId,
  setHoveredModelId,
  toggleModel,
  onSelectAll,
  onClearAll,
  visibleEmpty,
}: ModelSelectDropdownProps) {
  const { s } = useTranslation();
  const [innerQuery, setInnerQuery] = useState('');
  const inputRef = useRef<HTMLInputElement | null>(null);

  const filtered = useMemo(() => {
    const q = innerQuery.trim().toLowerCase();
    if (!q) return allStats;
    return allStats.filter((stat) =>
      `${stat.displayName ?? ''} ${stat.modelId} ${cleanModelId(stat.modelId)}`.toLowerCase().includes(q),
    );
  }, [allStats, innerQuery]);

  const triggerLabel = isFiltered
    ? fillTemplate(s.activityModelLatencyFilterSelectedModels, { selected: selectedCount, total: allStats.length })
    : fillTemplate(s.activityModelLatencyFilterAllModels, { count: allStats.length });

  return (
    <div className="relative">
      <StudioChipTrigger height={30} active={isFiltered} onClick={() => onOpenChange(!open)}>
        <Filter size={12} className="shrink-0 opacity-75" />
        <span className="truncate">{triggerLabel}</span>
        {isFiltered && (
          <span
            role="button"
            tabIndex={0}
            aria-label={s.activityModelLatencyFilterSelectAll}
            onClick={(e) => {
              e.stopPropagation();
              onSelectAll();
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                e.stopPropagation();
                onSelectAll();
              }
            }}
            className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full opacity-75 hover:bg-black/10 hover:opacity-100 dark:hover:bg-white/15"
          >
            <X size={11} strokeWidth={2.5} />
          </span>
        )}
      </StudioChipTrigger>

      <StudioDropdownMenu
        open={open}
        onClose={() => {
          onOpenChange(false);
          setInnerQuery('');
        }}
        align="left"
        minWidth={280}
        maxHeight={340}
        className="!overflow-hidden !py-0"
      >
        <ModelSelectMenuHeader
          showSearch={allStats.length >= 6}
          inputRef={inputRef}
          innerQuery={innerQuery}
          setInnerQuery={setInnerQuery}
          triggerLabel={triggerLabel}
          isFiltered={isFiltered}
          visibleEmpty={visibleEmpty}
          onSelectAll={onSelectAll}
          onClearAll={onClearAll}
        />

        <div className="max-h-[240px] space-y-0.5 overflow-y-auto p-1.5">
          {filtered.length === 0 ? (
            <div className="py-4 text-center text-xs" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
              {s.activityModelLatencyFilterNoMatch}
            </div>
          ) : (
            filtered.map((stat) => (
              <ModelSelectOptionRow
                key={stat.modelId}
                stat={stat}
                selected={!excludedModels.has(stat.modelId)}
                highlighted={hoveredModelId === stat.modelId}
                onHover={(hovering) => setHoveredModelId(hovering ? stat.modelId : null)}
                onToggle={() => toggleModel(stat.modelId)}
              />
            ))
          )}
        </div>
      </StudioDropdownMenu>
    </div>
  );
}

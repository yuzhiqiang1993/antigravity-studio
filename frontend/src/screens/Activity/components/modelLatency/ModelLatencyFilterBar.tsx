import React, { useState } from 'react';
import { Check, Clock, Gauge, Layers, Search, Zap } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { StudioButton } from '../../../../components/ui/StudioButton';
import { StudioSegmented } from '../../../../components/ui/StudioSegmented';
import { StudioTextField } from '../../../../components/ui/StudioTextField';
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
} from '../../../../domain/model/latencyStats';

/** 模型 chip 的搜索筛选胶囊。 */
const ModelFilterChip: React.FC<{
  label: string;
  title?: string;
  selected: boolean;
  highlighted?: boolean;
  onHover?: (hovering: boolean) => void;
  onClick: () => void;
}> = ({ label, title, selected, highlighted = false, onHover, onClick }) => {
  const [hovered, setHovered] = useState(false);
  const emphasized = hovered || highlighted;

  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={selected}
      title={title ?? label}
      onMouseEnter={() => {
        setHovered(true);
        onHover?.(true);
      }}
      onMouseLeave={() => {
        setHovered(false);
        onHover?.(false);
      }}
      className="inline-flex h-6 max-w-[220px] shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px] font-medium transition-all duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]"
      style={{
        backgroundColor: selected
          ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${emphasized ? 18 : 12}%, transparent)`
          : emphasized
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 7%, transparent)'
            : 'transparent',
        borderColor: selected
          ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${emphasized ? 85 : 55}%, transparent)`
          : emphasized
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
            : 'var(--md-sys-color-outline-variant, #CBD5E1)',
        color: selected
          ? 'var(--md-sys-color-primary, #0284C7)'
          : emphasized
            ? 'var(--md-sys-color-on-surface, #0F172A)'
            : 'var(--studio-text-muted, #64748B)',
        transform: hovered ? 'translateY(-1px)' : 'none',
      }}
    >
      {selected ? (
        <Check size={11} strokeWidth={3} className="shrink-0" />
      ) : (
        <span
          aria-hidden="true"
          className="h-1.5 w-1.5 shrink-0 rounded-full"
          style={{ backgroundColor: 'var(--md-sys-color-outline, #94A3B8)' }}
        />
      )}
      <span className="truncate">{label}</span>
    </button>
  );
};

/** 汇总指标卡片。 */
const SummaryCard: React.FC<{
  label: string;
  value: string;
  valueColor?: string;
  icon?: React.ReactNode;
}> = ({ label, value, valueColor, icon }) => (
  <div
    className="flex flex-1 flex-col gap-0.5 rounded-[10px] border px-3 py-2.5"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 35%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
    }}
  >
    <span className="flex items-center justify-between gap-1.5">
      <span
        className="truncate text-[10px]"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        title={label}
      >
        {label}
      </span>
      {icon && (
        <span
          className="flex shrink-0 items-center"
          style={{ color: 'var(--studio-icon-muted, #4B5B70)' }}
        >
          {icon}
        </span>
      )}
    </span>
    <span
      className="truncate text-[16px] font-bold tabular-nums"
      style={{ color: valueColor ?? 'var(--md-sys-color-on-surface, #0F172A)' }}
      title={value}
    >
      {value}
    </span>
  </div>
);

export function ComparisonSummary({
  summaryHidden,
  isFiltered,
  visibleSummary,
  allStats,
}: {
  summaryHidden: boolean;
  isFiltered: boolean;
  visibleSummary: LatencyAggregates;
  allStats: ModelLatencyStat[];
}) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 gap-2.5 pb-3">
      <SummaryCard
        icon={<Layers size={12} />}
        label={s.activityModelLatencyActiveModels}
        value={
          summaryHidden
            ? '--'
            : isFiltered
              ? `${visibleSummary.activeModelCount} / ${allStats.length}`
              : String(visibleSummary.activeModelCount)
        }
      />
      <SummaryCard
        icon={<Zap size={12} />}
        label={s.activityModelLatencyOverallAvg}
        value={summaryHidden ? '--' : formatLatencyDuration(visibleSummary.overallAvgTtft)}
        valueColor={summaryHidden ? undefined : latencyTierColor(getFirstTokenLatencyTier(visibleSummary.overallAvgTtft))}
      />
      <SummaryCard
        icon={<Gauge size={12} />}
        label={s.activityModelLatencyOverallAvgTps}
        value={summaryHidden ? '--' : visibleSummary.overallAvgTps !== null ? formatLatencyTps(visibleSummary.overallAvgTps) : '--'}
        valueColor={
          !summaryHidden && visibleSummary.overallAvgTps !== null
            ? 'var(--md-sys-color-secondary, #7C3AED)'
            : undefined
        }
      />
      <SummaryCard
        icon={<Clock size={12} />}
        label={s.activityModelLatencyOverallAvgDuration}
        value={summaryHidden ? '--' : visibleSummary.overallAvgDuration > 0 ? formatLatencyDuration(visibleSummary.overallAvgDuration) : '--'}
        valueColor={
          !summaryHidden && visibleSummary.overallAvgDuration > 0
            ? latencyTierColor(getDurationLatencyTier(visibleSummary.overallAvgDuration))
            : undefined
        }
      />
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
  chipStats: ModelLatencyStat[];
  excludedModels: Set<string>;
  hoveredModelId: string | null;
  setHoveredModelId: (modelId: string | null) => void;
  toggleModel: (modelId: string) => void;
}

export function ComparisonFilters({
  modelQuery,
  setModelQuery,
  sortKey,
  setSortKey,
  setExcludedModels,
  isFiltered,
  allStats,
  visibleStats,
  chipStats,
  excludedModels,
  hoveredModelId,
  setHoveredModelId,
  toggleModel,
}: ComparisonFiltersProps) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 flex-col gap-2 pb-3">
      <div className="flex flex-wrap items-center gap-2">
        <StudioTextField
          value={modelQuery}
          onValueChange={setModelQuery}
          height={28}
          fontSize={11}
          className="min-w-[150px] max-w-[280px] flex-1"
          leadingIcon={<Search size={12} />}
          placeholder={s.activityModelLatencyFilterSearch}
          ariaLabel={s.activityModelLatencyFilterSearch}
          clearable
          onClear={() => setModelQuery('')}
        />

        <StudioSegmented<ModelLatencySortKey>
          size="xs"
          value={sortKey}
          onChange={setSortKey}
          options={[
            {
              value: 'requests',
              label: s.activityModelLatencySortRequests,
              title: s.activityModelLatencySortRequestsTitle,
            },
            {
              value: 'ttft',
              label: s.activityModelLatencySortTtft,
              title: s.activityModelLatencySortTtftTitle,
            },
            {
              value: 'tps',
              label: s.activityModelLatencySortTps,
              title: s.activityModelLatencySortTpsTitle,
            },
            {
              value: 'duration',
              label: s.activityModelLatencySortDuration,
              title: s.activityModelLatencySortDurationTitle,
            },
          ]}
        />

        <div className="ml-auto flex items-center gap-0.5">
          <StudioButton
            variant="text"
            size="xs"
            onClick={() => setExcludedModels(new Set())}
            disabled={!isFiltered}
          >
            {s.activityModelLatencyFilterSelectAll}
          </StudioButton>
          <StudioButton
            variant="text"
            size="xs"
            onClick={() => setExcludedModels(new Set(allStats.map((stat) => stat.modelId)))}
            disabled={visibleStats.length === 0}
          >
            {s.activityModelLatencyFilterClear}
          </StudioButton>
        </div>
      </div>

      <div className="flex max-h-[88px] flex-wrap gap-1.5 overflow-y-auto pr-0.5">
        {chipStats.length === 0 ? (
          <span className="text-[11px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
            {s.activityModelLatencyFilterNoMatch}
          </span>
        ) : (
          chipStats.map((stat) => {
            const cleanedId = cleanModelId(stat.modelId);
            const label = stat.displayName?.trim() || cleanedId;
            return (
              <ModelFilterChip
                key={stat.modelId}
                label={label}
                title={label !== cleanedId ? `${label} · ${cleanedId}` : label}
                selected={!excludedModels.has(stat.modelId)}
                highlighted={hoveredModelId === stat.modelId}
                onHover={(hovering) => setHoveredModelId(hovering ? stat.modelId : null)}
                onClick={() => toggleModel(stat.modelId)}
              />
            );
          })
        )}
      </div>
    </div>
  );
}

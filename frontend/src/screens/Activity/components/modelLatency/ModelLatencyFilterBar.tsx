import { formatMessage } from '../../../../i18n/lookup.ts';
import { useState } from 'react';
import { Search } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { StudioSegmented } from '../../../../components/ui/StudioSegmented';
import { StudioTextField } from '../../../../components/ui/StudioTextField';
import { StudioTooltip } from '../../../../components/ui/StudioTooltip';
import { fillTemplate } from '../../../../i18n/interpolate';
import { ModelSelectDropdown } from './ModelSelectDropdown';
import {
  formatTpsNumber,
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
      ? fillTemplate(s.activityModelLatencySplitDetail, {
          exact: formatTpsNumber(splitTpsSummary.exactP50!), exactCount: splitTpsSummary.exactSamples,
          estimated: formatTpsNumber(splitTpsSummary.estimatedP50!), estimatedCount: splitTpsSummary.estimatedSamples,
        })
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
    style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)' }}
  />
);

const SummaryInlineMetric: React.FC<{ label: string; value: string; valueColor?: string }> = ({
  label,
  value,
  valueColor,
}) => (
  <div className="flex flex-col gap-0.5">
    <span className="text-[11px] font-medium" style={{ color: 'var(--studio-text-tertiary)' }}>
      {label}
    </span>
    <span
      className="font-mono text-[18px] font-bold leading-none tabular-nums"
      style={{ color: valueColor ?? 'var(--studio-text-primary)' }}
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
      : formatMessage(s, 'activityModelLatencyModelsCountBadge', { count: visibleSummary.activeModelCount });

  return (
    <div
      className="mb-3 flex shrink-0 flex-wrap items-center gap-x-5 gap-y-2 rounded-xl border px-4 py-2.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
      }}
    >
      <StudioTooltip position="below" text={tps.tpsTooltip} className="min-w-0">
        <div className="flex flex-col gap-0.5">
          <div className="flex items-center gap-1.5">
            <span className="text-[11px] font-medium" style={{ color: 'var(--studio-text-tertiary)' }}>
              {s.activityModelLatencyOverallAvgTps}
            </span>
            {!summaryHidden && tps.tpsSampleCount > 0 && (
              <span className="font-mono text-[11px] tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
                ({tps.tpsSampleCount})
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
            <span
              className="font-mono text-[20px] font-bold leading-none tabular-nums"
              style={{
                color: tps.hasTps
                  ? 'var(--studio-text-accent)'
                  : 'var(--studio-text-primary)',
              }}
            >
              {tps.tpsValue}
            </span>
            {tps.splitDetail && (
              <span
                className="whitespace-nowrap font-mono text-[11px] tabular-nums"
                style={{ color: 'var(--studio-text-muted)' }}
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
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 82%, transparent)',
            border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          {modelsBadge}
        </span>
      </div>
    </div>
  );
}

interface ComparisonFiltersProps {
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
        leadingIcon={<Search size={13} style={{ color: 'var(--studio-text-muted)' }} />}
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

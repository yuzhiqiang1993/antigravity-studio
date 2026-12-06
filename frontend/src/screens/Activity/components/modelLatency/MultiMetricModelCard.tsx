import React from 'react';
import { ArrowDown, ArrowUp } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { StudioTooltip } from '../../../../components/ui/StudioTooltip';
import {
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  resolveModelPrimaryTps,
  type ModelLatencySortKey,
  type ModelLatencyStat,
} from '../../../../domain/model/latencyStats';
import {
  BestBadge,
  durationValueColor,
  modelCallBadge,
  modelDisplayName,
  progressRatio,
  rangeFootnoteText,
  tpsFootnoteText,
  tpsValueColor,
  ttftValueColor,
} from './latencyDialogHelpers';

export interface ModelRankingListProps {
  stats: ModelLatencyStat[];
  sortKey: ModelLatencySortKey;
  onSortChange: (key: ModelLatencySortKey) => void;
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
  bestModelIds: { ttft: string | null; tps: string | null; duration: string | null };
  hoveredModelId?: string | null;
  onHoverModel?: (modelId: string | null) => void;
}

const GRID_COLS = 'grid-cols-[minmax(0,1.95fr)_minmax(108px,0.95fr)_minmax(126px,1.05fr)_minmax(108px,0.95fr)_74px]';

/**
 * 主视图：单表高信噪比模型性能排行表。
 *
 * - 去掉卡片套小卡片，一屏同时展示 6-8 个模型，纵向对齐扫读；
 * - 仅给核心指标（输出速率 P50 / 首字 / 耗时）配细长对比条，明细区间与精确/估算分桶放入简洁副文与悬停 Tooltip；
 * - 列头可直接点击切换排序，最优单元格自动标注「最优」轻徽标。
 */
export const MultiMetricModelCardList: React.FC<ModelRankingListProps> = ({
  stats,
  sortKey,
  onSortChange,
  maxAvgTtft,
  maxAvgTps,
  maxAvgDuration,
  bestModelIds,
  hoveredModelId,
  onHoverModel,
}) => {
  const { s } = useTranslation();

  return (
    <div
      className="flex h-full min-h-0 flex-col overflow-hidden rounded-xl border"
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      {/* 固定表头（点击列头切换排序） */}
      <div
        className={`grid shrink-0 items-center gap-3 border-b px-3.5 py-2 text-[11px] font-semibold select-none ${GRID_COLS}`}
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 34%, var(--md-sys-color-surface, #FFFFFF))',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          color: 'var(--studio-text-tertiary, #475569)',
        }}
      >
        <div className="truncate">{s.activityModelLatencyColModel}</div>
        <SortHeaderCell
          label={s.activityModelLatencyColAvgTtft}
          active={sortKey === 'ttft'}
          direction="asc"
          onClick={() => onSortChange('ttft')}
        />
        <SortHeaderCell
          label={s.activityModelLatencyColAvgTps}
          active={sortKey === 'tps'}
          direction="desc"
          onClick={() => onSortChange('tps')}
        />
        <SortHeaderCell
          label={s.activityModelLatencyColAvgDuration}
          active={sortKey === 'duration'}
          direction="asc"
          onClick={() => onSortChange('duration')}
        />
        <SortHeaderCell
          label={s.activityModelLatencyColCalls}
          active={sortKey === 'requests'}
          direction="desc"
          onClick={() => onSortChange('requests')}
        />
      </div>

      {/* 模型排行行列表 */}
      <div className="min-h-0 flex-1 divide-y overflow-y-auto" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)' }}>
        {stats.map((stat, idx) => (
          <ModelRankingRow
            key={stat.modelId}
            rank={idx + 1}
            stat={stat}
            maxAvgTtft={maxAvgTtft}
            maxAvgTps={maxAvgTps}
            maxAvgDuration={maxAvgDuration}
            isBestTtft={stats.length > 1 && bestModelIds.ttft === stat.modelId}
            isBestTps={stats.length > 1 && bestModelIds.tps === stat.modelId}
            isBestDuration={stats.length > 1 && bestModelIds.duration === stat.modelId}
            highlighted={hoveredModelId === stat.modelId}
            onHover={(hovering) => onHoverModel?.(hovering ? stat.modelId : null)}
          />
        ))}
      </div>
    </div>
  );
};

function SortHeaderCell({
  label,
  active,
  direction,
  onClick,
}: {
  label: string;
  active: boolean;
  direction: 'asc' | 'desc';
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full cursor-pointer items-center justify-end gap-1 text-right transition-colors hover:text-[var(--studio-text-primary)]"
      style={{
        color: active ? 'var(--studio-text-accent, #0369A1)' : 'inherit',
      }}
    >
      <span className="truncate">{label}</span>
      {active && (direction === 'asc' ? <ArrowUp size={11} className="shrink-0" /> : <ArrowDown size={11} className="shrink-0" />)}
    </button>
  );
}

interface ModelRankingRowProps {
  rank: number;
  stat: ModelLatencyStat;
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
  isBestTtft: boolean;
  isBestTps: boolean;
  isBestDuration: boolean;
  highlighted: boolean;
  onHover: (hovering: boolean) => void;
}

function ModelIdentityCell({ rank, displayName, cleanedId }: { rank: number; displayName: string; cleanedId: string }) {
  return (
    <div className="flex min-w-0 items-center gap-2.5">
      <span
        className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md font-mono text-[11px] font-bold tabular-nums"
        style={{
          backgroundColor:
            rank <= 3
              ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 75%, transparent)',
          color: rank <= 3 ? 'var(--studio-text-accent, #0369A1)' : 'var(--studio-text-muted, #64748B)',
        }}
      >
        {rank}
      </span>
      <div className="flex min-w-0 flex-col">
        <span
          className="truncate text-[13px] font-semibold leading-snug"
          style={{ color: 'var(--studio-text-primary, #0F172A)' }}
          title={displayName}
        >
          {displayName}
        </span>
        {displayName !== cleanedId && (
          <span
            className="truncate font-mono text-[11px] leading-tight"
            style={{ color: 'var(--studio-text-muted, #64748B)' }}
            title={cleanedId}
          >
            {cleanedId}
          </span>
        )}
      </div>
    </div>
  );
}

function CallsMetricCell({ stat, tooltip }: { stat: ModelLatencyStat; tooltip: string }) {
  return (
    <StudioTooltip position="above" text={tooltip} className="flex justify-end">
      <div className="flex flex-col items-end font-mono tabular-nums">
        <span
          className="text-[12.5px] font-semibold leading-snug"
          style={{ color: 'var(--studio-text-primary, #0F172A)' }}
        >
          {stat.completedCount}
          {stat.completedCount !== stat.totalRequests && (
            <span className="text-[11px] font-normal" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
              /{stat.totalRequests}
            </span>
          )}
        </span>
        <span className="text-[11px] leading-tight" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
          {stat.totalRequests > 0 ? `${Math.round((stat.completedCount / stat.totalRequests) * 100)}%` : '--'}
        </span>
      </div>
    </StudioTooltip>
  );
}

function ModelRankingRow({
  rank,
  stat,
  maxAvgTtft,
  maxAvgTps,
  maxAvgDuration,
  isBestTtft,
  isBestTps,
  isBestDuration,
  highlighted,
  onHover,
}: ModelRankingRowProps) {
  const { s } = useTranslation();
  const cleanedId = cleanModelId(stat.modelId);
  const displayName = modelDisplayName(stat);
  const primaryTps = resolveModelPrimaryTps(stat);

  const ttftRange = rangeFootnoteText(
    stat.minFirstTokenMs,
    stat.maxFirstTokenMs,
    stat.p50FirstTokenMs,
    stat.sampleCount > 0,
    s.activityModelLatencyMedian,
  );
  const tpsFootnote = tpsFootnoteText(
    stat,
    s.activityModelLatencyMedian,
    s.activityModelLatencyExactSamples,
    s.activityModelLatencyEstimatedSamples,
  );
  const durRange = rangeFootnoteText(
    stat.minDurationMs,
    stat.maxDurationMs,
    stat.p50DurationMs,
    stat.throughputSampleCount > 0 || stat.completedCount > 0,
    s.activityModelLatencyMedian,
  );
  const callTooltip = modelCallBadge(stat, s.activityModelLatencyCallsCount, s.activityModelLatencyCompletedCalls);
  const tpsSampleSub =
    (stat.exactSampleCount ?? 0) > 0 && (stat.estimatedSampleCount ?? 0) > 0
      ? `${stat.exactSampleCount}+≈${stat.estimatedSampleCount}`
      : primaryTps && primaryTps.sampleCount > 0
        ? `n=${primaryTps.sampleCount}`
        : undefined;

  return (
    <div
      onMouseEnter={() => onHover(true)}
      onMouseLeave={() => onHover(false)}
      className={`grid items-center gap-3 px-3.5 py-2.5 transition-colors duration-150 ${GRID_COLS}`}
      style={{
        backgroundColor: highlighted
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 6%, transparent)'
          : 'transparent',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 38%, transparent)',
      }}
    >
      <ModelIdentityCell rank={rank} displayName={displayName} cleanedId={cleanedId} />

      <MetricBarCell
        value={stat.sampleCount > 0 ? formatLatencyDuration(stat.averageFirstTokenMs) : '--'}
        subText={ttftRange !== '--' ? ttftRange : undefined}
        tooltip={`${s.activityModelLatencyColAvgTtft}: ${ttftRange}`}
        ratio={progressRatio(stat.averageFirstTokenMs, maxAvgTtft)}
        color={ttftValueColor(stat)}
        isBest={isBestTtft}
      />

      <MetricBarCell
        value={primaryTps !== null ? formatLatencyTps(primaryTps.value, primaryTps.isEstimated) : '--'}
        subText={tpsSampleSub}
        tooltip={tpsFootnote !== '--' ? `${s.activityModelLatencyColAvgTps}\n${tpsFootnote}` : undefined}
        ratio={progressRatio(primaryTps?.value ?? 0, maxAvgTps)}
        color={tpsValueColor(stat)}
        isBest={isBestTps}
        emphasized
      />

      <MetricBarCell
        value={stat.averageDurationMs > 0 ? formatLatencyDuration(stat.averageDurationMs) : '--'}
        subText={durRange !== '--' ? durRange : undefined}
        tooltip={`${s.activityModelLatencyColAvgDuration}: ${durRange}`}
        ratio={progressRatio(stat.averageDurationMs, maxAvgDuration)}
        color={durationValueColor(stat)}
        isBest={isBestDuration}
      />

      <CallsMetricCell stat={stat} tooltip={callTooltip} />
    </div>
  );
}

function MetricBarCell({
  value,
  subText,
  tooltip,
  ratio,
  color,
  isBest,
  emphasized = false,
}: {
  value: string;
  subText?: string;
  tooltip?: string;
  ratio: number;
  color: string;
  isBest: boolean;
  emphasized?: boolean;
}) {
  return (
    <StudioTooltip position="above" text={tooltip} className="min-w-0 w-full">
      <div className="flex w-full min-w-0 flex-col items-end gap-1">
        <div className="flex max-w-full items-center justify-end gap-1.5">
          {isBest && <BestBadge />}
          <span
            className={`truncate font-mono tabular-nums leading-none ${
              emphasized ? 'text-[14px] font-bold' : 'text-[13px] font-semibold'
            }`}
            style={{ color }}
          >
            {value}
          </span>
        </div>
        <div
          className="h-[3px] w-full overflow-hidden rounded-full"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 38%, transparent)' }}
        >
          {ratio > 0 && (
            <div
              className="h-full rounded-full transition-[width] duration-300"
              style={{ width: `${ratio * 100}%`, backgroundColor: color }}
            />
          )}
        </div>
        {subText && (
          <span
            className="max-w-full truncate font-mono text-[11px] leading-tight tabular-nums"
            style={{ color: 'var(--studio-text-muted, #64748B)' }}
          >
            {subText}
          </span>
        )}
      </div>
    </StudioTooltip>
  );
}

import React, { useState, useEffect, useCallback, useRef } from 'react';
import { Zap, Gauge, Clock, Activity } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { fillTemplate } from '../../../../domain/model/providerUtils';
import {
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  resolveModelPrimaryTps,
  type ModelLatencyStat,
} from '../../../../domain/model/latencyStats';
import {
  modelDisplayName,
  progressRatio,
  ttftValueColor,
  tpsValueColor,
  durationValueColor,
  rangeFootnoteText,
  tpsFootnoteText,
  BestBadge,
} from './latencyDialogHelpers';

/** 对比表单元格数据。 */
interface ComparisonCell {
  stat: ModelLatencyStat;
  value: string;
  footnote: string;
  ratio: number | null;
  color: string;
  barColor?: string;
  isBest: boolean;
}

/** 对比表指标列宽度（px）。 */
const COMPARE_LABEL_WIDTH = 112;

export interface ModelComparisonTableProps {
  stats: ModelLatencyStat[];
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
  bestModelIds: { ttft: string | null; tps: string | null; duration: string | null };
  hoveredModelId?: string | null;
  onHoverModel?: (modelId: string | null) => void;
  className?: string;
}

/**
 * 并排对比视图：列为模型、行为指标，逐行标注当前最优。
 *
 * - 列宽用 `table-layout: fixed` 均分，模型多于可视宽度时横向滚动；
 * - 指标列吸左、表头吸顶，滚动后仍保持对照关系；
 * - 横向溢出时右侧渐隐提示，并把纵向滚轮转为横向滚动，降低发现成本；
 * - 悬停模型列（或上方对应 chip）时高亮整列，便于纵向读同一模型。
 */
export const ModelComparisonTable: React.FC<ModelComparisonTableProps> = ({
  stats,
  maxAvgTtft,
  maxAvgTps,
  maxAvgDuration,
  bestModelIds,
  hoveredModelId = null,
  onHoverModel,
  className,
}) => {






  const { edges, scrollRef, syncEdges } = useComparisonScroll(stats.length);

  const rows = useComparisonRows({ stats, maxAvgTtft, maxAvgTps, maxAvgDuration, bestModelIds });

  const stickyShadow = edges.start ? 'none' : '10px 0 14px -12px rgba(15, 23, 42, 0.45)';

  // 整表代理 hover：避免单元格之间切换时反复触发闪烁。
  const handleTablePointer = (event: React.MouseEvent<HTMLTableElement>) => {
    const target = (event.target as HTMLElement).closest<HTMLElement>('[data-compare-model]');
    const next = target?.dataset.compareModel ?? null;
    if (next !== hoveredModelId) onHoverModel?.(next);
  };

  return (
    <div className={`relative flex min-h-0 flex-col pb-3 ${className ?? ''}`}>
      <div
        ref={scrollRef}
        onScroll={syncEdges}
        className="min-h-0 flex-1 overflow-auto"
        style={{ overscrollBehaviorX: 'contain' }}
      >
        <table
          className="w-full border-separate border-spacing-0 text-left"
          style={{ tableLayout: 'fixed', minWidth: COMPARE_LABEL_WIDTH + stats.length * 152 }}
          onMouseOver={handleTablePointer}
          onMouseLeave={() => onHoverModel?.(null)}
        >
          <thead>
            <tr>
              <th
                aria-hidden="true"
                className="sticky left-0 top-0 z-30 p-0"
                style={{
                  width: COMPARE_LABEL_WIDTH,
                  backgroundColor: headerBackground,
                  borderBottom: cellDivider,
                  boxShadow: stickyShadow,
                }}
              />
              {stats.map((stat) => {
                const name = modelDisplayName(stat);
                const cleanedId = cleanModelId(stat.modelId);
                const isHovered = hoveredModelId === stat.modelId;
                return (
                  <th
                    key={stat.modelId}
                    scope="col"
                    data-compare-model={stat.modelId}
                    className="sticky top-0 z-20 px-2.5 pb-2 pt-1 align-bottom font-normal transition-colors duration-150"
                    style={{
                      backgroundColor: isHovered ? headerHoverBackground : headerBackground,
                      borderBottom: cellDivider,
                      borderLeft: cellDivider,
                    }}
                  >
                    <span
                      className="line-clamp-2 break-words text-[12px] font-bold leading-[1.3]"
                      style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                      title={name !== cleanedId ? `${name} · ${cleanedId}` : name}
                    >
                      {name}
                    </span>
                  </th>
                );
              })}
            </tr>
          </thead>
          <ComparisonBody rows={rows} hoveredModelId={hoveredModelId} stickyShadow={stickyShadow} />
        </table>
      </div>

      {/* 右侧渐隐：提示还有更多模型列可横向滚动 */}
      {!edges.end && (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 right-0 z-40 w-10"
          style={{ background: `linear-gradient(to left, ${stickyBackground} 8%, transparent)` }}
        />
      )}
    </div>
  );
};

function useComparisonScroll(columnCount: number) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const [edges, setEdges] = useState({ start: true, end: true });
  const syncEdges = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const start = el.scrollLeft <= 2;
    const end = el.scrollLeft + el.clientWidth >= el.scrollWidth - 2;
    setEdges((prev) => (prev.start === start && prev.end === end ? prev : { start, end }));
  }, []);

  useEffect(() => {
    syncEdges();
    const el = scrollRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(syncEdges);
    observer.observe(el);
    return () => observer.disconnect();
  }, [syncEdges, columnCount]);

  // 纵向滚轮转横向：仅在内层与所有可滚动祖先都已无法纵向滚动时才接管，
  // 否则会把弹窗内容区的纵向滚动吃掉，导致滚不到表格最前/最后。
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;

    const canScrollVertically = (node: HTMLElement, deltaY: number): boolean => {
      const max = node.scrollHeight - node.clientHeight;
      if (max <= 1) return false;
      return deltaY > 0 ? node.scrollTop < max - 1 : node.scrollTop > 0;
    };

    // 祖先链稳定，挂载时一次性收集可纵向滚动的节点。
    const scrollAncestors: HTMLElement[] = [];
    let ancestor = el.parentElement;
    while (ancestor) {
      const overflowY = getComputedStyle(ancestor).overflowY;
      if (overflowY === 'auto' || overflowY === 'scroll') scrollAncestors.push(ancestor);
      ancestor = ancestor.parentElement;
    }

    const onWheel = (event: WheelEvent) => {
      // 横向手势交给原生滚动（带惯性，能精确滚到两端）。
      if (Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return;
      const maxLeft = el.scrollWidth - el.clientWidth;
      if (maxLeft <= 1) return;
      // 内层或外层还有纵向滚动空间时，优先让原生纵向滚动生效。
      if (canScrollVertically(el, event.deltaY)) return;
      if (scrollAncestors.some((node) => canScrollVertically(node, event.deltaY))) return;
      const next = Math.min(Math.max(el.scrollLeft + event.deltaY, 0), maxLeft);
      // 已到横向边界：不吞事件，交给外层链。
      if (next === el.scrollLeft) return;
      el.scrollLeft = next;
      event.preventDefault();
    };

    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);
  return { edges, scrollRef, syncEdges };
}


const stickyBackground = 'var(--md-sys-color-surface-container-high, #FFFFFF)';
const headerBackground = `color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 32%, ${stickyBackground})`;
const headerHoverBackground = `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 9%, ${stickyBackground})`;
const columnHoverBackground = 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 6%, transparent)';
const dividerColor = 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)';
const mutedColor = 'var(--md-sys-color-on-surface-variant, #475569)';
const trackColor = 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)';
const cellDivider = `1px solid ${dividerColor}`;


function useComparisonRows({ stats, maxAvgTtft, maxAvgTps, maxAvgDuration, bestModelIds }: ModelComparisonTableProps) {
  const { s } = useTranslation();
  const medianLabel = s.activityModelLatencyMedian;
  const totalCalls = Math.max(1, ...stats.map((stat) => stat.totalRequests));

  const rows: Array<{ key: string; icon: React.ReactNode; label: string; cells: ComparisonCell[] }> = [
    {
      key: 'ttft',
      icon: <Zap size={12} />,
      label: s.activityModelLatencyColAvgTtft,
      cells: stats.map((stat) => ({
        stat,
        value: stat.sampleCount > 0 ? formatLatencyDuration(stat.averageFirstTokenMs) : '--',
        footnote: rangeFootnoteText(
          stat.minFirstTokenMs,
          stat.maxFirstTokenMs,
          stat.p50FirstTokenMs,
          stat.sampleCount > 0,
          medianLabel,
        ),
        ratio: progressRatio(stat.averageFirstTokenMs, maxAvgTtft),
        color: ttftValueColor(stat),
        isBest: bestModelIds.ttft === stat.modelId,
      })),
    },
    {
      key: 'tps',
      icon: <Gauge size={12} />,
      label: s.activityModelLatencyColAvgTps,
      cells: stats.map((stat) => {
        const primaryTps = resolveModelPrimaryTps(stat);
        return {
          stat,
          value: primaryTps !== null ? formatLatencyTps(primaryTps.value, primaryTps.isEstimated) : '--',
          footnote: tpsFootnoteText(
            stat,
            medianLabel,
            s.activityModelLatencyExactSamples,
            s.activityModelLatencyEstimatedSamples,
          ),
          ratio: progressRatio(primaryTps?.value ?? 0, maxAvgTps),
          color: tpsValueColor(stat),
          isBest: bestModelIds.tps === stat.modelId,
        };
      }),
    },
    {
      key: 'duration',
      icon: <Clock size={12} />,
      label: s.activityModelLatencyColAvgDuration,
      cells: stats.map((stat) => ({
        stat,
        value: stat.averageDurationMs > 0 ? formatLatencyDuration(stat.averageDurationMs) : '--',
        footnote: rangeFootnoteText(
          stat.minDurationMs,
          stat.maxDurationMs,
          stat.p50DurationMs,
          stat.throughputSampleCount > 0 || stat.completedCount > 0,
          medianLabel,
        ),
        ratio: progressRatio(stat.averageDurationMs, maxAvgDuration),
        color: durationValueColor(stat),
        isBest: bestModelIds.duration === stat.modelId,
      })),
    },
    {
      key: 'calls',
      icon: <Activity size={12} />,
      label: s.activityModelLatencyColCalls,
      cells: stats.map((stat) => ({
        stat,
        value: String(stat.totalRequests),
        footnote: fillTemplate(s.activityModelLatencyCompletedOnly, {
          count: stat.completedCount,
        }),
        ratio: progressRatio(stat.totalRequests, totalCalls),
        color: mutedColor,
        barColor: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)',
        isBest: false,
      })),
    },
  ];
  return rows;
}


function ComparisonBody({ rows, hoveredModelId, stickyShadow }: {
  rows: ReturnType<typeof useComparisonRows>; hoveredModelId: string | null; stickyShadow: string;
}) {
  return (
    <tbody>
      {rows.map((row) => (
        <tr key={row.key}>
          <th
            scope="row"
            className="sticky left-0 z-10 px-1 py-2 align-middle text-left font-medium"
            style={{
              width: COMPARE_LABEL_WIDTH,
              backgroundColor: stickyBackground,
              borderBottom: cellDivider,
              boxShadow: stickyShadow,
            }}
          >
            <span
              className="flex items-center gap-1 text-[11px] leading-tight"
              style={{ color: mutedColor }}
            >
              <span className="shrink-0">{row.icon}</span>
              <span>{row.label}</span>
            </span>
          </th>
          {row.cells.map((cell) => {
            const isHovered = hoveredModelId === cell.stat.modelId;
            return (
              <td
                key={cell.stat.modelId}
                data-compare-model={cell.stat.modelId}
                className="px-2.5 py-2 align-top transition-colors duration-150"
                style={{
                  borderBottom: cellDivider,
                  borderLeft: cellDivider,
                  backgroundColor: isHovered ? columnHoverBackground : undefined,
                }}
              >
                <div className="flex items-center justify-between gap-1">
                  <span
                    className="truncate text-[15px] font-bold tabular-nums"
                    style={{ color: cell.color }}
                    title={cell.value}
                  >
                    {cell.value}
                  </span>
                  {cell.isBest && <BestBadge />}
                </div>
                {cell.ratio !== null && (
                  <div
                    className="mt-1 h-1 w-full overflow-hidden rounded-full"
                    style={{ backgroundColor: trackColor }}
                  >
                    {cell.ratio > 0 && (
                      <div
                        className="h-full rounded-full transition-[width] duration-300"
                        style={{
                          width: `${cell.ratio * 100}%`,
                          backgroundColor: cell.barColor ?? cell.color,
                        }}
                      />
                    )}
                  </div>
                )}
                {cell.footnote !== '' && (
                  <span
                    className="mt-1 block truncate text-[11px] tabular-nums"
                    style={{
                      color: 'var(--studio-text-muted, #4B5B70)',
                    }}
                    title={cell.footnote}
                  >
                    {cell.footnote}
                  </span>
                )}
              </td>
            );
          })}
        </tr>
      ))}
    </tbody>
  );
}

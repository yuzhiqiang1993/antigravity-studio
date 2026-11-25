import React from 'react';
import { Zap, Gauge, Clock } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { fillTemplate } from '../../../../domain/model/providerUtils';
import {
  formatLatencyDuration,
  formatLatencyTps,
  type ModelLatencyStat,
} from '../../../../domain/model/latencyStats';
import {
  modelDisplayName,
  ttftValueColor,
  tpsValueColor,
  durationValueColor,
  rangeFootnoteText,
  tpsFootnoteText,
  ttftBestValue,
  tpsBestValue,
  durationBestValue,
  pickBestStat,
  BestBadge,
} from './latencyDialogHelpers';

/** 「最佳」视图的展示行。 */
interface BestHighlightRow {
  key: string;
  icon: React.ReactNode;
  label: string;
  modelId: string;
  modelName: string;
  valueText: string;
  valueColor: string;
  footnote: string;
  detailText: string;
}

export interface ModelBestHighlightsProps {
  stats: ModelLatencyStat[];
  hoveredModelId?: string | null;
  onHoverModel?: (modelId: string | null) => void;
}

/**
 * 「最佳」视图：按指标列出当前对比范围内表现最好的模型。
 *
 * - 覆盖首字响应 / 生成速率 / 会话总耗时三个性能指标，调用次数属用量不做优劣标注；
 * - 最优判定与对比表共用 `pickBestStat`（首字、耗时取最小，速率取最大）；
 * - 领先幅度低于各指标的可感知阈值时标记为持平，不把毫秒级抖动当成优势。
 */
export const ModelBestHighlights: React.FC<ModelBestHighlightsProps> = ({
  stats,
  hoveredModelId = null,
  onHoverModel,
}) => {
  const { s } = useTranslation();

  const mutedColor = 'var(--md-sys-color-on-surface-variant, #475569)';
  const subtleColor = 'var(--studio-text-muted, #4B5B70)';

  const rows = useHighlightRows(stats);

  if (rows.length === 0) {
    return (
      <div className="flex h-full w-full items-center justify-center py-12">
        <span className="text-[12px]" style={{ color: mutedColor }}>
          {s.activityModelLatencyEmpty}
        </span>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2.5">
      {rows.map((row) => {
        const isHovered = hoveredModelId === row.modelId;
        return (
          <div
            key={row.key}
            onMouseEnter={() => onHoverModel?.(row.modelId)}
            onMouseLeave={() => onHoverModel?.(null)}
            className="flex flex-col gap-1.5 rounded-xl border px-3.5 py-2.5 transition-[border-color,box-shadow] duration-200 hover:shadow-sm"
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: isHovered
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
            }}
          >
            <div className="flex items-center justify-between gap-2">
              <span
                className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium"
                style={{ color: mutedColor }}
              >
                <span
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md"
                  style={{
                    backgroundColor: `color-mix(in srgb, ${row.valueColor} 12%, transparent)`,
                    color: row.valueColor,
                  }}
                >
                  {row.icon}
                </span>
                <span className="truncate" title={row.label}>
                  {row.label}
                </span>
              </span>
              <BestBadge />
            </div>

            <div className="flex items-end justify-between gap-3">
              <span
                className="min-w-0 flex-1 truncate text-[14px] font-bold"
                style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                title={row.modelName}
              >
                {row.modelName}
              </span>
              <span
                className="shrink-0 text-[18px] font-bold tabular-nums"
                style={{ color: row.valueColor }}
              >
                {row.valueText}
              </span>
            </div>

            <div
              className="flex items-center justify-between gap-2 text-[10px]"
              style={{ color: subtleColor }}
            >
              <span className="truncate" title={row.footnote}>
                {row.footnote}
              </span>
              <span className="shrink-0 truncate" title={row.detailText}>
                {row.detailText}
              </span>
            </div>
          </div>
        );
      })}
    </div>
  );
};

function useHighlightRows(stats: ModelBestHighlightsProps["stats"]) {
  const { s } = useTranslation();
  const medianLabel = s.activityModelLatencyMedian;
  const leadFootnote = (
    delta: number | null,
    threshold: number,
    format: (value: number) => string,
  ): string => {
    if (delta === null) return s.activityModelLatencyBestSingle;
    if (delta < threshold) return s.activityModelLatencyBestTie;
    return fillTemplate(s.activityModelLatencyBestLead, { delta: format(delta) });
  };

  const rows: BestHighlightRow[] = [];
  const ttft = pickBestStat(stats, ttftBestValue, 'min');
  const tps = pickBestStat(stats, tpsBestValue, 'max');
  const duration = pickBestStat(stats, durationBestValue, 'min');

  if (ttft) {
    rows.push({
      key: 'ttft',
      icon: <Zap size={13} />,
      label: s.activityModelLatencyColAvgTtft,
      modelId: ttft.best.modelId,
      modelName: modelDisplayName(ttft.best),
      valueText: formatLatencyDuration(ttft.value),
      valueColor: ttftValueColor(ttft.best),
      footnote: leadFootnote(ttft.delta, 50, formatLatencyDuration),
      detailText: rangeFootnoteText(
        ttft.best.minFirstTokenMs,
        ttft.best.maxFirstTokenMs,
        ttft.best.p50FirstTokenMs,
        ttft.best.sampleCount > 0,
        medianLabel,
      ),
    });
  }

  if (tps) {
    rows.push({
      key: 'tps',
      icon: <Gauge size={13} />,
      label: s.activityModelLatencyColAvgTps,
      modelId: tps.best.modelId,
      modelName: modelDisplayName(tps.best),
      valueText: formatLatencyTps(tps.value),
      valueColor: tpsValueColor(tps.best),
      footnote: leadFootnote(tps.delta, 0.5, formatLatencyTps),
      detailText: tpsFootnoteText(tps.best, medianLabel),
    });
  }

  if (duration) {
    rows.push({
      key: 'duration',
      icon: <Clock size={13} />,
      label: s.activityModelLatencyColAvgDuration,
      modelId: duration.best.modelId,
      modelName: modelDisplayName(duration.best),
      valueText: formatLatencyDuration(duration.value),
      valueColor: durationValueColor(duration.best),
      footnote: leadFootnote(duration.delta, 50, formatLatencyDuration),
      detailText: rangeFootnoteText(
        duration.best.minDurationMs,
        duration.best.maxDurationMs,
        duration.best.p50DurationMs,
        duration.best.throughputSampleCount > 0 || duration.best.completedCount > 0,
        medianLabel,
      ),
    });
  }
  return rows;
}

import React from 'react';
import { AlertTriangle } from 'lucide-react';
import type { ActivityLog } from '../../types';
import { formatDuration } from '../../utils/format';
import { SURFACE_SUNKEN, TEXT_TERTIARY } from '../../domain/activity/activityDetailHelpers';
import { SectionCard, DetailRow, MetricTile } from './ActivityDetailPrimitives';

/** 2. 时延与吞吐板块 */
interface TimingProps {
  log: ActivityLog;
  isPending: boolean;
  durationMs: number;
  firstTokenMs: number | null;
  firstTextMs: number | null;
  generationMs: number | null;
  generationTps: number | null;
  isSpeedEstimated?: boolean;
  throughputTps: number | null;
  speedReasonText: string;
  segments: Array<{ label: string; ms: number; color: string }>;
  label: (key: string, fallback: string) => string;
}

function TimingBreakdown({ segments, durationMs, label }: TimingProps) {
  if (!segments.length) return null;
  return (
    <div className="space-y-1.5 pt-1">
      <div className="flex h-2.5 overflow-hidden rounded-full" style={{ backgroundColor: SURFACE_SUNKEN }}>
        {segments.map((seg) => (
          <div
            key={seg.label}
            style={{ width: `${Math.max(2, (seg.ms / durationMs) * 100)}%`, backgroundColor: seg.color }}
            title={`${seg.label}: ${seg.ms}ms`}
          />
        ))}
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-[10px]" style={{ color: TEXT_TERTIARY }}>
        {segments.map((seg) => (
          <span key={seg.label} className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-sm" style={{ backgroundColor: seg.color }} />
            {seg.label} · {seg.ms}ms
          </span>
        ))}
      </div>
      <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
        {label(
          'activityTimingExplanation',
          '按代理实际交付时间划分，内容可能包含思考、正文和工具调用；目前无法单独区分排队、预填充与思考耗时。',
        )}
      </p>
    </div>
  );
}

function resolveTimingSpeedNote(
  generationTps: number | null,
  isSpeedEstimated: boolean,
  generationMs: number | null,
  label: (key: string, fallback: string) => string,
): string | null {
  if (generationTps == null) return null;
  const windowLabel =
    generationMs != null && generationMs > 0 ? `${(generationMs / 1000).toFixed(3)}s` : null;
  if (isSpeedEstimated) {
    return windowLabel
      ? label('activitySpeedEstimatedNote', '首块后交付速率估算 · 观测窗口 $window').replace(
          '$window',
          windowLabel,
        )
      : label('activitySpeedEstimatedNoteNoWindow', '首块后交付速率估算');
  }
  return windowLabel
    ? label('activitySpeedExactNote', '精确逐 Token 解码速率 · 首字后观测窗口 $window').replace(
        '$window',
        windowLabel,
      )
    : label('activitySpeedExactNoteNoWindow', '精确逐 Token 解码速率 (剔除首 Token)');
}

function TimingStallAlert({ log, label }: Pick<TimingProps, 'log' | 'label'>) {
  if ((log.stall_count ?? 0) <= 0) return null;
  return (
    <div
      className="flex items-start gap-2 rounded-lg border p-2.5 text-xs"
      style={{
        backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
        borderColor: 'var(--studio-badge-warning-border)',
        color: 'var(--studio-badge-warning-fg, #78350F)',
      }}
    >
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="space-y-0.5">
        <div className="font-semibold">
          {label('activityDetailStallDetected', '观测到流式传输卡顿 $count 次').replace(
            '$count',
            String(log.stall_count),
          )}
        </div>
        <div className="text-[11px]">
          {label('activityDetailStallDetail', '卡顿累计时长 $duration · 最大单分片等待间隔 $gap')
            .replace('$duration', formatDuration(log.stall_duration_ms ?? 0))
            .replace('$gap', `${log.max_chunk_gap_ms ?? 0}ms`)}
        </div>
      </div>
    </div>
  );
}

export const ActivityTimingSection: React.FC<TimingProps> = (props) => {
  const {
    log,
    isPending,
    firstTokenMs,
    firstTextMs,
    generationMs,
    generationTps,
    isSpeedEstimated = false,
    throughputTps,
    speedReasonText,
    label,
  } = props;
  const speedNote = resolveTimingSpeedNote(generationTps, isSpeedEstimated, generationMs, label);

  return (
    <SectionCard title={label('activityDetailTimingTitle', '时延与速率细分')}>
      <div className="grid grid-cols-2 gap-2">
        <MetricTile
          label={label('activityDetailDuration', '端到端总延迟')}
          value={isPending ? label('activityProcessing', '处理中...') : formatDuration(log.duration_ms)}
          tone="var(--studio-text-info, #075985)"
        />
        <MetricTile
          label={label('activityDetailFirstToken', '首字生成延迟 (TTFT)')}
          value={firstTokenMs != null ? formatDuration(firstTokenMs) : '—'}
          tone="var(--studio-text-accent, #075985)"
        />
        <MetricTile
          label={label('activityDetailGenerationDuration', '生成吐字耗时')}
          value={generationMs != null ? formatDuration(generationMs) : '—'}
          tone="var(--studio-text-secondary, #334155)"
        />
        <MetricTile
          label={label('activityDetailTps', '输出速率 (TPS)')}
          value={
            isPending
              ? label('activityProcessing', '处理中...')
              : generationTps != null
                ? `${isSpeedEstimated ? '≈' : ''}${generationTps.toFixed(1)} tok/s`
                : speedReasonText
                  ? `-- (${speedReasonText})`
                  : '--'
          }
          tone="var(--studio-text-accent, #075985)"
        />
        <MetricTile
          label={label('activityDetailThroughput', '端到端有效速率')}
          value={
            isPending
              ? label('activityProcessing', '处理中...')
              : throughputTps != null
                ? `${throughputTps.toFixed(1)} tok/s`
                : '--'
          }
        />
      </div>

      {(speedNote || throughputTps != null) && (
        <div className="space-y-0.5 text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
          {speedNote && <p>{speedNote}</p>}
          {throughputTps != null && (
            <p>
              {label(
                'activityEffectiveRateNote',
                '端到端有效速率：(输出 + 推理 Token) ÷ 总耗时，含首字等待',
              )}
            </p>
          )}
        </div>
      )}

      {firstTextMs != null && (
        <DetailRow
          name={label('activityFirstTextLabel', '首文本')}
          value={formatDuration(firstTextMs)}
          mono
        />
      )}
      <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
        {label(
          'activityFirstTextExplanation',
          '从请求开始到首个内容或文字成功写出的耗时 (TTFT)。',
        )}
      </p>

      <TimingBreakdown {...props} />
      <TimingStallAlert log={log} label={label} />
    </SectionCard>
  );
};

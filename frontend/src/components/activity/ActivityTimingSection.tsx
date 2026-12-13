import React from 'react';
import { AlertTriangle } from 'lucide-react';
import type { I18nDictionary } from '../../i18n';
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
  s: I18nDictionary;
}

function timingNote(template: string, windowLabel: string | null): string {
  return windowLabel ? template.replace('$window', windowLabel) : template;
}

function TimingBreakdown({ segments, durationMs, s }: TimingProps) {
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
        {s.activityTimingExplanation}
      </p>
    </div>
  );
}

function resolveTimingSpeedNote(
  generationTps: number | null,
  isSpeedEstimated: boolean,
  generationMs: number | null,
  s: I18nDictionary,
): string | null {
  if (generationTps == null) return null;
  const windowLabel = generationMs != null && generationMs > 0 ? `${(generationMs / 1000).toFixed(3)}s` : null;
  return isSpeedEstimated
    ? timingNote(windowLabel ? s.activitySpeedEstimatedNote : s.activitySpeedEstimatedNoteNoWindow, windowLabel)
    : timingNote(windowLabel ? s.activitySpeedExactNote : s.activitySpeedExactNoteNoWindow, windowLabel);
}

function TimingStallAlert({ log, s }: Pick<TimingProps, 'log' | 's'>) {
  if ((log.stall_count ?? 0) <= 0) return null;
  return (
    <div
      className="flex items-start gap-2 rounded-lg border p-2.5 text-xs"
      style={{
        backgroundColor: 'var(--studio-badge-warning-bg)',
        borderColor: 'var(--studio-badge-warning-border)',
        color: 'var(--studio-badge-warning-fg)',
      }}
    >
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="space-y-0.5">
        <div className="font-semibold">
          {s.activityDetailStallDetected.replace('$count', String(log.stall_count))}
        </div>
        <div className="text-[11px]">
          {s.activityDetailStallDetail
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
    s,
  } = props;
  const speedNote = resolveTimingSpeedNote(generationTps, isSpeedEstimated, generationMs, s);
  const pending = s.activityProcessing;

  return (
    <SectionCard title={s.activityDetailTimingTitle}>
      <div className="grid grid-cols-2 gap-2">
        <MetricTile
          label={s.activityDetailDuration}
          value={isPending ? pending : formatDuration(log.duration_ms)}
          tone="var(--studio-text-info)"
        />
        <MetricTile
          label={s.activityDetailFirstToken}
          value={firstTokenMs != null ? formatDuration(firstTokenMs) : '—'}
          tone="var(--studio-text-accent)"
        />
        <MetricTile
          label={s.activityDetailGenerationDuration}
          value={generationMs != null ? formatDuration(generationMs) : '—'}
          tone="var(--studio-text-secondary)"
        />
        <MetricTile
          label={s.activityDetailTps}
          value={
            isPending
              ? pending
              : generationTps != null
                ? `${isSpeedEstimated ? '≈' : ''}${generationTps.toFixed(1)} tok/s`
                : speedReasonText
                  ? `-- (${speedReasonText})`
                  : '--'
          }
          tone="var(--studio-text-accent)"
        />
        <MetricTile
          label={s.activityDetailThroughput}
          value={isPending ? pending : throughputTps != null ? `${throughputTps.toFixed(1)} tok/s` : '--'}
        />
      </div>

      {(speedNote || throughputTps != null) && (
        <div className="space-y-0.5 text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
          {speedNote && <p>{speedNote}</p>}
          {throughputTps != null && <p>{s.activityEffectiveRateNote}</p>}
        </div>
      )}

      {firstTextMs != null && (
        <DetailRow name={s.activityFirstTextLabel} value={formatDuration(firstTextMs)} mono />
      )}
      <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
        {s.activityFirstTextExplanation}
      </p>

      <TimingBreakdown {...props} />
      <TimingStallAlert log={log} s={s} />
    </SectionCard>
  );
};

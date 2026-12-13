import { CheckCircle2, Loader2, Radio } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { NodeCheckActiveItem, NodeCheckResult, NodeCheckSnapshot } from '../../types/ipc';
import {
  formatActiveNodeStep,
  nodeCheckStageLabel,
  nodeResultGroup,
  nodeResultStatusLabel,
} from '../../domain/network/nodeCheckPresentation';

function liveResultTone(status: string): { dot: string; badge: string } {
  if (status === 'passed' || status === 'candidate') {
    return {
      dot: 'var(--studio-badge-success-dot)',
      badge: 'border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)]',
    };
  }
  const group = nodeResultGroup(status);
  if (group === 'failed') {
    return {
      dot: 'var(--studio-badge-error-dot)',
      badge: 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
    };
  }
  if (group === 'region' || group === 'component' || status === 'rate_limited' || status === 'region_limited') {
    return {
      dot: 'var(--studio-badge-warning-dot)',
      badge: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
    };
  }
  return {
    dot: 'var(--studio-badge-neutral-dot)',
    badge: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]',
  };
}

export function NodeCheckProgressPane({ snapshot }: { snapshot: NodeCheckSnapshot }) {
  const { s, t } = useTranslation();
  const stageTitle = nodeCheckStageLabel(snapshot.stage, s);
  const hasTotal = snapshot.total > 0;
  const percent = hasTotal ? Math.min(100, Math.round((snapshot.completed / snapshot.total) * 100)) : 0;
  const active = snapshot.active ?? [];
  const recent = snapshot.recent ?? [];
  const inDeepPhase = snapshot.stage === 'deep' || snapshot.stage === 'waiting';

  return (
    <div className="space-y-4">
      <div
        role="status"
        aria-live="polite"
        className="space-y-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container)] p-4"
      >
        <PhaseIndicator inDeepPhase={inDeepPhase} />

        <div className="flex items-center justify-between gap-3">
          <span className="flex min-w-0 items-center gap-2 text-[13px] font-semibold text-[var(--studio-text-primary)]">
            <Loader2 size={14} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
            <span className="truncate">{stageTitle}</span>
          </span>
          {hasTotal && (
            <span className="shrink-0 font-mono text-xs font-semibold tabular-nums text-[var(--studio-text-primary)]">
              {snapshot.completed} / {snapshot.total}
              <span className="ml-1.5 text-[11px] font-normal text-[var(--studio-text-secondary)]">
                ({percent}%)
              </span>
            </span>
          )}
        </div>

        <div
          className="h-2 w-full overflow-hidden rounded-full"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 16%, transparent)' }}
        >
          {hasTotal ? (
            <div
              className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-300 ease-out"
              style={{ width: `${Math.max(percent, snapshot.completed > 0 ? 3 : 0)}%` }}
            />
          ) : (
            <div className="studio-progress-indeterminate h-full w-2/5 rounded-full bg-[var(--md-sys-color-primary)]" />
          )}
        </div>

        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-[var(--studio-text-secondary)]">
          <span className="tabular-nums">{t('nodeCheckQualified', { count: snapshot.qualified })}</span>
          {snapshot.skipped > 0 && (
            <span className="tabular-nums">{t('nodeCheckSkipped', { count: snapshot.skipped })}</span>
          )}
          {snapshot.notices > 0 && (
            <span className="tabular-nums">{t('nodeCheckNotices', { count: snapshot.notices })}</span>
          )}
        </div>
      </div>

      {active.length > 0 ? (
        <ActiveNodesSection items={active} />
      ) : snapshot.stage === 'preparing' ? (
        <p className="rounded-xl border border-dashed border-[var(--md-sys-color-outline-variant)] px-4 py-5 text-center text-xs text-[var(--studio-text-secondary)]">
          {s.nodeCheckLivePreparingHint}
        </p>
      ) : null}

      {recent.length > 0 && <RecentFeedSection items={recent} />}
    </div>
  );
}

function PhaseIndicator({ inDeepPhase }: { inDeepPhase: boolean }) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-2 text-[11px] font-semibold">
      <span
        className={clsx(
          'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5',
          inDeepPhase
            ? 'border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)]'
            : 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]',
        )}
      >
        {inDeepPhase ? <CheckCircle2 size={11} /> : <span className="h-1.5 w-1.5 rounded-full bg-[var(--md-sys-color-primary)]" />}
        <span>1. {s.nodeCheckLivePhaseScreen}</span>
      </span>
      <span aria-hidden="true" className="text-[var(--studio-text-muted)]">→</span>
      <span
        className={clsx(
          'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5',
          inDeepPhase
            ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
            : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-muted)]',
        )}
      >
        <span
          className="h-1.5 w-1.5 rounded-full"
          style={{ backgroundColor: inDeepPhase ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-outline)' }}
        />
        <span>2. {s.nodeCheckLivePhaseDeep}</span>
      </span>
    </div>
  );
}

function ActiveNodesSection({ items }: { items: NodeCheckActiveItem[] }) {
  const { s } = useTranslation();
  const single = items.length === 1;
  const dense = items.length > 4;

  return (
    <section className="space-y-2">
      <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-primary)]">
        <Radio size={13} className="text-[var(--studio-text-accent)]" />
        <span>{s.nodeCheckLiveActiveTitle} · {items.length}</span>
      </div>
      <div
        className={clsx(
          'grid gap-2',
          single ? 'grid-cols-1' : 'grid-cols-1 sm:grid-cols-2',
          dense && 'max-h-56 overflow-y-auto pr-0.5',
        )}
      >
        {items.map((item, index) => (
          <ActiveNodeCard key={`${item.provider}-${item.name}-${index}`} item={item} compact={dense} />
        ))}
      </div>
    </section>
  );
}

function ActiveNodeCard({ item, compact = false }: { item: NodeCheckActiveItem; compact?: boolean }) {
  const { s } = useTranslation();
  const direct = item.protocol === 'direct';
  const stepLabel = formatActiveNodeStep(item, s);
  const hasSubProgress = Boolean(item.total && item.total > 0);
  const subPercent = hasSubProgress
    ? Math.min(100, Math.round(((item.current ?? 0) / (item.total ?? 1)) * 100))
    : 0;

  return (
    <div
      className={clsx('flex flex-col gap-1.5 rounded-xl border', compact ? 'px-2.5 py-2' : 'px-3 py-2.5')}
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary-container) 28%, var(--md-sys-color-surface))',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 32%, transparent)',
      }}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-1.5 truncate text-xs font-semibold text-[var(--studio-text-primary)]">
            <Loader2 size={12} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
            <span className="truncate">{direct ? s.nodeCheckDirect : item.name}</span>
          </p>
          <p className="mt-0.5 truncate pl-4 text-[10.5px] text-[var(--studio-text-secondary)]">
            {direct ? s.nodeCheckDirect : item.provider || s.nodeCheckLocal}
            {item.region ? ` · ${item.region}` : ''}
            {' · '}
            {direct ? s.nodeCheckDirectProtocol : item.protocol || '—'}
          </p>
        </div>

        <span className="studio-badge-active shrink-0 rounded-full border px-2 py-0.5 font-mono text-[10.5px] font-semibold tabular-nums">
          {stepLabel}
        </span>
      </div>

      {hasSubProgress && (
        <div
          className="h-1 w-full overflow-hidden rounded-full"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 16%, transparent)' }}
        >
          <div
            className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-200"
            style={{ width: `${subPercent}%` }}
          />
        </div>
      )}
    </div>
  );
}

function RecentFeedSection({ items }: { items: NodeCheckResult[] }) {
  const { s } = useTranslation();
  return (
    <section className="space-y-2">
      <div className="flex items-center justify-between gap-2 text-xs font-semibold text-[var(--studio-text-primary)]">
        <span>{s.nodeCheckLiveRecentTitle}</span>
        <span className="font-mono text-[11px] font-normal tabular-nums text-[var(--studio-text-muted)]">
          {items.length}
        </span>
      </div>
      <div className="max-h-56 space-y-1.5 overflow-y-auto rounded-xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] p-2">
        {items.map((item, index) => (
          <RecentFeedRow key={`${item.provider}-${item.name}-${item.status}-${index}`} item={item} />
        ))}
      </div>
    </section>
  );
}

function RecentFeedRow({ item }: { item: NodeCheckResult }) {
  const { s } = useTranslation();
  const direct = item.protocol === 'direct';
  const tone = liveResultTone(item.status);
  const metricParts: string[] = [];
  if (item.region) metricParts.push(item.region);
  if (item.worst_ms > 0) metricParts.push(`${item.worst_ms} ms`);
  else if (item.latency_ms > 0) metricParts.push(`${item.latency_ms} ms`);
  if (item.bytes_per_sec > 0) metricParts.push(`${(item.bytes_per_sec / 1048576).toFixed(2)} MiB/s`);

  return (
    <div className="flex items-center justify-between gap-2 rounded-lg bg-[var(--md-sys-color-surface)] px-2.5 py-1.5 text-xs">
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: tone.dot }} />
        <span className="truncate font-medium text-[var(--studio-text-primary)]">
          {direct ? s.nodeCheckDirect : item.name}
        </span>
        {!direct && item.provider && (
          <span className="hidden truncate text-[10.5px] text-[var(--studio-text-muted)] sm:inline">
            {item.provider}
          </span>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-2">
        {metricParts.length > 0 && (
          <span className="font-mono text-[10.5px] tabular-nums text-[var(--studio-text-secondary)]">
            {metricParts.join(' · ')}
          </span>
        )}
        <span className={clsx('rounded-full border px-2 py-0.5 text-[10px] font-semibold', tone.badge)}>
          {nodeResultStatusLabel(item.status, s)}
        </span>
      </div>
    </div>
  );
}

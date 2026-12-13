import { useMemo, useState } from 'react';
import { CheckCircle2, Copy, Search, Trophy, X } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { NodeCheckResult, NodeCheckSnapshot } from '../../types/ipc';
import {
  formatNodeCheckTimestamp,
  nodeResultGroup,
  nodeResultStatusLabel,
  summarizeNodeCheckResults,
  type NodeCheckResultGroup,
} from '../../domain/network/nodeCheckPresentation';
import { StudioButton } from '../ui/StudioButton';
import { StudioInlineAlert } from '../ui/StudioInlineAlert';
import { copyTextToClipboard } from '../../utils/clipboard';

export { nodeResultGroup };

const GROUP_DOT_COLOR: Record<NodeCheckResultGroup, string> = {
  passed: 'var(--studio-badge-success-dot)',
  failed: 'var(--studio-badge-error-dot)',
  region: 'var(--studio-badge-warning-dot)',
  pending: 'var(--studio-badge-neutral-dot)',
  unsupported: 'var(--md-sys-color-outline)',
  component: 'var(--studio-badge-warning-dot)',
};

const GROUP_STATUS_BADGE: Record<NodeCheckResultGroup, string> = {
  passed: 'border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)]',
  failed: 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
  region: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
  pending: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]',
  unsupported: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-muted)]',
  component: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
};

type GroupFilter = 'all' | NodeCheckResultGroup;

export function NodeCheckResults({ snapshot }: { snapshot: NodeCheckSnapshot }) {
  const { s, t } = useTranslation();
  const { recommendations, directResult, groups } = useMemo(
    () => summarizeNodeCheckResults(snapshot.results, s),
    [snapshot.results, s],
  );
  const checkedClock = formatNodeCheckTimestamp(snapshot.checked_at);

  return (
    <div className="space-y-4">
      <ReportOverviewBar snapshot={snapshot} checkedClock={checkedClock} />

      {recommendations.length > 0 ? (
        <RankedSection recommendations={recommendations} directResult={directResult} />
      ) : (
        <StudioInlineAlert
          variant="info"
          title={directResult ? s.nodeCheckDirectUnavailable : s.nodeCheckNoRecommendation}
        >
          {directResult ? nodeResultStatusLabel(directResult.status, s) : s.nodeCheckNoRecommendationHelp}
        </StudioInlineAlert>
      )}

      {snapshot.results.length > 0 && (
        <DetailsSection totalCount={snapshot.results.length} groups={groups} />
      )}

      <p className="text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {t('nodeCheckLimit')}
      </p>
    </div>
  );
}

function DetailsSection({
  totalCount,
  groups,
}: {
  totalCount: number;
  groups: ReturnType<typeof summarizeNodeCheckResults>['groups'];
}) {
  const { s } = useTranslation();
  const [activeGroup, setActiveGroup] = useState<GroupFilter>('all');
  const [query, setQuery] = useState('');

  const effectiveGroup: GroupFilter =
    activeGroup !== 'all' && !groups.some((group) => group.id === activeGroup) ? 'all' : activeGroup;
  const normalizedQuery = query.trim().toLowerCase();

  const visibleGroups = useMemo(() => {
    const scoped = effectiveGroup === 'all' ? groups : groups.filter((group) => group.id === effectiveGroup);
    if (!normalizedQuery) return scoped;
    return scoped
      .map((group) => ({
        ...group,
        results: group.results.filter((item) =>
          `${item.name} ${item.provider} ${item.region} ${item.protocol}`.toLowerCase().includes(normalizedQuery),
        ),
      }))
      .filter((group) => group.results.length > 0);
  }, [effectiveGroup, groups, normalizedQuery]);

  return (
    <section aria-label={s.nodeCheckMore} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-xs font-semibold text-[var(--studio-text-primary)]">
          {s.nodeCheckMore} · {totalCount}
        </h3>
        <div className="relative w-full sm:w-56">
          <Search
            size={12}
            className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--studio-text-muted)]"
          />
          <input
            type="text"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={s.nodeCheckSearchPlaceholder}
            className="h-7 w-full rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] pl-7 pr-7 text-[11.5px] text-[var(--studio-text-primary)] outline-none transition-colors focus:border-[var(--md-sys-color-primary)]"
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery('')}
              aria-label="Clear"
              className="absolute right-2 top-1/2 -translate-y-1/2 cursor-pointer text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-wrap gap-1.5">
        <FilterChip
          active={effectiveGroup === 'all'}
          label={`${s.nodeCheckFilterAll} ${totalCount}`}
          onClick={() => setActiveGroup('all')}
        />
        {groups.map((group) => (
          <FilterChip
            key={group.id}
            active={effectiveGroup === group.id}
            dotColor={GROUP_DOT_COLOR[group.id]}
            label={`${group.title} ${group.results.length}`}
            onClick={() => setActiveGroup(group.id)}
          />
        ))}
      </div>

      {visibleGroups.length === 0 ? (
        <p className="rounded-xl border border-dashed border-[var(--md-sys-color-outline-variant)] py-6 text-center text-xs text-[var(--studio-text-muted)]">
          {s.nodeCheckSearchEmpty}
        </p>
      ) : (
        <div className="space-y-3">
          {visibleGroups.map((group) => (
            <div
              key={group.id}
              className="rounded-xl border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)] p-3"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-primary)]">
                  <span
                    className="h-2 w-2 rounded-full"
                    style={{ backgroundColor: GROUP_DOT_COLOR[group.id] }}
                  />
                  <span>{group.title} · {group.results.length}</span>
                </span>
              </div>
              {['unsupported', 'component'].includes(group.id) && (
                <p className="mt-1.5 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
                  {s.nodeCheckNotTestedHelp}
                </p>
              )}
              <div className="mt-2.5 space-y-1.5">
                {group.results.map((result, index) => (
                  <ResultRow key={`${group.id}-${result.provider}-${result.name}-${index}`} result={result} />
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

function ReportOverviewBar({ snapshot, checkedClock }: { snapshot: NodeCheckSnapshot; checkedClock: string }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-[var(--md-sys-color-surface-container)] px-3.5 py-2.5 text-[11.5px] text-[var(--studio-text-secondary)]">
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
        {checkedClock && (
          <span className="font-semibold text-[var(--studio-text-primary)]">
            {t('nodeCheckLastCheckedAt', { time: checkedClock })}
          </span>
        )}
        <span className="tabular-nums">{t('nodeCheckQualified', { count: snapshot.qualified })}</span>
        {snapshot.skipped > 0 && <span className="tabular-nums">{t('nodeCheckSkipped', { count: snapshot.skipped })}</span>}
        {snapshot.notices > 0 && <span className="tabular-nums">{t('nodeCheckNotices', { count: snapshot.notices })}</span>}
      </div>
    </div>
  );
}

function FilterChip({
  active,
  dotColor,
  label,
  onClick,
}: {
  active: boolean;
  dotColor?: string;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={clsx(
        'inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-semibold transition-colors',
        active
          ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
          : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]',
      )}
    >
      {dotColor && <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: dotColor }} />}
      <span className="tabular-nums">{label}</span>
    </button>
  );
}

function ResultRow({ result }: { result: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const direct = result.protocol === 'direct';
  const group = nodeResultGroup(result.status);
  const deep = result.success > 0 || ['unstable', 'transfer'].includes(result.status);

  return (
    <div className="rounded-lg bg-[var(--md-sys-color-surface)] px-3 py-2 text-xs">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-1.5 break-words font-semibold text-[var(--studio-text-primary)]">
            {result.rank > 0 && !direct && (
              <span className="inline-flex shrink-0 items-center rounded-md bg-[var(--md-sys-color-primary-container)] px-1.5 py-0.5 font-mono text-[10px] font-bold tabular-nums text-[var(--md-sys-color-on-primary-container)]">
                #{result.rank}
              </span>
            )}
            <span>{direct ? s.nodeCheckDirect : result.name}</span>
          </p>
          <p className="mt-0.5 break-words text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {direct ? s.nodeCheckDirect : result.provider || s.nodeCheckLocal}
            {' · '}
            {result.region || '—'}
            {' · '}
            {direct ? s.nodeCheckDirectProtocol : result.protocol || '—'}
            {result.latency_ms > 0 && ` · ${result.latency_ms} ms`}
          </p>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <span className={clsx('rounded-full border px-2 py-0.5 text-[10.5px] font-semibold', GROUP_STATUS_BADGE[group])}>
            {nodeResultStatusLabel(result.status, s)}
          </span>
          {!direct && (
            <button
              type="button"
              onClick={() => void copyTextToClipboard(result.name, s.nodeCheckCopied)}
              title={s.nodeCheckCopy}
              aria-label={s.nodeCheckCopy}
              className="cursor-pointer rounded-md p-1 text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-container)] hover:text-[var(--studio-text-accent)]"
            >
              <Copy size={12} />
            </button>
          )}
        </div>
      </div>

      {result.compatibility && (
        <p className="mt-1.5 text-[11px] text-[var(--md-sys-color-on-surface-variant)]" title={s.nodeCheckCompatibilityHelp}>
          {s.nodeCheckCompatibility}
        </p>
      )}
      {deep && (
        <p className="mt-1.5 font-mono text-[11px] tabular-nums text-[var(--md-sys-color-on-surface-variant)]">
          {t('nodeCheckSuccess', { count: result.success, total: Math.max(3, result.success) })} · {t('nodeCheckTransfers', { count: result.transfers })}
          {result.mean_ms > 0 && ` · ${t('nodeCheckMean', { count: result.mean_ms })}`}
          {result.worst_ms > 0 && ` · ${t('nodeCheckWorst', { count: result.worst_ms })}`}
          {result.bytes_per_sec > 0 && ` · ${(result.bytes_per_sec / 1048576).toFixed(2)} MiB/s`}
        </p>
      )}
    </div>
  );
}

function RankedSection({
  recommendations,
  directResult,
}: {
  recommendations: NodeCheckResult[];
  directResult: NodeCheckResult | undefined;
}) {
  const { s } = useTranslation();
  const primary = recommendations[0];
  const others = recommendations.slice(1);
  const directOnly = Boolean(directResult && recommendations.length === 1 && primary.protocol === 'direct');

  return (
    <section aria-label={s.nodeCheckRankingTitle} className="space-y-2.5">
      {!directOnly && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-primary)]">
            <Trophy size={13} className="text-[var(--md-sys-color-primary)]" />
            <span>{s.nodeCheckRankingTitle} · {recommendations.length}</span>
          </h3>
        </div>
      )}
      <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {directOnly ? s.nodeCheckDirectResultHelp : s.nodeCheckRecommendationHelp}
      </p>

      <PrimaryRankCard result={primary} />

      {others.length > 0 && (
        <ol className="space-y-2">
          {others.map((result) => (
            <RankedNodeRow key={`${result.rank}-${result.provider}-${result.name}`} result={result} primary={primary} />
          ))}
        </ol>
      )}
    </section>
  );
}

function PrimaryRankCard({ result }: { result: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const direct = result.protocol === 'direct';
  const exit = result.exit_group || s.nodeCheckExitUnknown;

  return (
    <article className="rounded-2xl border border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)]/35 p-4">
      <div className="mb-1.5 flex flex-wrap items-center gap-2 text-xs font-semibold text-[var(--md-sys-color-primary)]">
        {!direct && (
          <span className="inline-flex items-center rounded-md bg-[var(--md-sys-color-primary)] px-1.5 py-0.5 font-mono text-[11px] font-bold tabular-nums text-[var(--md-sys-color-on-primary)]">
            #{result.rank}
          </span>
        )}
        <span className="inline-flex items-center gap-1">
          {direct ? <CheckCircle2 size={14} /> : <Trophy size={14} />}
          {direct ? s.nodeCheckPassed : s.nodeCheckMain}
        </span>
      </div>
      <h3 className="break-words text-sm font-bold text-[var(--studio-text-primary)]">
        {direct ? s.nodeCheckDirectPassed : t('nodeCheckSelect', { provider: result.provider || s.nodeCheckLocal, name: result.name })}
      </h3>
      <div className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
        <span>{result.region || '—'} · {direct ? s.nodeCheckDirectProtocol : result.protocol || '—'}</span>
        <span>{t('nodeCheckSuccess', { count: result.success, total: Math.max(3, result.success) })}</span>
        {result.mean_ms > 0 && (
          <span className="font-mono tabular-nums">{t('nodeCheckMean', { count: result.mean_ms })}</span>
        )}
        <span className="font-mono tabular-nums">{t('nodeCheckWorst', { count: result.worst_ms })}</span>
        <span>{t('nodeCheckTransfers', { count: result.transfers })}</span>
        <span className="font-mono tabular-nums">{(result.bytes_per_sec / 1048576).toFixed(2)} MiB/s</span>
      </div>
      {result.compatibility && (
        <p className="mt-2 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.nodeCheckCompatibilityHelp}
        </p>
      )}
      {!direct && (
        <div className="mt-3 flex items-center justify-between gap-3">
          <span className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {exit}
            {result.exit_changed && ` · ${s.nodeCheckExitChanged}`}
          </span>
          <StudioButton
            size="xs"
            variant="tonal"
            icon={<Copy size={12} />}
            onClick={() => void copyTextToClipboard(result.name, s.nodeCheckCopied)}
          >
            {s.nodeCheckCopy}
          </StudioButton>
        </div>
      )}
    </article>
  );
}

function RankedNodeRow({ result, primary }: { result: NodeCheckResult; primary: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const isTopBackup = result.rank === 2 || result.rank === 3;
  const exitRelation =
    result.exit_group && primary.exit_group
      ? result.exit_group === primary.exit_group
        ? s.nodeCheckSameExit
        : s.nodeCheckOtherExit
      : '';
  const exitText = result.exit_group
    ? exitRelation
      ? `${result.exit_group} · ${exitRelation}`
      : result.exit_group
    : s.nodeCheckExitUnknown;

  return (
    <li className="rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] px-3.5 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-start gap-2.5">
          <span
            className={clsx(
              'mt-0.5 inline-flex h-6 min-w-7 shrink-0 items-center justify-center rounded-lg px-1.5 font-mono text-[11px] font-bold tabular-nums',
              isTopBackup
                ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                : 'bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-secondary)]',
            )}
          >
            #{result.rank}
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="break-words text-xs font-bold text-[var(--studio-text-primary)]">
                {result.name}
              </span>
              {isTopBackup && (
                <span className="rounded-full border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 py-0.5 text-[10px] font-semibold text-[var(--studio-text-secondary)]">
                  {t('nodeCheckBackup', { count: result.rank - 1 })}
                </span>
              )}
            </div>
            <p className="mt-0.5 break-words text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
              {result.provider || s.nodeCheckLocal}
              {' · '}
              {result.region || '—'}
              {' · '}
              {result.protocol || '—'}
              {' · '}
              {exitText}
              {result.exit_changed && ` · ${s.nodeCheckExitChanged}`}
            </p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2.5">
          <div className="flex flex-wrap items-center justify-end gap-x-2.5 gap-y-0.5 font-mono text-[11px] tabular-nums text-[var(--studio-text-secondary)]">
            {result.mean_ms > 0 && <span>{t('nodeCheckMean', { count: result.mean_ms })}</span>}
            <span>{t('nodeCheckWorst', { count: result.worst_ms })}</span>
            <span>{(result.bytes_per_sec / 1048576).toFixed(2)} MiB/s</span>
          </div>
          <StudioButton
            size="xs"
            variant="outlined"
            icon={<Copy size={12} />}
            onClick={() => void copyTextToClipboard(result.name, s.nodeCheckCopied)}
          >
            {s.nodeCheckCopy}
          </StudioButton>
        </div>
      </div>

      {result.compatibility && (
        <p className="mt-1.5 pl-9 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.nodeCheckCompatibilityHelp}
        </p>
      )}
    </li>
  );
}

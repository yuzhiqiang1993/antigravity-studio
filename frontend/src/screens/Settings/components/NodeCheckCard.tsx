import { useMemo } from 'react';
import {
  CheckCircle2,
  Copy,
  ListFilter,
  Loader2,
  RefreshCw,
  ScanLine,
  ShieldCheck,
  Trophy,
} from 'lucide-react';
import { useShallow } from 'zustand/react/shallow';
import { useTranslation } from '../../../i18n';
import type { NodeCheckResult, NodeCheckSnapshot } from '../../../types/ipc';
import { isNodeCheckRunning, useNodeCheckStore } from '../../../stores/useNodeCheckStore';
import {
  effectiveNodeCheckReport,
  formatActiveNodeStep,
  formatNodeCheckTimestamp,
  nodeCheckStageLabel,
  summarizeNodeCheckResults,
  type NodeCheckResultGroup,
} from '../../../domain/network/nodeCheckPresentation';
import { SettingsCard } from '../../../components/ui/SettingRow';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { copyTextToClipboard } from '../../../utils/clipboard';

const GROUP_BADGE_TONE: Record<NodeCheckResultGroup, string> = {
  passed: 'border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)]',
  failed: 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
  region: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
  pending: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)]',
  unsupported: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-muted)]',
  component: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
};

export function NodeCheckCard() {
  const { s } = useTranslation();
  const { snapshot, lastCompleted } = useNodeCheckStore(
    useShallow((state) => ({
      snapshot: state.snapshot,
      lastCompleted: state.lastCompletedSnapshot,
    })),
  );
  const running = isNodeCheckRunning(snapshot.stage);
  const report = effectiveNodeCheckReport(snapshot, lastCompleted);
  const openResults = () => useNodeCheckStore.getState().openDialog('results');
  const openSetup = () => useNodeCheckStore.getState().openDialog('setup');

  const trailing = running ? (
    <button
      type="button"
      onClick={openResults}
      className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
      style={{
        backgroundColor: 'var(--md-sys-color-primary)',
        color: 'var(--md-sys-color-on-primary)',
      }}
    >
      <Loader2 size={12} className="animate-spin" />
      <span>{s.nodeCheckResume}</span>
    </button>
  ) : report ? (
    <div className="flex items-center gap-2">
      <button
        type="button"
        onClick={openSetup}
        className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-semibold transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'var(--md-sys-color-outline-variant)',
          color: 'var(--studio-text-secondary)',
        }}
      >
        <RefreshCw size={12} />
        <span>{s.nodeCheckAgain}</span>
      </button>
      <button
        type="button"
        onClick={openResults}
        className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
        style={{
          backgroundColor: 'var(--md-sys-color-primary)',
          color: 'var(--md-sys-color-on-primary)',
        }}
      >
        <ListFilter size={12} />
        <span>{s.nodeCheckViewDetails}</span>
      </button>
    </div>
  ) : (
    <button
      type="button"
      onClick={openSetup}
      className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
      style={{
        backgroundColor: 'var(--md-sys-color-primary)',
        color: 'var(--md-sys-color-on-primary)',
      }}
    >
      <ScanLine size={12} />
      <span>{s.nodeCheckOpen}</span>
    </button>
  );

  return (
    <SettingsCard title={s.nodeCheckTitle} icon={<ScanLine size={18} />} trailing={trailing}>
      <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {s.nodeCheckDescription}
      </p>

      {running && <RunningProgressBanner snapshot={snapshot} onOpen={openResults} />}

      {report && <SavedReportSummary report={report} dim={running} onOpenDetails={openResults} />}

      {!running && !report && (
        <div
          className="mt-3 flex items-center gap-2 rounded-xl border px-3 py-2.5 text-[11.5px] text-[var(--studio-text-secondary)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-low)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
          }}
        >
          <ShieldCheck size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
          <span>{s.nodeCheckPrivacy}</span>
        </div>
      )}
    </SettingsCard>
  );
}

function RunningProgressBanner({ snapshot, onOpen }: { snapshot: NodeCheckSnapshot; onOpen: () => void }) {
  const { s, t } = useTranslation();
  const stageTitle = nodeCheckStageLabel(snapshot.stage, s);
  const progress = Math.min(100, Math.round((snapshot.completed / Math.max(snapshot.total, 1)) * 100));
  const active = snapshot.active ?? [];
  const firstActive = active[0];
  const firstActiveName = firstActive
    ? (firstActive.protocol === 'direct' ? s.nodeCheckDirect : firstActive.name)
    : '';
  const firstActiveStep = firstActive ? formatActiveNodeStep(firstActive, s) : '';

  return (
    <button
      type="button"
      onClick={onOpen}
      className="mt-3 flex w-full cursor-pointer flex-col gap-2 rounded-xl border px-3.5 py-3 text-left transition-colors hover:border-[var(--md-sys-color-primary)]"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 30%, transparent)',
      }}
    >
      <div className="flex items-center justify-between gap-2 text-xs font-semibold text-[var(--studio-text-primary)]">
        <span className="flex min-w-0 items-center gap-2">
          <Loader2 size={13} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
          <span className="truncate">{stageTitle}</span>
        </span>
        <span className="shrink-0 font-mono text-[11px] tabular-nums text-[var(--studio-text-secondary)]">
          {snapshot.completed} / {snapshot.total}
        </span>
      </div>
      <div
        className="h-1.5 w-full overflow-hidden rounded-full"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 16%, transparent)' }}
      >
        <div
          className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-200"
          style={{ width: `${progress}%` }}
        />
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--studio-text-secondary)]">
        <span>
          {t('nodeCheckQualified', { count: snapshot.qualified })}
          {snapshot.skipped > 0 && ` · ${t('nodeCheckSkipped', { count: snapshot.skipped })}`}
        </span>
        {firstActive && (
          <span className="truncate font-mono text-[10.5px] text-[var(--studio-text-accent)]">
            {t('nodeCheckLiveTestingLabel', { name: firstActiveName })} · {firstActiveStep}
            {active.length > 1 ? ` (+${active.length - 1})` : ''}
          </span>
        )}
      </div>
    </button>
  );
}

function SavedReportSummary({
  report,
  dim,
  onOpenDetails,
}: {
  report: NodeCheckSnapshot;
  dim: boolean;
  onOpenDetails: () => void;
}) {
  const { s, t } = useTranslation();
  const { recommendations, directResult, groups } = useMemo(
    () => summarizeNodeCheckResults(report.results, s),
    [report.results, s],
  );
  const checkedClock = formatNodeCheckTimestamp(report.checked_at);
  const primary = recommendations[0];
  const backups = recommendations.slice(1, 3);
  const moreRankedCount = Math.max(0, recommendations.length - 3);

  return (
    <div className={`mt-3 space-y-2.5 transition-opacity ${dim ? 'opacity-60' : ''}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-[var(--studio-text-secondary)]">
          {checkedClock && <span>{t('nodeCheckLastCheckedAt', { time: checkedClock })}</span>}
          {checkedClock && <span aria-hidden="true" className="opacity-45">·</span>}
          <span className="tabular-nums">{t('nodeCheckTestedCount', { count: report.results.length })}</span>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {groups.slice(0, 4).map((group) => (
            <button
              key={group.id}
              type="button"
              onClick={onOpenDetails}
              className={`inline-flex cursor-pointer items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold transition-opacity hover:opacity-80 ${GROUP_BADGE_TONE[group.id]}`}
            >
              <span>{group.title}</span>
              <span className="font-mono tabular-nums">{group.results.length}</span>
            </button>
          ))}
        </div>
      </div>

      {primary ? (
        <div className="space-y-2">
          <PrimaryRecommendationTile result={primary} />
          {backups.length > 0 && (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {backups.map((item) => (
                <BackupRecommendationTile key={item.rank} result={item} primary={primary} />
              ))}
            </div>
          )}
          {moreRankedCount > 0 && (
            <button
              type="button"
              onClick={onOpenDetails}
              className="flex w-full cursor-pointer items-center justify-center rounded-lg border border-dashed border-[var(--md-sys-color-outline-variant)] px-3 py-1.5 text-[11px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
            >
              {t('nodeCheckMoreRanked', { count: moreRankedCount })}
            </button>
          )}
        </div>
      ) : (
        <StudioInlineAlert
          variant="info"
          title={directResult ? s.nodeCheckDirectUnavailable : s.nodeCheckNoRecommendation}
        >
          {s.nodeCheckNoRecommendationHelp}
        </StudioInlineAlert>
      )}
    </div>
  );
}

function PrimaryRecommendationTile({ result }: { result: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const direct = result.protocol === 'direct';

  return (
    <div
      className="flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary-container) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)',
      }}
    >
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--md-sys-color-primary)] px-2 py-0.5 text-[10px] font-semibold text-[var(--md-sys-color-on-primary)]">
            {direct ? <CheckCircle2 size={11} /> : <Trophy size={11} />}
            {direct ? s.nodeCheckPassed : `#${result.rank} ${s.nodeCheckMain}`}
          </span>
          <span className="truncate text-[13px] font-bold text-[var(--studio-text-primary)]">
            {direct ? s.nodeCheckDirectPassed : result.name}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] text-[var(--studio-text-secondary)]">
          <span>{direct ? s.nodeCheckDirect : result.provider || s.nodeCheckLocal}</span>
          <span>{result.region || '—'} · {direct ? s.nodeCheckDirectProtocol : result.protocol || '—'}</span>
          {result.mean_ms > 0 && (
            <span className="font-mono tabular-nums">{t('nodeCheckMean', { count: result.mean_ms })}</span>
          )}
          <span className="font-mono tabular-nums">{t('nodeCheckWorst', { count: result.worst_ms })}</span>
          <span className="font-mono tabular-nums">{(result.bytes_per_sec / 1048576).toFixed(2)} MiB/s</span>
        </div>
      </div>

      {!direct && (
        <button
          type="button"
          onClick={() => void copyTextToClipboard(result.name, s.nodeCheckCopied)}
          className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-lg border px-2.5 py-1.5 text-[11px] font-semibold transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'var(--md-sys-color-outline-variant)',
            color: 'var(--studio-text-primary)',
          }}
        >
          <Copy size={12} />
          <span>{s.nodeCheckCopy}</span>
        </button>
      )}
    </div>
  );
}

function BackupRecommendationTile({ result, primary }: { result: NodeCheckResult; primary: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const exitHint =
    result.exit_group && primary.exit_group
      ? result.exit_group === primary.exit_group
        ? s.nodeCheckSameExit
        : s.nodeCheckOtherExit
      : '';

  return (
    <div
      className="flex items-center justify-between gap-2 rounded-xl border px-3 py-2"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
      }}
    >
      <div className="min-w-0 flex-1 space-y-0.5">
        <div className="flex items-center gap-1.5">
          <span className="shrink-0 rounded-md bg-[var(--md-sys-color-primary-container)] px-1.5 py-0.5 font-mono text-[10px] font-bold tabular-nums text-[var(--md-sys-color-on-primary-container)]">
            #{result.rank}
          </span>
          <span className="shrink-0 rounded-md bg-[var(--md-sys-color-surface-container)] px-1.5 py-0.5 text-[10px] font-semibold text-[var(--studio-text-secondary)]">
            {t('nodeCheckBackup', { count: result.rank - 1 })}
          </span>
          <span className="truncate text-xs font-semibold text-[var(--studio-text-primary)]">
            {result.name}
          </span>
        </div>
        <p className="truncate text-[10.5px] text-[var(--studio-text-muted)]">
          {result.region || '—'} · {t('nodeCheckWorst', { count: result.worst_ms })}
          {result.bytes_per_sec > 0 ? ` · ${(result.bytes_per_sec / 1048576).toFixed(2)} MiB/s` : ''}
          {exitHint ? ` · ${exitHint}` : ''}
        </p>
      </div>
      <button
        type="button"
        onClick={() => void copyTextToClipboard(result.name, s.nodeCheckCopied)}
        title={s.nodeCheckCopy}
        aria-label={s.nodeCheckCopy}
        className="shrink-0 cursor-pointer rounded-lg p-1.5 text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container)] hover:text-[var(--studio-text-accent)]"
      >
        <Copy size={12} />
      </button>
    </div>
  );
}

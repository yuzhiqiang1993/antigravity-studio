import { useMemo } from 'react';
import { Copy, Trophy } from 'lucide-react';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import type { NodeCheckResult, NodeCheckSnapshot } from '../../../types/ipc';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { copyTextToClipboard } from '../../../utils/clipboard';

function nodeResultStatus(status: string, s: I18nDictionary): string {
  const labels: Record<string, string> = {
    passed: s.nodeCheckPassed, candidate: s.nodeCheckCandidate,
    region_unknown: s.nodeCheckUnknownRegion, unsupported: s.nodeCheckUnsupported,
    unreachable: s.nodeCheckUnreachable, rate_limited: s.nodeCheckRateLimited,
    insecure_transport: s.nodeCheckInsecure, certificate: s.nodeCheckCertificate, region_limited: s.nodeCheckRegionLimited, deferred: s.nodeCheckDeferred,
    unstable: s.nodeCheckUnstable, transfer: s.nodeCheckTransfer,
    busy: s.nodeCheckBusy, kernel: s.nodeCheckKernelFailure, unsupported_protocol: s.nodeCheckProtocolUnsupported,
  };
  return labels[status] || s.nodeCheckError;
}

type ResultGroup = 'failed' | 'pending' | 'passed' | 'region' | 'unsupported' | 'component';

export function nodeResultGroup(status: string): ResultGroup {
  if (status === 'passed') return 'passed';
  if (['unreachable', 'unstable', 'transfer', 'certificate'].includes(status)) return 'failed';
  if (status === 'unsupported') return 'region';
  if (status === 'unsupported_protocol' || status === 'insecure_transport') return 'unsupported';
  if (status === 'kernel') return 'component';
  return 'pending';
}

function resultGroups(s: I18nDictionary) {
  return [
    { id: 'failed', title: s.nodeCheckMeasuredFailed },
    { id: 'pending', title: s.nodeCheckPending },
    { id: 'passed', title: s.nodeCheckPassed },
    { id: 'region', title: s.nodeCheckRegionExcluded },
    { id: 'unsupported', title: s.nodeCheckNotTested },
    { id: 'component', title: s.nodeCheckComponentIssue },
  ] as const;
}

function summarizeResults(results: NodeCheckResult[], s: I18nDictionary) {
  const recommendations: NodeCheckResult[] = [];
  let directResult: NodeCheckResult | undefined;
  const grouped: Record<ResultGroup, NodeCheckResult[]> = {
    failed: [], pending: [], passed: [], region: [], unsupported: [], component: [],
  };
  for (const result of results) {
    if (result.rank > 0) recommendations.push(result);
    if (!directResult && result.protocol === 'direct') directResult = result;
    grouped[nodeResultGroup(result.status)].push(result);
  }
  recommendations.sort((a, b) => a.rank - b.rank);
  const groups = resultGroups(s).map((group) => ({
    ...group,
    results: grouped[group.id].sort((a, b) =>
      Number(b.success > 0 || b.transfers > 0) - Number(a.success > 0 || a.transfers > 0)),
  })).filter((group) => group.results.length > 0);
  return { recommendations, directResult, groups };
}

export function NodeCheckResults({ snapshot }: { snapshot: NodeCheckSnapshot }) {
  const { s } = useTranslation();
  const { recommendations, directResult, groups } = useMemo(
    () => summarizeResults(snapshot.results, s),
    [snapshot.results, s],
  );
  return (
    <div className="space-y-4">
      {recommendations.length > 0 ? (
        <>
          <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{directResult ? s.nodeCheckDirectResultHelp : s.nodeCheckRecommendationHelp}</p>
          <div className="grid gap-3">
            {recommendations.map((result) => <Recommendation key={result.rank} result={result} primary={recommendations[0]} />)}
          </div>
        </>
      ) : (
        <StudioInlineAlert variant="info" title={directResult ? s.nodeCheckDirectUnavailable : s.nodeCheckNoRecommendation}>{directResult ? nodeResultStatus(directResult.status, s) : s.nodeCheckNoRecommendationHelp}</StudioInlineAlert>
      )}
      {snapshot.results.length > 0 && (
        <section aria-label={s.nodeCheckMore} className="space-y-3">
          <h3 className="text-xs font-semibold">{s.nodeCheckMore} · {snapshot.results.length}</h3>
          <div className="flex flex-wrap gap-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {groups.map((group) => <span key={group.id} className="rounded-lg bg-[var(--md-sys-color-surface-container)] px-2 py-1">{group.title} {group.results.length}</span>)}
          </div>
          {groups.map((group) => (
            <details key={group.id} open={recommendations.length === 0 && ['failed', 'pending'].includes(group.id)} className="rounded-xl border border-[var(--md-sys-color-outline-variant)] p-3">
              <summary className="cursor-pointer text-xs font-semibold">{group.title} · {group.results.length}</summary>
              {['unsupported', 'component'].includes(group.id) && <p className="mt-2 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckNotTestedHelp}</p>}
              <div className="mt-3 space-y-2">
                {group.results.map((result, index) => <ResultRow key={index} result={result} />)}
              </div>
            </details>
          ))}
        </section>
      )}
      <p className="text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckLimit}</p>
    </div>
  );
}

function ResultRow({ result }: { result: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const direct = result.protocol === 'direct';
  const deep = result.success > 0 || ['unstable', 'transfer'].includes(result.status);
  return (
    <div className="rounded-lg bg-[var(--md-sys-color-surface-container)] p-2.5 text-xs">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <p className="break-words font-semibold">{direct ? s.nodeCheckDirect : result.name}</p>
          <p className="mt-1 break-words text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{direct ? s.nodeCheckDirect : result.provider || s.nodeCheckLocal} · {result.region || '—'} · {direct ? s.nodeCheckDirectProtocol : result.protocol || '—'}</p>
        </div>
        <span className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{nodeResultStatus(result.status, s)}</span>
      </div>
      {result.compatibility && <p className="mt-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]" title={s.nodeCheckCompatibilityHelp}>{s.nodeCheckCompatibility}</p>}
      {deep && <p className="mt-2 text-[11px] tabular-nums text-[var(--md-sys-color-on-surface-variant)]">{t('nodeCheckSuccess', { count: result.success })} · {t('nodeCheckTransfers', { count: result.transfers })}{result.worst_ms > 0 && ` · ${t('nodeCheckWorst', { count: result.worst_ms })}`}</p>}
    </div>
  );
}

function Recommendation({ result, primary }: { result: NodeCheckResult; primary: NodeCheckResult }) {
  const { s, t } = useTranslation();
  const main = result.rank === 1;
  const direct = result.protocol === 'direct';
  const exit = !result.exit_group ? s.nodeCheckExitUnknown
    : main || !primary.exit_group ? result.exit_group
    : `${result.exit_group} · ${result.exit_group === primary.exit_group ? s.nodeCheckSameExit : s.nodeCheckOtherExit}`;
  return (
    <article className={`rounded-2xl border p-4 ${main ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)]/35' : 'border-[var(--md-sys-color-outline-variant)]'}`}>
      <div className="mb-2 flex items-center gap-1.5 text-xs font-semibold text-[var(--md-sys-color-primary)]">
        {main && <Trophy size={14} />}{direct ? s.nodeCheckPassed : main ? s.nodeCheckMain : t('nodeCheckBackup', { count: result.rank - 1 })}
      </div>
      <h3 className="break-words text-sm font-bold">{direct ? s.nodeCheckDirectPassed : t('nodeCheckSelect', { provider: result.provider || s.nodeCheckLocal, name: result.name })}</h3>
      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
        <span>{result.region || '—'} · {direct ? s.nodeCheckDirectProtocol : result.protocol || '—'}</span>
        <span>{t('nodeCheckSuccess', { count: result.success })}</span>
        <span>{t('nodeCheckWorst', { count: result.worst_ms })}</span>
        <span>{t('nodeCheckTransfers', { count: result.transfers })}</span>
        <span>{(result.bytes_per_sec / 1048576).toFixed(2)} MiB/s</span>
      </div>
      {result.compatibility && <p className="mt-2 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckCompatibilityHelp}</p>}
      {!direct && <div className="mt-3 flex items-center justify-between gap-3">
        <span className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{exit}{result.exit_changed && ` · ${s.nodeCheckExitChanged}`}</span>
        <StudioButton size="xs" variant={main ? 'tonal' : 'outlined'} icon={<Copy size={12} />} onClick={() => void copyTextToClipboard(result.name, s.nodeCheckCopied)}>{s.nodeCheckCopy}</StudioButton>
      </div>}
    </article>
  );
}

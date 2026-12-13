import { useEffect, useMemo, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { Loader2, ScanLine } from 'lucide-react';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { isNodeCheckRunning, useNodeCheckStore } from '../../../stores/useNodeCheckStore';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { NodeCheckResults } from './NodeCheckResults';
import { NodeCheckSetup, type NodeCheckMode } from './NodeCheckSetup';

function stageLabel(stage: string, s: I18nDictionary) {
  const labels: Record<string, string> = {
    idle: s.nodeCheckStageIdle, preparing: s.nodeCheckStagePreparing,
    screening: s.nodeCheckStageScreening, deep: s.nodeCheckStageDeep,
    cancelling: s.nodeCheckStageCancelling, cancelled: s.nodeCheckStageCancelled,
    completed: s.nodeCheckStageCompleted, failed: s.nodeCheckStageFailed, waiting: s.nodeCheckStageWaiting,
  };
  return labels[stage] || s.nodeCheckStageIdle;
}

function errorLabel(error: string, s: I18nDictionary) {
  const labels: Record<string, string> = {
    profile: s.nodeCheckErrorProfile, kernel: s.nodeCheckErrorKernel,
    cleanup: s.nodeCheckErrorCleanup, ports: s.nodeCheckErrorPorts, regions: s.nodeCheckErrorRegions,
    busy: s.nodeCheckErrorBusy, internal: s.nodeCheckErrorInternal,
    direct_blocked: s.nodeCheckDirectBlocked, unsupported: s.nodeCheckProtocolUnsupported,
  };
  return labels[error] || s.nodeCheckError;
}

export function NodeCheckDialog({ onDismiss }: { onDismiss: () => void }) {
  const { s, t } = useTranslation();
  const { snapshot, loading, profiles, directAllowed } = useNodeCheckStore(useShallow((state) => ({
    snapshot: state.snapshot,
    loading: state.loading,
    profiles: state.sources.profiles,
    directAllowed: state.sources.direct_allowed,
  })));
  const [modeChoice, setMode] = useState<NodeCheckMode | null>(null);
  const [excluded, setExcluded] = useState(() => new Set<string>());
  const [kernel, setKernel] = useState('');
  const [ports, setPorts] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const running = isNodeCheckRunning(snapshot.stage);
  const stageTitle = stageLabel(snapshot.stage, s);
  const [editing, setEditing] = useState(snapshot.stage === 'idle');
  const progress = Math.min(100, Math.round(snapshot.completed / Math.max(snapshot.total, 1) * 100));
  const perform = async (action: () => Promise<void>) => {
    setError('');
    setSubmitting(true);
    try { await action(); } catch { setError(s.nodeCheckError); } finally { setSubmitting(false); }
  };
  useEffect(() => {
    let active = true;
    void useNodeCheckStore.getState().discover().catch(() => { if (active) setError(s.nodeCheckError); });
    return () => { active = false; };
  }, [s.nodeCheckError]);
  const selectProfile = (id: string, checked: boolean) => setExcluded((current) => {
    const next = new Set(current);
    if (checked) next.delete(id);
    else next.add(id);
    return next;
  });
  const selected = useMemo(
    () => profiles.map((profile) => profile.id).filter((id) => !excluded.has(id)),
    [profiles, excluded],
  );
  const mode = modeChoice ?? (profiles.length === 0 && directAllowed ? 'direct' : 'profiles');
  const canStart = mode === 'direct' ? directAllowed
    : mode === 'ports' ? ports.trim().length > 0 : selected.length > 0;
  const start = () => perform(async () => {
    await useNodeCheckStore.getState().start({
      direct: mode === 'direct',
      source_ids: mode === 'profiles' ? selected : [],
      kernel_id: mode === 'profiles' ? kernel : '',
      ports: mode === 'ports' ? ports : '',
    });
    setEditing(false);
  });
  return (
    <StudioDialogScaffold title={s.nodeCheckTitle} subtitle={s.nodeCheckDescription} icon={<ScanLine size={20} />} maxWidth={780} maxHeight="90vh" onDismiss={onDismiss}
      actions={<>
        <StudioButton variant="text" onClick={onDismiss}>{running ? s.nodeCheckBackground : s.nodeCheckClose}</StudioButton>
        {running ? <StudioButton variant="outlined" disabled={snapshot.stage === 'cancelling' || submitting} onClick={() => void perform(() => useNodeCheckStore.getState().cancel())}>{s.nodeCheckCancel}</StudioButton>
          : editing ? <StudioButton disabled={!canStart || loading || submitting} loading={submitting} onClick={() => void start()}>{s.nodeCheckStart}</StudioButton>
            : <StudioButton disabled={loading || submitting || snapshot.error === 'cleanup'} onClick={() => { setEditing(true); setError(''); }}>{s.nodeCheckAgain}</StudioButton>}
      </>}>
      <div className="space-y-4 py-2">
        {error && <StudioInlineAlert variant="error">{error}</StudioInlineAlert>}
        {!editing && snapshot.error && <StudioInlineAlert variant="error">{errorLabel(snapshot.error, s)}</StudioInlineAlert>}
        {editing && !running ? <>
          <NodeCheckSetup mode={mode} setMode={(value) => { setMode(value); setError(''); }} excluded={excluded}
            selectProfile={selectProfile} kernel={kernel} setKernel={setKernel} ports={ports} setPorts={setPorts} perform={perform} />
          <StudioInlineAlert compact variant="info">{s.nodeCheckPrivacy}</StudioInlineAlert>
          <p className="text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{mode === 'direct' ? s.nodeCheckDirectBudget : s.nodeCheckBudget}</p>
          <p className="text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckLimit}</p>
        </> : <>
          <div role="status" aria-live="polite" className="rounded-xl bg-[var(--md-sys-color-surface-container)] p-4">
            <div className="flex items-center justify-between gap-3 text-xs font-semibold">
              <span className="flex items-center gap-2">{running && <Loader2 size={14} className="animate-spin" />}{stageTitle}</span>
              {running && <span className="tabular-nums">{snapshot.completed} / {snapshot.total}</span>}
            </div>
            {running && <progress value={progress} max={100} aria-label={stageTitle} className="mt-3 h-1.5 w-full accent-[var(--md-sys-color-primary)]" />}
            <p className="mt-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{t('nodeCheckQualified', { count: snapshot.qualified })}{snapshot.skipped > 0 && ` · ${t('nodeCheckSkipped', { count: snapshot.skipped })}`}{snapshot.notices > 0 && ` · ${t('nodeCheckNotices', { count: snapshot.notices })}`}</p>
          </div>
          {!running && (snapshot.stage === 'completed' || snapshot.results.length > 0) && <NodeCheckResults snapshot={snapshot} />}
        </>}
        {loading && <span className="sr-only" role="status">{s.commonLoading}</span>}
      </div>
    </StudioDialogScaffold>
  );
}

import { useEffect, useMemo, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { ScanLine } from 'lucide-react';
import { useTranslation, type I18nDictionary } from '../../i18n';
import {
  isNodeCheckRunning,
  useNodeCheckStore,
  type NodeCheckDialogView,
} from '../../stores/useNodeCheckStore';
import { effectiveNodeCheckReport } from '../../domain/network/nodeCheckPresentation';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { StudioInlineAlert } from '../ui/StudioInlineAlert';
import { StudioSegmented } from '../ui/StudioSegmented';
import { NodeCheckProgressPane } from './NodeCheckProgressPane';
import { NodeCheckResults } from './NodeCheckResults';
import { NodeCheckSetup, type NodeCheckMode } from './NodeCheckSetup';

function errorLabel(error: string, s: I18nDictionary) {
  const labels: Record<string, string> = {
    profile: s.nodeCheckErrorProfile, kernel: s.nodeCheckErrorKernel,
    cleanup: s.nodeCheckErrorCleanup, ports: s.nodeCheckErrorPorts, regions: s.nodeCheckErrorRegions,
    busy: s.nodeCheckErrorBusy, internal: s.nodeCheckErrorInternal,
    direct_blocked: s.nodeCheckDirectBlocked, unsupported: s.nodeCheckProtocolUnsupported,
  };
  return labels[error] || s.nodeCheckError;
}

function useNodeCheckSetupDraft(profiles: ReadonlyArray<{ id: string }>, directAllowed: boolean) {
  const [modeChoice, setMode] = useState<NodeCheckMode | null>(null);
  const [excluded, setExcluded] = useState(() => new Set<string>());
  const [kernel, setKernel] = useState('');
  const [ports, setPorts] = useState('');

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
  const buildRequest = () => ({
    direct: mode === 'direct',
    source_ids: mode === 'profiles' ? selected : [],
    kernel_id: mode === 'profiles' ? kernel : '',
    ports: mode === 'ports' ? ports : '',
  });

  return { mode, setMode, excluded, selectProfile, kernel, setKernel, ports, setPorts, canStart, buildRequest };
}

function useNodeCheckDialog(s: I18nDictionary) {
  const { snapshot, lastCompleted, loading, profiles, directAllowed, dialogView } = useNodeCheckStore(
    useShallow((state) => ({
      snapshot: state.snapshot,
      lastCompleted: state.lastCompletedSnapshot,
      loading: state.loading,
      profiles: state.sources.profiles,
      directAllowed: state.sources.direct_allowed,
      dialogView: state.dialogView,
    })),
  );
  const draft = useNodeCheckSetupDraft(profiles, directAllowed);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const running = isNodeCheckRunning(snapshot.stage);
  const report = effectiveNodeCheckReport(snapshot, lastCompleted);
  const showingSetup = !running && (!report || dialogView === 'setup');
  const setView = (next: NodeCheckDialogView) => {
    setError('');
    useNodeCheckStore.getState().setDialogView(next);
  };

  const perform = async (action: () => Promise<void>) => {
    setError('');
    setSubmitting(true);
    try { await action(); } catch { setError(s.nodeCheckError); } finally { setSubmitting(false); }
  };

  useEffect(() => {
    if (!showingSetup) return undefined;
    let active = true;
    void useNodeCheckStore.getState().discover().catch(() => { if (active) setError(s.nodeCheckError); });
    return () => { active = false; };
  }, [showingSetup, s.nodeCheckError]);

  const start = () => perform(() => useNodeCheckStore.getState().start(draft.buildRequest()));

  return {
    draft, error, setError, submitting, setView, start, perform,
    snapshot, report, running, loading, showingSetup, dialogView,
  };
}

export function NodeCheckDialog({ onDismiss }: { onDismiss: () => void }) {
  const { s } = useTranslation();
  const {
    draft, error, setError, submitting, setView, start, perform,
    snapshot, report, running, loading, showingSetup, dialogView,
  } = useNodeCheckDialog(s);
  const hasReport = report !== null;

  return (
    <StudioDialogScaffold
      title={s.nodeCheckTitle}
      subtitle={s.nodeCheckDescription}
      icon={<ScanLine size={20} />}
      maxWidth={820}
      maxHeight="90vh"
      onDismiss={onDismiss}
      actions={
        <NodeCheckDialogActions
          running={running}
          showingSetup={showingSetup}
          hasReport={hasReport}
          stage={snapshot.stage}
          snapshotError={snapshot.error}
          canStart={draft.canStart}
          loading={loading}
          submitting={submitting}
          onDismiss={onDismiss}
          onCancel={() => void perform(() => useNodeCheckStore.getState().cancel())}
          onStart={() => void start()}
          onSetView={setView}
        />
      }
    >
      <div className="space-y-4 py-2">
        {!running && hasReport && (
          <StudioSegmented<NodeCheckDialogView>
            size="sm"
            value={dialogView}
            onChange={setView}
            className="w-fit"
            options={[
              { value: 'results', label: s.nodeCheckTabResults, count: report.results.length },
              { value: 'setup', label: s.nodeCheckTabSetup },
            ]}
          />
        )}

        {error && <StudioInlineAlert variant="error">{error}</StudioInlineAlert>}
        {!showingSetup && snapshot.error && (
          <StudioInlineAlert variant="error">{errorLabel(snapshot.error, s)}</StudioInlineAlert>
        )}
        {!running && snapshot.stage === 'cancelled' && !showingSetup && hasReport && (
          <StudioInlineAlert compact variant="info">{s.nodeCheckStageCancelled}</StudioInlineAlert>
        )}

        {showingSetup ? (
          <NodeCheckSetupPane
            hasReport={hasReport}
            mode={draft.mode}
            setMode={(value) => { draft.setMode(value); setError(''); }}
            excluded={draft.excluded}
            selectProfile={draft.selectProfile}
            kernel={draft.kernel}
            setKernel={draft.setKernel}
            ports={draft.ports}
            setPorts={draft.setPorts}
            perform={perform}
          />
        ) : running ? (
          <NodeCheckProgressPane snapshot={snapshot} />
        ) : (
          report && <NodeCheckResults snapshot={report} />
        )}

        {loading && <span className="sr-only" role="status">{s.commonLoading}</span>}
      </div>
    </StudioDialogScaffold>
  );
}

function NodeCheckSetupPane(props: {
  hasReport: boolean;
  mode: NodeCheckMode;
  setMode: (mode: NodeCheckMode) => void;
  excluded: ReadonlySet<string>;
  selectProfile: (id: string, checked: boolean) => void;
  kernel: string;
  setKernel: (value: string) => void;
  ports: string;
  setPorts: (value: string) => void;
  perform: (action: () => Promise<void>) => Promise<void>;
}) {
  const { s } = useTranslation();
  return (
    <>
      {props.hasReport && (
        <StudioInlineAlert compact variant="info">{s.nodeCheckKeepPreviousHint}</StudioInlineAlert>
      )}
      <NodeCheckSetup
        mode={props.mode}
        setMode={props.setMode}
        excluded={props.excluded}
        selectProfile={props.selectProfile}
        kernel={props.kernel}
        setKernel={props.setKernel}
        ports={props.ports}
        setPorts={props.setPorts}
        perform={props.perform}
      />
      <StudioInlineAlert compact variant="info">{s.nodeCheckPrivacy}</StudioInlineAlert>
      <p className="text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {props.mode === 'direct' ? s.nodeCheckDirectBudget : s.nodeCheckBudget}
      </p>
      <p className="text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {s.nodeCheckLimit}
      </p>
    </>
  );
}

interface NodeCheckDialogActionsProps {
  running: boolean;
  showingSetup: boolean;
  hasReport: boolean;
  stage: string;
  snapshotError: string;
  canStart: boolean;
  loading: boolean;
  submitting: boolean;
  onDismiss: () => void;
  onCancel: () => void;
  onStart: () => void;
  onSetView: (view: NodeCheckDialogView) => void;
}

function NodeCheckDialogActions(props: NodeCheckDialogActionsProps) {
  const { s } = useTranslation();
  return (
    <>
      <StudioButton variant="text" onClick={props.onDismiss}>
        {props.running ? s.nodeCheckBackground : s.nodeCheckClose}
      </StudioButton>
      {props.running ? (
        <StudioButton
          variant="outlined"
          disabled={props.stage === 'cancelling' || props.submitting}
          onClick={props.onCancel}
        >
          {s.nodeCheckCancel}
        </StudioButton>
      ) : props.showingSetup ? (
        <>
          {props.hasReport && (
            <StudioButton variant="outlined" onClick={() => props.onSetView('results')}>
              {s.nodeCheckBackToResults}
            </StudioButton>
          )}
          <StudioButton
            disabled={!props.canStart || props.loading || props.submitting}
            loading={props.submitting}
            onClick={props.onStart}
          >
            {s.nodeCheckStart}
          </StudioButton>
        </>
      ) : (
        <StudioButton
          variant="tonal"
          disabled={props.loading || props.submitting || props.snapshotError === 'cleanup'}
          onClick={() => props.onSetView('setup')}
        >
          {s.nodeCheckAgain}
        </StudioButton>
      )}
    </>
  );
}

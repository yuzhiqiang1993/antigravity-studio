import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  Activity,
  ArrowRight,
  Loader2,
  RefreshCw,
  ScanLine,
  ShieldAlert,
  Wifi,
  WifiOff,
  X,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import { formatNetworkLatency } from '../../domain/network/diagnosisPresentation';
import { effectiveNodeCheckReport } from '../../domain/network/nodeCheckPresentation';
import { useNetworkStatusStore } from '../../stores/useNetworkStatusStore';
import { isNodeCheckRunning, useNodeCheckStore } from '../../stores/useNodeCheckStore';
import { noDragStyle } from '../../utils/windowControls';
import {
  DiagnosisSummaryBlock,
  NetworkMetricsCard,
  NodeCheckSummaryBlock,
  resolveOverallVisual,
  TONE_BADGE_CLASS,
  TONE_DOT_COLOR,
  type NetworkVisualTone,
} from './NetworkStatusPopoverSections';

const POPOVER_WIDTH = 348;

export interface NetworkStatusPopoverProps {
  anchorRef: React.RefObject<HTMLElement | null>;
  onClose: () => void;
  onOpenNetworkSettings: () => void;
}

function usePopoverAnchorAndDismiss(
  anchorRef: React.RefObject<HTMLElement | null>,
  popoverRef: React.RefObject<HTMLDivElement | null>,
  onClose: () => void,
) {
  const [coords, setCoords] = useState<{ left: number; bottom: number } | null>(null);

  useLayoutEffect(() => {
    const updatePosition = () => {
      const rect = anchorRef.current?.getBoundingClientRect();
      if (!rect) return;
      const left = Math.min(rect.right + 10, Math.max(12, window.innerWidth - POPOVER_WIDTH - 12));
      const bottom = Math.max(12, window.innerHeight - rect.bottom);
      setCoords({ left, bottom });
    };
    updatePosition();
    window.addEventListener('resize', updatePosition);
    return () => window.removeEventListener('resize', updatePosition);
  }, [anchorRef]);

  useEffect(() => {
    const handlePointerDown = (event: MouseEvent) => {
      const target = event.target as Node;
      if (popoverRef.current?.contains(target) || anchorRef.current?.contains(target)) return;
      onClose();
    };
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [anchorRef, popoverRef, onClose]);

  return coords;
}

export const NetworkStatusPopover: React.FC<NetworkStatusPopoverProps> = ({
  anchorRef,
  onClose,
  onOpenNetworkSettings,
}) => {
  const { s } = useTranslation();
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const coords = usePopoverAnchorAndDismiss(anchorRef, popoverRef, onClose);

  const current = useNetworkStatusStore((st) => st.current);
  const isProbing = useNetworkStatusStore((st) => st.isProbing);
  const probeError = useNetworkStatusStore((st) => st.probeError);
  const diagnosis = useNetworkStatusStore((st) => st.diagnosis);
  const diagnosisAiAdvice = useNetworkStatusStore((st) => st.diagnosisAiAdvice);
  const isDiagnosing = useNetworkStatusStore((st) => st.isDiagnosing);
  const diagnosisError = useNetworkStatusStore((st) => st.diagnosisError);
  const nodeCheckSnapshot = useNodeCheckStore((st) => st.snapshot);
  const lastCompletedNodeCheck = useNodeCheckStore((st) => st.lastCompletedSnapshot);

  const overall = resolveOverallVisual(current, s);
  const nodeCheckRunning = isNodeCheckRunning(nodeCheckSnapshot.stage);
  const nodeCheckReport = effectiveNodeCheckReport(nodeCheckSnapshot, lastCompletedNodeCheck);
  const bestNode = nodeCheckReport?.results.find((item) => item.rank === 1);

  const handleRetest = () => {
    void useNetworkStatusStore.getState().probeCurrentNetwork({
      force: true,
      refreshRegions: true,
      autoDiagnoseOnFailure: true,
    });
  };
  const handleDiagnose = () => {
    void useNetworkStatusStore.getState().runDiagnosis({ errorTitlePrefix: s.settingsNetworkDiagTitle });
  };
  const handleOpenNodeCheck = () => {
    onClose();
    useNodeCheckStore.getState().openDialog(nodeCheckReport || nodeCheckRunning ? 'results' : 'setup');
  };
  const handleOpenSettings = () => {
    onClose();
    onOpenNetworkSettings();
  };

  if (typeof document === 'undefined' || !coords) return null;

  return createPortal(
    <div
      ref={popoverRef}
      role="dialog"
      aria-label={s.sidebarNetworkPopoverTitle}
      data-app-region="no-drag"
      className="fixed z-50 flex max-h-[calc(100vh-24px)] flex-col overflow-hidden rounded-2xl border shadow-[0_20px_50px_-14px_rgba(15,23,42,0.24),0_4px_16px_-4px_rgba(15,23,42,0.10)] backdrop-blur-md"
      style={{
        ...noDragStyle,
        left: coords.left,
        bottom: coords.bottom,
        width: POPOVER_WIDTH,
        maxWidth: 'calc(100vw - 24px)',
        backgroundColor: 'var(--md-sys-color-surface-container-high)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <PopoverHeader overall={overall} isProbing={isProbing} onRetest={handleRetest} onClose={onClose} />

      <div className="flex-1 space-y-3 overflow-y-auto px-3.5 py-3">
        <NetworkMetricsCard current={current} probeError={probeError} />

        {(isDiagnosing || diagnosis || diagnosisError) && (
          <DiagnosisSummaryBlock
            isDiagnosing={isDiagnosing}
            diagnosis={diagnosis}
            aiAdvice={diagnosisAiAdvice}
            error={diagnosisError}
            onViewDetails={handleOpenSettings}
          />
        )}

        {(nodeCheckRunning || bestNode) && (
          <NodeCheckSummaryBlock
            snapshot={nodeCheckSnapshot}
            running={nodeCheckRunning}
            bestName={bestNode ? (bestNode.protocol === 'direct' ? s.nodeCheckDirect : bestNode.name) : ''}
            bestMeta={
              bestNode
                ? `${bestNode.region || '—'}${bestNode.worst_ms > 0 ? ` · ${formatNetworkLatency(bestNode.worst_ms)}` : ''}`
                : ''
            }
            onOpen={handleOpenNodeCheck}
          />
        )}
      </div>

      <PopoverFooter
        isDiagnosing={isDiagnosing}
        nodeCheckRunning={nodeCheckRunning}
        hasNodeCheckResults={Boolean(nodeCheckReport)}
        onDiagnose={handleDiagnose}
        onOpenNodeCheck={handleOpenNodeCheck}
        onOpenSettings={handleOpenSettings}
      />
    </div>,
    document.body,
  );
};

function PopoverHeader({
  overall,
  isProbing,
  onRetest,
  onClose,
}: {
  overall: { tone: NetworkVisualTone; label: string };
  isProbing: boolean;
  onRetest: () => void;
  onClose: () => void;
}) {
  const { s } = useTranslation();
  const HeaderIcon = overall.tone === 'error' ? WifiOff : overall.tone === 'warning' ? ShieldAlert : Wifi;

  return (
    <div
      className="flex items-center justify-between gap-2 border-b px-3.5 py-2.5"
      style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
    >
      <div className="flex min-w-0 items-center gap-2">
        <span
          className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
            color: 'var(--studio-text-accent)',
          }}
        >
          <HeaderIcon size={13} />
        </span>
        <span className="truncate text-[13px] font-bold tracking-tight text-[var(--studio-text-primary)]">
          {s.sidebarNetworkPopoverTitle}
        </span>
        <span
          className={clsx(
            'inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold',
            TONE_BADGE_CLASS[overall.tone],
          )}
        >
          <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: TONE_DOT_COLOR[overall.tone] }} />
          {overall.label}
        </span>
      </div>

      <div className="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          disabled={isProbing}
          onClick={onRetest}
          className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-lg px-2 text-[11px] font-semibold text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container-low)] hover:text-[var(--studio-text-primary)] disabled:cursor-wait disabled:opacity-55"
        >
          {isProbing ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
          <span>{isProbing ? s.sidebarNetworkRetesting : s.sidebarNetworkRetest}</span>
        </button>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="cursor-pointer rounded-lg p-1 text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-container-low)] hover:text-[var(--studio-text-primary)]"
        >
          <X size={14} />
        </button>
      </div>
    </div>
  );
}

function PopoverFooter({
  isDiagnosing,
  nodeCheckRunning,
  hasNodeCheckResults,
  onDiagnose,
  onOpenNodeCheck,
  onOpenSettings,
}: {
  isDiagnosing: boolean;
  nodeCheckRunning: boolean;
  hasNodeCheckResults: boolean;
  onDiagnose: () => void;
  onOpenNodeCheck: () => void;
  onOpenSettings: () => void;
}) {
  const { s } = useTranslation();

  return (
    <div
      className="space-y-2 border-t px-3.5 py-2.5"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        backgroundColor: 'var(--md-sys-color-surface-container)',
      }}
    >
      <div className="grid grid-cols-2 gap-2">
        <button
          type="button"
          disabled={isDiagnosing}
          onClick={onDiagnose}
          className="flex h-8 cursor-pointer items-center justify-center gap-1.5 rounded-lg border px-2 text-xs font-semibold transition-colors hover:border-[var(--md-sys-color-primary)] hover:bg-[var(--md-sys-color-primary-container)] hover:text-[var(--md-sys-color-on-primary-container)] disabled:cursor-wait disabled:opacity-55"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-high)',
            borderColor: 'var(--md-sys-color-outline-variant)',
            color: 'var(--studio-text-primary)',
          }}
        >
          {isDiagnosing ? <Loader2 size={13} className="animate-spin" /> : <Activity size={13} />}
          <span className="truncate">{s.sidebarNetworkActionDiagnose}</span>
        </button>

        <button
          type="button"
          onClick={onOpenNodeCheck}
          className="flex h-8 cursor-pointer items-center justify-center gap-1.5 rounded-lg border px-2 text-xs font-semibold transition-colors hover:border-[var(--md-sys-color-primary)] hover:bg-[var(--md-sys-color-primary-container)] hover:text-[var(--md-sys-color-on-primary-container)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-high)',
            borderColor: 'var(--md-sys-color-outline-variant)',
            color: 'var(--studio-text-primary)',
          }}
        >
          {nodeCheckRunning ? <Loader2 size={13} className="animate-spin" /> : <ScanLine size={13} />}
          <span className="truncate">
            {nodeCheckRunning
              ? s.nodeCheckResume
              : hasNodeCheckResults
                ? s.nodeCheckView
                : s.sidebarNetworkNodeCheckOpen}
          </span>
        </button>
      </div>

      <button
        type="button"
        onClick={onOpenSettings}
        className="flex w-full cursor-pointer items-center justify-center gap-1 rounded-lg py-1 text-[11.5px] font-semibold text-[var(--studio-text-accent)] transition-opacity hover:opacity-80"
      >
        <span>{s.sidebarNetworkActionSettings}</span>
        <ArrowRight size={12} />
      </button>
    </div>
  );
}

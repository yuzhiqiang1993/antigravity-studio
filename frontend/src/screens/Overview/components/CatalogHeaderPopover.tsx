import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  AlertTriangle,
  ArrowRight,
  CircleUserRound,
  Globe,
  Layers,
  Loader2,
  Monitor,
  RefreshCw,
  WifiOff,
  X,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../../i18n';
import type { UpstreamHealthStatus } from '../../../types/ipc';
import { dialogRoot } from '../../../components/lib/dialogRoot';
import { ResolvedAccountTierBadge } from '../../../components/shared/ResolvedAccountTierBadge';
import { StudioButton } from '../../../components/ui/StudioButton';
import { noDragStyle } from '../../../utils/windowControls';
import { CatalogModelPreviewList } from './CatalogHeaderModelList';
import {
  formatCatalogStateText,
  formatEndpointText,
  formatShortSyncClock,
  type CatalogHeaderSummary,
  type CatalogHealthCopy,
} from './catalogHeaderLogic';

const POPOVER_MAX_WIDTH = 468;
const POPOVER_VIEWPORT_MARGIN = 16;
const POPOVER_ANCHOR_GAP = 6;

interface PopoverCoords {
  top: number;
  left: number;
  width: number;
  maxHeight: number;
}

function computePopoverCoords(anchorEl: HTMLElement | null): PopoverCoords | null {
  if (!anchorEl || typeof window === 'undefined') return null;
  const rect = anchorEl.getBoundingClientRect();
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const width = Math.min(POPOVER_MAX_WIDTH, Math.max(280, vw - POPOVER_VIEWPORT_MARGIN * 2));
  const left = Math.round(
    Math.max(POPOVER_VIEWPORT_MARGIN, Math.min(rect.right - width, vw - width - POPOVER_VIEWPORT_MARGIN)),
  );
  const top = Math.round(rect.bottom + POPOVER_ANCHOR_GAP);
  const maxHeight = Math.round(Math.max(220, vh - top - POPOVER_VIEWPORT_MARGIN));
  return { top, left, width, maxHeight };
}

function useCatalogPopoverLifecycle(
  anchorRef: React.RefObject<HTMLElement | null>,
  popoverRef: React.RefObject<HTMLDivElement | null>,
  onClose: () => void,
) {
  const [coords, setCoords] = useState<PopoverCoords | null>(null);

  useLayoutEffect(() => {
    const syncPosition = () => {
      const next = computePopoverCoords(anchorRef.current);
      setCoords((prev) => {
        if (
          prev &&
          next &&
          prev.top === next.top &&
          prev.left === next.left &&
          prev.width === next.width &&
          prev.maxHeight === next.maxHeight
        ) {
          return prev;
        }
        return next;
      });
    };
    syncPosition();
    window.addEventListener('resize', syncPosition);
    window.addEventListener('scroll', syncPosition, true);
    return () => {
      window.removeEventListener('resize', syncPosition);
      window.removeEventListener('scroll', syncPosition, true);
    };
  }, [anchorRef]);

  useEffect(() => {
    const handlePointerDown = (event: MouseEvent) => {
      const target = event.target as Node;
      if (popoverRef.current?.contains(target) || anchorRef.current?.contains(target)) return;
      onClose();
    };
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [anchorRef, popoverRef, onClose]);

  return coords;
}

interface CatalogHeaderPopoverProps {
  anchorRef: React.RefObject<HTMLElement | null>;
  summary: CatalogHeaderSummary;
  status: UpstreamHealthStatus | null;
  healthCopy: CatalogHealthCopy | null;
  isRefreshing: boolean;
  onRefresh: () => void;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
  onNavigateToModels?: () => void;
  onNavigateToAccounts?: () => void;
}

const CatalogPopoverHeader: React.FC<{
  summary: CatalogHeaderSummary;
  healthCopy: CatalogHealthCopy | null;
  isRefreshing: boolean;
  onRefresh: () => void;
  onClose: () => void;
}> = ({ summary, healthCopy, isRefreshing, onRefresh, onClose }) => {
  const { s } = useTranslation();

  const statusChip = (() => {
    if (summary.hasNodeIssue && healthCopy) {
      return (
        <span
          className={clsx(
            'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold',
            healthCopy.isWarning
              ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]'
              : 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
          )}
        >
          <span
            className="h-1.5 w-1.5 rounded-full"
            style={{
              backgroundColor: healthCopy.isWarning
                ? 'var(--studio-badge-warning-dot)'
                : 'var(--studio-badge-error-dot)',
            }}
          />
          {healthCopy.pillLabel}
        </span>
      );
    }
    if (summary.mode === 'disk_cache') {
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2 py-0.5 text-[10px] font-semibold text-[var(--studio-text-secondary)]">
          <span className="h-1.5 w-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)]" />
          {s.catalogHeaderStatusDiskCache}
        </span>
      );
    }
    if (summary.mode === 'online') {
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] px-2 py-0.5 text-[10px] font-semibold text-[var(--studio-badge-success-fg)]">
          <span className="h-1.5 w-1.5 rounded-full bg-[var(--studio-badge-success-dot)]" />
          {s.catalogHeaderStatusOnline}
        </span>
      );
    }
    return null;
  })();

  return (
    <div
      className="flex shrink-0 items-center justify-between gap-2 border-b px-4 py-3"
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
          <Layers size={13} />
        </span>
        <span className="truncate text-[13px] font-bold tracking-tight text-[var(--studio-text-primary)]">
          {s.catalogHeaderPopoverTitle}
        </span>
        {statusChip}
      </div>
      <div className="flex shrink-0 items-center gap-1">
        <button
          type="button"
          disabled={isRefreshing}
          onClick={onRefresh}
          title={s.catalogHeaderRefreshTooltip}
          className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-lg px-2 text-[11px] font-semibold text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container-low)] hover:text-[var(--studio-text-primary)] disabled:cursor-not-allowed disabled:opacity-55"
        >
          {isRefreshing ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
          <span>{isRefreshing ? s.upstreamHealthRetrying : s.commonRefresh}</span>
        </button>
        <button
          type="button"
          onClick={onClose}
          className="cursor-pointer rounded-lg p-1 text-[var(--studio-text-muted)] transition-colors hover:bg-[var(--md-sys-color-surface-container-low)] hover:text-[var(--studio-text-primary)]"
          aria-label={s.commonClose}
        >
          <X size={14} />
        </button>
      </div>
    </div>
  );
};

function CatalogSourceHost({ summary }: { summary: CatalogHeaderSummary }) {
  const { s } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-2 px-3 py-2"
      style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
    >
      <div className="flex min-w-0 items-center gap-2.5">
        <span className="inline-flex w-[66px] shrink-0 items-center gap-1 text-[11px] font-medium text-[var(--studio-text-muted)]">
          <Monitor size={12} className="shrink-0 opacity-80" />
          <span>{s.catalogHeaderSourceHostLabel}</span>
        </span>
        <div className="flex min-w-0 items-center gap-1.5">
          <span
            className="h-1.5 w-1.5 shrink-0 rounded-full"
            style={{
              backgroundColor: summary.hostIsRunning
                ? 'var(--studio-badge-success-dot)'
                : 'var(--studio-text-muted)',
              opacity: summary.hostIsRunning ? 1 : 0.45,
            }}
          />
          <span className="truncate text-xs font-semibold text-[var(--studio-text-primary)]" title={summary.hostFullName}>
            {summary.hostFullName}
          </span>
          {summary.hostVersion && (
            <span className="shrink-0 rounded bg-[var(--md-sys-color-surface)] px-1.5 py-[1px] font-mono text-[10px] font-medium text-[var(--studio-text-muted)]">
              v{summary.hostVersion.replace(/^v/i, '')}
            </span>
          )}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <span className="text-[10px] text-[var(--studio-text-muted)]">
          {summary.hostIsRunning ? s.modelsOfficialHostRunning : s.modelsOfficialHostStopped}
        </span>
        <span className="rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 py-[1px] text-[10px] font-medium text-[var(--studio-text-secondary)]">
          {summary.hostIsManual ? s.catalogHeaderSourceManual : s.modelsOfficialHostAutoShort}
        </span>
      </div>
    </div>
  );
}

const CatalogSourcePanel: React.FC<{ summary: CatalogHeaderSummary }> = ({ summary }) => {
  const { s } = useTranslation();

  const accountMissingText = (() => {
    switch (summary.accountMissingReason) {
      case 'missing':
        return s.modelsOfficialAccountMissing;
      case 'not_imported':
        return s.modelsOfficialAccountNotImported;
      case 'not_logged_in':
        return s.modelsOfficialAccountNotLoggedIn;
      default:
        return '';
    }
  })();

  const routeText =
    summary.accountMissingReason === 'not_imported' || summary.accountMissingReason === 'missing'
      ? accountMissingText
      : formatEndpointText(summary.outboundEndpoint, s);

  return (
    <div className="shrink-0 px-4 pt-3">
      <div
        className="overflow-hidden rounded-xl border divide-y"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        <CatalogSourceHost summary={summary} />

        <div className="space-y-1 px-3 py-2" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
          <div className="flex items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="inline-flex w-[66px] shrink-0 items-center gap-1 text-[11px] font-medium text-[var(--studio-text-muted)]">
                <CircleUserRound size={12} className="shrink-0 opacity-80" />
                <span>{s.catalogHeaderSourceAccountLabel}</span>
              </span>
              <div className="flex min-w-0 items-center gap-1.5">
                <span
                  className={clsx(
                    'truncate text-xs font-semibold',
                    summary.accountDisplayEmail
                      ? 'text-[var(--studio-text-primary)]'
                      : 'text-[var(--studio-badge-warning-fg)]',
                  )}
                  title={summary.accountDisplayEmail || accountMissingText}
                >
                  {summary.accountDisplayEmail || accountMissingText}
                </span>
                {summary.accountId && <ResolvedAccountTierBadge accountId={summary.accountId} size="xs" className="shrink-0" />}
              </div>
            </div>
            <span className="shrink-0 rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 py-[1px] text-[10px] font-medium text-[var(--studio-text-secondary)]">
              {summary.accountIsManual ? s.catalogHeaderAccountFixed : s.modelsOfficialAccountFollowHost}
            </span>
          </div>
          <div className="flex items-center gap-1.5 pl-[76px] text-[10.5px] text-[var(--studio-text-muted)]">
            <Globe size={10} className="shrink-0 opacity-70" />
            <span className="truncate font-mono" title={routeText}>
              {routeText}
            </span>
          </div>
        </div>
      </div>
    </div>
  );
};

const CatalogNodeIssueCallout: React.FC<{
  status: UpstreamHealthStatus;
  healthCopy: CatalogHealthCopy;
  isRefreshing: boolean;
  onRefresh: () => void;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}> = ({ status, healthCopy, isRefreshing, onRefresh, onClose, onOpenNetworkSettings }) => {
  const { s, t } = useTranslation();

  return (
    <div
      className={clsx(
        'mx-4 mt-2.5 shrink-0 rounded-xl border px-3 py-2.5 text-xs',
        healthCopy.isWarning
          ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)]'
          : 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)]',
      )}
    >
      <div className="flex items-start gap-2">
        <AlertTriangle
          size={14}
          className={clsx(
            'mt-0.5 shrink-0',
            healthCopy.isWarning ? 'text-[var(--studio-badge-warning-fg)]' : 'text-[var(--studio-badge-error-fg)]',
          )}
        />
        <div className="min-w-0 flex-1">
          <div
            className={clsx(
              'text-xs font-bold leading-snug',
              healthCopy.isWarning ? 'text-[var(--studio-badge-warning-fg)]' : 'text-[var(--studio-badge-error-fg)]',
            )}
          >
            {healthCopy.title}
          </div>
          <p className="mt-1 text-[11px] leading-relaxed text-[var(--studio-text-secondary)]">{healthCopy.desc}</p>
          {status.message && (
            <div className="mt-1 truncate font-mono text-[10px] text-[var(--studio-text-muted)]" title={status.message}>
              {status.message}
            </div>
          )}
          <div className="mt-2 flex items-center justify-between gap-2 text-[10px] text-[var(--studio-text-secondary)]">
            <span className="truncate">{formatCatalogStateText(status, s, t)}</span>
            <div className="flex shrink-0 items-center gap-1.5">
              {onOpenNetworkSettings && (
                <StudioButton
                  variant="outlined"
                  size="sm"
                  onClick={() => {
                    onClose();
                    onOpenNetworkSettings();
                  }}
                  icon={<WifiOff size={11} />}
                >
                  {s.upstreamHealthOpenNetwork}
                </StudioButton>
              )}
              <StudioButton
                variant="primary"
                size="sm"
                disabled={isRefreshing}
                onClick={onRefresh}
                icon={isRefreshing ? <Loader2 size={11} className="animate-spin" /> : <RefreshCw size={11} />}
              >
                {isRefreshing ? s.upstreamHealthRetrying : s.upstreamHealthRetrySync}
              </StudioButton>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

const CatalogPopoverFooter: React.FC<{
  summary: CatalogHeaderSummary;
  onClose: () => void;
  onNavigateToModels?: () => void;
}> = ({ summary, onClose, onNavigateToModels }) => {
  const { s, t } = useTranslation();

  const footerText = (() => {
    if (summary.fromDiskCache) return s.catalogHeaderFooterDiskCache;
    if (summary.lastOnlineSyncAt > 0) {
      return t('catalogHeaderFooterSyncedAt', { time: formatShortSyncClock(summary.lastOnlineSyncAt) });
    }
    return s.catalogHeaderFooterWaiting;
  })();

  return (
    <div
      className="flex shrink-0 items-center justify-between gap-2 border-t px-4 py-2.5"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
      }}
    >
      <span className="inline-flex min-w-0 items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)]" title={footerText}>
        <span
          className="h-1.5 w-1.5 shrink-0 rounded-full"
          style={{
            backgroundColor: summary.fromDiskCache
              ? 'var(--studio-badge-neutral-dot)'
              : summary.lastOnlineSyncAt > 0
                ? 'var(--studio-badge-success-dot)'
                : 'var(--studio-badge-warning-dot)',
          }}
        />
        <span className="truncate">{footerText}</span>
      </span>
      {onNavigateToModels && (
        <button
          type="button"
          onClick={() => {
            onClose();
            onNavigateToModels();
          }}
          className="inline-flex shrink-0 cursor-pointer items-center gap-1 text-xs font-semibold text-[var(--studio-text-accent)] transition-opacity hover:opacity-80"
        >
          <span>{s.catalogHeaderManageModels}</span>
          <ArrowRight size={13} />
        </button>
      )}
    </div>
  );
};

export const CatalogHeaderPopover: React.FC<CatalogHeaderPopoverProps> = ({
  anchorRef,
  summary,
  status,
  healthCopy,
  isRefreshing,
  onRefresh,
  onClose,
  onOpenNetworkSettings,
  onNavigateToModels,
  onNavigateToAccounts,
}) => {
  const { s } = useTranslation();
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const coords = useCatalogPopoverLifecycle(anchorRef, popoverRef, onClose);
  const portalTarget = dialogRoot();

  if (!portalTarget || !coords) return null;

  return createPortal(
    <div
      ref={popoverRef}
      role="dialog"
      aria-label={s.catalogHeaderPopoverTitle}
      data-app-region="no-drag"
      className="fixed z-[9300] flex flex-col overflow-hidden rounded-2xl border shadow-[0_20px_50px_-14px_rgba(15,23,42,0.22),0_4px_16px_-4px_rgba(15,23,42,0.08)] backdrop-blur-md"
      style={{
        ...noDragStyle,
        top: coords.top,
        left: coords.left,
        width: coords.width,
        maxHeight: coords.maxHeight,
        backgroundColor: 'var(--md-sys-color-surface-container-high)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <CatalogPopoverHeader
        summary={summary}
        healthCopy={healthCopy}
        isRefreshing={isRefreshing}
        onRefresh={onRefresh}
        onClose={onClose}
      />

      <CatalogSourcePanel summary={summary} />

      {summary.hasNodeIssue && status && healthCopy && (
        <CatalogNodeIssueCallout
          status={status}
          healthCopy={healthCopy}
          isRefreshing={isRefreshing}
          onRefresh={onRefresh}
          onClose={onClose}
          onOpenNetworkSettings={onOpenNetworkSettings}
        />
      )}

      <CatalogModelPreviewList
        summary={summary}
        isRefreshing={isRefreshing}
        onRefresh={onRefresh}
        onClose={onClose}
        onNavigateToAccounts={onNavigateToAccounts}
        onNavigateToModels={onNavigateToModels}
      />

      <CatalogPopoverFooter summary={summary} onClose={onClose} onNavigateToModels={onNavigateToModels} />
    </div>,
    portalTarget,
  );
};

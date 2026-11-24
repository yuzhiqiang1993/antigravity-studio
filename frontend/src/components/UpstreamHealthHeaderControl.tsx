import React, { useEffect, useRef, useState } from 'react';
import { AlertTriangle, ChevronRight, Loader2, RefreshCw, X } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../i18n';
import { noDragStyle } from '../utils/windowControls';
import { StudioTooltip } from './StudioTooltip';
import { StudioButton } from './StudioButton';
import { notify } from '../stores/useNotificationStore';
import { isUpstreamHealthIssue, useUpstreamHealthStore } from '../stores/useUpstreamHealthStore';
import type { UpstreamHealthStatus } from '../types/ipc';

export interface UpstreamHealthHeaderControlProps {
  onOpenNetworkSettings?: () => void;
  className?: string;
}

interface HealthCopy {
  isWarning: boolean;
  pillLabel: string;
  pillSub: string;
  title: string;
  desc: string;
}

function resolveHealthCopy(
  status: UpstreamHealthStatus,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
): HealthCopy {
  switch (status.kind) {
    case 'location_unsupported':
      return {
        isWarning: false,
        pillLabel: s.upstreamHealthPillNodeIssue,
        pillSub: s.upstreamHealthSubLocation,
        title: s.upstreamHealthTitleLocation,
        desc: s.upstreamHealthDescLocation,
      };
    case 'proxy_intercepted':
      return {
        isWarning: false,
        pillLabel: s.upstreamHealthPillNodeIssue,
        pillSub: s.upstreamHealthSubIntercepted,
        title: s.upstreamHealthTitleIntercepted,
        desc: s.upstreamHealthDescIntercepted,
      };
    case 'catalog_incomplete': {
      const hasCounts = Boolean(status.expected_model_count && status.observed_model_count);
      return {
        isWarning: true,
        pillLabel: s.upstreamHealthPillCatalogIssue,
        pillSub: hasCounts
          ? t('upstreamHealthSubIncompleteCount', {
              observed: status.observed_model_count ?? 0,
              expected: status.expected_model_count ?? 0,
            })
          : s.upstreamHealthSubIncomplete,
        title: s.upstreamHealthTitleIncomplete,
        desc: hasCounts
          ? t('upstreamHealthDescIncompleteCount', {
              observed: status.observed_model_count ?? 0,
              expected: status.expected_model_count ?? 0,
            })
          : s.upstreamHealthDescIncomplete,
      };
    }
    case 'network_unreachable':
    default:
      return {
        isWarning: false,
        pillLabel: s.upstreamHealthPillNodeIssue,
        pillSub: s.upstreamHealthSubUnreachable,
        title: s.upstreamHealthTitleUnreachable,
        desc: s.upstreamHealthDescUnreachable,
      };
  }
}

function formatEndpointText(
  endpoint: string | undefined,
  s: ReturnType<typeof useTranslation>['s'],
): string {
  const trimmed = (endpoint ?? '').trim();
  if (!trimmed || trimmed === 'direct') return s.upstreamHealthEndpointDirect;
  if (trimmed === 'blocked') return s.upstreamHealthEndpointBlocked;
  return trimmed;
}

function formatCatalogStateText(
  status: UpstreamHealthStatus,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
): string {
  const count = status.cached_model_count ?? 0;
  if (count <= 0) return s.upstreamHealthCatalogEmpty;
  if (status.kind === 'catalog_incomplete') {
    return t('upstreamHealthCatalogShielded', { count });
  }
  if (status.from_disk_cache) {
    return t('upstreamHealthCatalogDiskCache', { count });
  }
  return t('upstreamHealthCatalogCached', { count });
}

interface UpstreamHealthPopoverProps {
  status: UpstreamHealthStatus;
  copy: HealthCopy;
  isRetrying: boolean;
  onRetry: () => void;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}

const UpstreamHealthPopover: React.FC<UpstreamHealthPopoverProps> = ({
  status,
  copy,
  isRetrying,
  onRetry,
  onClose,
  onOpenNetworkSettings,
}) => {
  const { s, t } = useTranslation();

  return (
    <div
      role="dialog"
      aria-label={copy.title}
      className="absolute right-0 top-[36px] z-50 w-[348px] overflow-hidden rounded-2xl border shadow-xl"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-high, var(--md-sys-color-surface))',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <div
        className="flex items-start justify-between gap-2 border-b px-4 py-3"
        style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
      >
        <div className="flex min-w-0 items-start gap-2">
          <span
            className={clsx(
              'mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg border',
              copy.isWarning
                ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]'
                : 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
            )}
          >
            <AlertTriangle size={13} />
          </span>
          <div className="min-w-0">
            <div className="text-xs font-bold leading-snug text-[var(--studio-text-primary)]">{copy.title}</div>
            {status.message && (
              <div
                className="mt-0.5 truncate font-mono text-[11px] text-[var(--studio-text-muted)]"
                title={status.message}
              >
                {status.message}
              </div>
            )}
          </div>
        </div>
        <button
          type="button"
          onClick={onClose}
          className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--studio-text-muted)] transition-colors hover:text-[var(--studio-text-primary)]"
          aria-label="Close"
        >
          <X size={14} />
        </button>
      </div>

      <div className="space-y-2.5 px-4 py-3 text-xs">
        <p className="leading-relaxed text-[var(--studio-text-secondary)]">{copy.desc}</p>
        <div
          className="flex items-center justify-between rounded-xl border px-3 py-2 text-[11px]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-low, var(--md-sys-color-surface))',
            borderColor: 'var(--md-sys-color-outline-variant)',
          }}
        >
          <span className="text-[var(--studio-text-muted)]">{s.upstreamHealthEndpointLabel}</span>
          <span className="font-mono font-semibold text-[var(--studio-text-primary)]">
            {formatEndpointText(status.outbound_endpoint, s)}
          </span>
        </div>
        <div
          className="flex items-center justify-between rounded-xl border px-3 py-2 text-[11px]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container-low, var(--md-sys-color-surface))',
            borderColor: 'var(--md-sys-color-outline-variant)',
          }}
        >
          <span className="text-[var(--studio-text-muted)]">{s.upstreamHealthCatalogLabel}</span>
          <span className="font-semibold text-[var(--studio-text-primary)]">
            {formatCatalogStateText(status, s, t)}
          </span>
        </div>
      </div>

      <div
        className="flex items-center justify-between gap-2 border-t px-4 py-2.5"
        style={{
          borderColor: 'var(--md-sys-color-outline-variant)',
          backgroundColor: 'var(--md-sys-color-surface-container-low, var(--md-sys-color-surface))',
        }}
      >
        {onOpenNetworkSettings ? (
          <StudioButton
            variant="outlined"
            size="sm"
            onClick={() => {
              onClose();
              onOpenNetworkSettings();
            }}
          >
            {s.upstreamHealthOpenNetwork}
          </StudioButton>
        ) : (
          <span />
        )}
        <StudioButton
          variant="primary"
          size="sm"
          disabled={isRetrying}
          onClick={onRetry}
          icon={isRetrying ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />}
        >
          {isRetrying ? s.upstreamHealthRetrying : s.upstreamHealthRetrySync}
        </StudioButton>
      </div>
    </div>
  );
};

/**
 * 中枢顶部右侧紧凑型代理节点健康提示胶囊（停靠于「界面增强」按钮正左侧）。
 *
 * - 节点健康时完全不渲染（零占位、零打扰）；
 * - 节点异常或模型目录残缺时展示与「界面增强」等高的 h-[30px] 分段胶囊；
 * - 点击原地向下展开轻量 Popover，提供重试同步与网络排查直达入口，不挤压下方拓扑。
 */
export const UpstreamHealthHeaderControl: React.FC<UpstreamHealthHeaderControlProps> = ({
  onOpenNetworkSettings,
  className,
}) => {
  const { s, t } = useTranslation();
  const status = useUpstreamHealthStore((st) => st.status);
  const isRetrying = useUpstreamHealthStore((st) => st.isRetrying);
  const retrySync = useUpstreamHealthStore((st) => st.retrySync);
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const hasIssue = isUpstreamHealthIssue(status);

  useEffect(() => {
    if (!hasIssue && open) setOpen(false);
  }, [hasIssue, open]);

  useEffect(() => {
    if (!open) return undefined;
    const handlePointerDown = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) setOpen(false);
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  if (!hasIssue || !status) return null;

  const copy = resolveHealthCopy(status, s, t);
  const toneClass = copy.isWarning
    ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)] hover:bg-[var(--studio-badge-warning-hover-bg)] shadow-2xs'
    : 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)] hover:bg-[var(--studio-badge-error-hover-bg)] shadow-2xs';
  const dotColor = copy.isWarning
    ? 'var(--studio-badge-warning-dot, #D97706)'
    : 'var(--studio-badge-error-dot, #DC2626)';

  const handleRetry = async () => {
    const next = await retrySync();
    if (next && !isUpstreamHealthIssue(next)) {
      setOpen(false);
      notify.success(s.upstreamHealthRecoveredNotice);
    } else {
      notify.warning(s.upstreamHealthStillIssueNotice);
    }
  };

  return (
    <div ref={containerRef} className={clsx('relative', className)} style={noDragStyle} data-app-region="no-drag">
      <StudioTooltip text={s.upstreamHealthTooltip} position="below" delay={260}>
        <button
          type="button"
          data-app-region="no-drag"
          style={noDragStyle}
          aria-expanded={open}
          aria-haspopup="dialog"
          onClick={() => setOpen((prev) => !prev)}
          className={clsx(
            'inline-flex h-[30px] cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-lg border px-2.5 text-xs font-semibold transition-colors duration-150 select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]',
            toneClass,
          )}
        >
          {isRetrying ? (
            <Loader2 size={13} className="shrink-0 animate-spin" />
          ) : (
            <span className="h-1.5 w-1.5 shrink-0 rounded-full studio-dot-gentle" style={{ backgroundColor: dotColor }} />
          )}
          <span>{isRetrying ? s.upstreamHealthPillChecking : copy.pillLabel}</span>
          <span aria-hidden="true" className="h-3 w-px bg-current opacity-25" />
          <span className="text-[11px] font-medium tabular-nums">
            {isRetrying ? s.upstreamHealthPillCheckingSub : copy.pillSub}
          </span>
          <ChevronRight
            size={13}
            className={clsx('shrink-0 opacity-75 transition-transform duration-150', open && 'rotate-90')}
          />
        </button>
      </StudioTooltip>

      {open && (
        <UpstreamHealthPopover
          status={status}
          copy={copy}
          isRetrying={isRetrying}
          onRetry={() => {
            void handleRetry();
          }}
          onClose={() => setOpen(false)}
          onOpenNetworkSettings={onOpenNetworkSettings}
        />
      )}
    </div>
  );
};

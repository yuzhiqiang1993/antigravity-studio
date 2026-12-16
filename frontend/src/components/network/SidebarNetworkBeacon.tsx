import React, { useRef, useState } from 'react';
import { ChevronRight, Globe, Loader2 } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation, type I18nDictionary } from '../../i18n';
import type { CurrentNetworkStatus, NodeCheckSnapshot } from '../../types/ipc';
import { formatEgressCountryDisplay } from '../../domain/quota/egressRegions';
import { formatNetworkLatency } from '../../domain/network/diagnosisPresentation';
import { useNetworkStatusStore } from '../../stores/useNetworkStatusStore';
import { isNodeCheckRunning, useNodeCheckStore } from '../../stores/useNodeCheckStore';
import { StudioTooltip } from '../ui/StudioTooltip';
import { noDragStyle } from '../../utils/windowControls';
import { NetworkStatusPopover } from './NetworkStatusPopover';

interface SidebarNetworkBeaconProps {
  isCollapsed: boolean;
  onOpenNetworkSettings: () => void;
}

type BeaconTone = 'success' | 'warning' | 'error' | 'neutral';

interface BeaconPresentation {
  tone: BeaconTone;
  shortCode: string;
  primaryText: string;
  secondaryText: string;
  tooltip: string;
  pulse: boolean;
}

function buildBeaconPresentation(
  current: CurrentNetworkStatus | null,
  isProbing: boolean,
  nodeCheckSnapshot: NodeCheckSnapshot,
  isEn: boolean,
  s: I18nDictionary,
  t: ReturnType<typeof useTranslation>['t'],
): BeaconPresentation {
  const shortCode = current?.public_region_code || '';
  const fullRegion = formatEgressCountryDisplay({ region_code: shortCode }, isEn);

  if (isNodeCheckRunning(nodeCheckSnapshot.stage)) {
    const runningLabel = t('sidebarNetworkPillNodeCheckRunning', {
      done: nodeCheckSnapshot.completed,
      total: nodeCheckSnapshot.total,
    });
    return {
      tone: 'neutral',
      shortCode,
      primaryText: runningLabel,
      secondaryText: '',
      tooltip: `${runningLabel} · ${s.sidebarNetworkTooltipClickHint}`,
      pulse: false,
    };
  }

  if (!current) {
    return {
      tone: 'neutral',
      shortCode: '',
      primaryText: isProbing ? s.sidebarNetworkChecking : s.sidebarNetworkStatusUnknown,
      secondaryText: '',
      tooltip: `${isProbing ? s.sidebarNetworkChecking : s.sidebarNetworkStatusUnknown} · ${s.sidebarNetworkTooltipClickHint}`,
      pulse: false,
    };
  }

  const latency = current.antigravity_latency_ms > 0 ? formatNetworkLatency(current.antigravity_latency_ms) : '';
  const regionPart = fullRegion ? `${s.sidebarNetworkFieldEgress} ${fullRegion} · ` : '';

  switch (current.status) {
    case 'available':
      return {
        tone: 'success',
        shortCode,
        primaryText: shortCode || s.sidebarNetworkPillAvailable,
        secondaryText: latency || s.sidebarNetworkPillAvailable,
        tooltip: `${regionPart}${s.sidebarNetworkStatusAvailable}${latency ? ` (${latency})` : ''} · ${s.sidebarNetworkTooltipClickHint}`,
        pulse: false,
      };
    case 'region_mismatch':
    case 'restricted': {
      const label = current.status === 'region_mismatch' ? s.sidebarNetworkRegionMismatch : s.sidebarNetworkPillRestricted;
      const terms = formatEgressCountryDisplay(current.egress, isEn);
      return {
        tone: 'warning',
        shortCode,
        primaryText: shortCode || label,
        secondaryText: shortCode ? label : latency,
        tooltip: `${regionPart}${s.sidebarNetworkFieldTerms} ${terms} · ${label} · ${s.sidebarNetworkTooltipClickHint}`,
        pulse: false,
      };
    }
    case 'degraded': {
      const sub = current.antigravity_status === 'rate_limited'
        ? s.sidebarNetworkPillRateLimited
        : s.sidebarNetworkPillUnconfirmed;
      return {
        tone: 'warning',
        shortCode,
        primaryText: shortCode || sub,
        secondaryText: shortCode ? sub : latency,
        tooltip: `${regionPart}${sub}${latency ? ` (${latency})` : ''} · ${s.sidebarNetworkTooltipClickHint}`,
        pulse: false,
      };
    }
    default: {
      const label = !current.gateway_ok ? s.sidebarNetworkPillGatewayDown : s.sidebarNetworkPillUnavailable;
      return {
        tone: 'error',
        shortCode,
        primaryText: label,
        secondaryText: shortCode,
        tooltip: `${regionPart}${label} · ${s.sidebarNetworkTooltipClickHint}`,
        pulse: true,
      };
    }
  }
}

function toneClasses(tone: BeaconTone, open: boolean): { container: string; dot: string } {
  if (tone === 'error') {
    return {
      container: 'studio-badge-error hover:border-[var(--studio-status-error)]',
      dot: 'var(--studio-badge-error-dot)',
    };
  }
  if (tone === 'warning') {
    return {
      container: 'studio-badge-warning hover:border-[var(--studio-status-warning)]',
      dot: 'var(--studio-badge-warning-dot)',
    };
  }
  if (open) {
    return {
      container: 'studio-badge-active border-[var(--md-sys-color-primary)]',
      dot: tone === 'success' ? 'var(--studio-badge-success-dot)' : 'var(--studio-badge-neutral-dot)',
    };
  }
  return {
    container:
      'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-primary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container)]',
    dot: tone === 'success' ? 'var(--studio-badge-success-dot)' : 'var(--studio-badge-neutral-dot)',
  };
}

interface NetworkButtonProps {
  triggerRef: React.RefObject<HTMLButtonElement | null>;
  open: boolean;
  onToggle: () => void;
  showSpinner: boolean;
  view: BeaconPresentation;
  visual: { container: string; dot: string };
}

function CollapsedNetworkButton({ triggerRef, open, onToggle, showSpinner, view, visual }: NetworkButtonProps) {
  return (
    <StudioTooltip text={view.tooltip} position="right" enabled={!open} className="w-full">
      <button
        ref={triggerRef}
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-label={view.tooltip}
        data-app-region="no-drag"
        style={noDragStyle}
        className={clsx(
          'relative flex h-[42px] w-full cursor-pointer items-center justify-center rounded-[10px] border transition-colors duration-150 active:scale-95',
          visual.container,
        )}
      >
        {showSpinner && !view.shortCode ? (
          <Loader2 size={16} className="animate-spin opacity-80" />
        ) : view.shortCode ? (
          <span className="font-mono text-[11px] font-bold tracking-tight">
            {view.shortCode.slice(0, 3)}
          </span>
        ) : (
          <Globe size={17} strokeWidth={2} />
        )}
        <span
          aria-hidden="true"
          className={clsx(
            'absolute right-1.5 top-1.5 h-2 w-2 rounded-full ring-2 ring-[var(--md-sys-color-surface)]',
            view.pulse && 'studio-dot-gentle',
          )}
          style={{ backgroundColor: visual.dot }}
        />
      </button>
    </StudioTooltip>
  );
}

function ExpandedNetworkButton({ triggerRef, open, onToggle, showSpinner, view, visual }: NetworkButtonProps) {
  return (
    <StudioTooltip text={view.tooltip} position="right" enabled={!open} delay={420} className="w-full">
      <button
        ref={triggerRef}
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-label={view.tooltip}
        data-app-region="no-drag"
        style={noDragStyle}
        className={clsx(
          'flex h-[38px] w-full cursor-pointer items-center justify-between gap-2 rounded-[10px] border px-2.5 text-xs transition-colors duration-150 active:scale-[0.99]',
          visual.container,
        )}
      >
        <span className="flex min-w-0 items-center gap-2">
          {showSpinner ? (
            <Loader2 size={13} className="shrink-0 animate-spin opacity-80" />
          ) : (
            <span
              aria-hidden="true"
              className={clsx('h-2 w-2 shrink-0 rounded-full', view.pulse && 'studio-dot-gentle')}
              style={{ backgroundColor: visual.dot }}
            />
          )}
          <span className="flex min-w-0 items-baseline gap-1.5 truncate">
            <span
              className={clsx(
                'truncate font-semibold leading-none',
                view.shortCode && view.primaryText === view.shortCode && 'font-mono font-bold',
              )}
            >
              {view.primaryText}
            </span>
            {view.secondaryText && (
              <>
                <span aria-hidden="true" className="opacity-40">·</span>
                <span
                  className={clsx(
                    'truncate text-[11px] font-medium tabular-nums leading-none',
                    view.tone === 'success' || view.tone === 'neutral'
                      ? 'text-[var(--studio-text-secondary)]'
                      : 'opacity-90',
                  )}
                >
                  {view.secondaryText}
                </span>
              </>
            )}
          </span>
        </span>
        <ChevronRight
          size={13}
          className={clsx('shrink-0 opacity-65 transition-transform duration-150', open && 'translate-x-0.5 opacity-100')}
        />
      </button>
    </StudioTooltip>
  );
}

/**
 * 侧栏底部常驻网络与 Antigravity 可用性状态槽：
 * - 展开态（204px 净宽）：紧凑单行胶囊，直显出口国家码 + 延迟/状态，点击向右展开详情浮层；
 * - 折叠态（56px 净宽）：居中状态图标/国家码 + 状态圆点 + 右侧 Tooltip。
 */
export const SidebarNetworkBeacon: React.FC<SidebarNetworkBeaconProps> = ({
  isCollapsed,
  onOpenNetworkSettings,
}) => {
  const { s, t, language } = useTranslation();
  const isEn = language === 'en-US';
  const current = useNetworkStatusStore((st) => st.current);
  const isProbing = useNetworkStatusStore((st) => st.isProbing);
  const nodeCheckSnapshot = useNodeCheckStore((st) => st.snapshot);
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement | null>(null);

  const view = buildBeaconPresentation(current, isProbing, nodeCheckSnapshot, isEn, s, t);
  const visual = toneClasses(view.tone, open);
  const showSpinner = isProbing || isNodeCheckRunning(nodeCheckSnapshot.stage);
  const buttonProps: NetworkButtonProps = {
    triggerRef,
    open,
    onToggle: () => setOpen((prev) => !prev),
    showSpinner,
    view,
    visual,
  };

  return (
    <div className="mb-2 w-full" data-app-region="no-drag" style={noDragStyle}>
      {isCollapsed ? <CollapsedNetworkButton {...buttonProps} /> : <ExpandedNetworkButton {...buttonProps} />}
      {open && (
        <NetworkStatusPopover
          anchorRef={triggerRef}
          onClose={() => setOpen(false)}
          onOpenNetworkSettings={onOpenNetworkSettings}
        />
      )}
    </div>
  );
};

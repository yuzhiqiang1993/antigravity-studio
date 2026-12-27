import React from 'react';
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  Copy,
  Globe,
  Loader2,
  Server,
  Sparkles,
  Trophy,
  Wifi,
  XCircle,
} from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation, type I18nDictionary } from '../../i18n';
import type { CurrentNetworkStatus, NetworkDiagnosis } from '../../types/ipc';
import {
  formatNetworkLatency,
  resolveDiagnosisConclusion,
  type DiagnosisTone,
} from '../../domain/network/diagnosisPresentation';
import { formatEgressCountryDisplay } from '../../domain/quota/egressRegions';
import { copyTextToClipboard } from '../../utils/clipboard';
import { useShallow } from 'zustand/react/shallow';
import { useNodeCheckStore } from '../../stores/useNodeCheckStore';
import { effectiveNodeCheckReport, nodeCheckProgress, nodeCheckStageLabel } from '../../domain/network/nodeCheckPresentation';

export type NetworkVisualTone = 'success' | 'warning' | 'error' | 'neutral';

export const TONE_BADGE_CLASS: Record<NetworkVisualTone, string> = {
  success: 'border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] text-[var(--studio-badge-success-fg)]',
  warning: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)]',
  error: 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)]',
  neutral: 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)]',
};

export const TONE_DOT_COLOR: Record<NetworkVisualTone, string> = {
  success: 'var(--studio-badge-success-dot)',
  warning: 'var(--studio-badge-warning-dot)',
  error: 'var(--studio-badge-error-dot)',
  neutral: 'var(--studio-badge-neutral-dot)',
};

const DIAG_TONE_STYLE: Record<DiagnosisTone, { fg: string; bg: string; onBg: string }> = {
  success: {
    fg: 'var(--studio-status-success)',
    bg: 'var(--studio-status-success-container)',
    onBg: 'var(--studio-status-on-success-container)',
  },
  warning: {
    fg: 'var(--studio-status-warning)',
    bg: 'var(--studio-status-warning-container)',
    onBg: 'var(--studio-status-on-warning-container)',
  },
  error: {
    fg: 'var(--studio-status-error)',
    bg: 'var(--studio-status-error-container)',
    onBg: 'var(--studio-status-on-error-container)',
  },
};

export function resolveOverallVisual(status: CurrentNetworkStatus | null, s: I18nDictionary): {
  tone: NetworkVisualTone;
  label: string;
} {
  if (!status) return { tone: 'neutral', label: s.sidebarNetworkStatusUnknown };
  if (status.gateway_ok === false) return { tone: 'error', label: s.sidebarNetworkPillGatewayDown };
  switch (status.status) {
    case 'available':
      return { tone: 'success', label: s.sidebarNetworkStatusAvailable };
    case 'region_mismatch':
      return { tone: 'warning', label: s.sidebarNetworkRegionMismatch };
    case 'restricted':
      return { tone: 'warning', label: s.sidebarNetworkStatusRestricted };
    case 'degraded':
      return { tone: 'warning', label: s.sidebarNetworkStatusDegraded };
    default:
      return { tone: 'error', label: s.sidebarNetworkStatusUnavailable };
  }
}

function formatClock(timestampMs: number, language: string): string {
  if (!timestampMs) return '';
  return new Date(timestampMs).toLocaleTimeString(language, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  });
}

function formatProxyModeLabel(mode: string | undefined, s: I18nDictionary): string {
  switch (mode) {
    case 'direct':
      return s.sidebarNetworkModeDirect;
    case 'system':
      return s.sidebarNetworkModeSystem;
    case 'manual':
      return s.sidebarNetworkModeManual;
    default:
      return s.sidebarNetworkModeAuto;
  }
}

function formatOutboundText(endpoint: string | undefined, s: I18nDictionary): string {
  if (!endpoint) return s.sidebarNetworkStatusUnknown;
  if (endpoint === 'direct') return s.upstreamHealthEndpointDirect;
  if (endpoint === 'blocked') return s.upstreamHealthEndpointBlocked;
  return endpoint;
}

function resolveServicePresentation(status: CurrentNetworkStatus | null, s: I18nDictionary): {
  tone: NetworkVisualTone;
  text: string;
  detail: string;
} {
  if (!status) return { tone: 'neutral', text: s.sidebarNetworkStatusUnknown, detail: '' };
  const latency = status.antigravity_latency_ms > 0 ? ` · ${formatNetworkLatency(status.antigravity_latency_ms)}` : '';
  switch (status.antigravity_status) {
    case 'reachable':
      return { tone: 'success', text: `${s.sidebarNetworkServiceReachable}${latency}`, detail: '' };
    case 'rate_limited':
      return { tone: 'warning', text: `${s.sidebarNetworkServiceRateLimited}${latency}`, detail: '' };
    case 'certificate':
      return { tone: 'error', text: s.sidebarNetworkServiceCertificate, detail: status.antigravity_error ?? '' };
    case 'blocked':
      return { tone: 'error', text: s.sidebarNetworkServiceBlocked, detail: status.antigravity_error ?? '' };
    default:
      return { tone: 'error', text: s.sidebarNetworkServiceUnreachable, detail: status.antigravity_error ?? '' };
  }
}

function resolveRegionPresentation(
  status: CurrentNetworkStatus | null,
  language: string,
  s: I18nDictionary,
): { display: string; badgeTone: NetworkVisualTone; badgeText: string } {
  const display = formatEgressCountryDisplay(status?.egress, language) || s.sidebarNetworkEgressUnknown;
  if (!status) {
    return { display, badgeTone: 'neutral', badgeText: '' };
  }
  switch (status.region_status) {
    case 'listed':
      return { display, badgeTone: 'success', badgeText: s.sidebarNetworkRegionListed };
    case 'unlisted':
      return { display, badgeTone: 'warning', badgeText: s.sidebarNetworkRegionUnlisted };
    default:
      return { display, badgeTone: 'neutral', badgeText: '' };
  }
}

export function NetworkMetricsCard({
  current,
  probeError,
}: {
  current: CurrentNetworkStatus | null;
  probeError: string | null;
}) {
  const { s, t, language } = useTranslation();
  const service = resolveServicePresentation(current, s);
  const checkedClock = current?.checked_at ? formatClock(current.checked_at, language) : '';
  const gatewayTone: NetworkVisualTone = !current ? 'neutral' : current.gateway_ok ? 'success' : 'error';

  return (
    <div className="space-y-1.5">
      <div
        className="divide-y overflow-hidden rounded-xl border"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        }}
      >
        <MetricRow
          icon={<Wifi size={12} />}
          label={s.sidebarNetworkFieldService}
          value={
            <span className="inline-flex items-center gap-1.5 font-semibold text-[var(--studio-text-primary)]">
              <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: TONE_DOT_COLOR[service.tone] }} />
              <span className="truncate font-mono text-[11.5px] tabular-nums">{service.text}</span>
            </span>
          }
          detail={service.detail || probeError || undefined}
        />

        <NetworkRouteMetrics current={current} />

        <MetricRow
          icon={<Server size={12} />}
          label={s.sidebarNetworkFieldGateway}
          value={
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-semibold text-[var(--studio-text-primary)]">
              <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: TONE_DOT_COLOR[gatewayTone] }} />
              <span>
                {!current
                  ? s.sidebarNetworkStatusUnknown
                  : current.gateway_ok
                    ? s.sidebarNetworkGatewayHealthy
                    : s.sidebarNetworkGatewayDown}
              </span>
            </span>
          }
          detail={current && !current.gateway_ok ? current.gateway_detail : undefined}
        />
      </div>

      <p className="px-0.5 text-[10.5px] text-[var(--studio-text-muted)]">
        {checkedClock ? t('sidebarNetworkCheckedAt', { time: checkedClock }) : s.sidebarNetworkNotCheckedYet}
      </p>
    </div>
  );
}

function NetworkRouteMetrics({ current }: { current: CurrentNetworkStatus | null }) {
  const { s, language } = useTranslation();
  const region = resolveRegionPresentation(current, language, s);
  const publicRegion = formatEgressCountryDisplay({ region_code: current?.public_region_code }, language);
  const outboundText = formatOutboundText(current?.outbound_endpoint, s);
  const proxyModeText = current?.proxy_mode && formatProxyModeLabel(current.proxy_mode, s);

  return (
    <>
      <MetricRow
        icon={<Globe size={12} />}
        label={s.sidebarNetworkFieldEgress}
        value={
          <span className="truncate text-[11.5px] font-semibold text-[var(--studio-text-primary)]" title={publicRegion}>
            {publicRegion || s.sidebarNetworkEgressUnknown}
          </span>
        }
      />

      <MetricRow
        icon={<Globe size={12} />}
        label={s.sidebarNetworkFieldTerms}
        detail={current?.status === 'region_mismatch' ? s.sidebarNetworkRegionMismatchHint : undefined}
        value={
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="truncate text-[11.5px] font-semibold text-[var(--studio-text-primary)]">
              {region.display}
            </span>
            {region.badgeText && (
              <span
                className={clsx(
                  'shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-semibold leading-none',
                  TONE_BADGE_CLASS[region.badgeTone],
                )}
              >
                {region.badgeText}
              </span>
            )}
          </span>
        }
      />

      <MetricRow
        icon={<ArrowRight size={12} />}
        label={s.sidebarNetworkFieldOutbound}
        value={
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="truncate font-mono text-[11px] text-[var(--studio-text-primary)]" title={outboundText}>
              {outboundText}
            </span>
            {proxyModeText && (
              <span className="shrink-0 rounded-md bg-[var(--md-sys-color-surface-container)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--studio-text-secondary)]">
                {proxyModeText}
              </span>
            )}
          </span>
        }
      />
    </>
  );
}

function MetricRow({
  icon,
  label,
  value,
  detail,
}: {
  icon: React.ReactNode;
  label: string;
  value: React.ReactNode;
  detail?: string;
}) {
  return (
    <div
      className="px-3 py-2"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex shrink-0 items-center gap-1.5 text-[11px] text-[var(--studio-text-secondary)]">
          <span className="opacity-75">{icon}</span>
          <span>{label}</span>
        </span>
        <div className="flex min-w-0 justify-end">{value}</div>
      </div>
      {detail && (
        <p className="mt-1 line-clamp-2 break-words text-[10.5px] leading-snug text-[var(--studio-text-muted)]">
          {detail}
        </p>
      )}
    </div>
  );
}

export function DiagnosisSummaryBlock({
  isDiagnosing,
  diagnosis,
  aiAdvice,
  error,
  onViewDetails,
}: {
  isDiagnosing: boolean;
  diagnosis: NetworkDiagnosis | null;
  aiAdvice: string;
  error: string | null;
  onViewDetails: () => void;
}) {
  const { s } = useTranslation();

  if (isDiagnosing) {
    return (
      <div className="flex items-center gap-2 rounded-xl bg-[var(--md-sys-color-surface-container)] px-3 py-2.5 text-[11.5px] text-[var(--studio-text-secondary)]">
        <Loader2 size={13} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
        <span>{s.sidebarNetworkDiagRunning}</span>
      </div>
    );
  }

  if (error && !diagnosis) {
    return (
      <div className="rounded-xl bg-[var(--studio-status-error-container)] px-3 py-2.5 text-[11.5px] text-[var(--studio-status-on-error-container)]">
        {s.settingsNetworkDiagFailed} · {error}
      </div>
    );
  }

  if (!diagnosis) return null;
  const conclusion = resolveDiagnosisConclusion(diagnosis, s);
  const style = DIAG_TONE_STYLE[conclusion.tone];
  const StatusIcon =
    conclusion.tone === 'error' ? XCircle : conclusion.tone === 'warning' ? AlertTriangle : CheckCircle2;

  return (
    <div className="rounded-xl px-3 py-2.5" style={{ backgroundColor: style.bg, color: style.onBg }}>
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-start gap-2">
          <StatusIcon size={14} className="mt-0.5 shrink-0" style={{ color: style.fg }} />
          <div className="min-w-0 flex-1">
            <p className="text-[12px] font-semibold leading-snug">{conclusion.title}</p>
            {conclusion.advice && (
              <p className="mt-1 text-[11px] leading-relaxed opacity-90">{conclusion.advice}</p>
            )}
            {aiAdvice && (
              <p className="mt-1.5 flex items-start gap-1 text-[11px] leading-relaxed opacity-90">
                <Sparkles size={11} className="mt-0.5 shrink-0" />
                <span>{aiAdvice}</span>
              </p>
            )}
          </div>
        </div>
        <button
          type="button"
          onClick={onViewDetails}
          className="shrink-0 cursor-pointer text-[11px] font-semibold underline-offset-2 hover:underline"
          style={{ color: style.fg }}
        >
          {s.sidebarNetworkDiagViewDetails}
        </button>
      </div>
      {conclusion.command && (
        <div className="mt-2 flex items-center gap-1.5">
          <code
            className="min-w-0 flex-1 truncate rounded-md px-2 py-1 font-mono text-[10.5px]"
            style={{ backgroundColor: 'color-mix(in srgb, currentColor 8%, transparent)' }}
          >
            {conclusion.command}
          </code>
          <button
            type="button"
            onClick={() => void copyTextToClipboard(conclusion.command, s.settingsNetworkDiagCopied)}
            className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 py-1 text-[10.5px] font-semibold hover:opacity-75"
            style={{ color: style.fg }}
          >
            <Copy size={11} />
            {s.settingsNetworkDiagCopyCommand}
          </button>
        </div>
      )}
    </div>
  );
}

export function NodeCheckSummaryBlock({ running, onOpen }: { running: boolean; onOpen: () => void }) {
  const { s, t } = useTranslation();
  const snapshot = useNodeCheckStore(useShallow(({ snapshot }) => ({
    stage: snapshot.stage, completed: snapshot.completed, total: snapshot.total,
  })));
  const best = useNodeCheckStore((state) => running ? undefined
    : effectiveNodeCheckReport(state.snapshot, state.lastCompletedSnapshot)?.results.find((item) => item.rank === 1),
  );
  if (!running && !best) return null;

  const progress = nodeCheckProgress(snapshot);
  const bestName = best ? (best.protocol === 'direct' ? s.nodeCheckDirect : best.name) : '';
  const bestMeta = best
    ? `${best.region || '—'}${best.worst_ms > 0 ? ` · ${formatNetworkLatency(best.worst_ms)}` : ''}`
    : '';

  return (
    <button
      type="button"
      onClick={onOpen}
      className="flex w-full cursor-pointer flex-col gap-1.5 rounded-xl border px-3 py-2.5 text-left transition-colors hover:border-[var(--md-sys-color-primary)]"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
      }}
    >
      <div className="flex items-center justify-between gap-2 text-[11.5px] font-semibold text-[var(--studio-text-primary)]">
        <span className="flex min-w-0 items-center gap-1.5">
          {running ? (
            <Loader2 size={13} className="shrink-0 animate-spin text-[var(--studio-text-accent)]" />
          ) : (
            <Trophy size={13} className="shrink-0 text-[var(--studio-text-accent)]" />
          )}
          <span className="truncate">
            {running
              ? t('sidebarNetworkNodeCheckRunningSummary', {
                  stage: nodeCheckStageLabel(snapshot.stage, s),
                  done: snapshot.completed,
                  total: snapshot.total,
                })
              : t('sidebarNetworkNodeCheckBestSummary', { name: bestName })}
          </span>
        </span>
        <span className="shrink-0 text-[11px] font-semibold text-[var(--studio-text-accent)]">
          {running ? s.nodeCheckResume : s.sidebarNetworkNodeCheckView}
        </span>
      </div>
      {running ? (
        <div
          className="h-1.5 w-full overflow-hidden rounded-full"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 16%, transparent)' }}
        >
          <div
            className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-200"
            style={{ width: `${progress}%` }}
          />
        </div>
      ) : (
        bestMeta && (
          <span className="truncate font-mono text-[10.5px] text-[var(--studio-text-secondary)]">
            {bestMeta}
          </span>
        )
      )}
    </button>
  );
}

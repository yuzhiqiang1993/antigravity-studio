import React from 'react';
import {
  CheckCircle2,
  RefreshCw,
  AlertCircle,
  Activity,
  RotateCw,
  Wrench,
  Zap,
  AlertTriangle,
} from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import type { ModelTestStatus, UniversalModelCardUiState } from '../../../domain/model/types';
import { formatDuration } from '../../../utils/format';
import { maskTextEmails } from '../../../utils/privacy';
import { fillTemplate } from '../../../i18n/interpolate';

interface ConnectivityCardProps {
  state: UniversalModelCardUiState;
}

interface ConnectivityCardState {
  s: I18nDictionary;
  isPrivacyMode: boolean;
  effectiveTestStatus: ModelTestStatus | null;
  hasConnectivitySlot: boolean;
}

export interface ToolCallTestControlProps {
  modelName: string;
  isPrivacyMode: boolean;
  status?: ModelTestStatus | null;
  onTest: () => void;
  onOpenFailure?: () => void;
}

type ProbeKind = 'tools' | 'fast';

const CHIP_BASE =
  'inline-flex h-6 shrink-0 items-center gap-0.5 rounded-[7px] border px-1.5 text-[11px] font-semibold leading-none transition-all duration-150 whitespace-nowrap';

function probeLatencyText(latencyMs: ModelTestStatus['latencyMs']): string | undefined {
  return typeof latencyMs === 'number' && Number.isFinite(latencyMs) && latencyMs >= 0
    ? formatDuration(latencyMs)
    : undefined;
}

function shortFailureLabel(status: ModelTestStatus, kind: 'ping' | ProbeKind, s: I18nDictionary): string {
  const code = status.statusCode;
  if (code && code > 0) {
    if (code < 200 || code >= 300) return String(code);
    if (kind === 'tools') return s.modelsToolNotTriggeredShort;
  }
  return s.providerTestFailed;
}

function renderSplitFailureChip(params: {
  label: string;
  tooltip: string;
  primaryAria: string;
  retryAria: string;
  retryTooltip: string;
  primaryAction: (() => void) | null;
  onRetry?: (() => void) | null;
  hasDialog?: boolean;
}) {
  const { label, tooltip, primaryAria, retryAria, retryTooltip, primaryAction, onRetry, hasDialog } = params;
  return (
    <div
      className="inline-flex h-6 max-w-full shrink-0 items-center overflow-hidden rounded-[7px] border"
      style={{
        backgroundColor: 'var(--studio-badge-error-bg)',
        borderColor: 'var(--studio-badge-error-border)',
        color: 'var(--studio-badge-error-fg)',
      }}
    >
      <StudioTooltip text={tooltip} position="above">
        <button
          type="button"
          disabled={!primaryAction}
          onClick={primaryAction ?? undefined}
          aria-haspopup={hasDialog ? 'dialog' : undefined}
          aria-label={primaryAria}
          className={`inline-flex h-full min-w-0 items-center gap-1 px-1.5 text-[11px] font-semibold leading-none transition-colors ${
            primaryAction ? 'cursor-pointer hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95' : 'cursor-default'
          }`}
        >
          <AlertCircle size={11.5} className="shrink-0" aria-hidden="true" />
          <span className="truncate font-mono tabular-nums whitespace-nowrap">{label}</span>
        </button>
      </StudioTooltip>
      {onRetry && (
        <>
          <span
            aria-hidden="true"
            className="h-3 w-px shrink-0"
            style={{ backgroundColor: 'var(--studio-badge-error-border)' }}
          />
          <StudioTooltip text={retryTooltip} position="above">
            <button
              type="button"
              onClick={onRetry}
              aria-label={retryAria}
              className="inline-flex h-full w-5 shrink-0 cursor-pointer items-center justify-center transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
            >
              <RotateCw size={11} aria-hidden="true" />
            </button>
          </StudioTooltip>
        </>
      )}
    </div>
  );
}

function renderPendingChip(tooltip: string, ariaLabel: string, shortText: string) {
  return (
    <StudioTooltip text={tooltip} position="above">
      <span
        role="status"
        aria-label={ariaLabel}
        className={`${CHIP_BASE} select-none`}
        style={{
          backgroundColor: 'var(--studio-badge-warning-bg)',
          borderColor: 'var(--studio-badge-warning-border)',
          color: 'var(--studio-badge-warning-fg)',
        }}
      >
        <RefreshCw size={11} className="animate-spin shrink-0" aria-hidden="true" />
        <span>{shortText}</span>
      </span>
    </StudioTooltip>
  );
}

function renderIdleProbeChip(params: {
  icon: React.ReactNode;
  shortLabel: string;
  tooltip: string;
  ariaLabel: string;
  onClick: () => void;
}) {
  return (
    <StudioTooltip text={params.tooltip} position="above">
      <button
        type="button"
        onClick={params.onClick}
        aria-label={params.ariaLabel}
        className={`${CHIP_BASE} cursor-pointer border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_68%,transparent)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:border-[var(--studio-badge-active-border)] hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)] active:scale-[0.97]`}
      >
        {params.icon}
        <span>{params.shortLabel}</span>
      </button>
    </StudioTooltip>
  );
}

function renderProbeFailure(
  { modelName, onTest, onOpenFailure, isPrivacyMode }: ToolCallTestControlProps,
  status: ModelTestStatus,
  kind: ProbeKind,
  s: I18nDictionary,
) {
  const failed = kind === 'fast' ? s.modelsFastTestFailed : s.modelsToolTestFailed;
  const details = kind === 'fast' ? s.modelsFastTestFailureDetails : s.modelsToolTestFailureDetails;
  const retry = kind === 'fast' ? s.modelsRetryFastTestTooltip : s.modelsRetryToolTestTooltip;
  const error = maskTextEmails(status.error || failed, isPrivacyMode);
  return renderSplitFailureChip({
    label: shortFailureLabel(status, kind, s),
    tooltip: onOpenFailure ? fillTemplate(s.modelsTestClickForDetails, { error }) : error,
    primaryAria: `${failed} · ${modelName} · ${details}`,
    retryAria: `${retry} · ${modelName}`,
    retryTooltip: retry,
    primaryAction: onOpenFailure ?? onTest,
    onRetry: onTest,
    hasDialog: Boolean(onOpenFailure),
  });
}

function renderProbeAction(props: ToolCallTestControlProps, kind: ProbeKind, s: I18nDictionary) {
  const { modelName, status, onTest } = props;
  const fast = kind === 'fast';
  if (status?.status === 'ERROR') return renderProbeFailure(props, status, kind, s);
  if (status?.status === 'PENDING') {
    const testing = fast ? s.modelsFastTesting : s.modelsToolTesting;
    return renderPendingChip(testing, `${testing} · ${modelName}`, s.modelsProbeTestingShort);
  }
  const fullLabel = fast ? s.modelsTestFast : s.modelsTestTools;
  const Icon = fast ? Zap : Wrench;
  return renderIdleProbeChip({
    icon: <Icon size={11.5} className="shrink-0" aria-hidden="true" />,
    shortLabel: fast ? s.modelsFastProbeShort : s.modelsToolProbeShort,
    tooltip: fast ? s.modelsTestFastTooltip : fullLabel,
    ariaLabel: `${fullLabel} · ${modelName}`,
    onClick: onTest,
  });
}

export function ToolCallTestControl(props: ToolCallTestControlProps) {
  const { s } = useTranslation();
  const { modelName, onTest, status } = props;
  if (status?.status !== 'SUCCESS') return renderProbeAction(props, 'tools', s);

  const formattedLatency = probeLatencyText(status.latencyMs);
  const tooltip = formattedLatency !== undefined
    ? fillTemplate(s.modelsToolTestClickToRetest, { latency: formattedLatency })
    : s.modelsToolTestPassed;
  return (
    <StudioTooltip text={tooltip} position="above">
      <button
        type="button"
        onClick={onTest}
        aria-label={`${s.modelsToolTestPassed} · ${modelName}`}
        className={`group/tool ${CHIP_BASE} cursor-pointer hover:bg-[var(--studio-badge-success-hover-bg)] active:scale-[0.97]`}
        style={{
          backgroundColor: 'var(--studio-badge-success-bg)',
          borderColor: 'var(--studio-badge-success-border)',
          color: 'var(--studio-badge-success-fg)',
        }}
      >
        <Wrench size={11.5} className="shrink-0 group-hover/tool:hidden group-focus-visible/tool:hidden" aria-hidden="true" />
        <RotateCw size={11.5} className="hidden shrink-0 group-hover/tool:block group-focus-visible/tool:block" aria-hidden="true" />
        <span role="status" className="font-mono tabular-nums">
          {formattedLatency ?? s.modelsToolProbeShort}
        </span>
      </button>
    </StudioTooltip>
  );
}

function fastTierShortLabel(status: ModelTestStatus, s: I18nDictionary): string {
  switch (status.serviceTierStatus) {
    case 'confirmed':
      return probeLatencyText(status.latencyMs) ?? s.modelsFastTestConfirmed;
    case 'default':
      return 'default';
    case 'other':
      return status.responseServiceTier || 'other';
    default:
      return s.modelsFastTestUnreported;
  }
}

function fastTierFullLabel(status: ModelTestStatus, s: I18nDictionary): string {
  switch (status.serviceTierStatus) {
    case 'confirmed':
      return s.modelsFastTestConfirmed;
    case 'default':
      return s.modelsFastTestDefaultEcho;
    case 'other':
      return fillTemplate(s.modelsFastTestOtherTier, { tier: status.responseServiceTier || 'other' });
    default:
      return s.modelsFastTestUnreported;
  }
}

export function FastTierTestControl(props: ToolCallTestControlProps) {
  const { s } = useTranslation();
  const { modelName, onTest, status } = props;
  if (status?.status !== 'SUCCESS') return renderProbeAction(props, 'fast', s);

  const confirmed = status.serviceTierStatus === 'confirmed';
  const fullLabel = fastTierFullLabel(status, s);
  const shortLabel = fastTierShortLabel(status, s);
  const formattedLatency = probeLatencyText(status.latencyMs);
  const tooltip = formattedLatency !== undefined
    ? fillTemplate(s.modelsFastTestClickToRetest, { summary: fullLabel, latency: formattedLatency })
    : fullLabel;
  return (
    <StudioTooltip text={tooltip} position="above">
      <button
        type="button"
        onClick={onTest}
        aria-label={`${fullLabel} · ${modelName}`}
        className={`group/fast ${CHIP_BASE} cursor-pointer hover:brightness-[0.97] active:scale-[0.97]`}
        style={confirmed ? {
          backgroundColor: 'var(--studio-badge-success-bg)',
          borderColor: 'var(--studio-badge-success-border)',
          color: 'var(--studio-badge-success-fg)',
        } : {
          backgroundColor: 'var(--studio-badge-warning-bg)',
          borderColor: 'var(--studio-badge-warning-border)',
          color: 'var(--studio-badge-warning-fg)',
        }}
      >
        {confirmed ? (
          <Zap size={11.5} className="shrink-0 group-hover/fast:hidden group-focus-visible/fast:hidden" aria-hidden="true" />
        ) : (
          <AlertTriangle size={11.5} className="shrink-0 group-hover/fast:hidden group-focus-visible/fast:hidden" aria-hidden="true" />
        )}
        <RotateCw size={11.5} className="hidden shrink-0 group-hover/fast:block group-focus-visible/fast:block" aria-hidden="true" />
        <span role="status" className="max-w-[72px] truncate font-mono tabular-nums">
          {shortLabel}
        </span>
      </button>
    </StudioTooltip>
  );
}

export function renderConnectivityControl(props: ConnectivityCardProps, card: ConnectivityCardState) {
  const { state } = props;
  const { s, effectiveTestStatus, hasConnectivitySlot, isPrivacyMode } = card;
  if (!hasConnectivitySlot) return null;

  switch (effectiveTestStatus?.status) {
    case 'PENDING':
      return renderPendingChip(s.modelsTesting, s.modelsTesting, s.modelsProbeTestingShort);
    case 'SUCCESS': {
      const latencyMs = effectiveTestStatus.latencyMs ?? 0;
      const rawLatency = `${latencyMs}ms`;
      const formattedLatency = formatDuration(latencyMs);
      const tooltip = state.onTest
        ? fillTemplate(s.modelsTestClickToRetest, { latency: rawLatency })
        : fillTemplate(s.modelsTestSuccess, { latency: rawLatency });
      return (
        <StudioTooltip text={tooltip} position="above">
          <button
            type="button"
            disabled={!state.onTest}
            onClick={state.onTest ?? undefined}
            aria-label={tooltip}
            className={`group/test ${CHIP_BASE} ${
              state.onTest ? 'cursor-pointer hover:bg-[var(--studio-badge-success-hover-bg)] active:scale-[0.97]' : 'cursor-default'
            }`}
            style={{
              backgroundColor: 'var(--studio-badge-success-bg)',
              borderColor: 'var(--studio-badge-success-border)',
              color: 'var(--studio-badge-success-fg)',
            }}
          >
            {state.onTest ? (
              <>
                <CheckCircle2 size={11.5} className="shrink-0 group-hover/test:hidden group-focus-visible/test:hidden" />
                <RotateCw size={11.5} className="hidden shrink-0 group-hover/test:block group-focus-visible/test:block" />
              </>
            ) : (
              <CheckCircle2 size={11.5} className="shrink-0" />
            )}
            <span className="font-mono tabular-nums">{formattedLatency}</span>
          </button>
        </StudioTooltip>
      );
    }
    case 'ERROR': {
      const error = maskTextEmails(effectiveTestStatus.error ?? s.modelsTestFailed, isPrivacyMode);
      const tooltip = state.onOpenTestFailure ? fillTemplate(s.modelsTestClickForDetails, { error }) : error;
      return renderSplitFailureChip({
        label: shortFailureLabel(effectiveTestStatus, 'ping', s),
        tooltip,
        primaryAria: tooltip,
        retryAria: s.modelsRetrySingleTooltip,
        retryTooltip: s.modelsRetrySingleTooltip,
        primaryAction: state.onOpenTestFailure ?? state.onTest ?? null,
        onRetry: state.onOpenTestFailure && state.onTest ? state.onTest : null,
        hasDialog: Boolean(state.onOpenTestFailure),
      });
    }
    default:
      return state.onTest
        ? renderIdleProbeChip({
            icon: <Activity size={11.5} className="shrink-0" aria-hidden="true" />,
            shortLabel: s.modelsPingProbeShort,
            tooltip: s.modelsTestConnection,
            ariaLabel: s.modelsTestConnection,
            onClick: state.onTest,
          })
        : null;
  }
}

export interface FastModeToggleProps {
  active: boolean;
  saving?: boolean;
  modelName: string;
  onToggle?: (() => void) | null;
}

/** BYOK 卡片左下独立 Fast 档位微型拨动开关（与右侧探针动作物理分离）。 */
export const FastModeToggle: React.FC<FastModeToggleProps> = ({
  active,
  saving = false,
  modelName,
  onToggle,
}) => {
  const { s } = useTranslation();
  const interactive = Boolean(onToggle) && !saving;

  return (
    <StudioTooltip text={s.modelsFastHint} position="above">
      <button
        type="button"
        disabled={!interactive}
        aria-pressed={active}
        aria-label={`${s.modelsShowFast} · ${modelName}`}
        onClick={interactive ? () => onToggle!() : undefined}
        className={`inline-flex h-6 shrink-0 items-center gap-1 rounded-[7px] border px-1.5 text-[11px] font-semibold leading-none transition-all duration-150 whitespace-nowrap ${
          interactive
            ? 'cursor-pointer hover:border-[var(--studio-badge-active-border)] active:scale-[0.97]'
            : 'cursor-default opacity-80'
        }`}
        style={active ? {
          backgroundColor: 'var(--studio-badge-active-bg)',
          borderColor: 'var(--studio-badge-active-border)',
          color: 'var(--studio-badge-active-fg)',
        } : {
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 78%, transparent)',
          color: 'var(--studio-text-secondary)',
        }}
      >
        {saving ? (
          <RefreshCw size={10.5} className="animate-spin shrink-0" aria-hidden="true" />
        ) : (
          <Zap
            size={11}
            className="shrink-0"
            style={{ color: active ? 'var(--studio-badge-active-fg)' : 'var(--studio-text-muted)' }}
            aria-hidden="true"
          />
        )}
        <span>Fast</span>
        <span
          aria-hidden="true"
          className="relative inline-flex h-[10px] w-[18px] shrink-0 items-center rounded-full transition-colors duration-200 ease-out"
          style={{
            backgroundColor: active
              ? 'var(--md-sys-color-primary)'
              : 'var(--md-sys-color-surface-container-highest)',
            boxShadow: active
              ? 'none'
              : 'inset 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline) 45%, transparent)',
          }}
        >
          <span
            className="inline-block h-[6px] w-[6px] rounded-full transition-transform duration-200 ease-out"
            style={{
              backgroundColor: active
                ? 'var(--md-sys-color-on-primary)'
                : 'var(--md-sys-color-outline)',
              transform: active ? 'translateX(10px)' : 'translateX(2px)',
            }}
          />
        </span>
      </button>
    </StudioTooltip>
  );
};

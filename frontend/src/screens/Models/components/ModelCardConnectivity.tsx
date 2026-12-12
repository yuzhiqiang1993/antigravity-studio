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

function renderProbeFailure(
  { modelName, onTest, onOpenFailure, isPrivacyMode }: ToolCallTestControlProps,
  status: ModelTestStatus,
  kind: ProbeKind,
  s: I18nDictionary,
) {
  const failed = kind === 'fast' ? s.modelsFastTestFailed : s.modelsToolTestFailed;
  const details = kind === 'fast' ? s.modelsFastTestFailureDetails : s.modelsToolTestFailureDetails;
  const retry = kind === 'fast' ? s.modelsRetryFastTestTooltip : s.modelsRetryToolTestTooltip;
  const primaryAction = onOpenFailure ?? onTest;
  const error = maskTextEmails(status.error || failed, isPrivacyMode);
  const tooltip = onOpenFailure ? fillTemplate(s.modelsTestClickForDetails, { error }) : error;
  const label =
    status.statusCode && status.statusCode > 0 && (status.statusCode < 200 || status.statusCode >= 300)
      ? `${status.statusCode} ${failed}`
      : failed;

  return (
    <div
      className="inline-flex h-[26px] max-w-full shrink-0 items-center overflow-hidden rounded-lg border"
      style={{
        backgroundColor: 'var(--studio-badge-error-bg)',
        borderColor: 'var(--studio-badge-error-border)',
        color: 'var(--studio-badge-error-fg)',
      }}
    >
      <StudioTooltip text={tooltip} position="above">
        <button
          type="button"
          onClick={primaryAction}
          aria-haspopup={onOpenFailure ? 'dialog' : undefined}
          aria-label={`${failed} · ${modelName} · ${details}`}
          className="inline-flex h-full min-w-0 cursor-pointer items-center gap-1.5 px-2 text-xs font-medium transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
        >
          <AlertCircle size={12.5} className="shrink-0" aria-hidden="true" />
          <span className="truncate whitespace-nowrap">{label}</span>
        </button>
      </StudioTooltip>
      <span
        aria-hidden="true"
        className="h-3.5 w-px shrink-0"
        style={{ backgroundColor: 'var(--studio-badge-error-border)' }}
      />
      <StudioTooltip text={retry} position="above">
        <button
          type="button"
          onClick={onTest}
          aria-label={`${retry} · ${modelName}`}
          className="inline-flex h-full w-6 shrink-0 cursor-pointer items-center justify-center transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
        >
          <RotateCw size={12} aria-hidden="true" />
        </button>
      </StudioTooltip>
    </div>
  );
}

function renderProbeAction(props: ToolCallTestControlProps, kind: ProbeKind, s: I18nDictionary) {
  const { modelName, status, onTest } = props;
  const fast = kind === 'fast';
  if (status?.status === 'ERROR') return renderProbeFailure(props, status, kind, s);
  if (status?.status === 'PENDING') {
    const testing = fast ? s.modelsFastTesting : s.modelsToolTesting;
    return (
      <StudioTooltip text={testing} position="above">
        <span
          role="status"
          aria-label={`${testing} · ${modelName}`}
          className="inline-flex h-[26px] shrink-0 items-center gap-1.5 rounded-lg border px-2 text-xs font-medium select-none"
          style={{
            backgroundColor: 'var(--studio-badge-warning-bg)',
            borderColor: 'var(--studio-badge-warning-border)',
            color: 'var(--studio-badge-warning-fg)',
          }}
        >
          <RefreshCw size={12} className="animate-spin shrink-0" aria-hidden="true" />
          <span className="whitespace-nowrap">{testing}</span>
        </span>
      </StudioTooltip>
    );
  }

  const label = fast ? s.modelsTestFast : s.modelsTestTools;
  const Icon = fast ? Zap : Wrench;
  return (
    <StudioTooltip text={fast ? s.modelsTestFastTooltip : label} position="above">
      <button
        type="button"
        onClick={onTest}
        aria-label={`${label} · ${modelName}`}
        className="inline-flex h-[26px] shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_35%,transparent)] px-2 text-xs font-medium text-[var(--studio-text-secondary)] transition-all duration-150 hover:border-[var(--studio-badge-active-border)] hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)] active:scale-[0.98]"
      >
        <Icon size={12} className="shrink-0" aria-hidden="true" />
        <span className="whitespace-nowrap">{label}</span>
      </button>
    </StudioTooltip>
  );
}

function probeLatencyText(latencyMs: ModelTestStatus['latencyMs']): string | undefined {
  return typeof latencyMs === 'number' && Number.isFinite(latencyMs) && latencyMs >= 0
    ? formatDuration(latencyMs)
    : undefined;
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
        className="group/tool inline-flex h-[26px] shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border px-2 text-xs font-medium transition-all duration-150 hover:bg-[var(--studio-badge-success-hover-bg)] active:scale-[0.98]"
        style={{
          backgroundColor: 'var(--studio-badge-success-bg)',
          borderColor: 'var(--studio-badge-success-border)',
          color: 'var(--studio-badge-success-fg)',
        }}
      >
        <CheckCircle2 size={12.5} className="shrink-0 group-hover/tool:hidden group-focus-visible/tool:hidden" aria-hidden="true" />
        <RotateCw size={12.5} className="hidden shrink-0 group-hover/tool:block group-focus-visible/tool:block" aria-hidden="true" />
        <span role="status" className="whitespace-nowrap">
          {s.modelsToolTestPassed}
          {formattedLatency && (
            <span className="ml-1 font-mono tabular-nums opacity-85">· {formattedLatency}</span>
          )}
        </span>
      </button>
    </StudioTooltip>
  );
}

function fastTierLabel(status: ModelTestStatus, s: I18nDictionary): string {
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
  const label = fastTierLabel(status, s);
  const formattedLatency = probeLatencyText(status.latencyMs);
  const summary = status.message || label;
  const tooltip = formattedLatency !== undefined
    ? fillTemplate(s.modelsFastTestClickToRetest, { summary, latency: formattedLatency })
    : summary;
  return (
    <StudioTooltip text={tooltip} position="above">
      <button
        type="button"
        onClick={onTest}
        aria-label={`${label} · ${modelName}`}
        className="group/fast inline-flex h-[26px] shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border px-2 text-xs font-medium transition-all duration-150 hover:brightness-[0.97] active:scale-[0.98]"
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
          <CheckCircle2 size={12.5} className="shrink-0 group-hover/fast:hidden group-focus-visible/fast:hidden" aria-hidden="true" />
        ) : (
          <AlertTriangle size={12.5} className="shrink-0 group-hover/fast:hidden group-focus-visible/fast:hidden" aria-hidden="true" />
        )}
        <RotateCw size={12.5} className="hidden shrink-0 group-hover/fast:block group-focus-visible/fast:block" aria-hidden="true" />
        <span role="status" className="whitespace-nowrap">
          {label}
          {formattedLatency && (
            <span className="ml-1 font-mono tabular-nums opacity-85">· {formattedLatency}</span>
          )}
        </span>
      </button>
    </StudioTooltip>
  );
}

function renderFailedConnection(props: ConnectivityCardProps, card: ConnectivityCardState) {
  const { state } = props;
  const { s, effectiveTestStatus, isPrivacyMode } = card;

  if (!effectiveTestStatus) return null;
  const statusCode = effectiveTestStatus.statusCode;
  const errorLabel =
    statusCode && statusCode > 0 ? `${statusCode} ${s.providerTestFailed}` : s.modelsTestFailed;
  const primaryAction = state.onOpenTestFailure ?? state.onTest ?? null;
  const error = maskTextEmails(effectiveTestStatus.error ?? s.modelsTestFailed, isPrivacyMode);
  const primaryTooltip = state.onOpenTestFailure ? fillTemplate(s.modelsTestClickForDetails, { error }) : error;
  const showSplitRetry = Boolean(state.onOpenTestFailure && state.onTest);

  return (
    <div
      className="inline-flex h-[26px] shrink-0 items-center overflow-hidden rounded-lg border"
      style={{
        backgroundColor: 'var(--studio-badge-error-bg)',
        borderColor: 'var(--studio-badge-error-border)',
        color: 'var(--studio-badge-error-fg)',
      }}
    >
      <StudioTooltip text={primaryTooltip} position="above">
        <button
          type="button"
          disabled={!primaryAction}
          onClick={primaryAction ?? undefined}
          aria-label={primaryTooltip}
          className={`inline-flex h-full items-center gap-1.5 px-2 text-xs font-medium transition-colors ${
            primaryAction
              ? 'cursor-pointer hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95'
              : 'cursor-default'
          }`}
        >
          <AlertCircle size={12.5} className="shrink-0" />
          <span className="whitespace-nowrap">{errorLabel}</span>
        </button>
      </StudioTooltip>

      {showSplitRetry && (
        <>
          <span
            aria-hidden="true"
            className="h-3.5 w-px shrink-0"
            style={{ backgroundColor: 'var(--studio-badge-error-border)' }}
          />
          <StudioTooltip text={s.modelsRetrySingleTooltip} position="above">
            <button
              type="button"
              onClick={state.onTest!}
              aria-label={s.modelsRetrySingleTooltip}
              className="inline-flex h-full w-6 cursor-pointer items-center justify-center transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
            >
              <RotateCw size={12} />
            </button>
          </StudioTooltip>
        </>
      )}
    </div>
  );
}

export function renderConnectivityControl(props: ConnectivityCardProps, card: ConnectivityCardState) {
  const { state } = props;
  const { s, effectiveTestStatus, hasConnectivitySlot } = card;

  if (!hasConnectivitySlot) return null;

  switch (effectiveTestStatus?.status) {
    case 'PENDING':
      return (
        <StudioTooltip text={s.modelsTesting} position="above">
          <span
            className="inline-flex h-[26px] shrink-0 items-center gap-1.5 rounded-lg border px-2 text-xs font-medium select-none"
            style={{
              backgroundColor: 'var(--studio-badge-warning-bg)',
              borderColor: 'var(--studio-badge-warning-border)',
              color: 'var(--studio-badge-warning-fg)',
            }}
          >
            <RefreshCw size={12} className="animate-spin shrink-0" />
            <span className="whitespace-nowrap">{s.modelsTesting}</span>
          </span>
        </StudioTooltip>
      );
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
            className={`group/test inline-flex h-[26px] shrink-0 items-center gap-1.5 rounded-lg border px-2 text-xs font-medium transition-all duration-150 ${
              state.onTest
                ? 'cursor-pointer hover:bg-[var(--studio-badge-success-hover-bg)] active:scale-[0.98]'
                : 'cursor-default'
            }`}
            style={{
              backgroundColor: 'var(--studio-badge-success-bg)',
              borderColor: 'var(--studio-badge-success-border)',
              color: 'var(--studio-badge-success-fg)',
            }}
          >
            {state.onTest ? (
              <>
                <CheckCircle2 size={12.5} className="shrink-0 group-hover/test:hidden group-focus-visible/test:hidden" />
                <RotateCw size={12.5} className="hidden shrink-0 group-hover/test:block group-focus-visible/test:block" />
              </>
            ) : (
              <CheckCircle2 size={12.5} className="shrink-0" />
            )}
            <span className="whitespace-nowrap font-mono tabular-nums">{formattedLatency}</span>
          </button>
        </StudioTooltip>
      );
    }
    case 'ERROR': {
      return renderFailedConnection(props, card);
    }
    default:
      return state.onTest ? (
        <StudioTooltip text={s.modelsTestConnection} position="above">
          <button
            type="button"
            onClick={state.onTest}
            aria-label={s.modelsTestConnection}
            className="inline-flex h-[26px] shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_35%,transparent)] px-2 text-xs font-medium text-[var(--studio-text-secondary)] transition-all duration-150 hover:border-[var(--studio-badge-active-border)] hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)] active:scale-[0.98]"
          >
            <Activity size={12.5} className="shrink-0" />
            <span className="whitespace-nowrap">{s.providerTestBtn}</span>
          </button>
        </StudioTooltip>
      ) : null;
  }
}

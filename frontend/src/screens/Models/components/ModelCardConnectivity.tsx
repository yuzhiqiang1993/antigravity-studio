import {
  CheckCircle2,
  RefreshCw,
  AlertCircle,
  Activity,
  RotateCw,
  Wrench,
} from 'lucide-react';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import type { ModelTestStatus, ToolTestMode, UniversalModelCardUiState } from '../../../domain/model/types';
import { formatDuration } from '../../../utils/format';
import { fillTemplate } from '../../../domain/model/providerUtils';

interface ConnectivityCardProps {
  state: UniversalModelCardUiState;
}

interface ConnectivityCardState {
  s: I18nDictionary;
  effectiveTestStatus: ModelTestStatus | null;
  hasConnectivitySlot: boolean;
}

export interface ToolCallTestControlProps {
  modelName: string;
  mode: ToolTestMode;
  status?: ModelTestStatus;
  onTest: () => void;
  onOpenFailure?: () => void;
}

export function ToolCallTestControl({ modelName, mode, status, onTest, onOpenFailure }: ToolCallTestControlProps) {
  const { s } = useTranslation();
  const testing = status?.status === 'PENDING';
  const passed = status?.status === 'SUCCESS';
  const labels = mode === 'streaming' ? {
    test: s.modelsTestStreamingTools,
    testing: s.modelsStreamingToolTesting,
    passed: s.modelsStreamingToolTestPassed,
    failed: s.modelsStreamingToolTestFailed,
    details: s.modelsStreamingToolTestFailureDetails,
  } : {
    test: s.modelsTestTools,
    testing: s.modelsToolTesting,
    passed: s.modelsToolTestPassed,
    failed: s.modelsToolTestFailed,
    details: s.modelsToolTestFailureDetails,
  };
  const action = testing ? labels.testing : labels.test;

  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <StudioButton
        type="button"
        size="xs"
        variant="outlined"
        icon={<Wrench size={12} aria-hidden="true" />}
        loading={testing}
        aria-label={`${action} · ${modelName}`}
        onClick={onTest}
      >
        {action}
      </StudioButton>
      {onOpenFailure && (
        <StudioButton
          type="button"
          size="xs"
          variant="destructive-outline"
          aria-haspopup="dialog"
          aria-label={`${labels.failed} · ${modelName} · ${labels.details}`}
          onClick={onOpenFailure}
        >
          {labels.failed}
        </StudioButton>
      )}
      <span role="status">
        {passed ? (
          <StatusBadge size="sm" variant="success" label={labels.passed} />
        ) : status && (
          <span className="sr-only">{testing ? labels.testing : labels.failed}</span>
        )}
        {status && <span className="sr-only"> · {modelName}</span>}
      </span>
    </div>
  );
}

function renderFailedConnection(props: ConnectivityCardProps, card: ConnectivityCardState) {
  const { state } = props;
  const { s, effectiveTestStatus } = card;

  if (!effectiveTestStatus) return null;
        const statusCode = effectiveTestStatus.statusCode;
        const errorLabel =
          statusCode && statusCode > 0 ? `${statusCode} ${s.providerTestFailed}` : s.modelsTestFailed;
        const primaryAction = state.onOpenTestFailure ?? state.onTest ?? null;
        const primaryTooltip = state.onOpenTestFailure
          ? fillTemplate(s.modelsTestClickForDetails, {
              error: effectiveTestStatus.error ?? s.modelsTestFailed,
            })
          : effectiveTestStatus.error ?? s.modelsTestFailed;
        const showSplitRetry = Boolean(state.onOpenTestFailure && state.onTest);

        return (
          <div
            className="inline-flex h-[26px] shrink-0 items-center overflow-hidden rounded-lg border"
            style={{
              backgroundColor: 'var(--studio-badge-error-bg, #FDECEC)',
              borderColor: 'var(--studio-badge-error-border)',
              color: 'var(--studio-badge-error-fg, #7F1D1D)',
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
              backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
              borderColor: 'var(--studio-badge-warning-border)',
              color: 'var(--studio-badge-warning-fg, #78350F)',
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
              backgroundColor: 'var(--studio-badge-success-bg, #E6F2EC)',
              borderColor: 'var(--studio-badge-success-border)',
              color: 'var(--studio-badge-success-fg, #064E3B)',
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
            className="inline-flex h-[26px] shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant,#CBD5E1)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant,#E2E8F0)_35%,transparent)] px-2 text-xs font-medium text-[var(--studio-text-secondary,#334155)] transition-all duration-150 hover:border-[var(--studio-badge-active-border)] hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)] active:scale-[0.98]"
          >
            <Activity size={12.5} className="shrink-0" />
            <span className="whitespace-nowrap">{s.providerTestBtn}</span>
          </button>
        </StudioTooltip>
      ) : null;
  }
}

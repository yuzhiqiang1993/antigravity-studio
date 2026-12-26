import { formatMessage } from '../../../i18n/lookup.ts';
import { useMemo } from 'react';
import {
  Activity, CheckCircle2,
  AlertCircle,
  RotateCw,
} from 'lucide-react';
import { ModernToolButton } from './ModernToolButton';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { formatDuration } from '../../../utils/format';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';
import { fillTemplate } from '../../../i18n/interpolate';
import type { ModelCompressionPolicyAssignment } from '../../../types/ipc';
import type {
  FastTestStatuses,
  ModelMetaInfo,
  ModelTestStatus,
  Provider,
  ProviderModelBinding,
  ToolTestStatuses,
} from '../../../domain/model/types';

export interface CustomProviderViewProps {
  provider: Provider;
  models: ProviderModelBinding[];
  modelTestStatuses: Record<string, ModelTestStatus>;
  toolTestStatuses: ToolTestStatuses;
  fastTestStatuses?: FastTestStatuses;
  isProviderTesting: boolean;
  retryProgress?: { done: number; total: number } | null;
  compressionPolicyAssignments: ModelCompressionPolicyAssignment[];
  onEditProvider: () => void;
  onDeleteProvider: () => void;
  onTestProvider: () => void;
  onRetryFailedModels?: (models: ProviderModelBinding[]) => void;
  onEditSingleModel: (model: ProviderModelBinding) => void;
  onDeleteSingleModel: (model: ProviderModelBinding) => void;
  onTestSingleModel: (model: ProviderModelBinding) => void;
  onOpenTestFailure?: (model: ProviderModelBinding, status: ModelTestStatus) => void;
  onTestTools: (model: ProviderModelBinding) => void;
  onOpenToolTestFailure: (model: ProviderModelBinding, status: ModelTestStatus) => void;
  onTestFast?: (model: ProviderModelBinding) => void;
  onOpenFastTestFailure?: (model: ProviderModelBinding, status: ModelTestStatus) => void;
  onToggleModelEnabled: (model: ProviderModelBinding) => void;
  onToggleModelFast?: (model: ProviderModelBinding) => void;
  savingFastBindingIds?: ReadonlySet<string>;
  onEditPolicy: (bindingId: string) => void;
  onOpenVisionDetail: (name: string, supportsVision: boolean) => void;
  onOpenReasoningDetail: (name: string, levels: string[]) => void;
  onOpenInfoDetail: (meta: ModelMetaInfo) => void;
  className?: string;
}

function useProviderTestSummary(props: CustomProviderViewProps) {
  const { models, modelTestStatuses, toolTestStatuses, fastTestStatuses, isProviderTesting } = props;

  const { s } = useTranslation();
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const { passedCount, failedModels, hasPending, latencyTooltip } = useMemo(() => {
    const failedModels: ProviderModelBinding[] = [];
    let hasPending = false;
    let passedCount = 0;
    let min = Infinity;
    let max = 0;
    let sum = 0;
    let measured = 0;
    for (const model of models) {
      const id = model.binding_id;
      const status = modelTestStatuses[id];
      if (status?.status === 'ERROR') failedModels.push(model);
      if (status?.status === 'PENDING' || toolTestStatuses[id]?.status === 'PENDING' ||
          fastTestStatuses?.[id]?.status === 'PENDING') hasPending = true;
      if (status?.status !== 'SUCCESS') continue;
      passedCount++;
      const latency = status.latencyMs;
      if (typeof latency !== 'number' || !Number.isFinite(latency) || latency < 0) continue;
      min = Math.min(min, latency);
      max = Math.max(max, latency);
      sum += latency;
      measured++;
    }
    const latencyTooltip = measured === 0
      ? ''
      : measured === 1
        ? fillTemplate(s.modelsTestLatencySingleTooltip, { latency: formatDuration(min) })
        : fillTemplate(s.modelsTestLatencyAvgRangeTooltip, {
            avg: formatDuration(Math.round(sum / measured)),
            min: formatDuration(min),
            max: formatDuration(max),
          });
    return { passedCount, failedModels, hasPending, latencyTooltip };
  }, [models, modelTestStatuses, toolTestStatuses, fastTestStatuses, s]);
  const failedCount = failedModels.length;
  const hasTested = passedCount + failedCount > 0;
  const isAnyTesting = isProviderTesting || hasPending;

  return { s, isPrivacyMode, failedModels, passedCount, failedCount, hasTested, isAnyTesting, latencyTooltip };
}

function renderFailedTests(
  props: CustomProviderViewProps,
  summary: ReturnType<typeof useProviderTestSummary>,
) {
  const { models, modelTestStatuses, onTestProvider, onRetryFailedModels, onOpenTestFailure } = props;
  const { failedModels, passedCount, failedCount } = summary;
  const { s } = summary;

  const failedNames = failedModels
    .map((model) => model.display_name || model.provider_model_id)
    .join(s.modelsListSeparator);
  const failedTooltip = fillTemplate(s.modelsFailedSummaryTooltip, { models: maskTextEmails(failedNames, summary.isPrivacyMode) });
  const summaryLabel = fillTemplate(s.modelsSummaryWithFailed, {
    passed: passedCount,
    total: models.length,
    failed: failedCount,
  });
  const firstFailed = failedModels[0];
  const firstFailedStatus = firstFailed ? modelTestStatuses[firstFailed.binding_id] : null;
  const canInspectFailure = Boolean(onOpenTestFailure && firstFailed && firstFailedStatus);

  return (
    <div className="flex items-center gap-1.5">
      <div
        className="inline-flex h-8 items-center overflow-hidden rounded-lg border"
        style={{
          backgroundColor: 'var(--studio-badge-error-bg)',
          borderColor: 'var(--studio-badge-error-border)',
          color: 'var(--studio-badge-error-fg)',
        }}
      >
        <StudioTooltip text={failedTooltip} position="above">
          <button
            type="button"
            disabled={!canInspectFailure}
            onClick={
              canInspectFailure
                ? () => onOpenTestFailure!(firstFailed, firstFailedStatus!)
                : undefined
            }
            className={`inline-flex h-full items-center gap-1.5 px-2.5 text-xs font-semibold transition-colors ${
              canInspectFailure
                ? 'cursor-pointer hover:bg-[var(--studio-badge-error-hover-bg)]'
                : 'cursor-default'
            }`}
          >
            <AlertCircle size={14} className="shrink-0" />
            <span className="whitespace-nowrap tabular-nums">{summaryLabel}</span>
          </button>
        </StudioTooltip>

        <span
          aria-hidden="true"
          className="h-4 w-px shrink-0"
          style={{ backgroundColor: 'var(--studio-badge-error-border)' }}
        />

        <StudioTooltip
          text={formatMessage(s, 'modelsRetryFailedTooltip', { count: failedCount })}
          position="above"
        >
          <button
            type="button"
            onClick={() =>
              onRetryFailedModels ? onRetryFailedModels(failedModels) : onTestProvider()
            }
            className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-xs font-semibold transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
          >
            <RotateCw size={13} className="shrink-0" />
            <span className="whitespace-nowrap">{s.modelsRetryFailedShort}</span>
          </button>
        </StudioTooltip>
      </div>

      <StudioTooltip text={s.modelsRetestAll} position="above">
        <button
          type="button"
          onClick={onTestProvider}
          aria-label={s.modelsRetestAll}
          className="inline-flex h-8 shrink-0 cursor-pointer items-center gap-1 rounded-lg border px-2 text-xs font-semibold transition-colors hover:border-[var(--studio-badge-active-border)] hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)] active:scale-[0.97]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'var(--md-sys-color-outline-variant)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          <Activity size={13} className="shrink-0" aria-hidden="true" />
          <span className="whitespace-nowrap">{s.modelsRetestAllShort}</span>
        </button>
      </StudioTooltip>
    </div>
  );
}

function renderPassedTests(
  props: CustomProviderViewProps,
  summary: ReturnType<typeof useProviderTestSummary>,
) {
  const { models, onTestProvider } = props;
  const { passedCount, latencyTooltip } = summary;
  const { s } = summary;

  const allPassed = passedCount === models.length;
  const untestedCount = models.length - passedCount;
  const statusLabel = allPassed
    ? fillTemplate(s.modelsPassedShort, { passed: passedCount, total: models.length })
    : fillTemplate(s.modelsPartialTestedShort, { passed: passedCount, total: models.length });
  const statusTooltip = allPassed
    ? latencyTooltip
    : [
        fillTemplate(s.modelsPartialTestedTooltip, {
          passed: passedCount,
          untested: untestedCount,
        }),
        latencyTooltip,
      ]
        .filter(Boolean)
        .join('\n');
  const actionLabel = allPassed ? s.modelsRetest : s.modelsBatchTest;
  const actionTooltip = allPassed
    ? s.modelsRetestAll
    : formatMessage(s, 'modelsBatchTestTooltip', { count: models.length });

  return (
    <div
      className="inline-flex h-8 items-center overflow-hidden rounded-lg border"
      style={{
        backgroundColor: 'var(--studio-badge-success-bg)',
        borderColor: 'var(--studio-badge-success-border)',
        color: 'var(--studio-badge-success-fg)',
      }}
    >
      <StudioTooltip text={statusTooltip} position="above">
        <span className="inline-flex h-full items-center gap-1.5 px-2.5 text-xs font-semibold select-none">
          <CheckCircle2 size={14} className="shrink-0" />
          <span className="whitespace-nowrap tabular-nums">{statusLabel}</span>
        </span>
      </StudioTooltip>

      <span
        aria-hidden="true"
        className="h-4 w-px shrink-0"
        style={{ backgroundColor: 'var(--studio-badge-success-border)' }}
      />

      <StudioTooltip text={actionTooltip} position="above">
        <button
          type="button"
          onClick={onTestProvider}
          className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-xs font-semibold transition-colors hover:bg-[var(--studio-badge-success-hover-bg)] active:brightness-95"
        >
          {allPassed ? (
            <RotateCw size={13} className="shrink-0" />
          ) : (
            <Activity size={13} className="shrink-0" />
          )}
          <span className="whitespace-nowrap">{actionLabel}</span>
        </button>
      </StudioTooltip>
    </div>
  );
}

export function ProviderBatchTestControl(props: CustomProviderViewProps) {
  const summary = useProviderTestSummary(props);
  const { models, retryProgress = null, onTestProvider } = props;
  const { failedCount, hasTested, isAnyTesting } = summary;
  const { s } = summary;

  if (models.length === 0) {
    return (
      <ModernToolButton
        icon={<Activity size={14} />}
        text={s.modelsBatchTest}
        onClick={onTestProvider}
        enabled={false}
      />
    );
  }

  if (isAnyTesting) {
    const testingLabel =
      retryProgress && retryProgress.total > 0
        ? fillTemplate(s.modelsRetryTestingProgress, {
            done: retryProgress.done,
            total: retryProgress.total,
          })
        : s.modelsTesting;
    return (
      <ModernToolButton
        icon={<Activity size={14} />}
        text={testingLabel}
        onClick={onTestProvider}
        enabled={false}
        isLoading
      />
    );
  }

  if (failedCount > 0) {
    return renderFailedTests(props, summary);
  }

  if (hasTested) {
    return renderPassedTests(props, summary);
  }

  return (
    <StudioTooltip
      text={formatMessage(s, 'modelsBatchTestTooltip', { count: models.length })}
      position="above"
    >
      <ModernToolButton
        icon={<Activity size={14} />}
        text={s.modelsBatchTest}
        onClick={onTestProvider}
        enabled={models.length > 0}
      />
    </StudioTooltip>
  );
}

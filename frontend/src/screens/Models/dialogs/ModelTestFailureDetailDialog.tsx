import React from 'react';
import { AlertCircle, Copy, Check, RefreshCw } from 'lucide-react';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { assistantModelHint } from '../../../domain/model/modelDisplayName';
import { fillTemplate } from '../../../i18n/interpolate';
import { formatDuration } from '../../../utils/format';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';

interface ModelTestFailureDetailDialogProps {
  modelName: string;
  errorMessage: string;
  statusCode?: number;
  latencyMs?: number;
  isToolTest?: boolean;
  isFastTest?: boolean;
  onDismiss: () => void;
  onRetryTest?: () => void;
}

export function resolveFailureDiagnosis(statusCode: number | undefined, s: I18nDictionary): string | null {
  switch (statusCode) {
    case 401:
      return s.modelsTestDiagnosis401;
    case 403:
      return s.modelsTestDiagnosis403;
    case 429:
      return s.modelsTestDiagnosis429;
    case 404:
      return s.modelsTestDiagnosis404;
    case 0:
      return s.modelsTestDiagnosisNetwork;
    default:
      if (statusCode !== undefined && statusCode >= 200 && statusCode < 300) {
        return null;
      }
      return s.modelsTestDiagnosisUpstream;
  }
}

export const ModelTestFailureDetailDialog: React.FC<ModelTestFailureDetailDialogProps> = ({
  modelName,
  errorMessage,
  statusCode,
  latencyMs,
  isToolTest,
  isFastTest,
  onDismiss,
  onRetryTest,
}) => {
  const { s } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'err' | 'assistant'>(COPY_FEEDBACK_MS.extended);
  const copied = copiedKey === 'err';
  const diagnosis = resolveFailureDiagnosis(statusCode, s);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const displayError = maskTextEmails(errorMessage || s.modelsTestUnknownError, isPrivacyMode);

  const assistantPrompt = fillTemplate(s.assistantModelCheck, {
    model: assistantModelHint(modelName, isPrivacyMode, s.assistantModelChoose),
    code: statusCode && statusCode >= 100 && statusCode <= 599 ? `HTTP ${statusCode}` : s.modelsTestUnknownError,
  });
  const handleCopy = () => {
    void triggerCopy('err', displayError);
  };

  return (
    <StudioDialogScaffold
      title={isFastTest ? s.modelsFastTestFailureDetails : isToolTest ? s.modelsToolTestFailureDetails : s.modelsTestFailureDetails}
      subtitle={maskTextEmails(modelName, isPrivacyMode)}
      icon={<AlertCircle size={18} className="text-[var(--studio-badge-error-dot)]" />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <div className="flex flex-wrap items-center justify-end gap-2.5">
          <StudioButton type="button" size="sm" variant="tonal" icon={<Copy size={13} />}
            onClick={() => void triggerCopy('assistant', assistantPrompt, s.assistantCheckCopied)}>
            {copiedKey === 'assistant' ? s.commonCopied : s.assistantCopyCheck}
          </StudioButton>
          <StudioButton type="button" size="sm" variant="outlined" onClick={onDismiss}>
            {s.commonClose}
          </StudioButton>
          {onRetryTest && (
            <StudioButton
              type="button"
              size="sm"
              variant="primary"
              icon={<RefreshCw size={12} />}
              onClick={() => {
                onDismiss();
                onRetryTest();
              }}
            >
              {s.commonRetry}
            </StudioButton>
          )}
        </div>
      }
    >
      <div className="space-y-4 pt-1">
        {/* Status Indicators */}
        <div className="flex items-center gap-3 text-xs flex-wrap">
          {statusCode !== undefined && statusCode > 0 && (
            <span className="px-2 py-0.5 rounded-md font-mono font-bold border studio-badge-error">
              HTTP {statusCode}
            </span>
          )}
          {latencyMs !== undefined && latencyMs > 0 && (
            <span className="px-2 py-0.5 rounded-md border studio-badge-neutral font-mono text-[11px]">
              {fillTemplate(s.modelsTestLatencySingleTooltip, { latency: formatDuration(latencyMs) })}
            </span>
          )}
          {diagnosis && (
            <span className="text-[11px] text-[var(--studio-text-muted)]">
              {diagnosis}
            </span>
          )}
        </div>

        {/* Error Code Box */}
        <div className="relative">
          <pre className="p-3.5 rounded-xl bg-slate-950 border border-slate-800 text-rose-200 font-mono text-xs max-h-56 overflow-y-auto whitespace-pre-wrap break-all select-text">
            {displayError}
          </pre>
          <button
            type="button"
            onClick={handleCopy}
            className="absolute top-2 right-2 px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-slate-100 text-[11px] font-medium flex items-center gap-1 cursor-pointer transition-colors"
          >
            {copied ? <Check size={12} className="text-[var(--studio-text-success-inverse)]" /> : <Copy size={12} />}
            <span>{copied ? s.commonCopied : s.activityDetailCopyError}</span>
          </button>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};

import React from 'react';
import { AlertTriangle, Check, Copy, Router } from 'lucide-react';
import { explainFailure, failurePrompt } from '../../domain/activity/failure';
import type { I18nDictionary } from '../../i18n';
import type { ActivityLog } from '../../types';
import { StudioButton } from '../ui/StudioButton';
import { ERROR_SOURCE_KEYS, tryPrettyJson } from '../../domain/activity/activityDetailHelpers';
import { SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityStatusMeta } from '../../domain/activity/activityDetailHelpers';

/** 失败详情在打开时即可查看本机判断，复制提示词不依赖 AI 连接。 */
export const ActivityErrorSection: React.FC<{
  log: ActivityLog;
  statusMeta: ReturnType<typeof resolveActivityStatusMeta>;
  s: I18nDictionary;
  copiedField: string | null;
  onCopy: (text: string, field: string) => void;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}> = ({ log, statusMeta, s, copiedField, onCopy, onClose, onOpenNetworkSettings }) => {
  const { hasError, isCancelled, errorMessage, errorTone, errorSurface } = statusMeta;
  if (!hasError) return null;
  const sourceKey = log.error_source && ERROR_SOURCE_KEYS.get(log.error_source);
  const prompt = failurePrompt(log.id, s);
  const copied = copiedField === 'failure-prompt';

  return (
    <SectionCard
      title={
        <span className="flex items-center gap-1.5" style={{ color: errorTone }}>
          <AlertTriangle className="h-3.5 w-3.5" />
          {isCancelled
            ? s.activityRequestCancelled
            : s.activityDetailErrorSection}
        </span>
      }
      tone={errorTone}
    >
      <p className="select-text text-xs leading-relaxed text-[var(--studio-text-primary)]">
        {explainFailure(statusMeta.statusCode, log.error_source, s)}
      </p>
      <p className="text-xs leading-relaxed text-[var(--studio-text-secondary)]">{s.activityFailureVerify}</p>
      <div className="flex flex-wrap items-center gap-2">
        <StudioButton
          size="sm"
          variant="tonal"
          disabled={!prompt}
          icon={copied ? <Check size={14} /> : <Copy size={14} />}
          onClick={() => prompt && onCopy(prompt, 'failure-prompt')}
        >
          {copied ? s.commonCopied : s.activityFailureAsk}
        </StudioButton>
        <span className="text-xs text-[var(--studio-text-secondary)]">
          {prompt ? s.activityFailureCopyHint : s.activityFailureUnsafeID}
        </span>
      </div>
      {log.error_source && (
        <DetailRow
          name={s.activityDetailErrorSource}
          value={
            <span>
              {sourceKey ? s[sourceKey] : log.error_source}
              {sourceKey && (
                <span className="ml-1.5 font-mono text-[10px] text-[var(--studio-text-muted)]">{log.error_source}</span>
              )}
            </span>
          }
          tone={errorTone}
        />
      )}
      {log.error_source === 'UPSTREAM_TRANSPORT' && onOpenNetworkSettings && (
        <StudioButton
          size="xs"
          variant="outlined"
          icon={<Router size={12} />}
          onClick={() => {
            onClose();
            onOpenNetworkSettings();
          }}
        >
          {s.activityDetailOpenNetworkSettings}
        </StudioButton>
      )}
      {errorMessage && (
        <pre
          className="max-h-48 select-text overflow-y-auto whitespace-pre-wrap break-all rounded-lg border p-3 font-mono text-[11px]"
          style={{ backgroundColor: errorSurface, borderColor: `color-mix(in srgb, ${errorTone} 35%, transparent)`, color: errorTone }}
        >
          {tryPrettyJson(errorMessage)}
        </pre>
      )}
    </SectionCard>
  );
};

import { formatMessage } from '../../i18n/lookup.ts';
import React from 'react';
import { interpolateMessage, type I18nDictionary } from '../../i18n';
import { maskActivityTextEmails } from '../../domain/activity/displayPrivacy';
import { formatLocalizedNumber } from '../../utils/format.ts';
import { activityTokenLabel } from '../../domain/activity/activityRow';
import { SURFACE_SUNKEN, OUTLINE, TEXT_PRIMARY, TEXT_SECONDARY, TEXT_TERTIARY } from '../../domain/activity/activityDetailHelpers';
import { CopyableTarget, SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityPurposeMeta } from '../../domain/activity/activityDetailHelpers';

interface PurposeProps {
  purposeMeta: ReturnType<typeof resolveActivityPurposeMeta>;
  phaseLabel: string | null;
  isPrivacyMode: boolean;
  s: I18nDictionary;
  language: string;
  copiedField: string | null;
  onCopy: (text: string, field: string) => void;
}

function CompressionRows({ purposeMeta, s, language }: PurposeProps) {
  const { purpose, compressionMetrics } = purposeMeta;
  if (!compressionMetrics) return null;
  const tokens = (count: number) => interpolateMessage(s.modelsTokenCount, { tokens: formatLocalizedNumber(count, language) });
  const withShortCount = (count: number) => `${tokens(count)} (${activityTokenLabel(count)})`;
  return (
    <>
      {compressionMetrics.beforeTokens != null && (
        <DetailRow
          name={s.activityDetailCompressionBefore}
          value={
            <span>
              {withShortCount(compressionMetrics.beforeTokens)}
              {compressionMetrics.isEstimatedBefore && (
                <span className="ml-1.5 text-[10.5px] text-[var(--studio-text-muted)]">({s.activityCompressionEstimated})</span>
              )}
            </span>
          }
          mono
        />
      )}
      <DetailRow
        name={s.activityDetailCompressionAfter}
        value={
          compressionMetrics.afterTokens != null ? (
            withShortCount(compressionMetrics.afterTokens)
          ) : (
            <span className="text-[var(--studio-text-warning)]">
              {s.activityDetailCompressionAwaiting}
            </span>
          )
        }
        mono
      />
      {compressionMetrics.savedTokens != null && compressionMetrics.savedTokens > 0 && (
        <DetailRow
          name={s.activityDetailCompressionReleased}
          value={`${withShortCount(compressionMetrics.savedTokens)}${compressionMetrics.reductionPercent != null ? ` · -${compressionMetrics.reductionPercent}%` : ''}`}
          tone="var(--studio-text-success)"
          mono
        />
      )}
      {compressionMetrics.summaryTokens != null && compressionMetrics.summaryTokens > 0 && (
        <DetailRow
          name={s.activityDetailCompressionSummaryOut}
          value={tokens(compressionMetrics.summaryTokens)}
          mono
        />
      )}
      {purpose?.compressionTaskLogId && (
        <DetailRow
          name={s.activityDetailCompressionLinkedTask}
          value={purpose.compressionTaskLogId}
          mono
        />
      )}
    </>
  );
}

function InspectionResult({ purposeMeta, s, isPrivacyMode, copiedField, onCopy }: PurposeProps) {
  const { purpose, inspectTargetText, verdictText } = purposeMeta;
  return (
    <>
      {inspectTargetText && (
        <div className="space-y-1.5 pt-0.5">
          <div className="flex items-center justify-between text-xs">
            <span style={{ color: TEXT_TERTIARY }}>{s.activityDetailInspectTarget}</span>
            {purpose?.pendingTool && (
              <span
                className="rounded border px-1.5 py-0.5 font-mono text-[11px] font-semibold"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 60%, transparent)',
                  borderColor: OUTLINE,
                  color: TEXT_SECONDARY,
                }}
              >
                {purpose.pendingTool}
              </span>
            )}
          </div>
          {purpose?.pendingTarget ? (
            <CopyableTarget
              text={maskActivityTextEmails(purpose.pendingTarget, isPrivacyMode)}
              copyTitle={s.commonCopy}
              copied={copiedField === 'inspect-target'}
              buttonLabel={copiedField === 'inspect-target' ? s.commonCopied : s.commonCopy}
              onCopy={(text) => onCopy(text, 'inspect-target')}
            />
          ) : (
            <div
              className="rounded-md border p-2 font-mono text-xs select-text break-all font-semibold text-right"
              style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_PRIMARY }}
            >
              {maskActivityTextEmails(inspectTargetText, isPrivacyMode)}
            </div>
          )}
        </div>
      )}
      {verdictText && (
        <DetailRow
          name={s.activityDetailVerdict}
          value={verdictText}
        />
      )}
      {purpose?.reason && (
        <DetailRow
          name={s.activityDetailReasonDesc}
          value={maskActivityTextEmails(purpose.reason, isPrivacyMode)}
        />
      )}
      {purpose?.generatedTitle && (
        <DetailRow
          name={s.activityDetailGeneratedTitle}
          value={maskActivityTextEmails(purpose.generatedTitle, isPrivacyMode)}
        />
      )}
      {purpose?.searchQuery && (
        <DetailRow
          name={s.activityDetailSearchQuery}
          value={maskActivityTextEmails(purpose.searchQuery, isPrivacyMode)}
        />
      )}
      {(purpose?.imageMode || purpose?.imageAspectRatio || (purpose?.generatedImageCount != null && purpose.generatedImageCount > 0)) && (
        <DetailRow
          name={s.activityDetailImageSpec}
          value={[
            purpose.imageMode === 'img2img'
              ? s.activityImageModeImg2Img
              : purpose.imageMode === 'text2img'
                ? s.activityImageModeText2Img
                : '',
            purpose.imageAspectRatio || '',
            purpose.generatedImageCount != null && purpose.generatedImageCount > 0
              ? formatMessage(s, 'activityImageOutputCount', { count: purpose.generatedImageCount })
              : '',
            purpose.generatedImageMimeType ? purpose.generatedImageMimeType.replace(/^image\//i, '').toUpperCase() : '',
          ]
            .filter(Boolean)
            .join(' · ')}
        />
      )}
      {purpose?.subagentTask && (
        <DetailRow
          name={s.activityDetailSubagentTask}
          value={maskActivityTextEmails(purpose.subagentTask, isPrivacyMode)}
        />
      )}
      {purpose?.parentSessionId && (
        <DetailRow
          name={s.activityDetailParentSession}
          value={purpose.parentSessionId}
          mono
        />
      )}
    </>
  );
}

/** 0. 调用用途与结果板块 */
export const ActivityPurposeSection: React.FC<PurposeProps> = (props) => {
  const { purposeMeta, phaseLabel, isPrivacyMode, s } = props;
  const {
    purpose,
    compression,
    isStudioTitleGen,
    compressionText,
    purposeTriggerReason,
    showPurposeSection,
  } = purposeMeta;

  if (!showPurposeSection) return null;

  return (
    <SectionCard title={s.activityDetailPurposeSection}>
      <DetailRow
        name={s.activityDetailPurposeType}
        value={compression !== 'none' ? compressionText : phaseLabel}
      />
      {purposeTriggerReason && (
        <DetailRow
          name={s.activityDetailTriggerReason}
          value={maskActivityTextEmails(purposeTriggerReason, isPrivacyMode)}
        />
      )}
      {compression === 'prompt_optimize' && (
        <>
          <p className="text-xs leading-relaxed" style={{ color: TEXT_SECONDARY }}>
            {s.activityPromptOptimizeResultHint}
          </p>
          {purpose?.promptOptimizeOperationId && (
            <DetailRow
              name={s.activityPromptOptimizeOperationId}
              value={purpose.promptOptimizeOperationId}
              mono
            />
          )}
        </>
      )}
      {compression === 'prompt_prediction' && purpose?.promptPredictionOperationId && (
        <DetailRow name={s.activityPromptPredictionOperationId} value={purpose.promptPredictionOperationId} mono />
      )}
      {isStudioTitleGen && (
        <>
          <p className="text-xs leading-relaxed" style={{ color: TEXT_SECONDARY }}>
            {s.activitySessionTitleResultHint}
          </p>
          {purpose?.titleGenerationOperationId && (
            <DetailRow
              name={s.activitySessionTitleOperationId}
              value={purpose.titleGenerationOperationId}
              mono
            />
          )}
        </>
      )}
      <CompressionRows {...props} />
      <InspectionResult {...props} />
    </SectionCard>
  );
};

import React from 'react';
import { maskActivityTextEmails } from '../../domain/activity/displayPrivacy';
import { activityTokenLabel } from '../../domain/activity/activityRow';
import { SURFACE_SUNKEN, OUTLINE, TEXT_PRIMARY, TEXT_SECONDARY, TEXT_TERTIARY } from '../../domain/activity/activityDetailHelpers';
import { CopyableTarget, SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityPurposeMeta } from '../../domain/activity/activityDetailHelpers';

interface PurposeProps {
  purposeMeta: ReturnType<typeof resolveActivityPurposeMeta>;
  phaseLabel: string | null;
  isPrivacyMode: boolean;
  en: boolean;
  s: Record<string, string>;
  label: (key: string, fallback: string) => string;
  copiedField: string | null;
  onCopy: (text: string, field: string) => void;
}

function CompressionRows({ purposeMeta, en, label }: PurposeProps) {
  const { purpose, compressionMetrics } = purposeMeta;
  if (!compressionMetrics) return null;
  return (
    <>
      {compressionMetrics.beforeTokens != null && (
        <DetailRow
          name={label('activityDetailCompressionBefore', '压缩前上下文')}
          value={
            <span>
              {compressionMetrics.beforeTokens.toLocaleString()} tokens ({activityTokenLabel(compressionMetrics.beforeTokens)})
              {compressionMetrics.isEstimatedBefore && (
                <span className="ml-1.5 text-[10.5px] text-[var(--studio-text-muted)]">({en ? 'Estimated' : '参考上轮估算'})</span>
              )}
            </span>
          }
          mono
        />
      )}
      <DetailRow
        name={label('activityDetailCompressionAfter', '压缩后上下文')}
        value={
          compressionMetrics.afterTokens != null ? (
            `${compressionMetrics.afterTokens.toLocaleString()} tokens (${activityTokenLabel(compressionMetrics.afterTokens)})`
          ) : (
            <span className="text-[var(--studio-text-warning)]">
              {label('activityDetailCompressionAwaiting', '等待下轮续接请求确认...')}
            </span>
          )
        }
        mono
      />
      {compressionMetrics.savedTokens != null && compressionMetrics.savedTokens > 0 && (
        <DetailRow
          name={label('activityDetailCompressionReleased', '释放 / 压缩率')}
          value={`${compressionMetrics.savedTokens.toLocaleString()} tokens (${activityTokenLabel(compressionMetrics.savedTokens)})${compressionMetrics.reductionPercent != null ? ` · -${compressionMetrics.reductionPercent}%` : ''}`}
          tone="var(--studio-text-success, #064E3B)"
          mono
        />
      )}
      {compressionMetrics.summaryTokens != null && compressionMetrics.summaryTokens > 0 && (
        <DetailRow
          name={label('activityDetailCompressionSummaryOut', '生成摘要输出')}
          value={`${compressionMetrics.summaryTokens.toLocaleString()} tokens`}
          mono
        />
      )}
      {purpose?.compressionTaskLogId && (
        <DetailRow
          name={label('activityDetailCompressionLinkedTask', '关联压缩任务')}
          value={purpose.compressionTaskLogId}
          mono
        />
      )}
    </>
  );
}

function InspectionResult({ purposeMeta, en, label, isPrivacyMode, copiedField, onCopy }: PurposeProps) {
  const { purpose, inspectTargetText, verdictText } = purposeMeta;
  return (
    <>
      {inspectTargetText && (
        <div className="space-y-1.5 pt-0.5">
          <div className="flex items-center justify-between text-xs">
            <span style={{ color: TEXT_TERTIARY }}>{label('activityDetailInspectTarget', '处理对象')}</span>
            {purpose?.pendingTool && (
              <span
                className="rounded border px-1.5 py-0.5 font-mono text-[11px] font-semibold"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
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
              copyTitle={en ? 'Copy' : '复制'}
              copied={copiedField === 'inspect-target'}
              buttonLabel={copiedField === 'inspect-target' ? label('commonCopied', '已复制') : en ? 'Copy' : '复制'}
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
          name={label('activityDetailVerdict', '判定结果')}
          value={verdictText}
        />
      )}
      {purpose?.reason && (
        <DetailRow
          name={label('activityDetailReasonDesc', '判定说明')}
          value={maskActivityTextEmails(purpose.reason, isPrivacyMode)}
        />
      )}
      {purpose?.generatedTitle && (
        <DetailRow
          name={label('activityDetailGeneratedTitle', '生成结果')}
          value={maskActivityTextEmails(purpose.generatedTitle, isPrivacyMode)}
        />
      )}
      {purpose?.searchQuery && (
        <DetailRow
          name={label('activityDetailSearchQuery', '检索词')}
          value={maskActivityTextEmails(purpose.searchQuery, isPrivacyMode)}
        />
      )}
      {purpose?.subagentTask && (
        <DetailRow
          name={label('activityDetailSubagentTask', '子代理任务')}
          value={maskActivityTextEmails(purpose.subagentTask, isPrivacyMode)}
        />
      )}
      {purpose?.parentSessionId && (
        <DetailRow
          name={label('activityDetailParentSession', '关联父会话')}
          value={purpose.parentSessionId}
          mono
        />
      )}
    </>
  );
}

/** 0. 调用用途与结果板块 */
export const ActivityPurposeSection: React.FC<PurposeProps> = (props) => {
  const { purposeMeta, phaseLabel, isPrivacyMode, s, label } = props;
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
    <SectionCard title={label('activityDetailPurposeSection', '调用用途与结果')}>
      <DetailRow
        name={label('activityDetailPurposeType', '调用用途')}
        value={compression !== 'none' ? compressionText : phaseLabel}
      />
      {purposeTriggerReason && (
        <DetailRow
          name={label('activityDetailTriggerReason', '触发原因')}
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

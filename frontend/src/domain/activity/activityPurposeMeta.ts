import { interpolateMessage } from '../../i18n/lookup.ts';
import type { I18nDictionary, I18nKey } from '../../i18n/types.ts';
import type { ActivityLog } from '../../types';
import { resolveToolActionLabel } from '../../utils/actionLabels.ts';
import {
  activityCompressionMetrics,
  parseActivityPurposeDetail,
} from './activityRow.ts';
import { parseCompressionState } from './endpointClassifier.ts';

const COMPRESSION_KEYS: Partial<Record<string, I18nKey>> = {
  compression_task: 'activityContextCompressionTaskDesc',
  prompt_optimize: 'activityContextPromptOptimizeDesc',
  prompt_prediction: 'activityContextPromptPredictionDesc',
  compressed: 'activityContextCompressedDesc',
  title_generation: 'activityContextTitleGenDesc',
  chapter_title: 'activityContextChapterTitleDesc',
  terminal_classifier: 'activityContextTerminalClassifierDesc',
  web_search: 'activityContextWebSearchDesc',
  image_generation: 'activityContextImageGenDesc',
  none: 'activityContextNormal',
};

function resolveTriggerAndVerdict(
  compression: ReturnType<typeof parseCompressionState>,
  isStudioTitleGen: boolean,
  purpose: ReturnType<typeof parseActivityPurposeDetail>,
  s: I18nDictionary,
): { purposeTriggerReason: string; verdictText: string } {
  const triggerByCompression: Partial<Record<string, string>> = {
    prompt_prediction: s.activityPromptPredictionTrigger,
    title_generation: s.activityTriggerTitleGeneration,
    chapter_title: s.activityTriggerChapterTitle,
    compression_task: s.activityTriggerCompression,
    web_search: s.activityTriggerWebSearch,
    terminal_classifier: s.activityTriggerTerminal,
    image_generation: s.activityTriggerImageGeneration,
  };
  let purposeTriggerReason = '';
  if (compression === 'agent_monitoring') {
    const base = purpose?.pendingTool
      ? interpolateMessage(s.activityTriggerBeforeTool, { tool: purpose.pendingTool })
      : s.activityTriggerSafetyEvaluation;
    purposeTriggerReason = purpose?.stepNumber != null
      ? `${base} · ${interpolateMessage(s.activityTriggerStep, { step: purpose.stepNumber })}`
      : base;
  } else if (compression === 'prompt_optimize') {
    purposeTriggerReason = s.activityPromptOptimizeTrigger;
  } else if (isStudioTitleGen) {
    purposeTriggerReason = s.activitySessionTitleTrigger;
  } else {
    purposeTriggerReason = triggerByCompression[compression] ?? '';
  }

  let verdictText = '';
  if (compression === 'agent_monitoring' && purpose?.severity != null) {
    const outcome = purpose.severity <= 3 ? s.activityVerdictPassed : s.activityVerdictReview;
    verdictText = [
      outcome,
      `${s.activityVerdictRisk} ${purpose.severity}/10`,
      purpose.confidence != null ? `${s.activityVerdictConfidence} ${purpose.confidence}/10` : '',
    ]
      .filter(Boolean)
      .join(' · ');
  } else if (compression === 'terminal_classifier' && purpose?.verdict) {
    verdictText = purpose.verdict;
  }
  return { purposeTriggerReason, verdictText };
}

/** 解析调用用途、触发原因、处理对象、判定结论与上下文压缩展示数据。 */
export function resolveActivityPurposeMeta(
  log: ActivityLog,
  fallbackSessionTitle: string,
  language: string,
  s: I18nDictionary,
  purpose = parseActivityPurposeDetail(log),
) {
  const compressionMetrics = activityCompressionMetrics(log, language, purpose);
  const compression = parseCompressionState(log.compression_state);
  const sessionTitle = log.session_title?.trim() || fallbackSessionTitle.trim();

  const isStudioTitleGen =
    compression === 'title_generation' &&
    (purpose?.subtype === 'studio_session_title' ||
      Boolean(purpose?.titleGenerationOperationId) ||
      (log.path || '').trim().replace(/^\/+/, '').toLowerCase() === 'studio/session-title');

  const compressionKey =
    compression === 'agent_monitoring'
      ? purpose?.isSecondReview
        ? 'activityContextAgentReviewDesc'
        : 'activityContextAgentMonitoringDesc'
      : isStudioTitleGen
        ? 'activityContextStudioTitleGenDesc'
        : COMPRESSION_KEYS[compression] ?? 'activityContextNormal';
  const compressionText =
    s[compressionKey] +
    ((compression === 'compressed' || compression === 'compression_task') && log.checkpoint_index != null
      ? ` [#${log.checkpoint_index}]`
      : '');

  const { purposeTriggerReason, verdictText } = resolveTriggerAndVerdict(
    compression,
    isStudioTitleGen,
    purpose,
    s,
  );

  const inspectTargetText = purpose?.pendingTool
    ? purpose.pendingTarget
      ? `${purpose.pendingTool} (${purpose.pendingTarget})`
      : purpose.pendingTool
    : purpose?.pendingTarget || purpose?.stepTitle || '';

  const showPurposeSection =
    compression === 'agent_monitoring' ||
    compression === 'chapter_title' ||
    compression === 'title_generation' ||
    compression === 'web_search' ||
    compression === 'image_generation' ||
    compression === 'terminal_classifier' ||
    compression === 'compression_task' ||
    compression === 'prompt_optimize' ||
    compression === 'prompt_prediction' ||
    Boolean(compressionMetrics) ||
    Boolean(purpose?.subagentTask) ||
    Boolean(purpose?.pendingTarget);

  const toolName = (log.tool_call_name || '').trim();
  const actionText = toolName ? `${resolveToolActionLabel(toolName, language)} (${toolName})` : '';

  return {
    purpose,
    compressionMetrics,
    sessionTitle,
    compression,
    isStudioTitleGen,
    compressionText,
    purposeTriggerReason,
    inspectTargetText,
    verdictText,
    showPurposeSection,
    toolName,
    actionText,
  };
}

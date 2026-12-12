import type { ActivityLog, SessionItem } from '../../types';
import { resolveToolActionLabel } from '../../utils/actionLabels.ts';
import {
  activityCompressionMetrics,
  parseActivityPurposeDetail,
} from './activityRow.ts';
import type { ActivityMetadata } from './activityMetadata';
import { parseCompressionState } from './endpointClassifier.ts';

export type ActivityLabelLookup = (key: string, fallback: string) => string;

const COMPRESSION_KEYS: Record<string, string> = {
  compression_task: 'activityContextCompressionTaskDesc',
  prompt_optimize: 'activityContextPromptOptimizeDesc',
  compressed: 'activityContextCompressedDesc',
  title_generation: 'activityContextTitleGenDesc',
  chapter_title: 'activityContextChapterTitleDesc',
  terminal_classifier: 'activityContextTerminalClassifierDesc',
  web_search: 'activityContextWebSearchDesc',
  none: 'activityContextNormal',
};

function resolveTriggerAndVerdict(
  compression: ReturnType<typeof parseCompressionState>,
  isStudioTitleGen: boolean,
  purpose: ReturnType<typeof parseActivityPurposeDetail>,
  en: boolean,
  label: ActivityLabelLookup,
): { purposeTriggerReason: string; verdictText: string } {
  let purposeTriggerReason = '';
  if (compression === 'agent_monitoring') {
    const base = purpose?.pendingTool
      ? (en
          ? `Triggered before calling ${purpose.pendingTool}`
          : `主代理准备调用 ${purpose.pendingTool} 前自动触发护栏评估`)
      : (en ? 'Background tool safety evaluation' : '后台安全护栏自动触发');
    purposeTriggerReason =
      purpose?.stepNumber != null
        ? `${base} · ${en ? `Step #${purpose.stepNumber}` : `步 #${purpose.stepNumber}`}`
        : base;
  } else if (compression === 'prompt_optimize') {
    purposeTriggerReason = label('activityPromptOptimizeTrigger', en ? 'Prompt optimization initiated from this session' : '由当前会话发起的提示词优化');
  } else if (isStudioTitleGen) {
    purposeTriggerReason = label('activitySessionTitleTrigger', en ? 'Session title generation initiated from this session' : '由当前会话发起的会话标题生成');
  } else if (compression === 'title_generation') {
    purposeTriggerReason = en ? 'Automatic naming after first conversation turn' : '新会话首轮完成后自动生成标题';
  } else if (compression === 'chapter_title') {
    purposeTriggerReason = en ? 'Automatic chapter naming for trajectory segment' : '对话阶段片段自动提取章节标题';
  } else if (compression === 'compression_task') {
    purposeTriggerReason = en ? 'Checkpointer context summarization task' : '对话达到阈值时触发 Checkpointer 上下文压缩';
  } else if (compression === 'web_search') {
    purposeTriggerReason = en ? 'Background search engine query for assistant' : '辅助主代理执行的后台搜索引擎检索';
  } else if (compression === 'terminal_classifier') {
    purposeTriggerReason = en ? 'Detect whether terminal command awaits stdin' : '检测终端命令是否在等待交互输入';
  }

  let verdictText = '';
  if (compression === 'agent_monitoring' && purpose?.severity != null) {
    const outcome = purpose.severity <= 3 ? (en ? 'Passed' : '通过') : (en ? 'Needs review' : '需确认');
    verdictText = [
      outcome,
      `${en ? 'Risk' : '风险'} ${purpose.severity}/10`,
      purpose.confidence != null ? `${en ? 'Confidence' : '置信度'} ${purpose.confidence}/10` : '',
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
  storeSessions: SessionItem[],
  en: boolean,
  label: ActivityLabelLookup,
  extra?: ActivityMetadata,
) {
  const purpose = parseActivityPurposeDetail(log, extra);
  const compressionMetrics = activityCompressionMetrics(log, en, purpose);
  const compression = parseCompressionState(log.compression_state);
  const sessionLookupId = (log.session_id || purpose?.parentSessionId || '').trim();
  const sessionTitle =
    log.session_title?.trim() ||
    (sessionLookupId ? storeSessions.find((item) => item.id === sessionLookupId)?.title?.trim() : '') ||
    '';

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
  const fallbackCompressionText =
    compression === 'agent_monitoring'
      ? (purpose?.isSecondReview ? '工具安全复审 (二级校验)' : '工具安全审查 (后台护栏)')
      : isStudioTitleGen
        ? (en ? 'Auxiliary Model Call for Session Title Generation' : '会话标题生成辅助模型调用')
        : compression === 'chapter_title'
          ? '对话章节标题生成'
          : '完整上下文';
  const compressionText =
    label(compressionKey, fallbackCompressionText) +
    ((compression === 'compressed' || compression === 'compression_task') && log.checkpoint_index != null
      ? ` [#${log.checkpoint_index}]`
      : '');

  const { purposeTriggerReason, verdictText } = resolveTriggerAndVerdict(
    compression,
    isStudioTitleGen,
    purpose,
    en,
    label,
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
    compression === 'terminal_classifier' ||
    compression === 'compression_task' ||
    compression === 'prompt_optimize' ||
    Boolean(compressionMetrics) ||
    Boolean(purpose?.subagentTask) ||
    Boolean(purpose?.pendingTarget);

  const toolName = (log.tool_call_name || '').trim();
  const actionText = toolName ? `${resolveToolActionLabel(toolName, en)} (${toolName})` : '';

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

import labels from '../../../pkg/model/action_labels.json' with { type: 'json' };

/** 主窗口、托盘和 Go 侧 HUD 共享工具、辅助任务和阶段词表。 */
export type AgentActionType = keyof typeof labels.tools;

export type ContextCompressionState =
  | 'none'
  | 'compressed'
  | 'compression_task'
  | 'prompt_optimize'
  | 'title_generation'
  | 'chapter_title'
  | 'agent_monitoring'
  | 'terminal_classifier'
  | 'web_search'
  | 'image_generation';

interface ActionLabelSpec {
  category: AgentActionType;
  zh: string;
  en: string;
}

function indexToolActions(): ReadonlyMap<string, ActionLabelSpec> {
  const specs = new Map<string, ActionLabelSpec>();
  for (const category of Object.keys(labels.tools) as AgentActionType[]) {
    for (const { names, zh, en } of labels.tools[category]) {
      const spec = Object.freeze({ category, zh, en });
      for (const name of names) specs.set(name, spec);
    }
  }
  return specs;
}

const TOOL_ACTION_SPECS = indexToolActions();
const BROWSER_SPEC: ActionLabelSpec = { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' };
const UNKNOWN_TOOL_SPEC: ActionLabelSpec = { category: 'custom_tool', zh: '调用工具', en: 'Tool Call' };
const CHAT_RESPONSE_SPEC: ActionLabelSpec = { category: 'chat_response', zh: '会话回复', en: 'Chat Reply' };

export const AUXILIARY_ACTION_LABELS = labels.auxiliary;
export const FLOW_PHASE_LABELS: Readonly<Record<string, { zh: string; en: string }>> = labels.phases;

/** 按工具名解析规格（视觉分类 + 统一中英文标签）。 */
export function resolveToolActionSpec(toolCallName?: string | null): ActionLabelSpec {
  const clean = (toolCallName ?? '').trim().toLowerCase();
  if (!clean) return CHAT_RESPONSE_SPEC;
  const spec = TOOL_ACTION_SPECS.get(clean);
  if (spec) return spec;
  if (
    clean.startsWith('browser_') ||
    clean.includes('playwright') ||
    clean.includes('chrome-devtools') ||
    clean.includes('puppeteer')
  ) {
    return BROWSER_SPEC;
  }
  return UNKNOWN_TOOL_SPEC;
}

/** 按工具名解析统一中英文展示文案。 */
export function resolveToolActionLabel(toolCallName?: string | null, isEnglish = false): string {
  const spec = resolveToolActionSpec(toolCallName);
  return isEnglish ? spec.en : spec.zh;
}

/** 解析后台辅助任务（compression_state / action_kind）统一标签。 */
export function resolveAuxiliaryActionLabel(
  kind?: string | null,
  isEnglish = false,
  isSecondReview = false,
): string | null {
  const clean = (kind ?? '').trim().toLowerCase();
  if (!clean) return null;
  if (clean === 'agent_monitoring' && isSecondReview) {
    return isEnglish ? AUXILIARY_ACTION_LABELS.agent_review.en : AUXILIARY_ACTION_LABELS.agent_review.zh;
  }
  if (!Object.prototype.hasOwnProperty.call(AUXILIARY_ACTION_LABELS, clean)) return null;
  const hit = AUXILIARY_ACTION_LABELS[clean as keyof typeof AUXILIARY_ACTION_LABELS];
  return isEnglish ? hit.en : hit.zh;
}

/** 统一解析在途会话 / 卡片 / 播报 / 托盘的实时动作标签（1:1 对齐 pkg/model/action_label.go）。 */
export function resolveLiveSessionActionLabel(
  input: {
    phase?: string | null;
    actionKind?: string | null;
    toolCallName?: string | null;
    actionLabel?: string | null;
    backgroundTaskCount?: number | null;
    isSecondReview?: boolean;
  },
  isEnglish = false,
): string {
  const phase = (input.phase ?? '').trim().toUpperCase();
  if (phase === 'FAILED' || phase === 'CANCELLED' || phase === 'INTERRUPTED' || phase === 'UNKNOWN') {
    const label = FLOW_PHASE_LABELS[phase];
    return isEnglish ? label.en : label.zh;
  }

  const kind = (input.actionKind ?? '').trim().toLowerCase();
  const toolName = (input.toolCallName ?? '').trim();
  const rawLabel = (input.actionLabel ?? '').trim();

  if (kind === 'background_task') {
    let count =
      typeof input.backgroundTaskCount === 'number' && Number.isFinite(input.backgroundTaskCount)
        ? Math.floor(input.backgroundTaskCount)
        : 0;
    if (count <= 0 && rawLabel) {
      const m = rawLabel.match(/^(\d+)\s+/);
      if (m) count = Number.parseInt(m[1], 10) || 0;
    }
    if (count > 1) {
      return isEnglish ? `${count} Background Tasks` : `${count} 后台任务`;
    }
    return isEnglish ? 'Background Task' : '后台任务';
  }

  if (kind === 'local_tool' && (rawLabel === '等待确认' || rawLabel === 'Wait Confirm')) {
    return isEnglish ? 'Wait Confirm' : '等待确认';
  }

  const auxLabel = resolveAuxiliaryActionLabel(kind, isEnglish, Boolean(input.isSecondReview));
  if (auxLabel) return auxLabel;

  if (kind === 'tool_call' || kind === 'local_tool' || toolName !== '') {
    if (kind === 'local_tool' && toolName === '') {
      return resolveToolActionLabel('run_command', isEnglish);
    }
    return resolveToolActionLabel(toolName, isEnglish);
  }

  if (phase === 'COMPLETED' || phase === 'FINISHED') {
    return isEnglish ? FLOW_PHASE_LABELS.COMPLETED.en : FLOW_PHASE_LABELS.COMPLETED.zh;
  }

  if (kind === 'waiting') {
    return isEnglish ? FLOW_PHASE_LABELS.WAITING.en : FLOW_PHASE_LABELS.WAITING.zh;
  }
  if (kind === 'retrying') {
    return isEnglish ? FLOW_PHASE_LABELS.RETRYING.en : FLOW_PHASE_LABELS.RETRYING.zh;
  }
  if (kind === 'dispatching') {
    return isEnglish ? FLOW_PHASE_LABELS.DISPATCHING.en : FLOW_PHASE_LABELS.DISPATCHING.zh;
  }
  if (kind === 'responding') {
    return isEnglish ? FLOW_PHASE_LABELS.STREAMING_BACK.en : FLOW_PHASE_LABELS.STREAMING_BACK.zh;
  }
  if (kind === 'thinking') {
    return isEnglish ? FLOW_PHASE_LABELS.THINKING.en : FLOW_PHASE_LABELS.THINKING.zh;
  }

  const phaseLabel = FLOW_PHASE_LABELS[phase] ?? FLOW_PHASE_LABELS.THINKING;
  return isEnglish ? phaseLabel.en : phaseLabel.zh;
}

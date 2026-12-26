import { normalizeLanguage, type SupportedLanguage } from '../i18n/language.ts';
import { dictionaryFor, translateMessage } from '../i18n/lookup.ts';
import labels from '../../../pkg/model/action_labels.json' with { type: 'json' };

/** 主窗口、托盘和 Go 侧 HUD 共享工具、辅助任务和阶段词表。 */
export type AgentActionType = keyof typeof labels.tools;

export type ContextCompressionState =
  | 'none'
  | 'compressed'
  | 'compression_task'
  | 'prompt_optimize'
  | 'prompt_prediction'
  | 'title_generation'
  | 'chapter_title'
  | 'agent_monitoring'
  | 'terminal_classifier'
  | 'web_search'
  | 'image_generation';

interface ActionLabelSpec {
  category: AgentActionType;
  label: (language?: string) => string;
}

function indexToolActions(): ReadonlyMap<string, ActionLabelSpec> {
  const specs = new Map<string, ActionLabelSpec>();
  for (const category of Object.keys(labels.tools) as AgentActionType[]) {
    for (const record of labels.tools[category]) {
      const spec = Object.freeze({ category, label: (language?: string) => actionLabel(language, record.labels) });
      for (const name of record.names) specs.set(name, spec);
    }
  }
  return specs;
}

const TOOL_ACTION_SPECS = indexToolActions();
const BROWSER_SPEC = TOOL_ACTION_SPECS.get('open_browser_url')!;
const WAIT_CONFIRM = labels.tools.custom_tool.find(({ names }) => names.includes('ask_question'))!.labels;
const UNKNOWN_TOOL_SPEC: ActionLabelSpec = {
  category: 'custom_tool', label: (language) => dictionaryFor(language).activityToolCall,
};
const CHAT_RESPONSE_SPEC: ActionLabelSpec = {
  category: 'chat_response', label: (language) => actionLabel(language, labels.phases.COMPLETED),
};

type ActionLabels = Readonly<Record<SupportedLanguage, string>>;

export function actionLabel(language: string | undefined, labels: ActionLabels): string {
  return labels[normalizeLanguage(language)];
}

export const AUXILIARY_ACTION_LABELS = labels.auxiliary;
export const FLOW_PHASE_LABELS: Readonly<Record<string, ActionLabels>> = labels.phases;

/** 按工具名解析规格（视觉分类 + 统一多语言标签）。 */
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

/** 按工具名解析统一多语言展示文案。 */
export function resolveToolActionLabel(toolCallName?: string | null, language?: string): string {
  return resolveToolActionSpec(toolCallName).label(language);
}

/** 解析后台辅助任务（compression_state / action_kind）统一标签。 */
export function resolveAuxiliaryActionLabel(
  kind?: string | null,
  language?: string,
  isSecondReview = false,
): string | null {
  const clean = (kind ?? '').trim().toLowerCase();
  if (!clean) return null;
  if (clean === 'agent_monitoring' && isSecondReview) {
    return actionLabel(language, AUXILIARY_ACTION_LABELS.agent_review);
  }
  if (!Object.prototype.hasOwnProperty.call(AUXILIARY_ACTION_LABELS, clean)) return null;
  const hit = AUXILIARY_ACTION_LABELS[clean as keyof typeof AUXILIARY_ACTION_LABELS];
  return actionLabel(language, hit);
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
  language?: string,
): string {
  const phase = (input.phase ?? '').trim().toUpperCase();
  if (phase === 'FAILED' || phase === 'CANCELLED' || phase === 'INTERRUPTED' || phase === 'UNKNOWN') {
    return actionLabel(language, FLOW_PHASE_LABELS[phase]);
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
    return count > 1
      ? translateMessage(language, 'activityBackgroundTaskCount', { count })
      : dictionaryFor(language).activityBackgroundTask;
  }

  if (kind === 'local_tool' && Object.values(WAIT_CONFIRM).includes(rawLabel)) {
    return actionLabel(language, WAIT_CONFIRM);
  }

  const auxLabel = resolveAuxiliaryActionLabel(kind, language, Boolean(input.isSecondReview));
  if (auxLabel) return auxLabel;

  if (kind === 'tool_call' || kind === 'local_tool' || toolName !== '') {
    if (kind === 'local_tool' && toolName === '') {
      return resolveToolActionLabel('run_command', language);
    }
    return resolveToolActionLabel(toolName, language);
  }

  if (phase === 'COMPLETED' || phase === 'FINISHED') {
    return actionLabel(language, FLOW_PHASE_LABELS.COMPLETED);
  }

  if (kind === 'waiting') {
    return actionLabel(language, FLOW_PHASE_LABELS.WAITING);
  }
  if (kind === 'retrying') {
    return actionLabel(language, FLOW_PHASE_LABELS.RETRYING);
  }
  if (kind === 'dispatching') {
    return actionLabel(language, FLOW_PHASE_LABELS.DISPATCHING);
  }
  if (kind === 'responding') {
    return actionLabel(language, FLOW_PHASE_LABELS.STREAMING_BACK);
  }
  if (kind === 'thinking') {
    return actionLabel(language, FLOW_PHASE_LABELS.THINKING);
  }

  const phaseLabel = FLOW_PHASE_LABELS[phase] ?? FLOW_PHASE_LABELS.THINKING;
  return actionLabel(language, phaseLabel);
}

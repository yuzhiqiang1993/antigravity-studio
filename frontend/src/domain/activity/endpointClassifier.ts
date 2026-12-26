/**
 * 活动日志端点分类与展示名解析（工具与辅助任务动作文案与后端/HUD 保持 1:1 一致）。
 */

import { dictionaryFor } from '../../i18n/lookup.ts';
import type { I18nKey } from '../../i18n/types.ts';
import {
  actionLabel,
  AUXILIARY_ACTION_LABELS,
  FLOW_PHASE_LABELS,
  resolveAuxiliaryActionLabel,
  resolveToolActionSpec,
  type AgentActionType,
  type ContextCompressionState,
} from '../../utils/actionLabels.ts';
import { parseActivityExtraMetadata, type ActivityMetadata } from './activityMetadata.ts';

export type { AgentActionType, ContextCompressionState };

/** 端点业务分类（1:1 对齐 ActivityEndpointCategory）。 */
type ActivityEndpointCategory = 'ai_chat' | 'code_assist' | 'system';

interface ActivityEndpointInfo {
  rawPath: string;
  displayName: string;
  category: ActivityEndpointCategory;
  description: string;
}

/**
 * 清理端点展示路径（1:1 对齐 `cleanEndpointDisplayPath`）：
 * 优先取最后一个冒号后的片段，否则剥离版本前缀。
 */
export function cleanEndpointDisplayPath(path: string): string {
  const trimmed = (path ?? '').trim();
  const colonIdx = trimmed.lastIndexOf(':');
  if (colonIdx >= 0 && colonIdx < trimmed.length - 1) {
    return trimmed.substring(colonIdx + 1);
  }
  const cleaned = trimmed
    .replace(/^\/v1internal\//, '')
    .replace(/^\/v1\//, '')
    .replace(/^\//, '');
  if (cleaned !== '') return cleaned;
  return trimmed !== '' ? trimmed : '/';
}

/**
 * 按工具名分类代理动作（1:1 对齐全端工具动作字典）。
 * 空工具名一律归类为 chat_response。
 */
export function classifyAgentAction(toolCallName?: string | null): AgentActionType {
  return resolveToolActionSpec(toolCallName).category;
}

/** 解析压缩状态字符串（1:1 对齐 ContextCompressionState.fromString）。 */
export function parseCompressionState(value?: string | null): ContextCompressionState {
  const state = value?.trim().toLowerCase();
  switch (state) {
    case 'compressed':
    case 'compression_task':
    case 'prompt_optimize':
    case 'prompt_prediction':
    case 'title_generation':
    case 'chapter_title':
    case 'agent_monitoring':
    case 'terminal_classifier':
    case 'web_search':
    case 'image_generation':
      return state;
    default:
      return 'none';
  }
}

/** 获取筛选器与活跃筛选条共用的任务/上下文状态展示名。 */
export function buildCompressionFilterLabels(language?: string): Record<string, string> {
  const s = dictionaryFor(language);
  const pick = (key: keyof typeof AUXILIARY_ACTION_LABELS) => actionLabel(language, AUXILIARY_ACTION_LABELS[key]);
  return {
    agent_monitoring: pick('agent_monitoring'),
    compression_task: pick('compression_task'),
    prompt_optimize: pick('prompt_optimize'),
    prompt_prediction: pick('prompt_prediction'),
    title_generation: pick('title_generation'),
    chapter_title: pick('chapter_title'),
    terminal_classifier: pick('terminal_classifier'),
    web_search: pick('web_search'),
    image_generation: pick('image_generation'),
    compressed: s.activityFilterCompressed,
    none: s.activityFilterNormalContext,
  };
}

// 规则按匹配优先级排列。生成请求先于通用模型目录路径，专有协议先于宽泛的聊天回退。
const ENDPOINTS: readonly {
  matches: (path: string) => boolean;
  category: ActivityEndpointCategory;
  name: I18nKey;
  description: I18nKey;
}[] = [
  {
    matches: (path) => path === '/' || path === '',
    category: 'system',
    name: 'activityEndpointPing', description: 'activityEndpointPingDesc',
  },
  {
    matches: (path) => path === 'health' || path === 'healthz',
    category: 'system',
    name: 'activityEndpointHealth', description: 'activityEndpointHealthDesc',
  },
  {
    matches: (path) => path === 'studio/prompt-optimize',
    category: 'ai_chat',
    name: 'activityEndpointPromptOptimize', description: 'activityContextPromptOptimizeDesc',
  },
  {
    matches: (path) => path === 'studio/prompt-prediction',
    category: 'ai_chat',
    name: 'composerHudPredictionLabel', description: 'activityContextPromptPredictionDesc',
  },
  {
    matches: (path) => path === 'studio/session-title',
    category: 'ai_chat',
    name: 'settingsAiTitleModel', description: 'activityContextStudioTitleGenDesc',
  },
  {
    matches: (path) => path.includes('streamgeneratecontent'),
    category: 'ai_chat',
    name: 'activityEndpointStreamGenerate', description: 'activityEndpointStreamGenerateDesc',
  },
  {
    matches: (path) => path.includes('generatecontent'),
    category: 'ai_chat',
    name: 'activityEndpointGenerate', description: 'activityEndpointGenerateDesc',
  },
  {
    matches: (path) => path.includes('completecode') || path.includes('inlinecompletion') || path.includes('getcompletions'),
    category: 'code_assist',
    name: 'activityEndpointCodeCompletion', description: 'activityEndpointCodeCompletionDesc',
  },
  {
    matches: (path) => path.includes('recordcodeassistmetrics') || path.includes('recordmetrics'),
    category: 'system',
    name: 'activityEndpointTelemetry', description: 'activityEndpointTelemetryDesc',
  },
  {
    matches: (path) => path.includes('models'),
    category: 'system',
    name: 'activityEndpointModels', description: 'activityEndpointModelsDesc',
  },
  {
    matches: (path) => path.includes('quotas'),
    category: 'system',
    name: 'activityEndpointQuotas', description: 'activityEndpointQuotasDesc',
  },
  {
    matches: (path) => path.includes('userinfo') || path.includes('getuserstatus'),
    category: 'system',
    name: 'activityEndpointUserProfile', description: 'activityEndpointUserProfileDesc',
  },
  {
    matches: (path) => path.includes('experiments'),
    category: 'system',
    name: 'activityEndpointExperiments', description: 'activityEndpointExperimentsDesc',
  },
  {
    matches: (path) => path.includes('nuxes'),
    category: 'system',
    name: 'activityEndpointOnboarding', description: 'activityEndpointOnboardingDesc',
  },
  {
    matches: (path) => path.includes('loadcodeassist'),
    category: 'system',
    name: 'activityEndpointAssistConfig', description: 'activityEndpointAssistConfigDesc',
  },
  {
    matches: (path) => path.includes('fetchadmincontrols'),
    category: 'system',
    name: 'activityEndpointAdminControls', description: 'activityEndpointAdminControlsDesc',
  },
  {
    matches: (path) => path.includes('messages'),
    category: 'ai_chat',
    name: 'activityEndpointMessages', description: 'activityEndpointMessagesDesc',
  },
  {
    matches: (path) => path.includes('responses'),
    category: 'ai_chat',
    name: 'activityEndpointResponses', description: 'activityEndpointResponsesDesc',
  },
];

export function resolveActivityEndpoint(path: string, language?: string): ActivityEndpointInfo {
  const displayPath = cleanEndpointDisplayPath(path);
  const clean = displayPath.toLowerCase();
  const s = dictionaryFor(language);
  for (const entry of ENDPOINTS) {
    if (entry.matches(clean)) {
      return { rawPath: path, displayName: s[entry.name], category: entry.category, description: s[entry.description] };
    }
  }

  const isAi = clean.includes('chat') || clean.includes('generate') || clean.includes('complet');
  return {
    rawPath: path,
    displayName: displayPath,
    category: isAi ? 'ai_chat' : 'system',
    description: isAi ? s.activityEndpointGenerationDesc : s.activityEndpointSystemDesc,
  };
}

/** 端点视觉分类。 */
export type ActivityEndpointVisualCategory =
  | 'agent_monitoring'
  | 'compression_task'
  | 'prompt_optimize'
  | 'prompt_prediction'
  | 'title_generation'
  | 'chapter_title'
  | 'terminal_classifier'
  | 'web_search'
  | 'image_generation'
  | 'command_exec'
  | 'code_edit'
  | 'code_search'
  | 'file_read'
  | 'subagent'
  | 'custom_tool'
  | 'ai_chat'
  | 'default';

/** 识别编辑器 Tab 自动补全模型（如 tab_flash_lite_preview）。 */
export function isTabAutocompleteModel(
  modelId?: string | null,
  metadata?: string | ActivityMetadata,
): boolean {
  const normalize = (value: unknown) =>
    typeof value === 'string' ? value.trim().replace(/^models\//i, '') : '';
  if (/^tab_/i.test(normalize(modelId))) return true;
  const extra = typeof metadata === 'string' ? parseActivityExtraMetadata(metadata) : metadata;
  return /^tab_/i.test(normalize(extra?.requested_model_id));
}

interface EndpointLog {
  path?: string;
  model_id?: string | null;
  status_code?: number;
  error_source?: string | null;
  error_message?: string | null;
  compression_state?: string | null;
  tool_call_name?: string | null;
  extra_metadata_json?: string | null;
}

/** 标签和视觉分类共用一次端点匹配。实时工具仅补充缺失的视觉分类，实时文案由会话状态提供。 */
export function resolveEndpointPresentation(
  log: EndpointLog,
  language?: string,
  extra = parseActivityExtraMetadata(log.extra_metadata_json),
  liveTool?: string | null,
): { phaseLabel: string; visualCategory: ActivityEndpointVisualCategory } {
  const state = parseCompressionState(log.compression_state);
  if (state !== 'none' && state !== 'compressed') {
    const review = state === 'agent_monitoring' && extra?.is_second_review === true;
    const phaseLabel = resolveAuxiliaryActionLabel(state, language, review)!;
    return { phaseLabel, visualCategory: state };
  }

  const tool = log.tool_call_name?.trim() ? resolveToolActionSpec(log.tool_call_name) : null;
  if (tool && tool.category !== 'chat_response') {
    return { phaseLabel: tool.label(language), visualCategory: tool.category };
  }
  const toolLabel = tool?.label(language);
  const liveCategory = !log.tool_call_name && liveTool ? classifyAgentAction(liveTool) : 'chat_response';
  if (isTabAutocompleteModel(log.model_id, extra)) {
    return {
      phaseLabel: toolLabel ?? dictionaryFor(language).activityTabAutocomplete,
      visualCategory: liveCategory === 'chat_response' ? 'code_edit' : liveCategory,
    };
  }

  const rawPath = (log.path ?? '').trim();
  const endpoint = resolveActivityEndpoint(rawPath || '/', language);
  const visualCategory = liveCategory !== 'chat_response' ? liveCategory
    : endpoint.category === 'system' ? 'default' : 'ai_chat';
  if (toolLabel || endpoint.category !== 'ai_chat') {
    return { phaseLabel: toolLabel ?? endpoint.displayName, visualCategory };
  }
  const isPending = log.status_code === 0 && !log.error_source && !log.error_message;
  const phase = isPending
    ? (rawPath ? FLOW_PHASE_LABELS.WAITING : FLOW_PHASE_LABELS.DISPATCHING)
    : FLOW_PHASE_LABELS.COMPLETED;
  return { phaseLabel: actionLabel(language, phase), visualCategory };
}

export function resolveEndpointVisualCategory(
  log: EndpointLog, extra = parseActivityExtraMetadata(log.extra_metadata_json),
) {
  return resolveEndpointPresentation(log, undefined, extra).visualCategory;
}

export function resolveEndpointPhaseLabel(
  log: EndpointLog, language?: string, extra = parseActivityExtraMetadata(log.extra_metadata_json),
) {
  return resolveEndpointPresentation(log, language, extra).phaseLabel;
}

export interface ActivityToolCall {
  id?: string;
  name: string;
  target?: string;
  summary?: string;
}

/** 从 extra_metadata_json 解析出完整的 tool_calls 列表。 */
export function extractToolCalls(metadata?: string | ActivityMetadata): ActivityToolCall[] {
  const extra = typeof metadata === 'string' ? parseActivityExtraMetadata(metadata) : metadata;
  return Array.isArray(extra?.tool_calls) ? extra.tool_calls : [];
}

/**
 * 活动日志端点分类与展示名解析（工具与辅助任务动作文案与后端/HUD 保持 1:1 一致）。
 */

import {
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
export function buildCompressionFilterLabels(isEnglish = false): Record<string, string> {
  const pick = (key: keyof typeof AUXILIARY_ACTION_LABELS) =>
    isEnglish ? AUXILIARY_ACTION_LABELS[key].en : AUXILIARY_ACTION_LABELS[key].zh;
  return {
    agent_monitoring: pick('agent_monitoring'),
    compression_task: pick('compression_task'),
    prompt_optimize: pick('prompt_optimize'),
    title_generation: pick('title_generation'),
    chapter_title: pick('chapter_title'),
    terminal_classifier: pick('terminal_classifier'),
    web_search: pick('web_search'),
    image_generation: pick('image_generation'),
    compressed: isEnglish ? 'Compressed' : '已压缩',
    none: isEnglish ? 'Normal Context' : '无压缩',
  };
}

interface EndpointText {
  zh: string;
  en: string;
  zhDesc: string;
  enDesc: string;
}

function endpointInfo(rawPath: string, text: EndpointText, category: ActivityEndpointCategory, isEnglish: boolean): ActivityEndpointInfo {
  return {
    rawPath,
    displayName: isEnglish ? text.en : text.zh,
    category,
    description: isEnglish ? text.enDesc : text.zhDesc,
  };
}

// 规则按匹配优先级排列。生成请求先于通用模型目录路径，专有协议先于宽泛的聊天回退。
const ENDPOINTS: readonly (EndpointText & {
  matches: (path: string) => boolean;
  category: ActivityEndpointCategory;
})[] = [
  {
    matches: (path) => path === '/' || path === '',
    category: 'system',
    zh: '服务连通性探测', en: 'Connectivity Ping',
    zhDesc: '客户端网络连通与存活探测', enDesc: 'Client connectivity and liveness check',
  },
  {
    matches: (path) => path === 'health' || path === 'healthz',
    category: 'system',
    zh: '服务健康检查', en: 'Health Check',
    zhDesc: '代理服务运行状态健康检查', enDesc: 'Proxy service health status check',
  },
  {
    matches: (path) => path === 'studio/prompt-optimize',
    category: 'ai_chat',
    zh: '提示词优化', en: 'Prompt Optimization',
    zhDesc: '提示词优化辅助模型调用', enDesc: 'Auxiliary model call for prompt optimization',
  },
  {
    matches: (path) => path === 'studio/session-title',
    category: 'ai_chat',
    zh: '会话标题生成', en: 'Session Title Generation',
    zhDesc: '会话标题生成辅助模型调用', enDesc: 'Auxiliary model call for session title generation',
  },
  {
    matches: (path) => path.includes('streamgeneratecontent'),
    category: 'ai_chat',
    zh: '流式内容生成', en: 'Stream Generation',
    zhDesc: '模型对话与流式文本生成', enDesc: 'Model chat and streaming text generation',
  },
  {
    matches: (path) => path.includes('generatecontent'),
    category: 'ai_chat',
    zh: '内容生成 (非流式)', en: 'Content Generation',
    zhDesc: '模型单次文本生成', enDesc: 'Single-turn text generation',
  },
  {
    matches: (path) => path.includes('completecode') || path.includes('inlinecompletion') || path.includes('getcompletions'),
    category: 'code_assist',
    zh: '代码补全', en: 'Code Completion',
    zhDesc: '编辑器代码补全与续写', enDesc: 'Editor code completion and generation',
  },
  {
    matches: (path) => path.includes('recordcodeassistmetrics') || path.includes('recordmetrics'),
    category: 'system',
    zh: '指标数据上报', en: 'Telemetry Report',
    zhDesc: '客户端性能监控与埋点', enDesc: 'Client metrics and performance telemetry',
  },
  {
    matches: (path) => path.includes('models'),
    category: 'system',
    zh: '可用模型拉取', en: 'Available Models',
    zhDesc: '获取支持的模型目录', enDesc: 'Fetch supported model catalog',
  },
  {
    matches: (path) => path.includes('quotas'),
    category: 'system',
    zh: '账号配额同步', en: 'Quota Sync',
    zhDesc: '查询当前生效账号配额', enDesc: 'Query active account quotas',
  },
  {
    matches: (path) => path.includes('userinfo') || path.includes('getuserstatus'),
    category: 'system',
    zh: '用户资料同步', en: 'User Profile',
    zhDesc: '用户账号信息获取', enDesc: 'Fetch user account profile',
  },
  {
    matches: (path) => path.includes('experiments'),
    category: 'system',
    zh: '实验特性检测', en: 'Experiment Flags',
    zhDesc: '灰度特性开关同步', enDesc: 'Sync rollout experiment flags',
  },
  {
    matches: (path) => path.includes('nuxes'),
    category: 'system',
    zh: '新手指引状态', en: 'Onboarding Guide',
    zhDesc: '新功能引导与打点', enDesc: 'Onboarding guide and status',
  },
  {
    matches: (path) => path.includes('loadcodeassist'),
    category: 'system',
    zh: '辅助模块配置', en: 'Assist Config',
    zhDesc: 'IDE 辅助配置加载', enDesc: 'Load IDE assist configuration',
  },
  {
    matches: (path) => path.includes('fetchadmincontrols'),
    category: 'system',
    zh: '企业策略拉取', en: 'Admin Controls',
    zhDesc: '管理员控制策略', enDesc: 'Admin control policies',
  },
  {
    matches: (path) => path.includes('messages'),
    category: 'ai_chat',
    zh: '消息接口', en: 'Messages API',
    zhDesc: 'Anthropic Messages 协议会话生成', enDesc: 'Anthropic Messages protocol chat generation',
  },
  {
    matches: (path) => path.includes('responses'),
    category: 'ai_chat',
    zh: '响应接口', en: 'Responses API',
    zhDesc: 'OpenAI Responses 协议会话生成', enDesc: 'OpenAI Responses protocol chat generation',
  },
];

export function resolveActivityEndpoint(path: string, isEnglish = false): ActivityEndpointInfo {
  const displayPath = cleanEndpointDisplayPath(path);
  const clean = displayPath.toLowerCase();
  for (const entry of ENDPOINTS) {
    if (entry.matches(clean)) return endpointInfo(path, entry, entry.category, isEnglish);
  }

  const isAi = clean.includes('chat') || clean.includes('generate') || clean.includes('complet');
  return endpointInfo(path, {
    zh: displayPath,
    en: displayPath,
    zhDesc: isAi ? '模型生成请求' : '通用系统请求',
    enDesc: isAi ? 'AI generation request' : 'General system request',
  }, isAi ? 'ai_chat' : 'system', isEnglish);
}

/** 端点视觉分类。 */
export type ActivityEndpointVisualCategory =
  | 'agent_monitoring'
  | 'compression_task'
  | 'prompt_optimize'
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
  isEnglish = false,
  extra = parseActivityExtraMetadata(log.extra_metadata_json),
  liveTool?: string | null,
): { phaseLabel: string; visualCategory: ActivityEndpointVisualCategory } {
  const state = parseCompressionState(log.compression_state);
  if (state !== 'none' && state !== 'compressed') {
    const review = state === 'agent_monitoring' && extra?.is_second_review === true;
    const phaseLabel = resolveAuxiliaryActionLabel(state, isEnglish, review)!;
    return { phaseLabel, visualCategory: state };
  }

  const tool = log.tool_call_name?.trim() ? resolveToolActionSpec(log.tool_call_name) : null;
  const toolLabel = tool && (isEnglish ? tool.en : tool.zh);
  if (tool && tool.category !== 'chat_response') {
    return { phaseLabel: isEnglish ? tool.en : tool.zh, visualCategory: tool.category };
  }
  const liveCategory = !log.tool_call_name && liveTool ? classifyAgentAction(liveTool) : 'chat_response';
  if (isTabAutocompleteModel(log.model_id, extra)) {
    return {
      phaseLabel: toolLabel ?? (isEnglish ? 'Tab Autocomplete' : 'Tab 补全'),
      visualCategory: liveCategory === 'chat_response' ? 'code_edit' : liveCategory,
    };
  }

  const rawPath = (log.path ?? '').trim();
  const endpoint = resolveActivityEndpoint(rawPath || '/', isEnglish);
  const visualCategory = liveCategory !== 'chat_response' ? liveCategory
    : endpoint.category === 'system' ? 'default' : 'ai_chat';
  if (toolLabel || endpoint.category !== 'ai_chat') {
    return { phaseLabel: toolLabel ?? endpoint.displayName, visualCategory };
  }
  const isPending = log.status_code === 0 && !log.error_source && !log.error_message;
  const phase = isPending
    ? (rawPath ? FLOW_PHASE_LABELS.THINKING : FLOW_PHASE_LABELS.DISPATCHING)
    : FLOW_PHASE_LABELS.COMPLETED;
  return { phaseLabel: isEnglish ? phase.en : phase.zh, visualCategory };
}

export function resolveEndpointVisualCategory(
  log: EndpointLog, extra = parseActivityExtraMetadata(log.extra_metadata_json),
) {
  return resolveEndpointPresentation(log, false, extra).visualCategory;
}

export function resolveEndpointPhaseLabel(
  log: EndpointLog, isEnglish = false, extra = parseActivityExtraMetadata(log.extra_metadata_json),
) {
  return resolveEndpointPresentation(log, isEnglish, extra).phaseLabel;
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

/**
 * 活动日志端点分类与展示名解析（工具与辅助任务动作文案与后端/HUD 保持 1:1 一致）。
 */

import {
  AUXILIARY_ACTION_LABELS,
  FLOW_PHASE_LABELS,
  resolveAuxiliaryActionLabel,
  resolveToolActionLabel,
  resolveToolActionSpec,
  type AgentActionType,
  type ContextCompressionState,
} from '../../utils/actionLabels.ts';

export type { AgentActionType, ContextCompressionState };

/** 端点业务分类（1:1 对齐 ActivityEndpointCategory）。 */
export type ActivityEndpointCategory = 'ai_chat' | 'code_assist' | 'system';

export interface ActivityEndpointInfo {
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
  if (!value || value.trim() === '') return 'none';
  const lookup: Record<string, ContextCompressionState> = {
    none: 'none',
    compressed: 'compressed',
    compression_task: 'compression_task',
    prompt_optimize: 'prompt_optimize',
    title_generation: 'title_generation',
    chapter_title: 'chapter_title',
    agent_monitoring: 'agent_monitoring',
    terminal_classifier: 'terminal_classifier',
    web_search: 'web_search',
  };
  return lookup[value.trim().toLowerCase()] ?? 'none';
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

/**
 * 按路径解析端点语义（1:1 对齐 `ActivityEndpointRegistry.resolve`）。
 * 匹配顺序固定：越具体的规则越靠前。
 */
export function resolveActivityEndpoint(path: string, isEnglish = false): ActivityEndpointInfo {
  const clean = cleanEndpointDisplayPath(path).toLowerCase();

  if (clean === '/' || clean === '') {
    return endpointInfo(path, {
      zh: '服务连通性探测', en: 'Connectivity Ping',
      zhDesc: '客户端网络连通与存活探测', enDesc: 'Client connectivity and liveness check',
    }, 'system', isEnglish);
  }
  if (clean === 'health' || clean === 'healthz') {
    return endpointInfo(path, {
      zh: '服务健康检查', en: 'Health Check',
      zhDesc: '代理服务运行状态健康检查', enDesc: 'Proxy service health status check',
    }, 'system', isEnglish);
  }
  if (clean === 'studio/prompt-optimize') {
    return endpointInfo(path, {
      zh: '提示词优化', en: 'Prompt Optimization',
      zhDesc: '提示词优化辅助模型调用', enDesc: 'Auxiliary model call for prompt optimization',
    }, 'ai_chat', isEnglish);
  }
  if (clean === 'studio/session-title') {
    return endpointInfo(path, {
      zh: '会话标题生成', en: 'Session Title Generation',
      zhDesc: '会话标题生成辅助模型调用', enDesc: 'Auxiliary model call for session title generation',
    }, 'ai_chat', isEnglish);
  }
  if (clean.includes('streamgeneratecontent')) {
    return endpointInfo(path, {
      zh: '流式内容生成', en: 'Stream Generation',
      zhDesc: '模型对话与流式文本生成', enDesc: 'Model chat and streaming text generation',
    }, 'ai_chat', isEnglish);
  }
  if (clean.includes('generatecontent')) {
    return endpointInfo(path, {
      zh: '内容生成 (非流式)', en: 'Content Generation',
      zhDesc: '模型单次文本生成', enDesc: 'Single-turn text generation',
    }, 'ai_chat', isEnglish);
  }
  if (clean.includes('completecode') || clean.includes('inlinecompletion') || clean.includes('getcompletions')) {
    return endpointInfo(path, {
      zh: '代码补全', en: 'Code Completion',
      zhDesc: '编辑器代码补全与续写', enDesc: 'Editor code completion and generation',
    }, 'code_assist', isEnglish);
  }
  if (clean.includes('recordcodeassistmetrics') || clean.includes('recordmetrics')) {
    return endpointInfo(path, {
      zh: '指标数据上报', en: 'Telemetry Report',
      zhDesc: '客户端性能监控与埋点', enDesc: 'Client metrics and performance telemetry',
    }, 'system', isEnglish);
  }
  if (clean.includes('fetchavailablemodels') || clean.includes('models')) {
    return endpointInfo(path, {
      zh: '可用模型拉取', en: 'Available Models',
      zhDesc: '获取支持的模型目录', enDesc: 'Fetch supported model catalog',
    }, 'system', isEnglish);
  }
  if (clean.includes('retrieveuserquotassummary') || clean.includes('quotas')) {
    return endpointInfo(path, {
      zh: '账号配额同步', en: 'Quota Sync',
      zhDesc: '查询当前生效账号配额', enDesc: 'Query active account quotas',
    }, 'system', isEnglish);
  }
  if (clean.includes('fetchuserinfo') || clean.includes('userinfo') || clean.includes('getuserstatus')) {
    return endpointInfo(path, {
      zh: '用户资料同步', en: 'User Profile',
      zhDesc: '用户账号信息获取', enDesc: 'Fetch user account profile',
    }, 'system', isEnglish);
  }
  if (clean.includes('listexperiments') || clean.includes('experiments')) {
    return endpointInfo(path, {
      zh: '实验特性检测', en: 'Experiment Flags',
      zhDesc: '灰度特性开关同步', enDesc: 'Sync rollout experiment flags',
    }, 'system', isEnglish);
  }
  if (clean.includes('cascadenuxes') || clean.includes('nuxes')) {
    return endpointInfo(path, {
      zh: '新手指引状态', en: 'Onboarding Guide',
      zhDesc: '新功能引导与打点', enDesc: 'Onboarding guide and status',
    }, 'system', isEnglish);
  }
  if (clean.includes('loadcodeassist')) {
    return endpointInfo(path, {
      zh: '辅助模块配置', en: 'Assist Config',
      zhDesc: 'IDE 辅助配置加载', enDesc: 'Load IDE assist configuration',
    }, 'system', isEnglish);
  }
  if (clean.includes('fetchadmincontrols')) {
    return endpointInfo(path, {
      zh: '企业策略拉取', en: 'Admin Controls',
      zhDesc: '管理员控制策略', enDesc: 'Admin control policies',
    }, 'system', isEnglish);
  }
  // BYOK 下游协议：Anthropic Messages 与 OpenAI Responses。
  // 缺少这两条会让它们落入 system 分支，显示裸路径且不计入“仅看会话”。
  if (clean.includes('messages')) {
    return endpointInfo(path, {
      zh: '消息接口', en: 'Messages API',
      zhDesc: 'Anthropic Messages 协议会话生成', enDesc: 'Anthropic Messages protocol chat generation',
    }, 'ai_chat', isEnglish);
  }
  if (clean.includes('responses')) {
    return endpointInfo(path, {
      zh: '响应接口', en: 'Responses API',
      zhDesc: 'OpenAI Responses 协议会话生成', enDesc: 'OpenAI Responses protocol chat generation',
    }, 'ai_chat', isEnglish);
  }

  const isAi = clean.includes('chat') || clean.includes('generate') || clean.includes('complet');
  return endpointInfo(path, {
    zh: cleanEndpointDisplayPath(path),
    en: cleanEndpointDisplayPath(path),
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
  extraMetadataJson?: string | null,
): boolean {
  const normalize = (value: unknown) =>
    typeof value === 'string' ? value.trim().replace(/^models\//i, '') : '';
  if (/^tab_/i.test(normalize(modelId))) return true;
  if (!extraMetadataJson) return false;
  try {
    const extra = typeof extraMetadataJson === 'string'
      ? JSON.parse(extraMetadataJson)
      : extraMetadataJson;
    if (extra && typeof extra === 'object') {
      return /^tab_/i.test(normalize((extra as Record<string, unknown>).requested_model_id));
    }
  } catch {
    // ignore invalid metadata
  }
  return false;
}

/**
 * 解析日志行的端点视觉分类。
 * 压缩状态优先，其次工具动作；Tab 补全归入 code_edit，普通 AI 对话归入 ai_chat，其余走 default。
 */
export function resolveEndpointVisualCategory(log: {
  path?: string;
  model_id?: string | null;
  compression_state?: string | null;
  tool_call_name?: string | null;
  extra_metadata_json?: string | null;
}): ActivityEndpointVisualCategory {
  const state = parseCompressionState(log.compression_state);
  switch (state) {
    case 'agent_monitoring':
      return 'agent_monitoring';
    case 'compression_task':
      return 'compression_task';
    case 'prompt_optimize':
      return 'prompt_optimize';
    case 'title_generation':
      return 'title_generation';
    case 'chapter_title':
      return 'chapter_title';
    case 'terminal_classifier':
      return 'terminal_classifier';
    case 'web_search':
      return 'web_search';
    default:
      break;
  }

  const action = classifyAgentAction(log.tool_call_name);
  switch (action) {
    case 'code_search':
      return 'code_search';
    case 'file_read':
      return 'file_read';
    case 'code_edit':
      return 'code_edit';
    case 'command_exec':
      return 'command_exec';
    case 'web_search':
      return 'web_search';
    case 'subagent':
      return 'subagent';
    case 'custom_tool':
      return 'custom_tool';
    default:
      break;
  }

  if (isTabAutocompleteModel(log.model_id, log.extra_metadata_json)) {
    return 'code_edit';
  }

  const endpoint = resolveActivityEndpoint(log.path ?? '/');
  return endpoint.category === 'ai_chat' || endpoint.category === 'code_assist' ? 'ai_chat' : 'default';
}

/**
 * 端点阶段展示名（1:1 对齐 `ActivityLogRowUiModel.valPhase`）。
 * 优先级：压缩状态 > 工具动作 > Tab 补全 > 会话响应 > 路径兜底。
 */
export function resolveEndpointPhaseLabel(
  log: {
    path?: string;
    model_id?: string | null;
    status_code?: number;
    error_source?: string | null;
    error_message?: string | null;
    compression_state?: string | null;
    tool_call_name?: string | null;
    extra_metadata_json?: string | null;
  },
  isEnglish = false
): string {
  const state = parseCompressionState(log.compression_state);
  let isSecondReview = false;
  if (state === 'agent_monitoring' && log.extra_metadata_json) {
    try {
      isSecondReview = JSON.parse(log.extra_metadata_json)?.is_second_review === true;
    } catch {
      // ignore invalid metadata
    }
  }
  const auxLabel = resolveAuxiliaryActionLabel(state, isEnglish, isSecondReview);
  if (auxLabel) return auxLabel;

  if (log.tool_call_name && log.tool_call_name.trim() !== '') {
    return resolveToolActionLabel(log.tool_call_name, isEnglish);
  }

  if (isTabAutocompleteModel(log.model_id, log.extra_metadata_json)) {
    return isEnglish ? 'Tab Autocomplete' : 'Tab 补全';
  }

  const rawPath = (log.path ?? '').trim();
  const endpoint = resolveActivityEndpoint(rawPath || '/', isEnglish);
  if (endpoint.category === 'ai_chat') {
    const isPending = log.status_code === 0 && !log.error_source && !log.error_message;
    if (isPending) {
      const pendingPhase = rawPath === '' ? FLOW_PHASE_LABELS.DISPATCHING : FLOW_PHASE_LABELS.THINKING;
      return isEnglish ? pendingPhase.en : pendingPhase.zh;
    }
    return isEnglish ? FLOW_PHASE_LABELS.COMPLETED.en : FLOW_PHASE_LABELS.COMPLETED.zh;
  }
  return endpoint.displayName;
}

export interface ActivityToolCall {
  id?: string;
  name: string;
  target?: string;
  summary?: string;
}

/** 从 extra_metadata_json 解析出完整的 tool_calls 列表。 */
export function extractToolCalls(extraJson?: string | null): ActivityToolCall[] {
  if (!extraJson) return [];
  try {
    const extra = typeof extraJson === 'string' ? JSON.parse(extraJson) : extraJson;
    if (extra && Array.isArray(extra.tool_calls)) {
      return extra.tool_calls;
    }
  } catch {
    // ignore
  }
  return [];
}

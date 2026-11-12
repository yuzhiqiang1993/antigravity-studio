/**
 * 活动日志端点分类与展示名解析。
 *
 * 1:1 对齐 Kotlin `ui/.../screens/ActivityLogFilter.kt` 的 `ActivityEndpointRegistry`
 * 与 `AgentActionClassifier`，以及 `ActivityLogRowUiModel.valPhase` 的端点展示名链路。
 * 该模块取代原先写死的 'Gemini 3.8 Flash (High)' / 'Antigravity App' 兜底。
 */

/** 端点业务分类（1:1 对齐 ActivityEndpointCategory）。 */
export type ActivityEndpointCategory = 'ai_chat' | 'code_assist' | 'system';

export interface ActivityEndpointInfo {
  rawPath: string;
  displayName: string;
  category: ActivityEndpointCategory;
  description: string;
}

/** 代理动作类型（1:1 对齐 AgentActionType）。 */
export type AgentActionType =
  | 'chat_response'
  | 'code_search'
  | 'file_read'
  | 'code_edit'
  | 'command_exec'
  | 'web_search'
  | 'subagent'
  | 'custom_tool';

/** 上下文压缩状态（1:1 对齐 ContextCompressionState 的 SerialName）。 */
export type ContextCompressionState =
  | 'none'
  | 'compressed'
  | 'compression_task'
  | 'title_generation'
  | 'chapter_title'
  | 'agent_monitoring'
  | 'terminal_classifier'
  | 'web_search';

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

/** 工具名到代理动作的映射表（1:1 对齐 AgentActionClassifier.classify）。 */
const TOOL_ACTION_MAP: Record<string, AgentActionType> = {
  grep_search: 'code_search',
  find_by_name: 'code_search',
  list_dir: 'code_search',
  view_file: 'file_read',
  read_file: 'file_read',
  read_resource: 'file_read',
  replace_file_content: 'code_edit',
  edit_file: 'code_edit',
  write_to_file: 'code_edit',
  write_file: 'code_edit',
  run_command: 'command_exec',
  manage_task: 'command_exec',
  search_web: 'web_search',
  read_url_content: 'web_search',
  invoke_subagent: 'subagent',
  manage_subagents: 'subagent',
  send_message: 'subagent',
  define_subagent: 'subagent',
  swarm: 'subagent',
  read_board: 'subagent',
  post_message: 'subagent',
  swarm_wait: 'subagent',
};

/**
 * 按工具名分类代理动作（1:1 对齐 `AgentActionClassifier.classify`）。
 * 空工具名一律归类为 chat_response。
 */
export function classifyAgentAction(toolCallName?: string | null): AgentActionType {
  if (!toolCallName || toolCallName.trim() === '') return 'chat_response';
  const clean = toolCallName.trim().toLowerCase();
  return TOOL_ACTION_MAP[clean] ?? 'custom_tool';
}

/** 解析压缩状态字符串（1:1 对齐 ContextCompressionState.fromString）。 */
export function parseCompressionState(value?: string | null): ContextCompressionState {
  if (!value || value.trim() === '') return 'none';
  const lookup: Record<string, ContextCompressionState> = {
    none: 'none',
    compressed: 'compressed',
    compression_task: 'compression_task',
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
  return isEnglish
    ? {
        agent_monitoring: 'Safety Review',
        compression_task: 'Context Compression',
        title_generation: 'Session Title',
        chapter_title: 'Chapter Title',
        terminal_classifier: 'Terminal Interaction Check',
        web_search: 'Web Search',
        compressed: 'Compressed',
        none: 'Normal Context',
      }
    : {
        agent_monitoring: '安全审查',
        compression_task: '上下文压缩',
        title_generation: '会话标题生成',
        chapter_title: '章节标题生成',
        terminal_classifier: '终端交互检测',
        web_search: '联网搜索',
        compressed: '已压缩',
        none: '无压缩',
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
 * 匹配顺序与 Kotlin 完全一致：越具体的规则越靠前。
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
  if (clean.includes('streamgeneratecontent')) {
    return endpointInfo(path, {
      zh: '流式内容生成', en: 'Stream Generation',
      zhDesc: '核心大模型对话与流式文本生成', enDesc: 'Model chat and streaming text generation',
    }, 'ai_chat', isEnglish);
  }
  if (clean.includes('generatecontent')) {
    return endpointInfo(path, {
      zh: '内容生成 (非流式)', en: 'Content Generation',
      zhDesc: '大模型单次文本生成', enDesc: 'Single-turn text generation',
    }, 'ai_chat', isEnglish);
  }
  if (clean.includes('completecode') || clean.includes('inlinecompletion') || clean.includes('getcompletions')) {
    return endpointInfo(path, {
      zh: '代码智能补全', en: 'Code Completion',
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
    zhDesc: isAi ? '大模型生成请求' : '通用系统请求',
    enDesc: isAi ? 'AI generation request' : 'General system request',
  }, isAi ? 'ai_chat' : 'system', isEnglish);
}

/** 端点视觉分类（1:1 对齐 CMP `ActivityEndpointVisualCategory`）。 */
export type ActivityEndpointVisualCategory =
  | 'agent_monitoring'
  | 'compression_task'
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

/**
 * 解析日志行的端点视觉分类（1:1 对齐 CMP `ActivityLogRowUiModel` 的 visualCategory）。
 * 压缩状态优先，其次工具动作；普通 AI 对话归入 ai_chat，其余走 default。
 */
export function resolveEndpointVisualCategory(log: {
  path?: string;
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

  const endpoint = resolveActivityEndpoint(log.path ?? '/');
  return endpoint.category === 'ai_chat' || endpoint.category === 'code_assist' ? 'ai_chat' : 'default';
}

/**
 * 端点阶段展示名（1:1 对齐 `ActivityLogRowUiModel.valPhase`）。
 * 优先级：压缩状态 > 工具动作 > 会话响应 > 路径兜底。
 */
export function resolveEndpointPhaseLabel(
  log: {
    path?: string;
    compression_state?: string | null;
    tool_call_name?: string | null;
    extra_metadata_json?: string | null;
  },
  isEnglish = false
): string {
  const state = parseCompressionState(log.compression_state);
  if (state === 'agent_monitoring') {
    let isSecondReview = false;
    if (log.extra_metadata_json) {
      try {
        isSecondReview = JSON.parse(log.extra_metadata_json)?.is_second_review === true;
      } catch {
        // ignore invalid metadata
      }
    }
    if (isSecondReview) return isEnglish ? 'Safety Re-review' : '安全复审';
    return isEnglish ? 'Safety Review' : '安全审查';
  }
  const stateLabel: Record<ContextCompressionState, { zh: string; en: string } | null> = {
    none: null,
    compressed: null,
    agent_monitoring: { zh: '安全审查', en: 'Safety Review' },
    compression_task: { zh: '上下文压缩', en: 'Context Compression' },
    title_generation: { zh: '会话标题生成', en: 'Session Title' },
    chapter_title: { zh: '章节标题生成', en: 'Chapter Title' },
    terminal_classifier: { zh: '终端交互检测', en: 'Terminal Interaction' },
    web_search: { zh: '联网搜索', en: 'Web Search' },
  };
  const stateText = stateLabel[state];
  if (stateText) return isEnglish ? stateText.en : stateText.zh;

  if (log.tool_call_name) {
    const clean = log.tool_call_name.trim().toLowerCase();
    switch (clean) {
      case 'swarm_wait':
        return isEnglish ? 'Wait Board' : '等待协作';
      case 'read_board':
        return isEnglish ? 'Read Board' : '读取看板';
      case 'post_message':
        return isEnglish ? 'Post Message' : '发送消息';
      case 'swarm':
        return isEnglish ? 'Swarm Dispatch' : '蜂群调度';
      case 'invoke_subagent':
        return isEnglish ? 'Invoke Subagent' : '唤起子代理';
      case 'manage_subagents':
        return isEnglish ? 'Manage Subagents' : '管理子代理';
      case 'send_message':
        return isEnglish ? 'Send Message' : '发送消息';
      case 'define_subagent':
        return isEnglish ? 'Define Subagent' : '定义子代理';
    }
  }

  const actionType = classifyAgentAction(log.tool_call_name);
  const actionLabel: Record<AgentActionType, { zh: string; en: string }> = {
    chat_response: { zh: '会话回复', en: 'Chat Response' },
    code_search: { zh: '检索文件', en: 'File Search' },
    file_read: { zh: '读取文件', en: 'Read File' },
    code_edit: { zh: '修改文件', en: 'Edit File' },
    command_exec: { zh: '执行命令', en: 'Command Exec' },
    web_search: { zh: '网页搜索', en: 'Web Search' },
    subagent: { zh: '子代理', en: 'Subagent' },
    custom_tool: { zh: '工具', en: 'Tool' },
  };
  if (actionType !== 'chat_response') {
    if (actionType === 'custom_tool' && log.tool_call_name) {
      return isEnglish ? `Tool: ${log.tool_call_name}` : `工具: ${log.tool_call_name}`;
    }
    const label = actionLabel[actionType];
    return isEnglish ? label.en : label.zh;
  }

  const endpoint = resolveActivityEndpoint(log.path ?? '/', isEnglish);
  if (endpoint.category === 'ai_chat') {
    return isEnglish ? 'Chat Response' : '会话回复';
  }
  return endpoint.displayName;
}

export interface ActivityToolCall {
  id?: string;
  name: string;
  target?: string;
  summary?: string;
}

/** 从 extra_metadata_json 解析出完整的 tool_calls 列表（1:1 对齐 CMP ActivityLog.toolCalls）。 */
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

/**
 * 全端统一动作与阶段语义字典（1:1 对齐后端 pkg/model/action_label.go）。
 * 注入 HUD、总览卡片、播报栏、调度表、活动日志、会话列表及托盘共用此唯一词表，确保各端文案完全一致。
 */

export type AgentActionType =
  | 'chat_response'
  | 'code_search'
  | 'file_read'
  | 'code_edit'
  | 'command_exec'
  | 'web_search'
  | 'image_generation'
  | 'subagent'
  | 'custom_tool';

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

export interface ActionLabelSpec {
  category: AgentActionType;
  zh: string;
  en: string;
}

export const TOOL_ACTION_SPECS: Record<string, ActionLabelSpec> = {
  // 文件查看
  view_file: { category: 'file_read', zh: '查看文件', en: 'View File' },
  read_file: { category: 'file_read', zh: '查看文件', en: 'View File' },
  read_resource: { category: 'file_read', zh: '查看文件', en: 'View File' },
  view_file_outline: { category: 'file_read', zh: '查看文件', en: 'View File' },
  view_code_item: { category: 'file_read', zh: '查看文件', en: 'View File' },
  read_notebook: { category: 'file_read', zh: '查看文件', en: 'View File' },
  // 文件创建
  write_to_file: { category: 'code_edit', zh: '创建文件', en: 'Create File' },
  write_file: { category: 'code_edit', zh: '创建文件', en: 'Create File' },
  create_file: { category: 'code_edit', zh: '创建文件', en: 'Create File' },
  // 文件编辑
  replace_file_content: { category: 'code_edit', zh: '编辑文件', en: 'Edit File' },
  multi_replace_file_content: { category: 'code_edit', zh: '编辑文件', en: 'Edit File' },
  edit_file: { category: 'code_edit', zh: '编辑文件', en: 'Edit File' },
  modify_file: { category: 'code_edit', zh: '编辑文件', en: 'Edit File' },
  notebook_edit: { category: 'code_edit', zh: '编辑文件', en: 'Edit File' },
  // 文件删除
  delete_file: { category: 'code_edit', zh: '删除文件', en: 'Delete File' },
  remove_file: { category: 'code_edit', zh: '删除文件', en: 'Delete File' },
  // 命令与终端
  run_command: { category: 'command_exec', zh: '执行命令', en: 'Run Command' },
  bash: { category: 'command_exec', zh: '执行命令', en: 'Run Command' },
  execute_command: { category: 'command_exec', zh: '执行命令', en: 'Run Command' },
  run_shell_command: { category: 'command_exec', zh: '执行命令', en: 'Run Command' },
  command_status: { category: 'command_exec', zh: '查看终端', en: 'Check Terminal' },
  send_command_input: { category: 'command_exec', zh: '查看终端', en: 'Check Terminal' },
  read_terminal: { category: 'command_exec', zh: '查看终端', en: 'Check Terminal' },
  manage_task: { category: 'command_exec', zh: '查看终端', en: 'Check Terminal' },
  // 代码与文件检索
  grep_search: { category: 'code_search', zh: '检索文件', en: 'Search Files' },
  find_by_name: { category: 'code_search', zh: '检索文件', en: 'Search Files' },
  list_dir: { category: 'code_search', zh: '检索文件', en: 'Search Files' },
  glob: { category: 'code_search', zh: '检索文件', en: 'Search Files' },
  ripgrep: { category: 'code_search', zh: '检索文件', en: 'Search Files' },
  search_code: { category: 'code_search', zh: '检索文件', en: 'Search Files' },
  // 联网与网页
  search_web: { category: 'web_search', zh: '联网搜索', en: 'Web Search' },
  web_search: { category: 'web_search', zh: '联网搜索', en: 'Web Search' },
  read_url_content: { category: 'web_search', zh: '读取网页', en: 'Fetch Page' },
  fetch_url: { category: 'web_search', zh: '读取网页', en: 'Fetch Page' },
  web_fetch: { category: 'web_search', zh: '读取网页', en: 'Fetch Page' },
  // 浏览器交互
  open_browser_url: { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' },
  read_browser_page: { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' },
  click_browser_pixel: { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' },
  capture_browser_screenshot: { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' },
  browser_subagent: { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' },
  // 规划与用户交互
  task_boundary: { category: 'custom_tool', zh: '规划任务', en: 'Plan Task' },
  todo_write: { category: 'custom_tool', zh: '规划任务', en: 'Plan Task' },
  update_task: { category: 'custom_tool', zh: '规划任务', en: 'Plan Task' },
  schedule: { category: 'custom_tool', zh: '规划任务', en: 'Plan Task' },
  ask_question: { category: 'custom_tool', zh: '等待确认', en: 'Wait Confirm' },
  notify_user: { category: 'chat_response', zh: '生成回复', en: 'Replying' },
  generate_image: { category: 'image_generation', zh: '生成图片', en: 'Generate Image' },
  // 子代理与蜂群协作（精细分类）
  invoke_subagent: { category: 'subagent', zh: '唤起子代理', en: 'Invoke Subagent' },
  agent: { category: 'subagent', zh: '唤起子代理', en: 'Invoke Subagent' },
  task: { category: 'subagent', zh: '唤起子代理', en: 'Invoke Subagent' },
  manage_subagents: { category: 'subagent', zh: '管理子代理', en: 'Manage Subagents' },
  define_subagent: { category: 'subagent', zh: '定义子代理', en: 'Define Subagent' },
  send_message: { category: 'subagent', zh: '发送消息', en: 'Send Message' },
  post_message: { category: 'subagent', zh: '发送消息', en: 'Send Message' },
  swarm: { category: 'subagent', zh: '蜂群调度', en: 'Swarm Dispatch' },
  read_board: { category: 'subagent', zh: '读取看板', en: 'Read Board' },
  swarm_wait: { category: 'subagent', zh: '等待协作', en: 'Wait Collaboration' },
};

const BROWSER_SPEC: ActionLabelSpec = { category: 'web_search', zh: '操作浏览器', en: 'Browser Action' };
const UNKNOWN_TOOL_SPEC: ActionLabelSpec = { category: 'custom_tool', zh: '调用工具', en: 'Tool Call' };
const CHAT_RESPONSE_SPEC: ActionLabelSpec = { category: 'chat_response', zh: '会话回复', en: 'Chat Reply' };

export const AUXILIARY_ACTION_LABELS: Record<string, { zh: string; en: string }> = {
  compression_task: { zh: '上下文压缩', en: 'Context Compression' },
  prompt_optimize: { zh: '提示词优化', en: 'Prompt Optimization' },
  agent_monitoring: { zh: '安全审查', en: 'Safety Review' },
  agent_review: { zh: '安全复审', en: 'Safety Re-review' },
  web_search: { zh: '联网搜索', en: 'Web Search' },
  terminal_classifier: { zh: '终端检测', en: 'Terminal Check' },
  title_generation: { zh: '生成标题', en: 'Session Title' },
  chapter_title: { zh: '章节标题', en: 'Chapter Title' },
  image_generation: { zh: '图像生成', en: 'Image Generation' },
};

export const FLOW_PHASE_LABELS: Record<string, { zh: string; en: string }> = {
  DISPATCHING: { zh: '分发请求', en: 'Dispatching' },
  THINKING: { zh: '模型思考', en: 'Thinking' },
  STREAMING_BACK: { zh: '生成回复', en: 'Replying' },
  COMPLETED: { zh: '会话回复', en: 'Chat Reply' },
  FINISHED: { zh: '会话回复', en: 'Chat Reply' },
  FAILED: { zh: '请求失败', en: 'Failed' },
  CANCELLED: { zh: '已取消', en: 'Cancelled' },
  INTERRUPTED: { zh: '连接中断', en: 'Interrupted' },
  UNKNOWN: { zh: '状态未知', en: 'Unknown' },
};

/** 按工具名解析规格（视觉分类 + 统一中英文标签）。 */
export function resolveToolActionSpec(toolCallName?: string | null): ActionLabelSpec {
  const clean = (toolCallName ?? '').trim().toLowerCase();
  if (!clean) return CHAT_RESPONSE_SPEC;
  if (Object.prototype.hasOwnProperty.call(TOOL_ACTION_SPECS, clean)) return TOOL_ACTION_SPECS[clean];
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
  const hit = AUXILIARY_ACTION_LABELS[clean];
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

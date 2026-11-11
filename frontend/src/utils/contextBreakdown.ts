import type { ContextBreakdown } from '../mygo';

export interface ContextCategoryItem {
  key: 'system_prompt' | 'tools' | 'messages' | 'mcp' | 'skills';
  labelZh: string;
  labelEn: string;
  color: string;
  tokens: number;
  pct: number;
}

export interface ResolvedContextUsage {
  totalTokens: number;
  contextLimit: number;
  totalPct: number;
  categories: ContextCategoryItem[];
}

export const CONTEXT_CATEGORY_COLORS = {
  system_prompt: '#6366F1', // Indigo / Blue-violet
  tools: '#10B981',         // Emerald / Green
  messages: '#F59E0B',      // Amber / Orange
  mcp: '#8B5CF6',           // Violet / Purple
  skills: '#EC4899',        // Pink / Magenta
} as const;

/**
 * 格式化上下文 Token 数量为截图风格（大写 K，保留一位小数，如 169.4K / 300.0K）
 */
export function formatContextTokensUpper(tokens: number): string {
  if (!Number.isFinite(tokens) || tokens <= 0) return '0';
  if (tokens < 1000) return `${Math.round(tokens)}`;
  if (tokens < 1_000_000) return `${(tokens / 1000).toFixed(1)}K`;
  return `${(tokens / 1_000_000).toFixed(1)}M`;
}

/**
 * 从 ActivityLog 的 extra_metadata_json 解析持久化下来的 context_breakdown
 */
export function parseContextBreakdownFromMetadata(
  extraMetaJson: string | null | undefined,
): ContextBreakdown | null {
  if (!extraMetaJson) return null;
  try {
    const parsed = JSON.parse(extraMetaJson);
    const cb = parsed?.context_breakdown;
    if (cb && typeof cb === 'object' && typeof cb.total_tokens === 'number') {
      return cb as ContextBreakdown;
    }
  } catch {
    // 忽略解析异常
  }
  return null;
}

/**
 * 解析并补齐上下文五大类别用量拆解：
 * 1. 若已有后端传入或历史落库的精准 breakdown，直接使用；
 * 2. 若无详细权重信息（如早期历史会话或仅知 contextTokens），按 Antigravity 标准基线推算分布。
 */
export function resolveContextUsage(
  contextTokens: number,
  contextLimit?: number | null,
  backendBreakdown?: ContextBreakdown | null,
): ResolvedContextUsage {
  const safeLimit =
    contextLimit && contextLimit > 0
      ? contextLimit
      : backendBreakdown?.context_limit && backendBreakdown.context_limit > 0
        ? backendBreakdown.context_limit
        : 300_000;

  const safeUsed = Math.max(
    0,
    contextTokens > 0 ? contextTokens : backendBreakdown?.total_tokens ?? 0,
  );

  const pct = (tokens: number) => Math.round((tokens / safeLimit) * 1000) / 10;

  if (
    backendBreakdown &&
    backendBreakdown.total_tokens > 0 &&
    (backendBreakdown.system_prompt_tokens > 0 ||
      backendBreakdown.tools_tokens > 0 ||
      backendBreakdown.messages_tokens > 0)
  ) {
    // 如果传入的 safeLimit 与后端记录一致（或无覆盖），直接使用后端百分比；否则基于真实 tokens 和当前 safeLimit 重算百分比
    const sameLimit = backendBreakdown.context_limit === safeLimit;
    return {
      totalTokens: safeUsed,
      contextLimit: safeLimit,
      totalPct: sameLimit ? backendBreakdown.total_pct : pct(safeUsed),
      categories: [
        {
          key: 'system_prompt',
          labelZh: '系统提示词',
          labelEn: 'System Prompt',
          color: CONTEXT_CATEGORY_COLORS.system_prompt,
          tokens: backendBreakdown.system_prompt_tokens,
          pct: sameLimit
            ? backendBreakdown.system_prompt_pct
            : pct(backendBreakdown.system_prompt_tokens),
        },
        {
          key: 'tools',
          labelZh: '工具及子智能体',
          labelEn: 'Tools & Subagents',
          color: CONTEXT_CATEGORY_COLORS.tools,
          tokens: backendBreakdown.tools_tokens,
          pct: sameLimit ? backendBreakdown.tools_pct : pct(backendBreakdown.tools_tokens),
        },
        {
          key: 'messages',
          labelZh: '对话消息',
          labelEn: 'Conversation Messages',
          color: CONTEXT_CATEGORY_COLORS.messages,
          tokens: backendBreakdown.messages_tokens,
          pct: sameLimit
            ? backendBreakdown.messages_pct
            : pct(backendBreakdown.messages_tokens),
        },
        {
          key: 'mcp',
          labelZh: '连接器及MCP',
          labelEn: 'Connectors & MCP',
          color: CONTEXT_CATEGORY_COLORS.mcp,
          tokens: backendBreakdown.mcp_tokens,
          pct: sameLimit ? backendBreakdown.mcp_pct : pct(backendBreakdown.mcp_tokens),
        },
        {
          key: 'skills',
          labelZh: '技能',
          labelEn: 'Skills',
          color: CONTEXT_CATEGORY_COLORS.skills,
          tokens: backendBreakdown.skills_tokens,
          pct: sameLimit ? backendBreakdown.skills_pct : pct(backendBreakdown.skills_tokens),
        },
      ],
    };
  }

  // 前端回退估算（与后端 BuildContextBreakdown 保持完全一致口径）
  const baseSys = 10_500;
  const baseTools = 37_200;
  const baseSkills = 3_600;
  const baseMcp = 600;
  const baseFixed = baseSys + baseTools + baseSkills + baseMcp; // 51900

  let sysTok = 0;
  let toolsTok = 0;
  let msgTok = 0;
  let mcpTok = 0;
  let skillsTok = 0;

  if (safeUsed >= baseFixed) {
    sysTok = baseSys;
    toolsTok = baseTools;
    skillsTok = baseSkills;
    mcpTok = baseMcp;
    msgTok = safeUsed - baseFixed;
  } else if (safeUsed > 0) {
    const scale = safeUsed / baseFixed;
    sysTok = Math.round(baseSys * scale);
    toolsTok = Math.round(baseTools * scale);
    skillsTok = Math.round(baseSkills * scale);
    mcpTok = Math.round(baseMcp * scale);
    msgTok = Math.max(0, safeUsed - sysTok - toolsTok - skillsTok - mcpTok);
  }

  return {
    totalTokens: safeUsed,
    contextLimit: safeLimit,
    totalPct: pct(safeUsed),
    categories: [
      {
        key: 'system_prompt',
        labelZh: '系统提示词',
        labelEn: 'System Prompt',
        color: CONTEXT_CATEGORY_COLORS.system_prompt,
        tokens: sysTok,
        pct: pct(sysTok),
      },
      {
        key: 'tools',
        labelZh: '工具及子智能体',
        labelEn: 'Tools & Subagents',
        color: CONTEXT_CATEGORY_COLORS.tools,
        tokens: toolsTok,
        pct: pct(toolsTok),
      },
      {
        key: 'messages',
        labelZh: '对话消息',
        labelEn: 'Conversation Messages',
        color: CONTEXT_CATEGORY_COLORS.messages,
        tokens: msgTok,
        pct: pct(msgTok),
      },
      {
        key: 'mcp',
        labelZh: '连接器及MCP',
        labelEn: 'Connectors & MCP',
        color: CONTEXT_CATEGORY_COLORS.mcp,
        tokens: mcpTok,
        pct: pct(mcpTok),
      },
      {
        key: 'skills',
        labelZh: '技能',
        labelEn: 'Skills',
        color: CONTEXT_CATEGORY_COLORS.skills,
        tokens: skillsTok,
        pct: pct(skillsTok),
      },
    ],
  };
}

import type { ContextBreakdown } from '../mygo';
import type { ContextLimitKind, ModelContextProfile } from './modelContextWindow';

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
  physicalLimit?: number | null;
  compressionThreshold?: number | null;
  limitKind?: ContextLimitKind | string | null;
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
 * 解析上下文用量与真实分类拆解：
 * 1. 动态上限 (`contextLimit`) 优先，其次采纳后端已解析的 `backendBreakdown.context_limit`；均缺失时保持为 0（未知），绝不回退硬编码 300K。
 * 2. 若后端未采集到真实请求体权重明细，则返回空 `categories`（禁止伪造模拟百分比）。
 */
export function resolveContextUsage(
  contextTokens: number,
  contextLimitOrProfile?: number | ModelContextProfile | null,
  backendBreakdown?: ContextBreakdown | null,
): ResolvedContextUsage {
  const inputIsProfile =
    contextLimitOrProfile !== null &&
    contextLimitOrProfile !== undefined &&
    typeof contextLimitOrProfile === 'object';

  const profileLimit = inputIsProfile
    ? contextLimitOrProfile.workingLimit
    : typeof contextLimitOrProfile === 'number'
      ? contextLimitOrProfile
      : null;

  const hasLiveWorkingLimit = profileLimit != null && profileLimit > 0;
  const safeLimit = hasLiveWorkingLimit
    ? profileLimit
    : backendBreakdown?.context_limit && backendBreakdown.context_limit > 0
      ? backendBreakdown.context_limit
      : 0;

  let physicalLimit: number | null = null;
  let compressionThreshold: number | null = null;
  let limitKind: string | null = null;

  if (inputIsProfile && hasLiveWorkingLimit) {
    physicalLimit =
      contextLimitOrProfile.physicalLimit && contextLimitOrProfile.physicalLimit > 0
        ? contextLimitOrProfile.physicalLimit
        : backendBreakdown?.physical_context_limit && backendBreakdown.physical_context_limit > 0
          ? backendBreakdown.physical_context_limit
          : null;
    compressionThreshold =
      contextLimitOrProfile.compressionThreshold && contextLimitOrProfile.compressionThreshold > 0
        ? contextLimitOrProfile.compressionThreshold
        : null;
    limitKind = contextLimitOrProfile.limitKind ?? null;
  } else if (!hasLiveWorkingLimit) {
    physicalLimit =
      backendBreakdown?.physical_context_limit && backendBreakdown.physical_context_limit > 0
        ? backendBreakdown.physical_context_limit
        : null;
    compressionThreshold =
      backendBreakdown?.compression_threshold && backendBreakdown.compression_threshold > 0
        ? backendBreakdown.compression_threshold
        : null;
    limitKind = backendBreakdown?.limit_kind ?? null;
  } else {
    physicalLimit =
      backendBreakdown?.physical_context_limit && backendBreakdown.physical_context_limit > 0
        ? backendBreakdown.physical_context_limit
        : null;
    if (backendBreakdown && backendBreakdown.context_limit === safeLimit) {
      compressionThreshold =
        backendBreakdown.compression_threshold && backendBreakdown.compression_threshold > 0
          ? backendBreakdown.compression_threshold
          : null;
      limitKind = backendBreakdown.limit_kind ?? null;
    }
  }

  const safeUsed = Math.max(
    0,
    contextTokens > 0 ? contextTokens : backendBreakdown?.total_tokens ?? 0,
  );

  const pct = (tokens: number) =>
    safeLimit > 0 ? Math.round((tokens / safeLimit) * 1000) / 10 : 0;

  if (
    backendBreakdown &&
    backendBreakdown.total_tokens > 0 &&
    (backendBreakdown.system_prompt_tokens > 0 ||
      backendBreakdown.tools_tokens > 0 ||
      backendBreakdown.messages_tokens > 0 ||
      backendBreakdown.mcp_tokens > 0 ||
      backendBreakdown.skills_tokens > 0)
  ) {
    // 只有当限额一致且有效时沿用后端百分比，否则按真实 tokens 与当前窗口重算
    const sameLimit =
      safeLimit > 0 &&
      backendBreakdown.context_limit === safeLimit &&
      backendBreakdown.total_tokens === safeUsed;
    return {
      totalTokens: safeUsed,
      contextLimit: safeLimit,
      totalPct: sameLimit ? backendBreakdown.total_pct : pct(safeUsed),
      physicalLimit,
      compressionThreshold,
      limitKind,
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

  return {
    totalTokens: safeUsed,
    contextLimit: safeLimit,
    totalPct: pct(safeUsed),
    physicalLimit,
    compressionThreshold,
    limitKind,
    categories: [],
  };
}

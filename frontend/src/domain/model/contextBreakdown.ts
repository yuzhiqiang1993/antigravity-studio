import type { SessionContextBreakdownSnapshot } from '../../types';
import type { ContextBreakdown } from '../../types/ipc';
import { fromEffectiveContextProfile, type ContextLimitKind, type ModelContextProfile } from './contextWindow';

// 总量不变时，分类占比和工作窗口仍可能更新。兼容旧事件的三种窗口字段。
export function sameContextBreakdown(
  a?: SessionContextBreakdownSnapshot | null,
  b?: SessionContextBreakdownSnapshot | null,
): boolean {
  if (a === b) return true;
  if (!a || !b) return !a && !b;
  return (
    a.total_tokens === b.total_tokens &&
    a.context_limit === b.context_limit &&
    a.physical_context_limit === b.physical_context_limit &&
    a.compression_threshold === b.compression_threshold &&
    a.limit_kind === b.limit_kind &&
    a.system_prompt_tokens === b.system_prompt_tokens &&
    a.tools_tokens === b.tools_tokens &&
    a.messages_tokens === b.messages_tokens &&
    a.mcp_tokens === b.mcp_tokens &&
    a.skills_tokens === b.skills_tokens &&
    a.system_prompt_pct === b.system_prompt_pct &&
    a.tools_pct === b.tools_pct &&
    a.messages_pct === b.messages_pct &&
    a.mcp_pct === b.mcp_pct &&
    a.skills_pct === b.skills_pct &&
    a.total_pct === b.total_pct &&
    a.context_tokens === b.context_tokens &&
    a.working_limit === b.working_limit &&
    a.physical_limit === b.physical_limit
  );
}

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
  metadata: string | Record<string, unknown> | null | undefined,
): ContextBreakdown | null {
  if (!metadata) return null;
  try {
    const parsed = typeof metadata === 'string' ? JSON.parse(metadata) : metadata;
    const cb = parsed?.context_breakdown;
    if (cb && typeof cb === 'object' && typeof cb.total_tokens === 'number') {
      return cb as ContextBreakdown;
    }
  } catch {
    // 忽略解析异常
  }
  return null;
}

/** 已完成请求使用当时的工作窗口，缺少快照的旧日志才按当前模型回退。 */
export function recordedContextProfile(breakdown: ContextBreakdown | null) {
  if (!breakdown || !(breakdown.context_limit > 0)) return null;
  return fromEffectiveContextProfile({
    working_limit: breakdown.context_limit,
    physical_limit: breakdown.physical_context_limit,
    compression_threshold: breakdown.compression_threshold,
    limit_kind: breakdown.limit_kind,
  });
}

function resolveUsageLimits(
  contextLimitOrProfile?: number | ModelContextProfile | null,
  backendBreakdown?: ContextBreakdown | null,
) {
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
  return { safeLimit, physicalLimit, compressionThreshold, limitKind };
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
  const { safeLimit, physicalLimit, compressionThreshold, limitKind } =
    resolveUsageLimits(contextLimitOrProfile, backendBreakdown);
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
          labelZh: '工具与子代理',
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
          labelZh: '连接器与 MCP',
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

/**
 * 解析当前生效上限的人性化口径说明：聚焦用户真实关心的「配置上限来源」而非内部技术术语。
 */
export function resolveContextLimitMeta(
  usage: Pick<ResolvedContextUsage, 'limitKind'>,
  limitStr: string,
  en: boolean,
): {
  kindBadge: string;
  kindTooltip: string;
  badgeVariant: 'sky' | 'indigo' | 'neutral';
} {
  if (usage.limitKind === 'custom_compression') {
    return {
      kindBadge: en ? 'Custom Limit' : '自定义上限',
      kindTooltip: en
        ? `Using custom context limit configured in Models (${limitStr})`
        : `已在「模型」页为当前模型自定义上下文上限（${limitStr}）`,
      badgeVariant: 'indigo',
    };
  }
  if (usage.limitKind === 'official_compression') {
    return {
      kindBadge: en ? 'Auto-Compact' : '默认压缩上限',
      kindTooltip: en
        ? `Default context limit before Antigravity auto-compaction (${limitStr}, adjustable in Models)`
        : `Antigravity 官方默认在接近 ${limitStr} 时自动压缩上下文（可在「模型」页调整）`,
      badgeVariant: 'sky',
    };
  }
  return {
    kindBadge: en ? 'Model Window' : '物理窗口上限',
    kindTooltip: en
      ? `Using full model hardware context window (${limitStr})`
      : `直接使用底层模型的完整物理上下文窗口（${limitStr}）`,
    badgeVariant: 'neutral',
  };
}

/**
 * 格式化「已用 / 配置上限」与「剩余可用」摘要文本，供上下文面板、卡片提示与悬浮浮标共用。
 */
export function formatContextSummaryText(
  usage: Pick<ResolvedContextUsage, 'totalTokens' | 'contextLimit' | 'totalPct' | 'physicalLimit'>,
  en: boolean,
): {
  hasLimit: boolean;
  usedStr: string;
  limitStr: string;
  remainingTokens: number;
  remainingStr: string;
  overStr: string;
  physicalStr: string | null;
  physicalRatioPct: string | null;
  tooltipText: string;
} {
  const hasLimit = usage.contextLimit > 0;
  const usedStr = formatContextTokensUpper(usage.totalTokens);
  const limitStr = hasLimit ? formatContextTokensUpper(usage.contextLimit) : '';
  const remainingTokens = hasLimit ? usage.contextLimit - usage.totalTokens : 0;
  const remainingStr = hasLimit ? formatContextTokensUpper(Math.max(0, remainingTokens)) : '';
  const overStr = hasLimit ? formatContextTokensUpper(Math.max(0, -remainingTokens)) : '';

  const hasDistinctPhysical = Boolean(
    usage.physicalLimit &&
    usage.physicalLimit > 0 &&
    usage.physicalLimit !== usage.contextLimit,
  );
  const physicalTokens = hasDistinctPhysical ? (usage.physicalLimit as number) : 0;
  const physicalStr = hasDistinctPhysical ? formatContextTokensUpper(physicalTokens) : null;
  const physicalRatioPct =
    hasDistinctPhysical && physicalTokens > 0
      ? ((usage.totalTokens / physicalTokens) * 100).toFixed(1)
      : null;

  const physicalSuffix = physicalStr
    ? en
      ? ` · Model max ${physicalStr}`
      : ` · 物理窗口 ${physicalStr}`
    : '';

  let tooltipText: string;
  if (!hasLimit) {
    tooltipText = en
      ? `${usedStr} · Context used (limit unknown)`
      : `${usedStr} · 上下文已使用（上限未配置）`;
  } else if (remainingTokens >= 0) {
    tooltipText = en
      ? `${usage.totalPct.toFixed(1)}% · ${usedStr} / ${limitStr} used · ${remainingStr} left${physicalSuffix}`
      : `${usage.totalPct.toFixed(1)}% · 已用 ${usedStr} / ${limitStr} · 剩余 ${remainingStr}${physicalSuffix}`;
  } else {
    tooltipText = en
      ? `${usage.totalPct.toFixed(1)}% · ${usedStr} / ${limitStr} used · ${overStr} over${physicalSuffix}`
      : `${usage.totalPct.toFixed(1)}% · 已用 ${usedStr} / ${limitStr} · 超出 ${overStr}${physicalSuffix}`;
  }

  return {
    hasLimit,
    usedStr,
    limitStr,
    remainingTokens,
    remainingStr,
    overStr,
    physicalStr,
    physicalRatioPct,
    tooltipText,
  };
}

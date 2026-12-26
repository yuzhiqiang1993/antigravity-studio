/**
 * 会话多维过滤、排序与工作区分组算法（纯函数式、零状态）。
 */
import { LEGACY_LANGUAGE } from '../../i18n/language.ts';
import { translateMessage } from '../../i18n/lookup.ts';
import type { TranslationContext } from '../../i18n/types.ts';
import {
  getSessionSources,
  type SessionCleanupRule,
  type SessionFilter,
  type SessionGroup,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
  type SourceCounts,
} from './types.ts';
import {
  UNCATEGORIZED_WORKSPACE_KEY,
  normalizeWorkspaceKey,
  sanitizeWorkspacePath,
  workspaceFileName,
} from '../../utils/path.ts';
import { sameContextBreakdown } from '../model/contextBreakdown.ts';
import { BYTES_PER_MIB } from '../../utils/format.ts';
import { sameStringList } from '../../utils/sameStringList.ts';

export { normalizeWorkspaceKey, sanitizeWorkspacePath, workspaceFileName };

const MS_PER_DAY = 86_400_000;
const SESSION_TITLE_ORDER = new Intl.Collator(undefined, { sensitivity: 'base' });

/** 浅交互测试会话的防误杀豁免阈值：达到任一指标视为深度工作会话。 */
const LOW_INTERACTION_GUARD_TOTAL_TOKENS = 50_000;
const LOW_INTERACTION_GUARD_CONTEXT_TOKENS = 30_000;
const LOW_INTERACTION_GUARD_SIZE_BYTES = BYTES_PER_MIB;

const ROLE_PREFIX_ZH_RE =
  /^你是(?:一位|一名)?[^，,。.！!；;\n]{1,28}(?:工程师|专家|架构师|顾问|助手|设计师|研究员|开发者|审查员)[，,。.；;\s]+/;
const ROLE_PREFIX_EN_RE = /^(?:You are|Act as) (?:a|an|the) [^\n.,;]{2,42}[.,;\s]+/i;
const DEEP_ABS_PATH_RE = /\/(?:Users|home)\/[^/\s,，。；;)]+\/(?:[^/\s,，。；;)]+\/)+([^/\s,，。；;)]+\/[^/\s,，。；;)]+)/g;

// 无标题会话沿用原来的搜索和排序名称。界面传入 t，随当前语言显示。
export function sessionTitleOrFallback(session: Pick<SessionSummary, 'title' | 'id'>, t?: TranslationContext['t']): string {
  if (session.title) return session.title;
  const id = session.id.slice(0, 8);
  return t ? t('sessionsDefaultTitle', { id }) : translateMessage(LEGACY_LANGUAGE, 'sessionsDefaultTitle', { id });
}

/**
 * 清洗会话原始标题。
 * 自动剥离 XML 标签（如 <USER_REQUEST>）、Slash 指令（如 /boost）、角色套话前缀与本机长路径前缀，
 * 将视觉宽度截断交给 CSS truncate，仅对超长文本做安全兜底。
 */
export function cleanDisplayTitle(
  rawTitle: string,
  sessionId: string,
  language?: string,
  workspacePath?: string
): string {
  let text = (rawTitle || '').trim();

  // 1. 提取 <USER_REQUEST> 内容或去除 XML 标签
  const userRequestMatch = text.match(/<USER_REQUEST>([\s\S]*?)<\/USER_REQUEST>/i);
  if (userRequestMatch && userRequestMatch[1]) {
    text = userRequestMatch[1].trim();
  }
  text = text.replace(/<[^>]+>/g, '').trim();

  // 2. 去除前导 Slash 指令，如 /boost, /teamwork-preview 等
  text = text.replace(/^\/(?:boost|teamwork-preview|goal|learn|grill-me|browser|schedule|[a-zA-Z0-9_-]+)\s*/i, '');

  // 3. 提取前两行非空文本；若首行仅为角色设定或引导短句，拼入次行保留区分度
  const lines = text
    .split('\n')
    .map((line) => line.replace(/^[#*\-`\s]+/, '').trim())
    .filter(Boolean);
  if (lines.length >= 2 && (ROLE_PREFIX_ZH_RE.test(lines[0] + '，') || ROLE_PREFIX_EN_RE.test(lines[0] + '.') || /[：:]$/.test(lines[0]))) {
    text = `${lines[0].replace(/[，,。.：:\s]+$/, '')} · ${lines[1]}`;
  } else if (lines.length > 0) {
    text = lines[0];
  }

  // 4. 去除前导 Task:/任务:、[标签] 及千篇一律的角色设定套话
  text = text.replace(/^\*{0,2}(?:Task|任务)\*{0,2}[:：]\s*/i, '');
  text = text.replace(/^[【\[].*?[】\]][:：]?\s*/, '');
  const strippedZh = text.replace(ROLE_PREFIX_ZH_RE, '').replace(/^正在/, '');
  if (strippedZh !== text && strippedZh.trim().length >= 6) {
    text = strippedZh.trim();
  } else {
    const strippedEn = text.replace(ROLE_PREFIX_EN_RE, '');
    if (strippedEn !== text && strippedEn.trim().length >= 8) {
      text = strippedEn.trim();
    }
  }

  // 5. 折叠与当前工程一致的绝对路径前缀及深层本机目录前缀，露出有辨识度的子路径与任务描述
  const cleanWs = workspacePath ? sanitizeWorkspacePath(workspacePath) : '';
  if (cleanWs.length >= 6 && cleanWs.includes('/')) {
    const wsName = workspaceFileName(cleanWs) || cleanWs;
    text = text.split(cleanWs).join(wsName);
  }
  text = text.replace(DEEP_ABS_PATH_RE, '…/$1');

  const maxLength = 180;
  if (text.length > maxLength) {
    text = text.slice(0, maxLength) + '...';
  }

  return text || translateMessage(language, 'sessionsDevTaskTitle', { id: sessionId.slice(0, 8) });
}

/** 各来源计数的零值。 */
export function emptySourceCounts(): SourceCounts {
  return {
    ideCount: 0,
    appCount: 0,
    cliCount: 0,
    vscodeCount: 0,
    intellijCount: 0,
    androidStudioCount: 0,
    xcodeCount: 0,
    jetbrainsCount: 0,
    zedCount: 0,
  };
}

/** 分面顺序与计数字段共用同一张表，旧宿主仅用于展示历史来源。 */
export const SESSION_SOURCE_COUNTS: ReadonlyMap<SessionSourceType, keyof SourceCounts> = new Map([
  ['STANDALONE_APP', 'appCount'],
  ['IDE', 'ideCount'],
  ['CLI', 'cliCount'],
  ['VSCODE', 'vscodeCount'],
  ['INTELLIJ_IDEA', 'intellijCount'],
  ['ANDROID_STUDIO', 'androidStudioCount'],
  ['XCODE', 'xcodeCount'],
  ['JETBRAINS', 'jetbrainsCount'],
  ['ZED', 'zedCount'],
]);

/** 计算各来源会话数量。 */
export function computeSourceCounts(sessions: SessionSummary[]): SourceCounts {
  const counts = emptySourceCounts();
  for (const session of sessions) {
    const sources = getSessionSources(session);
    for (let i = 0; i < sources.length; i++) {
      const source = sources[i];
      if (i > 0 && sources.indexOf(source) !== i) continue;
      const field = SESSION_SOURCE_COUNTS.get(source);
      if (field) counts[field]++;
    }
  }
  return counts;
}

/** 判断会话是否受清理保护（已置顶或存在运行中的子代理）。 */
export function isProtectedCleanupSession(session: SessionSummary): boolean {
  return Boolean(session.isPinned) || (session.activeSubagentCount ?? 0) > 0;
}

/**
 * 判断会话是否属于“浅交互测试会话”。
 *
 * - 以真实模型调用次数为主，并与用户轮次取最大值避免日志不完整导致低估；
 * - 派生过子代理、累计 Token ≥ 50K、上下文水位 ≥ 30K 或物理体积 ≥ 1MB 的深度会话自动豁免；
 * - 非空会话若两项交互统计均缺失（为 0），保守跳过防止误判。
 */
export function isLowInteractionSession(
  session: SessionSummary,
  maxModelCalls: number
): boolean {
  if ((session.subagentCount ?? 0) > 0 || (session.activeSubagentCount ?? 0) > 0) {
    return false;
  }
  if (
    (session.totalTokens ?? 0) >= LOW_INTERACTION_GUARD_TOTAL_TOKENS ||
    (session.contextTokens ?? 0) >= LOW_INTERACTION_GUARD_CONTEXT_TOKENS
  ) {
    return false;
  }
  if ((session.sizeBytes ?? 0) >= LOW_INTERACTION_GUARD_SIZE_BYTES) {
    return false;
  }

  const effectiveCalls = Math.max(session.modelCallCount ?? 0, session.stepCount ?? 0);
  if (effectiveCalls <= 0 && !session.isEmpty) {
    return false;
  }
  return effectiveCalls <= maxModelCalls;
}

/** 判定会话是否超过长期未活动天数阈值。 */
export function isInactiveCleanupSession(
  session: SessionSummary,
  inactiveDays: number,
  now: number = Date.now()
): boolean {
  const days = (now - session.updatedAtEpochMillis) / MS_PER_DAY;
  return days >= inactiveDays;
}

/** 判定会话是否命中清理规则。 */
export function matchesCleanupRule(
  session: SessionSummary,
  rule: SessionCleanupRule,
  now: number = Date.now()
): boolean {
  if (!rule.isCustomActive) return true;
  if ((rule.excludeProtected ?? true) && isProtectedCleanupSession(session)) {
    return false;
  }

  const checks: boolean[] = [];
  if (rule.emptySessionsEnabled) {
    checks.push(Boolean(session.isEmpty));
  }
  if (rule.inactiveDaysEnabled) {
    checks.push(isInactiveCleanupSession(session, rule.inactiveDays, now));
  }
  if (rule.lowInteractionEnabled) {
    checks.push(isLowInteractionSession(session, rule.maxInteractions));
  }
  if (rule.abnormalEnabled) {
    checks.push(Boolean(session.isAbnormal));
  }

  if (checks.length === 0) return false;
  return (rule.matchMode ?? 'any') === 'all'
    ? checks.every(Boolean)
    : checks.some(Boolean);
}

/**
 * 按工作区、搜索关键字与清理规则过滤会话（不含宿主来源分面过滤，供来源分面实时统计联动计数复用）。
 */
export function filterSessionsWithoutSource(
  sessions: SessionSummary[],
  filter: SessionFilter,
  now: number = Date.now()
): SessionSummary[] {
  const query = filter.query.trim().toLowerCase();
  const rule = filter.cleanupRule;
  const cleanFilterWs = filter.selectedWorkspace ? sanitizeWorkspacePath(filter.selectedWorkspace) : null;

  return sessions.filter((session) => {
    if (
      cleanFilterWs !== null &&
      sanitizeWorkspacePath(session.workspacePath) !== cleanFilterWs &&
      !session.workspacePaths.some((p) => sanitizeWorkspacePath(p) === cleanFilterWs)
    ) return false;

    if (query !== '') {
      const matchQuery =
        sessionTitleOrFallback(session).toLowerCase().includes(query) ||
        session.workspacePath.toLowerCase().includes(query) ||
        session.workspaceName.toLowerCase().includes(query) ||
        session.id.toLowerCase().includes(query);
      if (!matchQuery) return false;
    }

    return matchesCleanupRule(session, rule, now);
  });
}

/**
 * 根据来源、工作区、搜索关键字与清理规则过滤并排序会话列表。
 *
 * - 来源分栏过滤（null 代表全部）；
 * - 指定工作区过滤（匹配主路径或任一关联路径）；
 * - 关键字搜索（标题 / 工作区路径 / 工作区名 / 会话 ID，大小写不敏感）；
 * - 自定义清理规则过滤（条件为「或」关系）；
 * - 排序：置顶优先，其后按 RECENT / INTERACTIONS / CONTEXT / SIZE / TITLE。
 */
export function applyFilterAndSort(
  sessions: SessionSummary[],
  activeSource: SessionSourceType | null,
  filter: SessionFilter
): SessionSummary[] {
  const baseFiltered = filterSessionsWithoutSource(sessions, filter);
  const filtered =
    activeSource === null
      ? baseFiltered
      : baseFiltered.filter((session) => getSessionSources(session).includes(activeSource));

  // 上面的筛选已生成独立数组，排序不会修改传入的会话列表。
  return filtered.sort((a, b) => {
    if (a.isPinned !== b.isPinned) {
      return a.isPinned ? -1 : 1;
    }
    switch (filter.sortOrder) {
      case 'RECENT':
        return b.updatedAtEpochMillis - a.updatedAtEpochMillis;
      case 'INTERACTIONS':
        return (b.stepCount - a.stepCount) || ((b.modelCallCount ?? 0) - (a.modelCallCount ?? 0)) || (b.updatedAtEpochMillis - a.updatedAtEpochMillis);
      case 'CONTEXT':
        return ((b.contextTokens ?? 0) - (a.contextTokens ?? 0)) || ((b.totalTokens ?? 0) - (a.totalTokens ?? 0)) || (b.updatedAtEpochMillis - a.updatedAtEpochMillis);
      case 'SIZE':
        return ((b.sizeBytes ?? 0) - (a.sizeBytes ?? 0)) || (b.updatedAtEpochMillis - a.updatedAtEpochMillis);
      case 'TITLE':
        return SESSION_TITLE_ORDER.compare(sessionTitleOrFallback(a), sessionTitleOrFallback(b));
      default:
        return 0;
    }
  });
}

/**
 * 计算并生成按物理工作区归类分组的结构树。
 *
 * - 按归一化工作区 key 分组，保持首次出现顺序；
 * - 未归类工作区使用 i18n 文案；
 * - 搜索状态下强制展开全部分组。
 */
function computeGroups(
  sessions: SessionSummary[],
  collapsedKeys: Set<string>,
  isSearching: boolean,
  uncategorizedLabel: string
): SessionGroup[] {
  const groups = new Map<string, SessionGroup>();
  for (const session of sessions) {
    const key = normalizeWorkspaceKey(session.workspacePath);
    let group = groups.get(key);
    if (!group) {
      group = {
        groupKey: key,
        label: key === UNCATEGORIZED_WORKSPACE_KEY ? uncategorizedLabel : workspaceFileName(key) || key,
        fullPath: key,
        items: [],
        totalSizeBytes: 0,
        isExpanded: isSearching || !collapsedKeys.has(key),
      };
      groups.set(key, group);
    }
    group.items.push(session);
    group.totalSizeBytes += session.sizeBytes || 0;
  }
  return Array.from(groups.values());
}

function visibleSessionList(
  sessions: SessionSummary[],
  source: SessionSourceType | null,
  filter: SessionFilter,
  collapsedKeys: Set<string>,
  uncategorizedLabel: string
) {
  const filteredSessions = applyFilterAndSort(sessions, source, filter);
  const groups = filter.groupByPath
    ? computeGroups(filteredSessions, collapsedKeys, filter.query.trim() !== '', uncategorizedLabel)
    : [];
  return { filteredSessions, groups };
}

/** 用新的会话原始列表重建状态。 */
export function updateWithSessions(
  state: SessionUiState,
  rawSessions: SessionSummary[],
  uncategorizedLabel: string
): SessionUiState {
  // 子代理会话不进主列表
  const mainSessions = rawSessions.filter((s) => !s.isSubagent);
  const counts = computeSourceCounts(mainSessions);
  const visible = visibleSessionList(
    mainSessions, state.activeSourceTab, state.currentFilter, state.collapsedGroupKeys, uncategorizedLabel
  );

  // 收集全部可用工作区
  const workspaceSet = new Set<string>();
  for (const s of mainSessions) {
    const key = normalizeWorkspaceKey(s.workspacePath);
    if (key !== UNCATEGORIZED_WORKSPACE_KEY) workspaceSet.add(key);
    for (const p of s.workspacePaths) {
      const k = normalizeWorkspaceKey(p);
      if (k !== UNCATEGORIZED_WORKSPACE_KEY) workspaceSet.add(k);
    }
  }

  return {
    ...state,
    ...counts,
    sessions: mainSessions,
    ...visible,
    availableWorkspaces: Array.from(workspaceSet).sort(),
  };
}

/** 更新过滤条件。 */
export function updateFilter(
  state: SessionUiState,
  newFilter: SessionFilter,
  newSourceTab: SessionSourceType | null = state.activeSourceTab,
  clearSelection = false,
  uncategorizedLabel = ''
): SessionUiState {
  const visible = visibleSessionList(state.sessions, newSourceTab, newFilter, state.collapsedGroupKeys, uncategorizedLabel);
  return {
    ...state,
    activeSourceTab: newSourceTab,
    currentFilter: newFilter,
    ...visible,
    selectedSessionIds: clearSelection ? new Set<string>() : state.selectedSessionIds,
  };
}

/** 折叠/展开单个工作区分组。 */
export function toggleGroupExpanded(state: SessionUiState, groupKey: string): SessionUiState {
  const updated = new Set(state.collapsedGroupKeys);
  if (updated.has(groupKey)) {
    updated.delete(groupKey);
  } else {
    updated.add(groupKey);
  }

  const isSearching = state.currentFilter.query.trim() !== '';
  const newGroups = state.groups.map((g) =>
    g.groupKey === groupKey ? { ...g, isExpanded: isSearching || !updated.has(g.groupKey) } : g
  );

  return {
    ...state,
    collapsedGroupKeys: updated,
    groups: newGroups,
  };
}

/** 全部展开 / 全部折叠。 */
export function toggleAllGroupsExpanded(state: SessionUiState): SessionUiState {
  if (state.groups.length === 0) return state;

  const allExpanded = state.groups.every((g) => g.isExpanded);
  const newCollapsed = allExpanded
    ? new Set(state.groups.map((g) => g.groupKey))
    : new Set<string>();
  const isSearching = state.currentFilter.query.trim() !== '';

  const newGroups = state.groups.map((g) => ({
    ...g,
    isExpanded: isSearching || !newCollapsed.has(g.groupKey),
  }));

  return {
    ...state,
    collapsedGroupKeys: newCollapsed,
    groups: newGroups,
  };
}

/** 选中 / 取消选中整个分组。 */
export function toggleSelectGroup(state: SessionUiState, groupKey: string): SessionUiState {
  const targetGroup = state.groups.find((g) => g.groupKey === groupKey);
  if (!targetGroup) return state;

  const groupSessionIds = new Set(targetGroup.items.map((it) => it.id));
  const allSelected =
    groupSessionIds.size > 0 &&
    Array.from(groupSessionIds).every((id) => state.selectedSessionIds.has(id));

  const updatedSelected = new Set(state.selectedSessionIds);
  if (allSelected) {
    groupSessionIds.forEach((id) => updatedSelected.delete(id));
  } else {
    groupSessionIds.forEach((id) => updatedSelected.add(id));
  }

  return { ...state, selectedSessionIds: updatedSelected };
}

/** 选中 / 取消选中单个会话。 */
export function toggleSelectSession(state: SessionUiState, sessionId: string): SessionUiState {
  const set = new Set(state.selectedSessionIds);
  if (set.has(sessionId)) {
    set.delete(sessionId);
  } else {
    set.add(sessionId);
  }
  return { ...state, selectedSessionIds: set };
}

/**
 * 判断两条会话摘要的展示字段是否一致。
 *
 * 用于刷新时复用旧对象：字段没变的会话保持同一引用，卡片就能被 React.memo 跳过，
 * 避免每 60 秒把整份列表的卡片全部重渲染一遍。
 */
export function isSameSessionSummary(previous: SessionSummary, next: SessionSummary): boolean {
  return (
    previous.id === next.id &&
    previous.title === next.title &&
    previous.stepCount === next.stepCount &&
    (previous.modelCallCount ?? 0) === (next.modelCallCount ?? 0) &&
    (previous.totalTokens ?? 0) === (next.totalTokens ?? 0) &&
    (previous.contextTokens ?? 0) === (next.contextTokens ?? 0) &&
    sameContextBreakdown(previous.contextBreakdown, next.contextBreakdown) &&
    (previous.lastModelId ?? '') === (next.lastModelId ?? '') &&
    previous.sizeBytes === next.sizeBytes &&
    previous.updatedAtEpochMillis === next.updatedAtEpochMillis &&
    previous.workspacePath === next.workspacePath &&
    previous.workspaceName === next.workspaceName &&
    previous.sourceType === next.sourceType &&
    previous.handoffTarget === next.handoffTarget &&
    previous.sourceInferred === next.sourceInferred &&
    previous.sourceDetectionIncomplete === next.sourceDetectionIncomplete &&
    previous.sourceUnknown === next.sourceUnknown &&
    sameStringList(previous.sourceHosts, next.sourceHosts) &&
    sameStringList(previous.sourceInferredHosts, next.sourceInferredHosts) &&
    sameStringList(previous.workspacePaths, next.workspacePaths) &&
    previous.hostDetail === next.hostDetail &&
    previous.directoryPath === next.directoryPath &&
    previous.isSubagent === next.isSubagent &&
    (previous.subagentCount ?? 0) === (next.subagentCount ?? 0) &&
    (previous.activeSubagentCount ?? 0) === (next.activeSubagentCount ?? 0) &&
    previous.isAbnormal === next.isAbnormal &&
    previous.isEmpty === next.isEmpty &&
    previous.isPinned === next.isPinned
  );
}

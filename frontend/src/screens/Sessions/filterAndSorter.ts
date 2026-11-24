/**
 * 会话多维过滤、排序与工作区分组算法（纯函数式、零状态）。
 */
import {
  getSessionSources,
  type SessionCleanupRule,
  type SessionFilter,
  type SessionGroup,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
  type SourceCounts,
} from './types';
import {
  UNCATEGORIZED_WORKSPACE_KEY,
  normalizeWorkspaceKey,
  sanitizeWorkspacePath,
  workspaceFileName,
} from '../../utils/path';

export { normalizeWorkspaceKey, sanitizeWorkspacePath, workspaceFileName };

const MS_PER_DAY = 86_400_000;

/** 浅交互测试会话的防误杀豁免阈值：达到任一指标视为深度工作会话。 */
export const LOW_INTERACTION_GUARD_TOTAL_TOKENS = 50_000;
export const LOW_INTERACTION_GUARD_CONTEXT_TOKENS = 30_000;
export const LOW_INTERACTION_GUARD_SIZE_BYTES = 1024 * 1024;

const ROLE_PREFIX_ZH_RE =
  /^你是(?:一位|一名)?[^，,。.！!；;\n]{1,28}(?:工程师|专家|架构师|顾问|助手|设计师|研究员|开发者|审查员)[，,。.；;\s]+/;
const ROLE_PREFIX_EN_RE = /^(?:You are|Act as) (?:a|an|the) [^\n.,;]{2,42}[.,;\s]+/i;
const DEEP_ABS_PATH_RE = /\/(?:Users|home)\/[^/\s,，。；;)]+\/(?:[^/\s,，。；;)]+\/)+([^/\s,，。；;)]+\/[^/\s,，。；;)]+)/g;

/**
 * 清洗会话原始标题。
 * 自动剥离 XML 标签（如 <USER_REQUEST>）、Slash 指令（如 /boost）、角色套话前缀与本机长路径前缀，
 * 将视觉宽度截断交给 CSS truncate，仅对超长文本做安全兜底。
 */
export function cleanDisplayTitle(
  rawTitle: string,
  sessionId: string,
  isZh = true,
  workspacePath?: string
): string {
  if (!rawTitle) {
    return isZh ? `研发任务 ${sessionId.slice(0, 8)}` : `Dev Task ${sessionId.slice(0, 8)}`;
  }

  let text = rawTitle.trim();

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

  return text || (isZh ? `研发任务 ${sessionId.slice(0, 8)}` : `Dev Task ${sessionId.slice(0, 8)}`);
}

/** 计算各来源会话数量。 */
export function computeSourceCounts(sessions: SessionSummary[]): SourceCounts {
  const counts: SourceCounts = {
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

  for (const s of sessions) {
    for (const source of new Set(getSessionSources(s))) {
      switch (source) {
        case 'IDE':
          counts.ideCount++;
          break;
        case 'STANDALONE_APP':
          counts.appCount++;
          break;
        case 'CLI':
          counts.cliCount++;
          break;
        case 'VSCODE':
          counts.vscodeCount++;
          break;
        case 'INTELLIJ_IDEA':
          counts.intellijCount++;
          break;
        case 'ANDROID_STUDIO':
          counts.androidStudioCount++;
          break;
        case 'XCODE':
          counts.xcodeCount++;
          break;
        case 'JETBRAINS':
          counts.jetbrainsCount++;
          break;
        case 'ZED':
          counts.zedCount++;
          break;
      }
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
    if (cleanFilterWs !== null) {
      const matchesPrimary = sanitizeWorkspacePath(session.workspacePath) === cleanFilterWs;
      const matchesAny = session.workspacePaths.some(
        (p) => sanitizeWorkspacePath(p) === cleanFilterWs
      );
      if (!matchesPrimary && !matchesAny) return false;
    }

    if (query !== '') {
      const matchQuery =
        session.title.toLowerCase().includes(query) ||
        session.workspacePath.toLowerCase().includes(query) ||
        session.workspaceName.toLowerCase().includes(query) ||
        session.id.toLowerCase().includes(query);
      if (!matchQuery) return false;
    }

    if (!matchesCleanupRule(session, rule, now)) return false;

    return true;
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

  // 排序：置顶优先
  return [...filtered].sort((a, b) => {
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
        return a.title.localeCompare(b.title, undefined, { sensitivity: 'base' });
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
export function computeGroups(
  sessions: SessionSummary[],
  collapsedKeys: Set<string>,
  isSearching: boolean,
  uncategorizedLabel: string
): SessionGroup[] {
  const map = new Map<string, SessionSummary[]>();
  for (const s of sessions) {
    const key = normalizeWorkspaceKey(s.workspacePath);
    const bucket = map.get(key);
    if (bucket) {
      bucket.push(s);
    } else {
      map.set(key, [s]);
    }
  }

  const groups: SessionGroup[] = [];
  for (const [key, items] of map.entries()) {
    const label =
      key === UNCATEGORIZED_WORKSPACE_KEY
        ? uncategorizedLabel
        : workspaceFileName(key) || key;
    const totalSize = items.reduce((sum, it) => sum + (it.sizeBytes || 0), 0);
    const isExpanded = isSearching || !collapsedKeys.has(key);
    groups.push({
      groupKey: key,
      label,
      fullPath: key,
      items,
      totalSizeBytes: totalSize,
      isExpanded,
    });
  }
  return groups;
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
  const filtered = applyFilterAndSort(mainSessions, state.activeSourceTab, state.currentFilter);
  const isSearching = state.currentFilter.query.trim() !== '';
  const groups = state.currentFilter.groupByPath
    ? computeGroups(filtered, state.collapsedGroupKeys, isSearching, uncategorizedLabel)
    : [];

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
    filteredSessions: filtered,
    groups,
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
  const filtered = applyFilterAndSort(state.sessions, newSourceTab, newFilter);
  const isSearching = newFilter.query.trim() !== '';
  const groups = newFilter.groupByPath
    ? computeGroups(filtered, state.collapsedGroupKeys, isSearching, uncategorizedLabel)
    : [];

  return {
    ...state,
    activeSourceTab: newSourceTab,
    currentFilter: newFilter,
    filteredSessions: filtered,
    groups,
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
    expandedGroupKeys: new Set(newGroups.filter((g) => g.isExpanded).map((g) => g.groupKey)),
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
    expandedGroupKeys: new Set(newGroups.filter((g) => g.isExpanded).map((g) => g.groupKey)),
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
function stringArrayEqual(a?: readonly string[] | null, b?: readonly string[] | null): boolean {
  if (a === b) return true;
  if (!a || !b || a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

export function isSameSessionSummary(previous: SessionSummary, next: SessionSummary): boolean {
  return (
    previous.id === next.id &&
    previous.title === next.title &&
    previous.stepCount === next.stepCount &&
    (previous.modelCallCount ?? 0) === (next.modelCallCount ?? 0) &&
    (previous.totalTokens ?? 0) === (next.totalTokens ?? 0) &&
    (previous.contextTokens ?? 0) === (next.contextTokens ?? 0) &&
    (previous.contextBreakdown?.total_tokens ?? 0) === (next.contextBreakdown?.total_tokens ?? 0) &&
    (previous.lastModelId ?? '') === (next.lastModelId ?? '') &&
    previous.sizeBytes === next.sizeBytes &&
    previous.updatedAtEpochMillis === next.updatedAtEpochMillis &&
    previous.workspacePath === next.workspacePath &&
    previous.workspaceName === next.workspaceName &&
    previous.sourceType === next.sourceType &&
    previous.sourceInferred === next.sourceInferred &&
    previous.sourceDetectionIncomplete === next.sourceDetectionIncomplete &&
    previous.sourceUnknown === next.sourceUnknown &&
    stringArrayEqual(previous.sourceHosts, next.sourceHosts) &&
    stringArrayEqual(previous.sourceInferredHosts, next.sourceInferredHosts) &&
    stringArrayEqual(previous.workspacePaths, next.workspacePaths) &&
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

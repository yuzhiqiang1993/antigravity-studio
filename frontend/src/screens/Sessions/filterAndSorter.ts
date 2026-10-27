/**
 * 会话多维过滤、排序与工作区分组算法（纯函数式、零状态）。
 *
 * 1:1 移植 CMP `ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/session/presentation/SessionFilterAndSorter.kt`。
 * 所有函数均为纯函数，输入状态返回新状态，不做任何副作用。
 */
import {
  UNCATEGORIZED_WORKSPACE_KEY,
  getSessionSources,
  type SessionCleanupRule,
  type SessionFilter,
  type SessionGroup,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
  type SourceCounts,
} from './types';

const MS_PER_DAY = 86_400_000;

/**
 * 清洗会话原始标题（1:1 对齐 CMP `SessionTitleRules.cleanRawPrompt` 与 `cleanDisplayTitle`）。
 * 自动剥离 XML 标签（如 <USER_REQUEST>）、Slash 指令（如 /boost）、Markdown 格式符号、冗余问候，
 * 并支持字符超长截断与空值安全兜底。
 */
export function cleanDisplayTitle(
  rawTitle: string,
  sessionId: string,
  isZh = true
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

  // 3. 去除前导 Task: 任务: Markdown 符号
  text = text.replace(/^[#*\-`\s]+/, '');
  text = text.replace(/^\*{0,2}(?:Task|任务)\*{0,2}[:：]\s*/i, '');
  text = text.replace(/^[【\[].*?[】\]][:：]?\s*/, '');

  // 4. 取首行有效文本
  const firstLine = text.split('\n')[0].trim();
  if (firstLine) {
    text = firstLine;
  }

  const maxLength = isZh ? 45 : 60;
  if (text.length > maxLength) {
    text = text.slice(0, maxLength) + '...';
  }

  return text || (isZh ? `研发任务 ${sessionId.slice(0, 8)}` : `Dev Task ${sessionId.slice(0, 8)}`);
}

/**
 * 归一化工作区路径：去掉尾部斜杠、统一分隔符（1:1 对齐 CMP `WorkspacePathUtils.sanitizeWorkspacePath`）。
 */
export function sanitizeWorkspacePath(raw: string): string {
  if (!raw) return '';
  let p = raw.trim().replace(/\\/g, '/');
  // Windows 盘符统一为大写
  if (/^[a-z]:\//.test(p)) {
    p = p[0].toUpperCase() + p.slice(1);
  }
  // 去掉尾部斜杠（保留根路径 `/`）
  while (p.length > 1 && p.endsWith('/')) {
    p = p.slice(0, -1);
  }
  return p;
}

/**
 * 归一化工作区分组 key（1:1 对齐 CMP `WorkspacePathUtils.normalizeWorkspaceKey`）。
 *
 * 空路径归入未归类工作区。
 */
export function normalizeWorkspaceKey(raw: string): string {
  const cleaned = sanitizeWorkspacePath(raw);
  return cleaned === '' ? UNCATEGORIZED_WORKSPACE_KEY : cleaned;
}

/**
 * 取路径最后一段作为展示名（1:1 对齐 CMP `WorkspacePathUtils.fileName`）。
 */
export function workspaceFileName(path: string): string {
  const cleaned = sanitizeWorkspacePath(path);
  if (cleaned === '' || cleaned === UNCATEGORIZED_WORKSPACE_KEY) return '';
  const segments = cleaned.split('/').filter(Boolean);
  return segments.length > 0 ? segments[segments.length - 1] : cleaned;
}

/** 计算各来源会话数量（1:1 对齐 CMP `computeSourceCounts`）。 */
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

/** 判定会话是否命中清理规则（1:1 对齐 CMP `rule.isCustomActive` 分支）。 */
export function matchesCleanupRule(
  session: SessionSummary,
  rule: SessionCleanupRule,
  now: number = Date.now()
): boolean {
  if (!rule.isCustomActive) return true;

  // 空壳会话优先判定：没有任何对话内容，清理时应当一并带走。
  if (rule.emptySessionsEnabled && session.isEmpty) return true;

  if (rule.inactiveDaysEnabled) {
    const days = (now - session.updatedAtEpochMillis) / MS_PER_DAY;
    if (days >= rule.inactiveDays) return true;
  }
  if (rule.lowInteractionEnabled) {
    if (session.stepCount <= rule.maxInteractions) return true;
  }
  if (rule.abnormalEnabled) {
    if (session.isAbnormal) return true;
  }
  return false;
}

/**
 * 根据来源、工作区、搜索关键字与清理规则过滤并排序会话列表。
 *
 * 1:1 移植 CMP `applyFilterAndSort`：
 * - 来源分栏过滤（null 代表全部）；
 * - 指定工作区过滤（匹配主路径或任一关联路径）；
 * - 关键字搜索（标题 / 工作区路径 / 工作区名 / 会话 ID，大小写不敏感）；
 * - 自定义清理规则过滤（三条件为「或」关系）；
 * - 排序：置顶优先，其后按 RECENT / INTERACTIONS / TITLE。
 */
export function applyFilterAndSort(
  sessions: SessionSummary[],
  activeSource: SessionSourceType | null,
  filter: SessionFilter
): SessionSummary[] {
  const query = filter.query.trim();
  const now = Date.now();
  const rule = filter.cleanupRule;
  const cleanFilterWs = filter.selectedWorkspace ? sanitizeWorkspacePath(filter.selectedWorkspace) : null;

  const filtered = sessions.filter((session) => {
    // 1. 来源分栏过滤
    if (activeSource !== null && !getSessionSources(session).includes(activeSource)) return false;

    // 2. 指定工作区过滤
    if (cleanFilterWs !== null) {
      const matchesPrimary = sanitizeWorkspacePath(session.workspacePath) === cleanFilterWs;
      const matchesAny = session.workspacePaths.some(
        (p) => sanitizeWorkspacePath(p) === cleanFilterWs
      );
      if (!matchesPrimary && !matchesAny) return false;
    }

    // 3. 关键字搜索
    if (query !== '') {
      const q = query.toLowerCase();
      const matchQuery =
        session.title.toLowerCase().includes(q) ||
        session.workspacePath.toLowerCase().includes(q) ||
        session.workspaceName.toLowerCase().includes(q) ||
        session.id.toLowerCase().includes(q);
      if (!matchQuery) return false;
    }

    // 4. 自定义清理规则过滤
    if (!matchesCleanupRule(session, rule, now)) return false;

    return true;
  });

  // 排序：置顶优先
  return filtered.sort((a, b) => {
    if (a.isPinned !== b.isPinned) {
      return a.isPinned ? -1 : 1;
    }
    switch (filter.sortOrder) {
      case 'RECENT':
        return b.updatedAtEpochMillis - a.updatedAtEpochMillis;
      case 'INTERACTIONS':
        return b.stepCount - a.stepCount;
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
 * 1:1 移植 CMP `computeGroups`：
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

/** 用新的会话原始列表重建状态（1:1 对齐 CMP `updateWithSessions`）。 */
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

/** 更新过滤条件（1:1 对齐 CMP `updateFilter`）。 */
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

/** 折叠/展开单个工作区分组（1:1 对齐 CMP `toggleGroupExpanded`）。 */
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

/** 全部展开 / 全部折叠（1:1 对齐 CMP `toggleAllGroupsExpanded`）。 */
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

/** 选中 / 取消选中整个分组（1:1 对齐 CMP `toggleSelectGroup`）。 */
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

/** 选中 / 取消选中单个会话（1:1 对齐 CMP `toggleSelectSession`）。 */
export function toggleSelectSession(state: SessionUiState, sessionId: string): SessionUiState {
  const set = new Set(state.selectedSessionIds);
  if (set.has(sessionId)) {
    set.delete(sessionId);
  } else {
    set.add(sessionId);
  }
  return { ...state, selectedSessionIds: set };
}

/** 全选 / 全不选当前可见会话（1:1 对齐 CMP `toggleSelectAllVisible`）。 */
export function toggleSelectAllVisible(state: SessionUiState): SessionUiState {
  const visibleIds = state.filteredSessions.map((s) => s.id);
  const allSelected =
    visibleIds.length > 0 && visibleIds.every((id) => state.selectedSessionIds.has(id));
  return {
    ...state,
    selectedSessionIds: allSelected ? new Set<string>() : new Set(visibleIds),
  };
}

/** 为指定会话展开其所属分组（1:1 对齐 CMP `expandGroupForSession`）。 */
export function expandGroupForSession(state: SessionUiState, sessionId: string): SessionUiState {
  const targetGroup = state.groups.find((g) => g.items.some((it) => it.id === sessionId));
  if (!targetGroup || !state.collapsedGroupKeys.has(targetGroup.groupKey)) return state;

  const newCollapsed = new Set(state.collapsedGroupKeys);
  newCollapsed.delete(targetGroup.groupKey);

  return {
    ...state,
    collapsedGroupKeys: newCollapsed,
    groups: state.groups.map((g) =>
      g.groupKey === targetGroup.groupKey ? { ...g, isExpanded: true } : g
    ),
  };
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
    previous.sizeBytes === next.sizeBytes &&
    previous.updatedAtEpochMillis === next.updatedAtEpochMillis &&
    previous.workspacePath === next.workspacePath &&
    previous.workspaceName === next.workspaceName &&
    previous.sourceType === next.sourceType &&
    previous.sourceInferred === next.sourceInferred &&
    previous.sourceDetectionIncomplete === next.sourceDetectionIncomplete &&
    previous.sourceUnknown === next.sourceUnknown &&
    JSON.stringify(previous.sourceHosts) === JSON.stringify(next.sourceHosts) &&
    JSON.stringify(previous.sourceInferredHosts) === JSON.stringify(next.sourceInferredHosts) &&
    JSON.stringify(previous.workspacePaths) === JSON.stringify(next.workspacePaths) &&
    previous.hostDetail === next.hostDetail &&
    previous.directoryPath === next.directoryPath &&
    previous.isSubagent === next.isSubagent &&
    previous.isAbnormal === next.isAbnormal &&
    previous.isEmpty === next.isEmpty &&
    previous.isPinned === next.isPinned
  );
}

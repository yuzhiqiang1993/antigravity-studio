package com.yuzhiqiang.antigravity.session.ui.presentation

import com.yuzhiqiang.antigravity.i18n.currentStrings
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import com.yuzhiqiang.antigravity.session.domain.model.*
import java.io.File

/**
 * 会话多维过滤、排序与工作区分组算法组件（纯函数式、零状态）。
 */
object SessionFilterAndSorter {

    data class SourceCounts(
        val ideCount: Int,
        val appCount: Int,
        val cliCount: Int,
        val vscodeCount: Int,
        val intellijCount: Int,
        val androidStudioCount: Int,
        val xcodeCount: Int,
        val jetbrainsCount: Int,
        val zedCount: Int
    )

    fun computeSourceCounts(sessions: List<SessionSummary>): SourceCounts {
        var ide = 0
        var app = 0
        var cli = 0
        var vscode = 0
        var intellij = 0
        var androidStudio = 0
        var xcode = 0
        var jetbrains = 0
        var zed = 0
        for (s in sessions) {
            when (s.sourceType) {
                SessionSourceType.IDE -> ide++
                SessionSourceType.STANDALONE_APP -> app++
                SessionSourceType.CLI -> cli++
                SessionSourceType.VSCODE -> vscode++
                @Suppress("DEPRECATION")
                SessionSourceType.VSCODE_EXTENSION -> vscode++
                SessionSourceType.INTELLIJ_IDEA -> intellij++
                SessionSourceType.ANDROID_STUDIO -> androidStudio++
                SessionSourceType.XCODE -> xcode++
                SessionSourceType.JETBRAINS -> jetbrains++
                SessionSourceType.ZED -> zed++
            }
        }
        return SourceCounts(
            ideCount = ide,
            appCount = app,
            cliCount = cli,
            vscodeCount = vscode,
            intellijCount = intellij,
            androidStudioCount = androidStudio,
            xcodeCount = xcode,
            jetbrainsCount = jetbrains,
            zedCount = zed
        )
    }

    /**
     * 根据来源、工作区、搜索关键字与清理规则过滤并排序会话列表
     */
    fun applyFilterAndSort(
        sessions: List<SessionSummary>,
        activeSource: SessionSourceType?,
        filter: SessionFilter
    ): List<SessionSummary> {
        val query = filter.query.trim()
        val now = System.currentTimeMillis()
        val rule = filter.cleanupRule
        val selectedWs = filter.selectedWorkspace
        val cleanFilterWs = if (!selectedWs.isNullOrBlank()) {
            WorkspacePathUtils.sanitizeWorkspacePath(selectedWs)
        } else null

        val filtered = sessions.filter { session ->
            // 1. 来源分栏过滤 (null 代表全部)
            if (activeSource != null) {
                val matchesSource = if (activeSource == SessionSourceType.VSCODE) {
                    session.sourceType == SessionSourceType.VSCODE || @Suppress("DEPRECATION") (session.sourceType == SessionSourceType.VSCODE_EXTENSION)
                } else {
                    session.sourceType == activeSource
                }
                if (!matchesSource) return@filter false
            }

            // 2. 指定工作区过滤
            if (cleanFilterWs != null) {
                val matchesPrimary = WorkspacePathUtils.sanitizeWorkspacePath(session.workspacePath) == cleanFilterWs
                val matchesAny = session.workspacePaths.any { WorkspacePathUtils.sanitizeWorkspacePath(it) == cleanFilterWs }
                if (!matchesPrimary && !matchesAny) return@filter false
            }

            // 3. 关键字搜索匹配 (零临时字符串分配)
            val matchQuery = query.isEmpty() ||
                    session.title.contains(query, ignoreCase = true) ||
                    session.workspacePath.contains(query, ignoreCase = true) ||
                    session.workspaceName.contains(query, ignoreCase = true) ||
                    session.id.contains(query, ignoreCase = true)

            if (!matchQuery) return@filter false

            // 4. 自定义清理规则过滤
            if (rule.isCustomActive) {
                var matchesAnyRule = false
                if (rule.inactiveDaysEnabled) {
                    val days = (now - session.updatedAtEpochMillis) / 86_400_000L
                    if (days >= rule.inactiveDays) matchesAnyRule = true
                }
                if (rule.lowInteractionEnabled) {
                    if (session.stepCount <= rule.maxInteractions) matchesAnyRule = true
                }
                if (rule.abnormalEnabled) {
                    if (session.isAbnormal) matchesAnyRule = true
                }
                if (!matchesAnyRule) return@filter false
            }

            true
        }

        // 排序规则
        return filtered.sortedWith { a, b ->
            if (a.isPinned != b.isPinned) {
                if (a.isPinned) -1 else 1
            } else {
                when (filter.sortOrder) {
                    SessionSortOrder.RECENT -> b.updatedAtEpochMillis.compareTo(a.updatedAtEpochMillis)
                    SessionSortOrder.INTERACTIONS -> b.stepCount.compareTo(a.stepCount)
                    SessionSortOrder.TITLE -> a.title.compareTo(b.title, ignoreCase = true)
                }
            }
        }
    }

    /**
     * 计算并生成按物理工作区归类分组的结构树
     */
    fun computeGroups(
        sessions: List<SessionSummary>,
        collapsedKeys: Set<String>,
        isSearching: Boolean
    ): List<SessionGroup> {
        val map = linkedMapOf<String, MutableList<SessionSummary>>()
        for (s in sessions) {
            val key = WorkspacePathUtils.normalizeWorkspaceKey(s.workspacePath)
            map.getPut(key) { mutableListOf() }.add(s)
        }

        val s = currentStrings()
        return map.map { (key, items) ->
            val label = if (key == WorkspacePathUtils.UNCATEGORIZED_WORKSPACE_KEY || key == "未归类工作区") {
                s.sessionsUncategorizedWorkspace
            } else {
                File(key).name.ifBlank { key }
            }
            val totalSize = items.sumOf { it.sizeBytes }
            val isExpanded = isSearching || (key !in collapsedKeys)
            SessionGroup(
                groupKey = key,
                label = label,
                fullPath = key,
                items = items,
                totalSizeBytes = totalSize,
                isExpanded = isExpanded
            )
        }
    }

    private inline fun <K, V> MutableMap<K, V>.getPut(key: K, defaultValue: () -> V): V {
        return get(key) ?: defaultValue().also { put(key, it) }
    }

    fun updateWithSessions(state: SessionUiState, rawSessions: List<SessionSummary>): SessionUiState {
        val mainSessions = rawSessions.filterNot { it.isSubagent }
        val counts = computeSourceCounts(mainSessions)
        val filtered = applyFilterAndSort(mainSessions, state.activeSourceTab, state.currentFilter)
        val isSearching = state.currentFilter.query.isNotBlank()
        val groups = if (state.currentFilter.groupByPath) {
            computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
        } else emptyList()

        val activeUpdated = if (state.activeSession != null) {
            rawSessions.find { it.id == state.activeSession.id }
        } else null

        val detailUpdated = if (activeUpdated != null && state.activeSessionDetail != null && state.activeSessionDetail.summary.id == activeUpdated.id) {
            withLatestMetadata(state.activeSessionDetail, activeUpdated)
        } else if (activeUpdated == null) {
            null
        } else {
            state.activeSessionDetail
        }

        return state.copy(
            ideCount = counts.ideCount,
            appCount = counts.appCount,
            cliCount = counts.cliCount,
            vscodeCount = counts.vscodeCount,
            intellijCount = counts.intellijCount,
            androidStudioCount = counts.androidStudioCount,
            xcodeCount = counts.xcodeCount,
            jetbrainsCount = counts.jetbrainsCount,
            zedCount = counts.zedCount,
            extensionCount = counts.vscodeCount,
            sessions = mainSessions,
            filteredSessions = filtered,
            groups = groups,
            activeSession = activeUpdated,
            activeSessionDetail = detailUpdated
        )
    }

    fun updateFilter(
        state: SessionUiState,
        newFilter: SessionFilter,
        newSourceTab: SessionSourceType? = state.activeSourceTab,
        clearSelection: Boolean = false
    ): SessionUiState {
        val filtered = applyFilterAndSort(state.sessions, newSourceTab, newFilter)
        val isSearching = newFilter.query.isNotBlank()
        val groups = if (newFilter.groupByPath) {
            computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
        } else emptyList()

        return state.copy(
            activeSourceTab = newSourceTab,
            currentFilter = newFilter,
            filteredSessions = filtered,
            groups = groups,
            selectedSessionIds = if (clearSelection) emptySet() else state.selectedSessionIds
        )
    }

    fun toggleGroupExpanded(state: SessionUiState, groupKey: String): SessionUiState {
        val updated = state.collapsedGroupKeys.toMutableSet()
        if (groupKey in updated) updated.remove(groupKey) else updated.add(groupKey)
        val isSearching = state.currentFilter.query.isNotBlank()
        val newGroups = state.groups.map {
            if (it.groupKey == groupKey) it.copy(isExpanded = isSearching || (it.groupKey !in updated)) else it
        }
        return state.copy(
            collapsedGroupKeys = updated,
            expandedGroupKeys = newGroups.filter { it.isExpanded }.map { it.groupKey }.toSet(),
            groups = newGroups
        )
    }

    fun toggleAllGroupsExpanded(state: SessionUiState): SessionUiState {
        if (state.groups.isEmpty()) return state
        val allExpanded = state.groups.all { it.isExpanded }
        val newCollapsed = if (allExpanded) state.groups.map { it.groupKey }.toSet() else emptySet()
        val isSearching = state.currentFilter.query.isNotBlank()
        val newGroups = state.groups.map {
            it.copy(isExpanded = isSearching || (it.groupKey !in newCollapsed))
        }
        return state.copy(
            collapsedGroupKeys = newCollapsed,
            expandedGroupKeys = newGroups.filter { it.isExpanded }.map { it.groupKey }.toSet(),
            groups = newGroups
        )
    }

    fun toggleSelectGroup(state: SessionUiState, groupKey: String): SessionUiState {
        val targetGroup = state.groups.find { it.groupKey == groupKey } ?: return state
        val groupSessionIds = targetGroup.items.map { it.id }.toSet()
        val allSelected = groupSessionIds.isNotEmpty() && state.selectedSessionIds.containsAll(groupSessionIds)
        val updatedSelected = state.selectedSessionIds.toMutableSet()
        if (allSelected) {
            updatedSelected.removeAll(groupSessionIds)
        } else {
            updatedSelected.addAll(groupSessionIds)
        }
        return state.copy(selectedSessionIds = updatedSelected)
    }

    fun toggleSelectSession(state: SessionUiState, sessionId: String): SessionUiState {
        val set = state.selectedSessionIds.toMutableSet()
        if (sessionId in set) set.remove(sessionId) else set.add(sessionId)
        return state.copy(selectedSessionIds = set)
    }

    fun toggleSelectAllVisible(state: SessionUiState): SessionUiState {
        val visibleIds = state.filteredSessions.map { it.id }.toSet()
        val allSelected = visibleIds.isNotEmpty() && state.selectedSessionIds.containsAll(visibleIds)
        return state.copy(selectedSessionIds = if (allSelected) emptySet() else visibleIds)
    }

    fun expandGroupForSession(state: SessionUiState, sessionId: String): SessionUiState {
        val targetGroupKey = state.groups.find { g -> g.items.any { it.id == sessionId } }?.groupKey
        return if (targetGroupKey != null && targetGroupKey in state.collapsedGroupKeys) {
            state.copy(
                collapsedGroupKeys = state.collapsedGroupKeys - targetGroupKey,
                groups = state.groups.map { if (it.groupKey == targetGroupKey) it.copy(isExpanded = true) else it }
            )
        } else state
    }

    fun withLatestMetadata(detail: SessionDetail, latest: SessionSummary?): SessionDetail {
        if (latest == null || latest.id != detail.summary.id) return detail
        return detail.copy(summary = latest.copy(
            updatedAtEpochMillis = detail.summary.updatedAtEpochMillis,
            stepCount = detail.summary.stepCount
        ))
    }
}

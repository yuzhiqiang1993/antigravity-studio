package com.yuzhiqiang.antigravity.session.ui.presentation

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.i18n.currentStrings
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import com.yuzhiqiang.antigravity.session.domain.model.*
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.util.concurrent.atomic.AtomicInteger

/**
 * 会话管理模块 MVI 状态机与协调 Delegate。
 */
class SessionDelegate(
    private val scope: CoroutineScope,
    private val sessionRepository: SessionRepository,
    private val dispatchers: AppDispatchers
) {

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    private val _uiState = MutableStateFlow(SessionUiState())
    val uiState: StateFlow<SessionUiState> = _uiState.asStateFlow()

    private var detailLoadingJob: Job? = null
    private var refreshJob: Job? = null
    private var autoRefreshJob: Job? = null
    private val refreshSequence = AtomicInteger(0)
    private val sessionGeneration = AtomicInteger(0)
    private val searchQueryFlow = MutableStateFlow("")

    init {
        startAutoRefresh(_uiState.value.autoRefreshIntervalSeconds)

        scope.launch(dispatchers.default) {
            sessionRepository.sessionsFlow.collect { rawSessions ->
                _uiState.update { state ->
                    val mainSessions = rawSessions.filterNot { it.isSubagent }
                    val ideCount = mainSessions.count { it.sourceType == SessionSourceType.IDE }
                    val appCount = mainSessions.count { it.sourceType == SessionSourceType.STANDALONE_APP }
                    val cliCount = mainSessions.count { it.sourceType == SessionSourceType.CLI }
                    val vscodeCount = mainSessions.count {
                        it.sourceType == SessionSourceType.VSCODE || @Suppress("DEPRECATION") (it.sourceType == SessionSourceType.VSCODE_EXTENSION)
                    }
                    val intellijCount = mainSessions.count { it.sourceType == SessionSourceType.INTELLIJ_IDEA }
                    val androidStudioCount = mainSessions.count { it.sourceType == SessionSourceType.ANDROID_STUDIO }
                    val xcodeCount = mainSessions.count { it.sourceType == SessionSourceType.XCODE }
                    val zedCount = mainSessions.count { it.sourceType == SessionSourceType.ZED }
                    val jetbrainsCount = mainSessions.count { it.sourceType == SessionSourceType.JETBRAINS }

                    val filtered = applyFilterAndSort(mainSessions, state.activeSourceTab, state.currentFilter)
                    val isSearching = state.currentFilter.query.isNotBlank()
                    val groups = if (state.currentFilter.groupByPath) {
                        computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
                    } else emptyList()

                    val activeUpdated = if (state.activeSession != null) {
                        rawSessions.find { it.id == state.activeSession.id }
                    } else null

                    val detailUpdated = if (activeUpdated != null && state.activeSessionDetail != null && state.activeSessionDetail.summary.id == activeUpdated.id) {
                        state.activeSessionDetail.withLatestMetadata(activeUpdated)
                    } else if (activeUpdated == null) {
                        null
                    } else {
                        state.activeSessionDetail
                    }

                    state.copy(
                        ideCount = ideCount,
                        appCount = appCount,
                        cliCount = cliCount,
                        vscodeCount = vscodeCount,
                        intellijCount = intellijCount,
                        androidStudioCount = androidStudioCount,
                        xcodeCount = xcodeCount,
                        jetbrainsCount = jetbrainsCount,
                        zedCount = zedCount,
                        extensionCount = vscodeCount,
                        sessions = mainSessions,
                        filteredSessions = filtered,
                        groups = groups,
                        activeSession = activeUpdated,
                        activeSessionDetail = detailUpdated
                    )
                }
            }
        }

        @OptIn(kotlinx.coroutines.FlowPreview::class)
        scope.launch(dispatchers.default) {
            searchQueryFlow
                .debounce(200L)
                .collect { debouncedQuery ->
                    _uiState.update { state ->
                        val newFilter = state.currentFilter.copy(query = debouncedQuery)
                        val filtered = applyFilterAndSort(state.sessions, state.activeSourceTab, newFilter)
                        val isSearching = debouncedQuery.isNotBlank()
                        val groups = if (newFilter.groupByPath) {
                            computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
                        } else emptyList()

                        state.copy(
                            currentFilter = newFilter,
                            filteredSessions = filtered,
                            groups = groups,
                            selectedSessionIds = emptySet()
                        )
                    }
                }
        }
    }

    fun onIntent(intent: SessionIntent) {
        when (intent) {
            is SessionIntent.Refresh -> refresh(intent.force, isSilent = false)
            is SessionIntent.SetAutoRefreshInterval -> setAutoRefreshInterval(intent.seconds)
            is SessionIntent.SwitchSourceTab -> switchSourceTab(intent.sourceType)
            is SessionIntent.SetWorkspaceFilter -> setWorkspaceFilter(intent.workspacePath)
            is SessionIntent.ToggleGroupByPath -> toggleGroupByPath()
            is SessionIntent.ToggleAllGroupsExpanded -> toggleAllGroupsExpanded()
            is SessionIntent.ToggleGroupExpanded -> toggleGroupExpanded(intent.groupKey)
            is SessionIntent.ToggleSelectGroup -> toggleSelectGroup(intent.groupKey)
            is SessionIntent.SetSortOrder -> setSortOrder(intent.sortOrder)
            is SessionIntent.UpdateCleanupRule -> updateCleanupRule(intent.rule)
            is SessionIntent.ResetCleanupRule -> resetCleanupRule()
            is SessionIntent.SelectSession -> selectSession(intent.sessionId)
            is SessionIntent.LoadMoreMessages -> loadMoreMessages(intent.limit)
            is SessionIntent.SearchQueryChanged -> searchQueryChanged(intent.query)
            is SessionIntent.ToggleBatchMode -> toggleBatchMode()
            is SessionIntent.ToggleSelectSession -> toggleSelectSession(intent.sessionId)
            is SessionIntent.ToggleSelectAllVisible -> toggleSelectAllVisible()
            is SessionIntent.ClearSelection -> clearSelection()
            is SessionIntent.ConfirmDeleteSessions -> confirmDeleteSessions(intent.sessionIds)
            is SessionIntent.RenameSession -> renameSession(intent.sessionId, intent.newTitle)
            is SessionIntent.MoveWorkspace -> moveWorkspace(intent.sessionId, intent.newWorkspacePath)
            is SessionIntent.BatchMoveWorkspace -> batchMoveWorkspace(intent.sessionIds, intent.newWorkspacePath)
            is SessionIntent.SuggestAiTitle -> suggestAiTitle(intent.sessionId, intent.allowCloud)
            is SessionIntent.TogglePin -> togglePin(intent.sessionId)
            is SessionIntent.CopySessionId -> copySessionId(intent.sessionId)
            is SessionIntent.FixConversations -> fixConversations()
        }
    }

    private fun startAutoRefresh(intervalSeconds: Int) {
        autoRefreshJob?.cancel()
        if (intervalSeconds <= 0) return
        autoRefreshJob = scope.launch(dispatchers.io) {
            while (isActive) {
                delay(intervalSeconds * 1000L)
                refresh(force = false, isSilent = true)
            }
        }
    }

    private fun setAutoRefreshInterval(seconds: Int) {
        val safeSeconds = seconds.coerceAtLeast(0)
        _uiState.update { it.copy(autoRefreshIntervalSeconds = safeSeconds) }
        startAutoRefresh(safeSeconds)
    }

    private fun refresh(force: Boolean, isSilent: Boolean = false) {
        refreshJob?.cancel()
        val currentSeq = refreshSequence.incrementAndGet()
        if (!isSilent) {
            _uiState.update { it.copy(isScanning = true, errorMessage = null) }
        }
        refreshJob = scope.launch(dispatchers.io) {
            val syncResult = sessionRepository.syncSessions(force)
            if (currentSeq != refreshSequence.get() || !isActive) return@launch

            val workspaces = sessionRepository.getAvailableWorkspaces()
            if (currentSeq != refreshSequence.get() || !isActive) return@launch

            val syncedSessions = sessionRepository.sessionsFlow.first()
            if (currentSeq != refreshSequence.get() || !isActive) return@launch

            // 若当前右侧主舞台有活跃选中的会话，且底层步数或更新时间发生变化，静默同步刷新其详情
            val currentGen = sessionGeneration.get()
            val currentActiveId = _uiState.value.activeSession?.id
            if (currentActiveId != null) {
                val updatedSummary = syncedSessions.find { it.id == currentActiveId }
                val currentDetail = _uiState.value.activeSessionDetail
                if (updatedSummary != null && currentDetail?.summary?.id == currentActiveId &&
                    (updatedSummary.updatedAtEpochMillis != currentDetail.summary.updatedAtEpochMillis || updatedSummary.stepCount != currentDetail.summary.stepCount)
                ) {
                    sessionRepository.getSessionDetail(currentActiveId).onSuccess { freshDetail ->
                        if (currentSeq == refreshSequence.get() && isActive) {
                            _uiState.update { state ->
                                if (currentGen == sessionGeneration.get() && state.activeSession?.id == currentActiveId) {
                                    state.copy(
                                        activeSessionDetail = freshDetail.withLatestMetadata(state.activeSession),
                                        hasMoreMessages = freshDetail.hasMoreSteps,
                                        isLoadingMoreMessages = false
                                    )
                                } else state
                            }
                        }
                    }
                }
            }

           if (currentSeq != refreshSequence.get() || !isActive) return@launch
           _uiState.update { state ->
               state.copy(
                   isScanning = if (isSilent) state.isScanning else false,
                    currentTimeEpochMillis = if (isSilent) state.currentTimeEpochMillis else System.currentTimeMillis(),
                   availableWorkspaces = workspaces,
                   errorMessage = syncResult.exceptionOrNull()?.message
               )
           }
        }
    }

    private fun switchSourceTab(sourceType: SessionSourceType?) {
        detailLoadingJob?.cancel()
        detailLoadingJob = null
        sessionGeneration.incrementAndGet()

        _uiState.update { state ->
            val newFilter = state.currentFilter.copy(sourceType = sourceType)
            val filtered = applyFilterAndSort(state.sessions, sourceType, newFilter)
            val isSearching = newFilter.query.isNotBlank()
            val groups = if (newFilter.groupByPath) {
                computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
            } else emptyList()

            state.copy(
                activeSourceTab = sourceType,
                currentFilter = newFilter,
                filteredSessions = filtered,
                groups = groups,
                activeSession = null,
                activeSessionDetail = null,
                isDetailLoading = false,
                selectedSessionIds = emptySet(),
                isSelectionMode = false
            )
        }
    }

    private fun setWorkspaceFilter(workspacePath: String?) {
        _uiState.update { state ->
            val newFilter = state.currentFilter.copy(selectedWorkspace = workspacePath)
            val filtered = applyFilterAndSort(state.sessions, state.activeSourceTab, newFilter)
            val isSearching = newFilter.query.isNotBlank()
            val groups = if (newFilter.groupByPath) {
                computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
            } else emptyList()
            state.copy(
                currentFilter = newFilter,
                filteredSessions = filtered,
                groups = groups
            )
        }
    }

    private fun toggleGroupByPath() {
        _uiState.update { state ->
            val newGroupByPath = !state.currentFilter.groupByPath
            val newFilter = state.currentFilter.copy(groupByPath = newGroupByPath)
            val isSearching = newFilter.query.isNotBlank()
            val groups = if (newGroupByPath) {
                computeGroups(state.filteredSessions, state.collapsedGroupKeys, isSearching = isSearching)
            } else emptyList()
            state.copy(
                currentFilter = newFilter,
                groups = groups
            )
        }
    }

    private fun toggleGroupExpanded(groupKey: String) {
        _uiState.update { state ->
            val updated = state.collapsedGroupKeys.toMutableSet()
            if (groupKey in updated) updated.remove(groupKey) else updated.add(groupKey)
            val isSearching = state.currentFilter.query.isNotBlank()
            val newGroups = state.groups.map {
                if (it.groupKey == groupKey) it.copy(isExpanded = isSearching || (it.groupKey !in updated)) else it
            }
            state.copy(
                collapsedGroupKeys = updated,
                expandedGroupKeys = newGroups.filter { it.isExpanded }.map { it.groupKey }.toSet(),
                groups = newGroups
            )
        }
    }

    private fun toggleAllGroupsExpanded() {
        _uiState.update { state ->
            if (state.groups.isEmpty()) return@update state
            val allExpanded = state.groups.all { it.isExpanded }
            val newCollapsed = if (allExpanded) {
                state.groups.map { it.groupKey }.toSet()
            } else {
                emptySet()
            }
            val isSearching = state.currentFilter.query.isNotBlank()
            val newGroups = state.groups.map {
                it.copy(isExpanded = isSearching || (it.groupKey !in newCollapsed))
            }
            state.copy(
                collapsedGroupKeys = newCollapsed,
                expandedGroupKeys = newGroups.filter { it.isExpanded }.map { it.groupKey }.toSet(),
                groups = newGroups
            )
        }
    }

    private fun toggleSelectGroup(groupKey: String) {
        _uiState.update { state ->
            val targetGroup = state.groups.find { it.groupKey == groupKey } ?: return@update state
            val groupSessionIds = targetGroup.items.map { it.id }.toSet()
            val allSelected = groupSessionIds.isNotEmpty() && state.selectedSessionIds.containsAll(groupSessionIds)

            val updatedSelected = state.selectedSessionIds.toMutableSet()
            if (allSelected) {
                updatedSelected.removeAll(groupSessionIds)
            } else {
                updatedSelected.addAll(groupSessionIds)
            }

            state.copy(selectedSessionIds = updatedSelected)
        }
    }

    private fun setSortOrder(sortOrder: SessionSortOrder) {
        _uiState.update { state ->
            val newFilter = state.currentFilter.copy(sortOrder = sortOrder)
            val filtered = applyFilterAndSort(state.sessions, state.activeSourceTab, newFilter)
            val isSearching = newFilter.query.isNotBlank()
            val groups = if (newFilter.groupByPath) {
                computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
            } else emptyList()
            state.copy(
                currentFilter = newFilter,
                filteredSessions = filtered,
                groups = groups
            )
        }
    }

    private fun updateCleanupRule(rule: SessionCleanupRule) {
        _uiState.update { state ->
            val newFilter = state.currentFilter.copy(cleanupRule = rule)
            val filtered = applyFilterAndSort(state.sessions, state.activeSourceTab, newFilter)
            val isSearching = newFilter.query.isNotBlank()
            val groups = if (newFilter.groupByPath) {
                computeGroups(filtered, state.collapsedGroupKeys, isSearching = isSearching)
            } else emptyList()
            state.copy(
                currentFilter = newFilter,
                filteredSessions = filtered,
                groups = groups
            )
        }
    }

    private fun resetCleanupRule() {
        updateCleanupRule(SessionCleanupRule())
    }

    private fun searchQueryChanged(query: String) {
        _uiState.update { state ->
            val newFilter = state.currentFilter.copy(query = query)
            if (query.isBlank()) {
                val filtered = applyFilterAndSort(state.sessions, state.activeSourceTab, newFilter)
                val groups = if (newFilter.groupByPath) {
                    computeGroups(filtered, state.collapsedGroupKeys, isSearching = false)
                } else emptyList()
                state.copy(
                    currentFilter = newFilter,
                    filteredSessions = filtered,
                    groups = groups,
                    selectedSessionIds = emptySet()
                )
            } else {
                state.copy(
                    currentFilter = newFilter,
                    selectedSessionIds = emptySet() // 搜索变更时清理选中项，杜绝跨过滤误删
                )
            }
        }
        searchQueryFlow.value = query
    }

    private fun selectSession(sessionId: String?) {
        val currentGen = sessionGeneration.incrementAndGet()
        detailLoadingJob?.cancel()

        if (sessionId == null) {
            _uiState.update {
                it.copy(
                    activeSession = null,
                    activeSessionDetail = null,
                    isDetailLoading = false,
                    hasMoreMessages = false
                )
            }
            return
        }

        val targetSummary = _uiState.value.sessions.find { it.id == sessionId }
        if (targetSummary != null) {
            // 如果目标会话被当前的宿主 Tab 或检索条件过滤，自动重置以确保其可见展示
            val currentSourceTab = _uiState.value.activeSourceTab
            val needResetSource = currentSourceTab != null && currentSourceTab != targetSummary.sourceType
            val currentQuery = searchQueryFlow.value
            val needResetQuery = currentQuery.isNotBlank() &&
                    !targetSummary.title.contains(currentQuery, ignoreCase = true) &&
                    !targetSummary.id.contains(currentQuery, ignoreCase = true)

            if (needResetSource || needResetQuery) {
                if (needResetQuery) searchQueryFlow.value = ""
                if (needResetSource) {
                    _uiState.update { it.copy(activeSourceTab = null) }
                }
            }

            // 若在分组模式下且该分组折叠，自动展开该分组
            val targetGroupKey = _uiState.value.groups.find { g -> g.items.any { it.id == sessionId } }?.groupKey
            if (targetGroupKey != null && targetGroupKey in _uiState.value.collapsedGroupKeys) {
                _uiState.update { state ->
                    state.copy(
                        collapsedGroupKeys = state.collapsedGroupKeys - targetGroupKey,
                        groups = state.groups.map { g ->
                            if (g.groupKey == targetGroupKey) g.copy(isExpanded = true) else g
                        }
                    )
                }
            }
        }

        _uiState.update {
            it.copy(
                activeSession = targetSummary ?: it.activeSession,
                activeSessionDetail = null,
                isDetailLoading = true,
                isLoadingMoreMessages = false,
                errorMessage = null
            )
        }

        detailLoadingJob = scope.launch(dispatchers.io) {
            try {
                if (currentGen != sessionGeneration.get() || !isActive) return@launch
                val detailResult = sessionRepository.getSessionDetail(sessionId)
                if (currentGen != sessionGeneration.get() || !isActive) return@launch

                detailResult.onSuccess { detail ->
                    _uiState.update { state ->
                        if (currentGen != sessionGeneration.get()) return@update state
                        val latestSummary = state.sessions.find { it.id == sessionId } ?: detail.summary
                        state.copy(
                            activeSession = latestSummary,
                            activeSessionDetail = detail.withLatestMetadata(latestSummary),
                            isDetailLoading = false,
                            hasMoreMessages = detail.hasMoreSteps
                        )
                    }
                }.onFailure { error ->
                    if (error is CancellationException) return@onFailure
                    _uiState.update { it.copy(isDetailLoading = false, errorMessage = error.message) }
                }
            } finally {
                withContext(NonCancellable) {
                    if (currentGen == sessionGeneration.get()) {
                        _uiState.update { if (it.isDetailLoading) it.copy(isDetailLoading = false) else it }
                    }
                }
            }
        }
    }

    private fun loadMoreMessages(limit: Int) {
        val active = _uiState.value.activeSessionDetail ?: return
        if (_uiState.value.isLoadingMoreMessages || !active.hasMoreSteps) return

        val currentGen = sessionGeneration.get()
        _uiState.update { it.copy(isLoadingMoreMessages = true) }
        scope.launch(dispatchers.io) {
            val offset = active.messages.size
            val pagedResult = sessionRepository.loadMessagesPaged(active.summary.id, offset = offset, limit = limit)
            _uiState.update { state ->
                val current = state.activeSessionDetail
                if (currentGen != sessionGeneration.get() || current?.summary?.id != active.summary.id ||
                    current.messages !== active.messages
                ) {
                    state
                } else {
                    val newMessages = pagedResult.getOrDefault(emptyList())
                    val updatedMessages = current.messages + newMessages
                    state.copy(
                        isLoadingMoreMessages = false,
                        hasMoreMessages = newMessages.size >= limit,
                        activeSessionDetail = current.copy(
                            messages = updatedMessages,
                            hasMoreSteps = newMessages.size >= limit
                        )
                    )
                }
            }
        }
    }

    private fun toggleBatchMode() {
        _uiState.update { state ->
            val next = !state.isSelectionMode
            state.copy(
                isSelectionMode = next,
                selectedSessionIds = if (!next) emptySet() else state.selectedSessionIds
            )
        }
    }

    private fun toggleSelectSession(sessionId: String) {
        _uiState.update { state ->
            val set = state.selectedSessionIds.toMutableSet()
            if (sessionId in set) set.remove(sessionId) else set.add(sessionId)
            state.copy(selectedSessionIds = set)
        }
    }

    private fun toggleSelectAllVisible() {
        _uiState.update { state ->
            val visibleIds = state.filteredSessions.map { it.id }.toSet()
            val allSelected = visibleIds.isNotEmpty() && state.selectedSessionIds.containsAll(visibleIds)
            val newSelected = if (allSelected) emptySet() else visibleIds
            state.copy(selectedSessionIds = newSelected)
        }
    }

    private fun clearSelection() {
        _uiState.update { it.copy(selectedSessionIds = emptySet(), isSelectionMode = false) }
    }

    private fun confirmDeleteSessions(sessionIds: List<String>) {
        if (sessionIds.isEmpty()) return
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val deleteResult = sessionRepository.deleteSessions(sessionIds)
            deleteResult.onSuccess { deleted ->
                if (deleted.isNotEmpty()) {
                    showNotice(s.sessionsDeleteSuccess(deleted.size), NoticeKind.INFO)
                    clearSelection()
                    if (_uiState.value.activeSession?.id in deleted) {
                        selectSession(null)
                    }
                } else {
                    showNotice(s.sessionsDeleteFailed(s.sessionsUnknownError), NoticeKind.ERROR)
                }
            }.onFailure {
                showNotice(s.sessionsDeleteFailed(it.message ?: ""), NoticeKind.ERROR)
            }
        }
    }

    private fun renameSession(sessionId: String, newTitle: String) {
        val trimmed = newTitle.trim()
        if (trimmed.isBlank()) return

        val oldState = _uiState.value
        val oldSession = oldState.sessions.find { it.id == sessionId } ?: return
        val oldTitle = oldSession.title
        if (oldTitle == trimmed) return

        // 1. 0ms 立即执行前端乐观更新 (Optimistic UI Update)
        _uiState.update { applySessionTransform(it, sessionId) { session -> session.copy(title = trimmed) } }

        // 2. 后台异步执行持久化写盘与物理同步，失败时自动回滚
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val result = sessionRepository.renameSession(sessionId, trimmed)
            if (result.isSuccess) {
                showNotice(s.sessionsRenameSuccess(trimmed), NoticeKind.SUCCESS)
            } else {
                _uiState.update { applySessionTransform(it, sessionId) { session -> session.copy(title = oldTitle) } }
                showNotice(s.sessionsRenameFailed, NoticeKind.ERROR)
            }
        }
    }

    private fun moveWorkspace(sessionId: String, newWorkspacePath: String) {
        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        if (cleanPath.isBlank()) return

        val oldState = _uiState.value
        val oldSession = oldState.sessions.find { it.id == sessionId } ?: return
        val oldPath = oldSession.workspacePath
        val oldPaths = oldSession.workspacePaths
        val oldName = oldSession.workspaceName
        val newName = File(cleanPath).name.ifBlank { cleanPath }

        // 1. 0ms 乐观更新
        _uiState.update {
            applySessionTransform(it, sessionId) { session ->
                session.copy(workspacePath = cleanPath, workspacePaths = listOf(cleanPath), workspaceName = newName)
            }
        }

        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val result = sessionRepository.moveSessionWorkspace(sessionId, cleanPath)
            if (result.isSuccess) {
                val workspaces = sessionRepository.getAvailableWorkspaces()
                _uiState.update { it.copy(availableWorkspaces = workspaces) }
                val folderName = File(cleanPath).name.ifBlank { cleanPath }
                showNotice(s.sessionsMoveWorkspaceSuccess(folderName), NoticeKind.SUCCESS)
            } else {
                _uiState.update {
                    applySessionTransform(it, sessionId) { session ->
                        session.copy(workspacePath = oldPath, workspacePaths = oldPaths, workspaceName = oldName)
                    }
                }
                showNotice(s.sessionsMoveWorkspaceFailed, NoticeKind.ERROR)
            }
        }
    }

    private fun SessionDetail.withLatestMetadata(latest: SessionSummary?): SessionDetail {
        if (latest == null || latest.id != summary.id) return this
        // 标题、置顶和工作区即时更新；内容版本只能随消息加载结果前进。
        return copy(summary = latest.copy(
            updatedAtEpochMillis = summary.updatedAtEpochMillis,
            stepCount = summary.stepCount
        ))
    }

    private fun applySessionTransform(
        state: SessionUiState,
        sessionId: String,
        transform: (SessionSummary) -> SessionSummary
    ): SessionUiState {
        val updatedSessions = state.sessions.map { if (it.id == sessionId) transform(it) else it }
        val updatedFiltered = state.filteredSessions.map { if (it.id == sessionId) transform(it) else it }
        val isSearching = state.currentFilter.query.isNotBlank()
        val updatedGroups = if (state.currentFilter.groupByPath) {
            computeGroups(updatedFiltered, state.collapsedGroupKeys, isSearching = isSearching)
        } else emptyList()
        val updatedActive = if (state.activeSession?.id == sessionId) transform(state.activeSession) else state.activeSession
        val updatedDetail = if (state.activeSessionDetail?.summary?.id == sessionId) {
            state.activeSessionDetail.copy(summary = transform(state.activeSessionDetail.summary))
        } else state.activeSessionDetail

        return state.copy(
            sessions = updatedSessions,
            filteredSessions = updatedFiltered,
            groups = updatedGroups,
            activeSession = updatedActive,
            activeSessionDetail = updatedDetail
        )
    }

    private fun batchMoveWorkspace(sessionIds: List<String>, newWorkspacePath: String) {
        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        if (sessionIds.isEmpty() || cleanPath.isBlank()) return
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            var successCount = 0
            for (id in sessionIds) {
                val res = sessionRepository.moveSessionWorkspace(id, cleanPath)
                if (res.isSuccess) successCount++
            }
            val workspaces = sessionRepository.getAvailableWorkspaces()
            _uiState.update {
                it.copy(
                    availableWorkspaces = workspaces,
                    selectedSessionIds = emptySet(),
                    isSelectionMode = false
                )
            }
            val folderName = File(cleanPath).name.ifBlank { cleanPath }
            if (successCount == sessionIds.size) {
                showNotice(s.sessionsBatchMoveSuccess(successCount, folderName), NoticeKind.SUCCESS)
            } else {
                showNotice(s.sessionsBatchMovePartial(successCount, sessionIds.size - successCount), NoticeKind.WARNING)
            }
        }
    }

    private fun suggestAiTitle(sessionId: String, allowCloud: Boolean? = null) {
        _uiState.update {
            it.copy(
                isGeneratingTitleId = sessionId,
                generatingTitleSessionIds = it.generatingTitleSessionIds + sessionId,
                suggestedTitles = it.suggestedTitles - sessionId
            )
        }
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            try {
                val result = sessionRepository.suggestAiTitle(sessionId, allowCloud = allowCloud)
                val newTitle = result.getOrNull()
                if (!newTitle.isNullOrBlank()) {
                    _uiState.update {
                        it.copy(suggestedTitles = it.suggestedTitles + (sessionId to newTitle))
                    }
                    showNotice(s.sessionsAiTitleSuccess(newTitle), NoticeKind.SUCCESS)
                } else {
                    val ex = result.exceptionOrNull()
                    if (ex !is CancellationException) {
                        showNotice(s.sessionsAiTitleFailed(ex?.message ?: s.sessionsUnknownError), NoticeKind.ERROR)
                    }
                }
            } catch (ce: CancellationException) {
                throw ce
            } finally {
                withContext(NonCancellable) {
                    _uiState.update {
                        it.copy(
                            isGeneratingTitleId = if (it.isGeneratingTitleId == sessionId) null else it.isGeneratingTitleId,
                            generatingTitleSessionIds = it.generatingTitleSessionIds - sessionId
                        )
                    }
                }
            }
        }
    }

    private fun togglePin(sessionId: String) {
        scope.launch(dispatchers.io) {
            sessionRepository.togglePin(sessionId)
        }
    }

    private fun copySessionId(sessionId: String) {
        val s = currentStrings()
        val session = _uiState.value.sessions.find { it.id == sessionId }
        val textToCopy = session?.copyText ?: sessionId
        if (copyToClipboard(textToCopy)) {
            showNotice(s.sessionsCopySessionIdSuccess, NoticeKind.SUCCESS)
        }
    }

    private fun fixConversations() {
        _uiState.update { it.copy(isFixing = true) }
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val result = sessionRepository.fixBrokenSessions()
            _uiState.update { it.copy(isFixing = false) }
            if (result.isSuccess) {
                showNotice(s.sessionsFixSuccess(result.getOrNull() ?: 0), NoticeKind.SUCCESS)
            } else {
                showNotice(s.sessionsFixFailed(result.exceptionOrNull()?.message ?: ""), NoticeKind.ERROR)
            }
        }
    }

    private fun applyFilterAndSort(
        sessions: List<SessionSummary>,
        activeSource: SessionSourceType?,
        filter: SessionFilter
    ): List<SessionSummary> {
        val query = filter.query.trim()
        val now = System.currentTimeMillis()
        val rule = filter.cleanupRule
        val cleanFilterWs = if (!filter.selectedWorkspace.isNullOrBlank()) {
            WorkspacePathUtils.sanitizeWorkspacePath(filter.selectedWorkspace)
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
                return@sortedWith if (a.isPinned) -1 else 1
            }
            when (filter.sortOrder) {
                SessionSortOrder.RECENT -> b.updatedAtEpochMillis.compareTo(a.updatedAtEpochMillis)
                SessionSortOrder.INTERACTIONS -> b.stepCount.compareTo(a.stepCount)
                SessionSortOrder.TITLE -> a.title.compareTo(b.title, ignoreCase = true)
            }
        }
    }

    private fun computeGroups(
        sessions: List<SessionSummary>,
        collapsedKeys: Set<String>,
        isSearching: Boolean
    ): List<SessionGroup> {
        val map = linkedMapOf<String, MutableList<SessionSummary>>()
        for (s in sessions) {
            val key = WorkspacePathUtils.normalizeWorkspaceKey(s.workspacePath)
            map.getOrPut(key) { mutableListOf() }.add(s)
        }

        val s = currentStrings()
        return map.map { (key, items) ->
            val label = if (key == WorkspacePathUtils.UNCATEGORIZED_WORKSPACE_KEY || key == "未归类工作区") s.sessionsUncategorizedWorkspace else File(key).name.ifBlank { key }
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
}

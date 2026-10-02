package com.yuzhiqiang.antigravity.ui.session.presentation

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.session.*
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import java.util.concurrent.atomic.AtomicInteger

/**
 * 会话管理模块 MVI 状态机与协调 Delegate。
 * 委托 SessionFilterAndSorter 处理过滤排序算法，委托 SessionBatchActionCoordinator 处理数据变更与乐观回滚。
 */
class SessionDelegate(
    private val scope: CoroutineScope,
    private val sessionService: SessionService,
    private val dispatchers: AppDispatchers,
    platform: DesktopPlatform
) {
    private val _uiState = MutableStateFlow(SessionUiState())
    val uiState: StateFlow<SessionUiState> = _uiState.asStateFlow()

    private var detailLoadingJob: Job? = null
    private var refreshJob: Job? = null
    private val refreshSequence = AtomicInteger(0)
    private val refreshLock = Any()
    private val sessionGeneration = AtomicInteger(0)
    private val searchQueryFlow = MutableStateFlow("")

    private val batchCoordinator = SessionBatchActionCoordinator(
        scope, sessionService, dispatchers, platform, _uiState,
        onClearSelection = { clearSelection() },
        onSelectSession = { selectSession(it) }
    )

    init {
        scope.launch(dispatchers.default) {
            sessionService.autoRefreshInterval.collect { seconds ->
                _uiState.update { it.copy(autoRefreshIntervalSeconds = seconds) }
            }
        }
        scope.launch(dispatchers.io) {
            sessionService.backgroundRefresh.collectLatest { completion ->
                if (completion.revision == 0L) return@collectLatest
                val currentSeq = synchronized(refreshLock) {
                    if (_uiState.value.isScanning) null else refreshSequence.incrementAndGet()
                } ?: return@collectLatest
                try {
                    completeRefresh(completion.errorMessage, isSilent = true, currentSeq)
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (error: Exception) {
                    _uiState.update { if (currentSeq == refreshSequence.get()) it.copy(errorMessage = error.message) else it }
                }
            }
        }
        scope.launch(dispatchers.default) {
            sessionService.sessionsFlow.collect { rawSessions ->
                _uiState.update { SessionFilterAndSorter.updateWithSessions(it, rawSessions) }
            }
        }
        @OptIn(FlowPreview::class)
        scope.launch(dispatchers.default) {
            searchQueryFlow.debounce(200.milliseconds).collect { query ->
                _uiState.update { SessionFilterAndSorter.updateFilter(it, it.currentFilter.copy(query = query), clearSelection = true) }
            }
        }
    }

    fun onIntent(intent: SessionIntent) {
        if (batchCoordinator.handleIntent(intent)) return
        when (intent) {
            is SessionIntent.Refresh -> refresh(intent.force)
            is SessionIntent.SetAutoRefreshInterval -> sessionService.setAutoRefreshInterval(intent.seconds)
            is SessionIntent.SwitchSourceTab -> switchSourceTab(intent.sourceType)
            is SessionIntent.SetWorkspaceFilter -> setWorkspaceFilter(intent.workspacePath)
            is SessionIntent.ToggleGroupByPath -> toggleGroupByPath()
            is SessionIntent.ToggleAllGroupsExpanded -> _uiState.update { SessionFilterAndSorter.toggleAllGroupsExpanded(it) }
            is SessionIntent.ToggleGroupExpanded -> _uiState.update { SessionFilterAndSorter.toggleGroupExpanded(it, intent.groupKey) }
            is SessionIntent.ToggleSelectGroup -> _uiState.update { SessionFilterAndSorter.toggleSelectGroup(it, intent.groupKey) }
            is SessionIntent.SetSortOrder -> setSortOrder(intent.sortOrder)
            is SessionIntent.UpdateCleanupRule -> updateCleanupRule(intent.rule)
            is SessionIntent.ApplyCleanupRuleAndSelect -> applyCleanupRuleAndSelect(intent.rule, intent.selectedIds)
            is SessionIntent.ResetCleanupRule -> updateCleanupRule(SessionCleanupRule())
            is SessionIntent.SelectSession -> selectSession(intent.sessionId)
            is SessionIntent.LoadMoreMessages -> loadMoreMessages(intent.limit)
            is SessionIntent.SearchQueryChanged -> searchQueryChanged(intent.query)
            is SessionIntent.ToggleBatchMode -> toggleBatchMode()
            is SessionIntent.ToggleSelectSession -> _uiState.update { SessionFilterAndSorter.toggleSelectSession(it, intent.sessionId) }
            is SessionIntent.ToggleSelectAllVisible -> _uiState.update { SessionFilterAndSorter.toggleSelectAllVisible(it) }
            is SessionIntent.ClearSelection -> clearSelection()
            else -> Unit
        }
    }

    private fun refresh(force: Boolean) {
        val currentSeq = synchronized(refreshLock) {
            refreshSequence.incrementAndGet().also {
                _uiState.update { it.copy(isScanning = true, errorMessage = null) }
            }
        }
        refreshJob?.cancel()

        refreshJob = scope.launch(dispatchers.io) {
            try {
                val syncResult = sessionService.syncSessions(force)
                (syncResult.exceptionOrNull() as? CancellationException)?.let { throw it }
                completeRefresh(syncResult.exceptionOrNull()?.message, isSilent = false, currentSeq)
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                _uiState.update { if (currentSeq == refreshSequence.get()) it.copy(errorMessage = error.message) else it }
            } finally {
                _uiState.update { if (currentSeq == refreshSequence.get()) it.copy(isScanning = false) else it }
            }
        }
    }

    private suspend fun completeRefresh(errorMessage: String?, isSilent: Boolean, currentSeq: Int) {
        if (currentSeq != refreshSequence.get()) return
        currentCoroutineContext().ensureActive()
        val workspaces = sessionService.getAvailableWorkspaces()
        val syncedSessions = sessionService.sessionsFlow.first()
        if (currentSeq != refreshSequence.get()) return
        currentCoroutineContext().ensureActive()
        syncActiveDetailIfChanged(syncedSessions, currentSeq)
        currentCoroutineContext().ensureActive()
        _uiState.update { state ->
            if (currentSeq != refreshSequence.get()) state else state.copy(
                currentTimeEpochMillis = if (isSilent) state.currentTimeEpochMillis else System.currentTimeMillis(),
                availableWorkspaces = workspaces,
                errorMessage = errorMessage
            )
        }
    }

    private suspend fun syncActiveDetailIfChanged(syncedSessions: List<SessionSummary>, currentSeq: Int) {
        val currentGen = sessionGeneration.get()
        val currentActiveId = _uiState.value.activeSession?.id ?: return
        val updatedSummary = syncedSessions.find { it.id == currentActiveId } ?: return
        val currentDetail = _uiState.value.activeSessionDetail ?: return
        if (currentDetail.summary.id != currentActiveId ||
            (updatedSummary.updatedAtEpochMillis == currentDetail.summary.updatedAtEpochMillis && updatedSummary.stepCount == currentDetail.summary.stepCount)
        ) return

        sessionService.getSessionDetail(currentActiveId).onSuccess { freshDetail ->
            if (currentSeq == refreshSequence.get() && currentGen == sessionGeneration.get()) {
                _uiState.update { state ->
                    if (currentSeq == refreshSequence.get() && currentGen == sessionGeneration.get() && state.activeSession?.id == currentActiveId) {
                        state.copy(
                            activeSessionDetail = SessionFilterAndSorter.withLatestMetadata(freshDetail, state.activeSession),
                            hasMoreMessages = freshDetail.hasMoreSteps,
                            isLoadingMoreMessages = false
                        )
                    } else state
                }
            }
        }
    }

    private fun switchSourceTab(sourceType: SessionSourceType?) {
        detailLoadingJob?.cancel()
        detailLoadingJob = null
        sessionGeneration.incrementAndGet()
        _uiState.update {
            SessionFilterAndSorter.updateFilter(it, it.currentFilter.copy(sourceType = sourceType), newSourceTab = sourceType, clearSelection = true)
                .copy(activeSession = null, activeSessionDetail = null, isDetailLoading = false, isSelectionMode = false)
        }
    }

    private fun setWorkspaceFilter(path: String?) = _uiState.update { SessionFilterAndSorter.updateFilter(it, it.currentFilter.copy(selectedWorkspace = path)) }
    private fun toggleGroupByPath() = _uiState.update { SessionFilterAndSorter.updateFilter(it, it.currentFilter.copy(groupByPath = !it.currentFilter.groupByPath)) }
    private fun setSortOrder(order: SessionSortOrder) = _uiState.update { SessionFilterAndSorter.updateFilter(it, it.currentFilter.copy(sortOrder = order)) }
    private fun updateCleanupRule(rule: SessionCleanupRule) = _uiState.update { SessionFilterAndSorter.updateFilter(it, it.currentFilter.copy(cleanupRule = rule)) }
    private fun applyCleanupRuleAndSelect(rule: SessionCleanupRule, selectedIds: Set<String>) = _uiState.update { state ->
        val updated = SessionFilterAndSorter.updateFilter(state, state.currentFilter.copy(cleanupRule = rule), clearSelection = false)
        updated.copy(
            isSelectionMode = true,
            selectedSessionIds = selectedIds
        )
    }

    private fun searchQueryChanged(query: String) {
        _uiState.update { state ->
            val newFilter = state.currentFilter.copy(query = query)
            if (query.isBlank()) SessionFilterAndSorter.updateFilter(state, newFilter, clearSelection = true)
            else state.copy(currentFilter = newFilter, selectedSessionIds = emptySet())
        }
        searchQueryFlow.value = query
    }

    private fun selectSession(sessionId: String?) {
        val currentGen = sessionGeneration.incrementAndGet()
        detailLoadingJob?.cancel()
        if (sessionId == null) {
            _uiState.update { it.copy(activeSession = null, activeSessionDetail = null, isDetailLoading = false, hasMoreMessages = false) }
            return
        }

        val targetSummary = _uiState.value.sessions.find { it.id == sessionId }
        if (targetSummary != null) {
            val curTab = _uiState.value.activeSourceTab
            val curQuery = searchQueryFlow.value
            if (curTab != null && curTab != targetSummary.sourceType) _uiState.update { it.copy(activeSourceTab = null) }
            if (curQuery.isNotBlank() && !targetSummary.title.contains(curQuery, true) && !targetSummary.id.contains(curQuery, true)) {
                searchQueryFlow.value = ""
            }
            _uiState.update { SessionFilterAndSorter.expandGroupForSession(it, sessionId) }
        }

        _uiState.update {
            it.copy(activeSession = targetSummary ?: it.activeSession, activeSessionDetail = null, isDetailLoading = true, isLoadingMoreMessages = false, errorMessage = null)
        }

        detailLoadingJob = scope.launch(dispatchers.io) {
            try {
                if (currentGen != sessionGeneration.get() || !isActive) return@launch
                val result = sessionService.getSessionDetail(sessionId)
                if (currentGen != sessionGeneration.get() || !isActive) return@launch

                result.onSuccess { detail ->
                    _uiState.update { state ->
                        if (currentGen != sessionGeneration.get()) return@update state
                        val latest = state.sessions.find { it.id == sessionId } ?: detail.summary
                        state.copy(
                            activeSession = latest,
                            activeSessionDetail = SessionFilterAndSorter.withLatestMetadata(detail, latest),
                            isDetailLoading = false,
                            hasMoreMessages = detail.hasMoreSteps
                        )
                    }
                }.onFailure { err ->
                    if (err !is CancellationException) _uiState.update { it.copy(isDetailLoading = false, errorMessage = err.message) }
                }
            } finally {
                withContext(NonCancellable) {
                    if (currentGen == sessionGeneration.get()) _uiState.update { if (it.isDetailLoading) it.copy(isDetailLoading = false) else it }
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
            val paged = sessionService.loadMessagesPaged(active.summary.id, offset, limit).getOrDefault(emptyList())
            _uiState.update { state ->
                val cur = state.activeSessionDetail
                if (currentGen != sessionGeneration.get() || cur?.summary?.id != active.summary.id || cur.messages !== active.messages) state
                else state.copy(
                    isLoadingMoreMessages = false,
                    hasMoreMessages = paged.size >= limit,
                    activeSessionDetail = cur.copy(messages = cur.messages + paged, hasMoreSteps = paged.size >= limit)
                )
            }
        }
    }

    private fun toggleBatchMode() = _uiState.update {
        val next = !it.isSelectionMode
        it.copy(isSelectionMode = next, selectedSessionIds = if (!next) emptySet() else it.selectedSessionIds)
    }

    private fun clearSelection() = _uiState.update { it.copy(selectedSessionIds = emptySet(), isSelectionMode = false) }
}

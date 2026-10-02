package com.yuzhiqiang.antigravity.ui.session.presentation

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.i18n.currentStrings
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.domain.model.session.SessionDetail
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.domain.model.session.copyText
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update

/**
 * 会话批处理与操作协调器：
 * 承载批量删除、移动工作区、会话重命名、AI 标题生成、会话修复的并发调度与乐观更新回滚状态。
 */
class SessionBatchActionCoordinator(
    private val scope: CoroutineScope,
    private val sessionRepository: SessionRepository,
    private val dispatchers: AppDispatchers,
    private val platform: DesktopPlatform,
    private val uiState: MutableStateFlow<SessionUiState>,
    private val onClearSelection: () -> Unit,
    private val onSelectSession: (String?) -> Unit
) {
    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    fun handleIntent(intent: SessionIntent): Boolean = when (intent) {
        is SessionIntent.ConfirmDeleteSessions -> { confirmDeleteSessions(intent.sessionIds); true }
        is SessionIntent.RenameSession -> { renameSession(intent.sessionId, intent.newTitle); true }
        is SessionIntent.MoveWorkspace -> { moveWorkspace(intent.sessionId, intent.newWorkspacePath); true }
        is SessionIntent.BatchMoveWorkspace -> { batchMoveWorkspace(intent.sessionIds, intent.newWorkspacePath); true }
        is SessionIntent.SuggestAiTitle -> { suggestAiTitle(intent.sessionId, intent.languageCode); true }
        is SessionIntent.TogglePin -> { togglePin(intent.sessionId); true }
        is SessionIntent.CopySessionId -> { copySessionId(intent.sessionId); true }
        is SessionIntent.FixConversations -> { fixConversations(); true }
        else -> false
    }

    fun confirmDeleteSessions(sessionIds: List<String>) {
        if (sessionIds.isEmpty()) return
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val deleteResult = sessionRepository.deleteSessions(sessionIds)
            deleteResult.onSuccess { deleted ->
                if (deleted.isNotEmpty()) {
                    showNotice(s.sessionsDeleteSuccess(deleted.size), NoticeKind.INFO)
                    onClearSelection()
                    if (uiState.value.activeSession?.id in deleted) {
                        onSelectSession(null)
                    }
                } else {
                    showNotice(s.sessionsDeleteFailed(s.sessionsUnknownError), NoticeKind.ERROR)
                }
            }.onFailure {
                showNotice(s.sessionsDeleteFailed(it.message ?: ""), NoticeKind.ERROR)
            }
        }
    }

    fun renameSession(sessionId: String, newTitle: String) {
        val trimmed = newTitle.trim()
        if (trimmed.isBlank()) return

        val oldState = uiState.value
        val oldSession = oldState.sessions.find { it.id == sessionId } ?: return
        val oldTitle = oldSession.title
        if (oldTitle == trimmed) return

        // 1. 0ms 立即执行前端乐观更新 (Optimistic UI Update)
        uiState.update { applySessionTransform(it, sessionId) { session -> session.copy(title = trimmed) } }

        // 2. 后台异步执行持久化写盘与物理同步，失败时自动回滚
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val result = sessionRepository.renameSession(sessionId, trimmed)
            if (result.isSuccess) {
                showNotice(s.sessionsRenameSuccess(trimmed), NoticeKind.SUCCESS)
            } else {
                uiState.update { applySessionTransform(it, sessionId) { session -> session.copy(title = oldTitle) } }
                showNotice(s.sessionsRenameFailed, NoticeKind.ERROR)
            }
        }
    }

    fun moveWorkspace(sessionId: String, newWorkspacePath: String) {
        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        if (cleanPath.isBlank()) return

        val oldState = uiState.value
        val oldSession = oldState.sessions.find { it.id == sessionId } ?: return
        val oldPath = oldSession.workspacePath
        val oldPaths = oldSession.workspacePaths
        val oldName = oldSession.workspaceName
        val newName = WorkspacePathUtils.fileName(cleanPath).ifBlank { cleanPath }

        // 1. 0ms 乐观更新
        uiState.update {
            applySessionTransform(it, sessionId) { session ->
                session.copy(workspacePath = cleanPath, workspacePaths = listOf(cleanPath), workspaceName = newName)
            }
        }

        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val result = sessionRepository.moveSessionWorkspace(sessionId, cleanPath)
            if (result.isSuccess) {
                val workspaces = sessionRepository.getAvailableWorkspaces()
                uiState.update { it.copy(availableWorkspaces = workspaces) }
                val folderName = WorkspacePathUtils.fileName(cleanPath).ifBlank { cleanPath }
                showNotice(s.sessionsMoveWorkspaceSuccess(folderName), NoticeKind.SUCCESS)
            } else {
                uiState.update {
                    applySessionTransform(it, sessionId) { session ->
                        session.copy(workspacePath = oldPath, workspacePaths = oldPaths, workspaceName = oldName)
                    }
                }
                showNotice(s.sessionsMoveWorkspaceFailed, NoticeKind.ERROR)
            }
        }
    }

    fun batchMoveWorkspace(sessionIds: List<String>, newWorkspacePath: String) {
        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        if (sessionIds.isEmpty() || cleanPath.isBlank()) return
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val results = coroutineScope {
                sessionIds.map { id ->
                    async {
                        sessionRepository.moveSessionWorkspace(id, cleanPath)
                    }
                }.awaitAll()
            }
            val successCount = results.count { it.isSuccess }
            val workspaces = sessionRepository.getAvailableWorkspaces()
            uiState.update {
                it.copy(
                    availableWorkspaces = workspaces,
                    selectedSessionIds = emptySet(),
                    isSelectionMode = false
                )
            }
            val folderName = WorkspacePathUtils.fileName(cleanPath).ifBlank { cleanPath }
            if (successCount == sessionIds.size) {
                showNotice(s.sessionsBatchMoveSuccess(successCount, folderName), NoticeKind.SUCCESS)
            } else {
                showNotice(s.sessionsBatchMovePartial(successCount, sessionIds.size - successCount), NoticeKind.WARNING)
            }
        }
    }

    fun suggestAiTitle(
        sessionId: String,
        languageCode: String = com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN.code
    ) {
        uiState.update {
            it.copy(
                isGeneratingTitleId = sessionId,
                generatingTitleSessionIds = it.generatingTitleSessionIds + sessionId,
                suggestedTitles = it.suggestedTitles - sessionId
            )
        }
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            try {
                val result = sessionRepository.suggestAiTitle(
                    sessionId,
                    languageCode = languageCode
                )
                val newTitle = result.getOrNull()
                if (!newTitle.isNullOrBlank()) {
                    uiState.update {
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
                    uiState.update {
                        it.copy(
                            isGeneratingTitleId = if (it.isGeneratingTitleId == sessionId) null else it.isGeneratingTitleId,
                            generatingTitleSessionIds = it.generatingTitleSessionIds - sessionId
                        )
                    }
                }
            }
        }
    }

    fun togglePin(sessionId: String) {
        scope.launch(dispatchers.io) {
            sessionRepository.togglePin(sessionId)
        }
    }

    fun copySessionId(sessionId: String) {
        val s = currentStrings()
        val session = uiState.value.sessions.find { it.id == sessionId }
        val textToCopy = session?.copyText ?: sessionId
        if (platform.copyToClipboard(textToCopy)) {
            showNotice(s.sessionsCopySessionIdSuccess, NoticeKind.SUCCESS)
        }
    }

    fun fixConversations() {
        uiState.update { it.copy(isFixing = true) }
        scope.launch(dispatchers.io) {
            val s = currentStrings()
            val result = sessionRepository.fixBrokenSessions()
            uiState.update { it.copy(isFixing = false) }
            if (result.isSuccess) {
                showNotice(s.sessionsFixSuccess(result.getOrNull() ?: 0), NoticeKind.SUCCESS)
            } else {
                showNotice(s.sessionsFixFailed(result.exceptionOrNull()?.message ?: ""), NoticeKind.ERROR)
            }
        }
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
            SessionFilterAndSorter.computeGroups(updatedFiltered, state.collapsedGroupKeys, isSearching = isSearching)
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
}

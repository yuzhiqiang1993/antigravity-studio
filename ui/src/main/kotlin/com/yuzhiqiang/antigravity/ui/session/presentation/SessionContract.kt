package com.yuzhiqiang.antigravity.ui.session.presentation

import androidx.compose.runtime.Immutable
import com.yuzhiqiang.antigravity.domain.model.session.*

/**
 * Antigravity Studio 统一会话模块 UI 状态契约 (UI State)
 */
@Immutable
data class SessionUiState(
    val isScanning: Boolean = false,
    val isDetailLoading: Boolean = false,
    val isLoadingMoreMessages: Boolean = false,
    val hasMoreMessages: Boolean = false,
    val activeSourceTab: SessionSourceType? = null,
    val ideCount: Int = 0,
    val appCount: Int = 0,
    val cliCount: Int = 0,
    val vscodeCount: Int = 0,
    val intellijCount: Int = 0,
    val androidStudioCount: Int = 0,
    val xcodeCount: Int = 0,
    val zedCount: Int = 0,
    val jetbrainsCount: Int = 0,
    val sessions: List<SessionSummary> = emptyList(),
    val filteredSessions: List<SessionSummary> = emptyList(),
    val groups: List<SessionGroup> = emptyList(),
    val expandedGroupKeys: Set<String> = emptySet(),
    val collapsedGroupKeys: Set<String> = emptySet(),
    val activeSession: SessionSummary? = null,
    val activeSessionDetail: SessionDetail? = null,
    val selectedSessionIds: Set<String> = emptySet(),
    val isSelectionMode: Boolean = false,
    val availableWorkspaces: List<String> = emptyList(),
    val currentFilter: SessionFilter = SessionFilter(),
    val isFixing: Boolean = false,
    val isGeneratingTitleId: String? = null,
    val generatingTitleSessionIds: Set<String> = emptySet(),
    val titleSuggestionErrors: Map<String, String> = emptyMap(),
    val suggestedTitles: Map<String, List<String>> = emptyMap(),
    val autoRefreshIntervalSeconds: Int = 60,
    val currentTimeEpochMillis: Long = 0L,
    val errorMessage: String? = null
) {
    fun countForSource(sourceType: SessionSourceType?): Int = when (sourceType) {
        null -> sessions.size
        SessionSourceType.STANDALONE_APP -> appCount
        SessionSourceType.VSCODE -> vscodeCount
        SessionSourceType.INTELLIJ_IDEA -> intellijCount
        SessionSourceType.ANDROID_STUDIO -> androidStudioCount
        SessionSourceType.XCODE -> xcodeCount
        SessionSourceType.ZED -> zedCount
        SessionSourceType.JETBRAINS -> jetbrainsCount
        SessionSourceType.CLI -> cliCount
        SessionSourceType.IDE -> ideCount
    }
}

/**
 * 用户操作意图（User Intent / Action）
 */
sealed interface SessionIntent {
    data class Refresh(val force: Boolean = false) : SessionIntent
    data class SetAutoRefreshInterval(val seconds: Int) : SessionIntent
    data class SwitchSourceTab(val sourceType: SessionSourceType?) : SessionIntent
    data class SetWorkspaceFilter(val workspacePath: String?) : SessionIntent
    data object ToggleGroupByPath : SessionIntent
    data object ToggleAllGroupsExpanded : SessionIntent
    data class ToggleGroupExpanded(val groupKey: String) : SessionIntent
    data class ToggleSelectGroup(val groupKey: String) : SessionIntent
    data class SetSortOrder(val sortOrder: SessionSortOrder) : SessionIntent
    data class UpdateCleanupRule(val rule: SessionCleanupRule) : SessionIntent
    data class ApplyCleanupRuleAndSelect(val rule: SessionCleanupRule, val selectedIds: Set<String>) : SessionIntent
    data object ResetCleanupRule : SessionIntent
    data class SelectSession(val sessionId: String?) : SessionIntent
    data class LoadMoreMessages(val limit: Int = 50) : SessionIntent
    data class SearchQueryChanged(val query: String) : SessionIntent
    data object ToggleBatchMode : SessionIntent
    data class ToggleSelectSession(val sessionId: String) : SessionIntent
    data object ToggleSelectAllVisible : SessionIntent
    data object ClearSelection : SessionIntent
    data class ConfirmDeleteSessions(val sessionIds: List<String>) : SessionIntent
    data class RenameSession(val sessionId: String, val newTitle: String) : SessionIntent
    data class MoveWorkspace(val sessionId: String, val newWorkspacePath: String) : SessionIntent
    data class BatchMoveWorkspace(val sessionIds: List<String>, val newWorkspacePath: String) : SessionIntent
    data class CancelAiTitle(val sessionId: String) : SessionIntent

    data class SuggestAiTitle(
        val sessionId: String,
        val languageCode: String = com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN.code
    ) : SessionIntent
    data class TogglePin(val sessionId: String) : SessionIntent
    data class CopySessionId(val sessionId: String) : SessionIntent
    data object FixConversations : SessionIntent
}

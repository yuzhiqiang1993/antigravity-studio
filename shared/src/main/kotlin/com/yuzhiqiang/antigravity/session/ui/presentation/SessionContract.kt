package com.yuzhiqiang.antigravity.session.ui.presentation

import androidx.compose.runtime.Immutable
import com.yuzhiqiang.antigravity.session.domain.model.*

/**
 * UI 响应式状态机模型（Single Immutable State）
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
    val jetbrainsCount: Int = 0,
    val zedCount: Int = 0,
    val acpCount: Int = 0,
    @Deprecated("Use vscodeCount instead")
    val extensionCount: Int = 0,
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
    val searchMatches: List<SearchMatch> = emptyList(),
    val isSearchingContent: Boolean = false,
   val isFixing: Boolean = false,
   val isGeneratingTitleId: String? = null,
   val generatingTitleSessionIds: Set<String> = emptySet(),
   val suggestedTitles: Map<String, String> = emptyMap(),
    val autoRefreshIntervalSeconds: Int = 60,
    val currentTimeEpochMillis: Long = 0L,
    val errorMessage: String? = null
) {
    fun countForSource(sourceType: SessionSourceType?): Int = when (sourceType) {
        null -> sessions.size
        SessionSourceType.STANDALONE_APP -> appCount
        SessionSourceType.VSCODE -> vscodeCount
        SessionSourceType.JETBRAINS -> jetbrainsCount
        SessionSourceType.ZED -> 0
        SessionSourceType.CLI -> cliCount
        SessionSourceType.IDE -> ideCount
        SessionSourceType.ACP -> 0
        @Suppress("DEPRECATION")
        SessionSourceType.VSCODE_EXTENSION -> vscodeCount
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
    data class SuggestAiTitle(val sessionId: String) : SessionIntent
    data class TogglePin(val sessionId: String) : SessionIntent
    data class CopySessionId(val sessionId: String) : SessionIntent
    data object FixConversations : SessionIntent
}

package com.yuzhiqiang.antigravity.ui.session.screens

import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost

import androidx.compose.foundation.layout.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.ui.session.components.*
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.screens.models.resolveOfficialGeminiTitleOptions
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import org.koin.compose.viewmodel.koinViewModel

/**
 * Antigravity Studio 桌面端原生态会话管理主屏 (SessionScreen)
 */
@Composable
fun SessionScreen(
    modifier: Modifier = Modifier,
    onNavigateToAccounts: () -> Unit = {},
    sessionViewModel: SessionViewModel = koinViewModel()
) {
    val s = strings()
    val currentLang = LocalAppLanguage.current
    val state by sessionViewModel.uiState.collectAsStateWithLifecycle()
    val appConfig by sessionViewModel.config.collectAsStateWithLifecycle()
    val accounts by sessionViewModel.accounts.collectAsStateWithLifecycle()
    val officialModels by sessionViewModel.officialModels.collectAsStateWithLifecycle()

    val hasLoggedInAccount = accounts.isNotEmpty()
    val availableGeminiModels = remember(officialModels) {
        resolveOfficialGeminiTitleOptions(officialModels)
    }

    // 局部交互对话框状态持有
    var showDeleteConfirmIds by remember { mutableStateOf<List<String>?>(null) }
    var renameTargetSession by remember { mutableStateOf<SessionSummary?>(null) }
    var moveWorkspaceTargetSessions by remember { mutableStateOf<List<SessionSummary>?>(null) }
    var showCleanupRuleDialog by remember { mutableStateOf(false) }

    val countBadge = remember(
        state.activeSourceTab,
        state.sessions.size,
        state.filteredSessions.size,
        state.ideCount,
        state.appCount,
        state.cliCount,
        state.vscodeCount,
        state.intellijCount,
        state.androidStudioCount,
        state.xcodeCount,
        state.zedCount,
        state.jetbrainsCount
    ) {
        val currentSourceCount = state.countForSource(state.activeSourceTab)
        if (state.filteredSessions.size != currentSourceCount) {
            "${state.filteredSessions.size} / $currentSourceCount"
        } else {
            "$currentSourceCount"
        }
    }
    val workspaceSessionCounts = remember(state.sessions, state.activeSourceTab) {
        countWorkspaceSessions(state.sessions, state.activeSourceTab)
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        // 1. 顶部 Header (遵循 Studio 全局 PageHeader 规范，纯净大标题与总数 Badge)
        PageHeader(
            title = s.sessionsTitle,
            badge = countBadge
        )

        // 2. 会话管理列表（自适应全宽展示）
        SessionMasterList(
            state = state,
            workspaceSessionCounts = workspaceSessionCounts,
            onIntent = sessionViewModel::onIntent,
            onOpenRenameDialog = { renameTargetSession = it },
            onOpenMoveWorkspaceDialog = { moveWorkspaceTargetSessions = listOf(it) },
            onOpenBatchMoveWorkspaceDialog = { moveWorkspaceTargetSessions = it },
            onOpenDeleteConfirmDialog = { showDeleteConfirmIds = it },
            onOpenCleanupRuleDialog = { showCleanupRuleDialog = true },
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
        )
    }

    // 3. 交互动作对话框挂载 (一体化修改标题与 AI 智能生成)
    StudioDialogHost(value = renameTargetSession) { targetSession ->
        DisposableEffect(targetSession.id, currentLang.code, appConfig.aiTitleModel) {
            onDispose { sessionViewModel.onIntent(SessionIntent.CancelAiTitle(targetSession.id)) }
        }
        // 弹窗打开后自动触发 AI 标题生成
        LaunchedEffect(targetSession.id) {
            if (hasLoggedInAccount) {
                sessionViewModel.onIntent(SessionIntent.SuggestAiTitle(targetSession.id, currentLang.code))
            }
        }
        val isAiGenerating =
            targetSession.id in state.generatingTitleSessionIds || state.isGeneratingTitleId == targetSession.id
        SessionRenameDialog(
            targetSession = targetSession,
            isAiGenerating = isAiGenerating,
            suggestedTitles = state.suggestedTitles[targetSession.id].orEmpty(),
            suggestionError = state.titleSuggestionErrors[targetSession.id],
            currentAiTitleModel = appConfig.aiTitleModel,
            availableGeminiModels = availableGeminiModels,
            hasLoggedInAccount = hasLoggedInAccount,
            onNavigateToAccounts = onNavigateToAccounts,
            onUpdateAiTitleModel = sessionViewModel::updateAiTitleModel,
            onDismiss = { renameTargetSession = null },
            onConfirmRename = { newTitle ->
                sessionViewModel.onIntent(SessionIntent.RenameSession(targetSession.id, newTitle))
                renameTargetSession = null
            },
            onTriggerAiSuggest = {
                sessionViewModel.onIntent(SessionIntent.SuggestAiTitle(targetSession.id, currentLang.code))
            }
        )
    }

    StudioDialogHost(value = moveWorkspaceTargetSessions) { targetSessions ->
        SessionMoveWorkspaceDialog(
            targetSessions = targetSessions,
            availableWorkspaces = state.availableWorkspaces,
            workspaceSessionCounts = workspaceSessionCounts,
            onDismiss = { moveWorkspaceTargetSessions = null },
            onConfirmMove = { newWorkspacePath ->
                if (targetSessions.size == 1) {
                    sessionViewModel.onIntent(SessionIntent.MoveWorkspace(targetSessions.first().id, newWorkspacePath))
                } else {
                    sessionViewModel.onIntent(SessionIntent.BatchMoveWorkspace(targetSessions.map { it.id }, newWorkspacePath))
                }
                moveWorkspaceTargetSessions = null
            }
        )
    }

    StudioDialogHost(visible = showCleanupRuleDialog) {
        SessionCleanupRuleDialog(
            currentRule = state.currentFilter.cleanupRule,
            allSessions = state.sessions,
            onDismiss = { showCleanupRuleDialog = false },
            onApplyRule = { newRule ->
                sessionViewModel.onIntent(SessionIntent.UpdateCleanupRule(newRule))
                showCleanupRuleDialog = false
            },
            onApplyAndBatchSelect = { newRule, selectedIds ->
                sessionViewModel.onIntent(SessionIntent.ApplyCleanupRuleAndSelect(newRule, selectedIds))
                showCleanupRuleDialog = false
            },
            onResetRule = {
                sessionViewModel.onIntent(SessionIntent.ResetCleanupRule)
                showCleanupRuleDialog = false
            }
        )
    }

    StudioDialogHost(value = showDeleteConfirmIds) { targetIds ->
        SessionDeleteConfirmDialog(
            targetIds = targetIds,
            onConfirm = {
                sessionViewModel.onIntent(SessionIntent.ConfirmDeleteSessions(targetIds))
                showDeleteConfirmIds = null
            },
            onDismiss = { showDeleteConfirmIds = null }
        )
    }
}

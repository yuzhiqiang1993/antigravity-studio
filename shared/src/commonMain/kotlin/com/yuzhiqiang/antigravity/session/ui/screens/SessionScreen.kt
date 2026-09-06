package com.yuzhiqiang.antigravity.session.ui.screens

import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Timer
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import com.yuzhiqiang.antigravity.session.ui.components.*
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.presentation.AppViewModel
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import com.yuzhiqiang.antigravity.ui.screens.models.resolveOfficialGeminiTitleOptions
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * Antigravity Studio 桌面端原生会话管理主屏 (SessionScreen):
 * - 采用生产级经典双栏 Master-Detail 桌面原生架构 (R1)
 * - 左侧 Master 导航列表 (360dp~420dp 弹性拖拽分栏): 来源切换、紧凑检索、工程过滤、桌面紧凑卡片、键盘导航 (R1, R3)
 * - 右侧 Detail 沉浸式主舞台: 常驻元数据 Header、关键指标看板、流式时序时间线、空状态插画 (R1)
 * - 鼠标右键在光标处唤起桌面端专属上下文菜单 (R2)
 * - 键盘方向键 (↑ / ↓) 毫秒级极速巡检与零闪烁视图同步 (R3)
 * - 继承并稳固子代理过滤与跨端物理同步链路 (R4)
 */
@Composable
fun SessionScreen(
    viewModel: AppViewModel,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val state by viewModel.sessionUiState.collectAsState()
    val appConfig by viewModel.config.collectAsState()
    val accounts by viewModel.accounts.collectAsState()
    val officialModels by viewModel.officialModels.collectAsState()

    val hasLoggedInAccount = accounts.isNotEmpty()
    val availableGeminiModels = remember(officialModels) {
        resolveOfficialGeminiTitleOptions(officialModels)
    }
    val onNavigateToAccounts: () -> Unit = {
        viewModel.selectTab(NavTab.ACCOUNTS)
    }

    // 局部交互对话框状态持有
    var showDeleteConfirmIds by remember { mutableStateOf<List<String>?>(null) }
    var renameTargetSession by remember { mutableStateOf<SessionSummary?>(null) }
    var moveWorkspaceTargetSession by remember { mutableStateOf<SessionSummary?>(null) }
    var showCleanupRuleDialog by remember { mutableStateOf(false) }

    val currentSourceCount = when (state.activeSourceTab) {
        SessionSourceType.IDE -> state.ideCount
        SessionSourceType.STANDALONE_APP -> state.appCount
        SessionSourceType.CLI -> state.cliCount
    }

    val countBadge = if (state.filteredSessions.size != currentSourceCount) {
        "${state.filteredSessions.size} / $currentSourceCount"
    } else {
        "$currentSourceCount"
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
            subtitle = s.sessionsSubtitle,
            badge = countBadge
        )

        // 2. 会话管理列表（自适应全宽展示）
        SessionMasterList(
            state = state,
            onIntent = viewModel::onSessionIntent,
            onOpenRenameDialog = { renameTargetSession = it },
            onOpenMoveWorkspaceDialog = { moveWorkspaceTargetSession = it },
            onOpenDeleteConfirmDialog = { showDeleteConfirmIds = it },
            onOpenCleanupRuleDialog = { showCleanupRuleDialog = true },
            currentAiTitleModel = appConfig.aiTitleModel,
            availableGeminiModels = availableGeminiModels,
            hasLoggedInAccount = hasLoggedInAccount,
            onNavigateToAccounts = onNavigateToAccounts,
            onUpdateAiTitleModel = viewModel::updateAiTitleModel,
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
        )
    }

    // 3. 交互动作对话框挂载 (一体化修改标题与 AI 智能生成)
    renameTargetSession?.let { targetSession ->
        val isAiGenerating =
            targetSession.id in state.generatingTitleSessionIds || state.isGeneratingTitleId == targetSession.id
        SessionRenameDialog(
            targetSession = targetSession,
            isAiGenerating = isAiGenerating,
            suggestedTitle = state.suggestedTitles[targetSession.id],
            currentAiTitleModel = appConfig.aiTitleModel,
            availableGeminiModels = availableGeminiModels,
            hasLoggedInAccount = hasLoggedInAccount,
            onNavigateToAccounts = onNavigateToAccounts,
            onUpdateAiTitleModel = viewModel::updateAiTitleModel,
            onDismiss = { renameTargetSession = null },
            onConfirmRename = { newTitle ->
                viewModel.onSessionIntent(SessionIntent.RenameSession(targetSession.id, newTitle))
                renameTargetSession = null
            },
            onTriggerAiSuggest = {
                viewModel.onSessionIntent(SessionIntent.SuggestAiTitle(targetSession.id))
            }
        )
    }

    moveWorkspaceTargetSession?.let { targetSession ->
        SessionMoveWorkspaceDialog(
            targetSession = targetSession,
            availableWorkspaces = state.availableWorkspaces,
            onDismiss = { moveWorkspaceTargetSession = null },
            onConfirmMove = { newWorkspacePath ->
                viewModel.onSessionIntent(SessionIntent.MoveWorkspace(targetSession.id, newWorkspacePath))
                moveWorkspaceTargetSession = null
            }
        )
    }

    if (showCleanupRuleDialog) {
        SessionCleanupRuleDialog(
            currentRule = state.currentFilter.cleanupRule,
            allSessions = state.sessions,
            onDismiss = { showCleanupRuleDialog = false },
            onApplyRule = { newRule ->
                viewModel.onSessionIntent(SessionIntent.UpdateCleanupRule(newRule))
                showCleanupRuleDialog = false
            },
            onResetRule = {
                viewModel.onSessionIntent(SessionIntent.ResetCleanupRule)
                showCleanupRuleDialog = false
            }
        )
    }

    showDeleteConfirmIds?.let { targetIds ->
        SessionDeleteConfirmDialog(
            targetIds = targetIds,
            onConfirm = {
                viewModel.onSessionIntent(SessionIntent.ConfirmDeleteSessions(targetIds))
                showDeleteConfirmIds = null
            },
            onDismiss = { showDeleteConfirmIds = null }
        )
    }
}

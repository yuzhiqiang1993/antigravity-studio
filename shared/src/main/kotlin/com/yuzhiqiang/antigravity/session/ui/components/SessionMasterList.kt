package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.animation.*
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.*
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.FormatListBulleted
import androidx.compose.material.icons.automirrored.outlined.Sort
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.key.*
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.PopupProperties
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import com.yuzhiqiang.antigravity.session.domain.model.*
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionUiState
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import kotlinx.coroutines.launch
import java.io.File

/**
 * 左侧 Master 导航列表面板 (SessionMasterList):
 * - 集成会话来源滑动 Tab (IDE / App / CLI) 及计数
 * - 紧凑搜索框与工程快捷药丸栏（含更多工程下拉）
 * - 视图切换 (目录分组 vs 平铺列表)、排序规则、高级清理规则、批量管理
 * - 桌面原生键盘 ↑ / ↓ 方向键焦点导航与视口平滑滚动跟随
 * - 原生 StudioVerticalScrollbar 顺滑滚动条
 */
@Composable
fun SessionMasterList(
    state: SessionUiState,
    onIntent: (SessionIntent) -> Unit,
    onOpenRenameDialog: (SessionSummary) -> Unit,
    onOpenMoveWorkspaceDialog: (SessionSummary) -> Unit,
    onOpenBatchMoveWorkspaceDialog: ((List<SessionSummary>) -> Unit)? = null,
    onOpenDeleteConfirmDialog: (List<String>) -> Unit,
    onOpenCleanupRuleDialog: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val coroutineScope = rememberCoroutineScope()
    val listState = rememberLazyListState()
    val listFocusRequester = remember { FocusRequester() }

    // 各工程对应的主会话数量映射（基于当前激活的宿主平台维度联动计算，打破数据割裂）
    val workspaceSessionCounts = remember(state.sessions, state.activeSourceTab) {
        val targetSessions = if (state.activeSourceTab != null) {
            state.sessions.filter { it.sourceType == state.activeSourceTab }
        } else {
            state.sessions
        }
        val map = mutableMapOf<String, Int>()
        for (session in targetSessions) {
            val targets = if (session.workspacePaths.isNotEmpty()) session.workspacePaths else listOf(session.workspacePath)
            for (ws in targets) {
                val clean = WorkspacePathUtils.sanitizeWorkspacePath(ws)
                if (clean.isNotBlank()) {
                    map[clean] = (map[clean] ?: 0) + 1
                }
            }
        }
        map
    }

    // 按会话数倒序排列的工程列表 (循环外单次 O(N) 预提取清洗元数据，比较器直接进行基本类型比对)
    val sortedWorkspaces = remember(state.availableWorkspaces, workspaceSessionCounts) {
        state.availableWorkspaces.map { ws ->
            val clean = WorkspacePathUtils.sanitizeWorkspacePath(ws)
            val count = workspaceSessionCounts[clean] ?: 0
            val sortName = File(clean).name.takeIf { it.isNotEmpty() }?.lowercase() ?: ws.lowercase()
            Triple(ws, count, sortName)
        }.sortedWith(
            compareByDescending<Triple<String, Int, String>> { it.second }
                .thenBy { it.third }
        ).map { it.first }
    }

    val isFilterActive = state.currentFilter.query.isNotBlank() ||
            state.currentFilter.selectedWorkspace != null ||
            state.currentFilter.cleanupRule.isCustomActive ||
            state.activeSourceTab != null

    // 计算当前“屏幕可见会话扁平序列” (排除折叠分组中的隐藏会话，确保方向键计算精准)
    val visibleSessions = remember(state.filteredSessions, state.groups, state.currentFilter.groupByPath) {
        if (!state.currentFilter.groupByPath) {
            state.filteredSessions
        } else {
            state.groups.filter { it.isExpanded }.flatMap { it.items }
        }
    }

    // 自动挂载键盘焦点
    LaunchedEffect(Unit) {
        runCatching { listFocusRequester.requestFocus() }
    }

    // 当活跃会话变化时（如从外部账号卡片跳转或内部切换），自动平滑滚动对齐该会话
    LaunchedEffect(state.activeSession?.id) {
        val activeId = state.activeSession?.id ?: return@LaunchedEffect
        val targetIndex = if (!state.currentFilter.groupByPath) {
            state.filteredSessions.indexOfFirst { it.id == activeId }
        } else {
            visibleSessions.indexOfFirst { it.id == activeId }
        }
        if (targetIndex >= 0) {
            listState.animateScrollToItem(targetIndex)
        }
    }

    Column(
        modifier = modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 顶栏：全局检索与控制台 (集成规范工程下拉选择器与跨端接力微药丸)
        SessionMasterHeader(
            state = state,
            workspaceSessionCounts = workspaceSessionCounts,
            onIntent = onIntent,
            onOpenCleanupRuleDialog = onOpenCleanupRuleDialog
        )

        // 2. 宿主工作台分面过滤栏 (独占一行平铺各真实宿主来源，杜绝挤压)
        SessionFacetFilterBar(
            state = state,
            onIntent = onIntent
        )
        // 2. 批量多选浮动操作栏
        AnimatedVisibility(
            visible = state.isSelectionMode,
            enter = expandVertically() + fadeIn(),
            exit = shrinkVertically() + fadeOut()
        ) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.70f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.50f))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = s.sessionsBatchSelectedCount(state.selectedSessionIds.size),
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onPrimaryContainer
                    )

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        TextButton(
                            onClick = { onIntent(SessionIntent.ToggleSelectAllVisible) },
                            contentPadding = PaddingValues(horizontal = 6.dp, vertical = 2.dp)
                        ) {
                            Text(s.sessionsBatchSelectAll, style = MaterialTheme.typography.labelSmall)
                        }
                        if (onOpenBatchMoveWorkspaceDialog != null) {
                            StudioOutlinedButton(
                                text = s.sessionsBatchMoveCount(state.selectedSessionIds.size),
                                icon = Icons.AutoMirrored.Outlined.DriveFileMove,
                                onClick = {
                                    val selectedSessions = state.sessions.filter { it.id in state.selectedSessionIds }
                                    if (selectedSessions.isNotEmpty()) {
                                        onOpenBatchMoveWorkspaceDialog(selectedSessions)
                                    }
                                },
                                enabled = state.selectedSessionIds.isNotEmpty(),
                                height = 26.dp
                            )
                        }
                        StudioButton(
                            text = s.sessionsBatchDeleteCount(state.selectedSessionIds.size),
                            icon = Icons.Outlined.Delete,
                            onClick = { onOpenDeleteConfirmDialog(state.selectedSessionIds.toList()) },
                            enabled = state.selectedSessionIds.isNotEmpty(),
                            containerColor = MaterialTheme.colorScheme.error,
                            contentColor = MaterialTheme.colorScheme.onError,
                            height = 26.dp
                        )
                    }
                }
            }
        }

        // 3. 会话卡片列表区 (支持键盘上下键快捷导航)
        if (state.filteredSessions.isEmpty()) {
            SessionListEmptyState(
                query = state.currentFilter.query,
                hasFilter = isFilterActive,
                onResetFilter = {
                    onIntent(SessionIntent.SearchQueryChanged(""))
                    onIntent(SessionIntent.SetWorkspaceFilter(null))
                    onIntent(SessionIntent.ResetCleanupRule)
                },
                modifier = Modifier.weight(1f)
            )
        } else {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .focusRequester(listFocusRequester)
                    .focusable()
                    .onPreviewKeyEvent { keyEvent ->
                        if (keyEvent.type == KeyEventType.KeyDown) {
                            when (keyEvent.key) {
                                Key.DirectionDown -> {
                                    if (visibleSessions.isNotEmpty()) {
                                        coroutineScope.launch {
                                            val next = (listState.firstVisibleItemIndex + 1).coerceAtMost(visibleSessions.lastIndex)
                                            listState.animateScrollToItem(next)
                                        }
                                    }
                                    true
                                }

                                Key.DirectionUp -> {
                                    if (visibleSessions.isNotEmpty()) {
                                        coroutineScope.launch {
                                            val prev = (listState.firstVisibleItemIndex - 1).coerceAtLeast(0)
                                            listState.animateScrollToItem(prev)
                                        }
                                    }
                                    true
                                }

                                Key.PageDown -> {
                                    if (visibleSessions.isNotEmpty()) {
                                        coroutineScope.launch {
                                            val next = (listState.firstVisibleItemIndex + 5).coerceAtMost(visibleSessions.lastIndex)
                                            listState.animateScrollToItem(next)
                                        }
                                    }
                                    true
                                }

                                Key.PageUp -> {
                                    if (visibleSessions.isNotEmpty()) {
                                        coroutineScope.launch {
                                            val prev = (listState.firstVisibleItemIndex - 5).coerceAtLeast(0)
                                            listState.animateScrollToItem(prev)
                                        }
                                    }
                                    true
                                }

                                else -> false
                            }
                        } else false
                    }
            ) {
                LazyColumn(
                    state = listState,
                    modifier = Modifier.fillMaxSize(),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (state.currentFilter.groupByPath) {
                        state.groups.forEach { group ->
                            @OptIn(ExperimentalFoundationApi::class)
                            stickyHeader(key = "group_${group.groupKey}") {
                                val isAllGroupSelected = group.items.isNotEmpty() && group.items.all { it.id in state.selectedSessionIds }

                                SessionGroupHeader(
                                    group = group,
                                    isSelectionMode = state.isSelectionMode,
                                    isGroupChecked = isAllGroupSelected,
                                    onToggleGroupCheck = { onIntent(SessionIntent.ToggleSelectGroup(group.groupKey)) },
                                    onToggleExpand = { onIntent(SessionIntent.ToggleGroupExpanded(group.groupKey)) }
                                )
                            }

                            if (group.isExpanded) {
                                items(group.items, key = { it.id }) { session ->
                                    // 现代化桌面级微缩进 (14dp)，层次分明，彻底告别生硬粗红电线，纯净清爽
                                    Box(
                                        modifier = Modifier
                                            .animateItem()
                                            .fillMaxWidth()
                                            .padding(start = 14.dp)
                                    ) {
                                        CompactSessionCard(
                                            session = session,
                                            isActive = session.id == state.activeSession?.id,
                                            isSelectionMode = state.isSelectionMode,
                                            isChecked = session.id in state.selectedSessionIds,
                                            isGeneratingTitle = session.id in state.generatingTitleSessionIds || state.isGeneratingTitleId == session.id,
                                            showWorkspaceBadge = false, // 分组模式下由母体头部承载，子卡片免去冗余的工程微胶囊
                                            showSourceBadge = state.activeSourceTab == null,
                                            onCardClick = {
                                                if (state.isSelectionMode) {
                                                    onIntent(SessionIntent.ToggleSelectSession(session.id))
                                                } else {
                                                    onIntent(SessionIntent.SelectSession(session.id))
                                                }
                                            },
                                            onToggleCheck = { onIntent(SessionIntent.ToggleSelectSession(session.id)) },
                                            onRename = { onOpenRenameDialog(session) },
                                            onMoveWorkspace = { onOpenMoveWorkspaceDialog(session) },
                                            onDelete = { onOpenDeleteConfirmDialog(listOf(session.id)) },
                                            onCopySessionId = { onIntent(SessionIntent.CopySessionId(it)) }
                                        )
                                    }
                                }

                                item(key = "group_spacer_${group.groupKey}") {
                                    Spacer(Modifier.animateItem().height(10.dp))
                                }
                            }
                        }
                    } else {
                        items(state.filteredSessions, key = { it.id }) { session ->
                            CompactSessionCard(
                                session = session,
                                isActive = session.id == state.activeSession?.id,
                                isSelectionMode = state.isSelectionMode,
                                isChecked = session.id in state.selectedSessionIds,
                                isGeneratingTitle = session.id in state.generatingTitleSessionIds || state.isGeneratingTitleId == session.id,
                                modifier = Modifier.animateItem(),
                                showSourceBadge = state.activeSourceTab == null,
                                onCardClick = {
                                    if (state.isSelectionMode) {
                                        onIntent(SessionIntent.ToggleSelectSession(session.id))
                                    } else {
                                        onIntent(SessionIntent.SelectSession(session.id))
                                    }
                                },
                                onToggleCheck = { onIntent(SessionIntent.ToggleSelectSession(session.id)) },
                                onRename = { onOpenRenameDialog(session) },
                                onMoveWorkspace = { onOpenMoveWorkspaceDialog(session) },
                                onDelete = { onOpenDeleteConfirmDialog(listOf(session.id)) },
                                onCopySessionId = { onIntent(SessionIntent.CopySessionId(it)) }
                            )
                        }
                    }
                }
            }
        }
    }
}






package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.animation.*
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.*
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.*
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionUiState
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import kotlinx.coroutines.launch

/**
 * 左侧 Master 导航列表面板 (SessionMasterList):
 * - 集成会话来源滑动 Tab (IDE / App / CLI) 及计数
 * - 紧凑搜索框与工程快捷药丸栏（含更多工程下拉）
 * - 视图切换 (目录分组 vs 平铺列表)、排序规则、高级清理规则、批量管理
 * - 桌面原生键盘 ↑ / ↓ 方向键焦点导航与视口平滑滚动跟随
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
    val motion = com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current
    val isDark = MaterialTheme.isDark
    val coroutineScope = rememberCoroutineScope()
    val listState = rememberLazyListState()
    val listFocusRequester = remember { FocusRequester() }
    var dismissedError by remember { mutableStateOf<String?>(null) }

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
            val sortName = WorkspacePathUtils.fileName(clean).takeIf { it.isNotEmpty() }?.lowercase() ?: ws.lowercase()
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
        // 1. 顶栏：全局检索控制台 + 来源分面过滤栏 (参考 AccountsTopBar 规范一体化卡片)
        SessionMasterHeader(
            state = state,
            workspaceSessionCounts = workspaceSessionCounts,
            onIntent = onIntent
        )

        // 顶栏异常横幅：当列表不为空但增量同步失败时呈现
        if (state.errorMessage != null && state.filteredSessions.isNotEmpty() && dismissedError != state.errorMessage) {
            SessionSyncErrorBanner(
                errorMessage = state.errorMessage,
                onRetry = {
                    dismissedError = null
                    onIntent(SessionIntent.Refresh(force = true))
                },
                onDismiss = {
                    dismissedError = state.errorMessage
                }
            )
        }

        // 2. 批量多选浮动操作栏 (卡片圆角、高度与内边距与顶栏保持一致，统一 50dp 规格)
        AnimatedVisibility(
            visible = state.isSelectionMode,
            enter = fadeIn(animationSpec = tween(AppTokens.Motion.navigationEnter, easing = FastOutSlowInEasing)) +
                    expandVertically(
                        animationSpec = spring(
                            dampingRatio = 0.86f,
                            stiffness = Spring.StiffnessMediumLow
                        ),
                        expandFrom = Alignment.Top,
                        clip = true
                    ),
            exit = fadeOut(animationSpec = tween(AppTokens.Motion.navigationExit, easing = FastOutLinearInEasing)) +
                   shrinkVertically(
                       animationSpec = tween(AppTokens.Motion.hover, easing = FastOutLinearInEasing),
                       shrinkTowards = Alignment.Top,
                       clip = true
                   )
        ) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.70f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.50f))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(
                            horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                            vertical = 8.dp
                        ),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    val isCustomActive = state.currentFilter.cleanupRule.isCustomActive
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Checklist,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                        Text(
                            text = s.sessionsBatchSelectedCount(state.selectedSessionIds.size),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp),
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onPrimaryContainer
                        )
                        if (isCustomActive) {
                            Surface(
                                shape = RoundedCornerShape(AppTokens.Radius.pill),
                                color = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.16f else 0.10f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.40f else 0.30f))
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.FilterAlt,
                                        contentDescription = null,
                                        modifier = Modifier.size(12.dp),
                                        tint = MaterialTheme.colorScheme.primary
                                    )
                                    Text(
                                        text = s.sessionsQuickFilterActiveBadge,
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = StudioDesignTokens.TextSize.micro),
                                        fontWeight = FontWeight.SemiBold,
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                    Box(
                                        modifier = Modifier
                                            .size(16.dp)
                                            .clip(CircleShape)
                                            .clickable { onIntent(SessionIntent.ResetCleanupRule) }
                                            .pointerHoverIcon(PointerIcon.Hand),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Close,
                                            contentDescription = s.sessionsClearFilter,
                                            tint = MaterialTheme.colorScheme.primary.copy(alpha = 0.85f),
                                            modifier = Modifier.size(10.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        // 快速筛选：与全局主题色彩完全统一 (微药丸形态 + 品牌主色调)
                        StudioOutlinedButton(
                            text = s.sessionsQuickFilter,
                            icon = Icons.Outlined.FilterAlt,
                            onClick = onOpenCleanupRuleDialog,
                            customColor = MaterialTheme.colorScheme.primary,
                            height = 32.dp,
                            shape = RoundedCornerShape(AppTokens.Radius.pill),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        )

                        TextButton(
                            onClick = { onIntent(SessionIntent.ToggleSelectAllVisible) },
                            modifier = Modifier.height(34.dp),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp)
                        ) {
                            Text(
                                s.sessionsBatchSelectAll,
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                            )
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
                                height = 34.dp
                            )
                        }
                        StudioButton(
                            text = s.sessionsBatchDeleteCount(state.selectedSessionIds.size),
                            icon = Icons.Outlined.Delete,
                            onClick = { onOpenDeleteConfirmDialog(state.selectedSessionIds.toList()) },
                            enabled = state.selectedSessionIds.isNotEmpty(),
                            isDestructive = true,
                            height = 34.dp
                        )
                    }
                }
            }
        }

        // 2.5 清理规则生效中提示横幅（当未处于多选模式时，支持一键转入批量全选清理）
        AnimatedVisibility(
            visible = state.currentFilter.cleanupRule.isCustomActive && !state.isSelectionMode && state.filteredSessions.isNotEmpty(),
            enter = expandVertically() + fadeIn(),
            exit = shrinkVertically() + fadeOut()
        ) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.25f else 0.45f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(
                            horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                            vertical = 8.dp
                        ),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.FilterAlt,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = "${s.sessionsCleanupActiveBanner} (${state.filteredSessions.size})",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurface
                        )
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        TextButton(
                            onClick = { onIntent(SessionIntent.ResetCleanupRule) },
                            modifier = Modifier.height(34.dp),
                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)
                        ) {
                            Text(s.sessionsClearFilter, style = MaterialTheme.typography.labelSmall)
                        }
                        StudioButton(
                            text = s.sessionsCleanupSelectAllPrompt,
                            icon = Icons.Outlined.Checklist,
                            onClick = {
                                onIntent(
                                    SessionIntent.ApplyCleanupRuleAndSelect(
                                        state.currentFilter.cleanupRule,
                                        state.filteredSessions.map { it.id }.toSet()
                                    )
                                )
                            },
                            height = 34.dp
                        )
                    }
                }
            }
        }

        // 3. 会话卡片列表区 (支持键盘上下键快捷导航)
        if (state.filteredSessions.isEmpty()) {
            if (state.errorMessage != null) {
                SessionScanErrorState(
                    errorMessage = state.errorMessage,
                    onRetry = { onIntent(SessionIntent.Refresh(force = true)) },
                    modifier = Modifier.weight(1f)
                )
            } else {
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
            }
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
                    contentPadding = PaddingValues(top = 2.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (state.currentFilter.groupByPath) {
                        state.groups.forEach { group ->
                            @OptIn(ExperimentalFoundationApi::class)
                            stickyHeader(key = "group_${group.groupKey}", contentType = "session_group_header") {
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
                                items(
                                    items = group.items,
                                    key = { it.id },
                                    contentType = { "compact_session_card" }
                                ) { session ->
                                    // 现代化桌面级微缩进 (14dp)，层次分明，彻底告别生硬粗红电线，纯净清爽
                                    Box(
                                        modifier = Modifier
                                            .animateItem(
                                                fadeInSpec = if (motion.animate) tween(AppTokens.Motion.interaction) else null,
                                                fadeOutSpec = if (motion.animate) tween(AppTokens.Motion.interaction) else null,
                                                placementSpec = if (motion.animate && state.currentFilter.query.isBlank()) motion.spatial() else null
                                            )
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

                                item(key = "group_spacer_${group.groupKey}", contentType = "group_spacer") {
                                    Spacer(
                                        Modifier.animateItem(
                                            fadeInSpec = if (motion.animate) tween(AppTokens.Motion.interaction) else null,
                                            fadeOutSpec = if (motion.animate) tween(AppTokens.Motion.interaction) else null,
                                            placementSpec = if (motion.animate && state.currentFilter.query.isBlank()) motion.spatial() else null
                                        ).height(10.dp)
                                    )
                                }
                            }
                        }
                    } else {
                        items(
                            items = state.filteredSessions,
                            key = { it.id },
                            contentType = { "compact_session_card" }
                        ) { session ->
                            CompactSessionCard(
                                session = session,
                                isActive = session.id == state.activeSession?.id,
                                isSelectionMode = state.isSelectionMode,
                                isChecked = session.id in state.selectedSessionIds,
                                isGeneratingTitle = session.id in state.generatingTitleSessionIds || state.isGeneratingTitleId == session.id,
                                modifier = Modifier.animateItem(
                                    fadeInSpec = if (motion.animate) tween(AppTokens.Motion.interaction) else null,
                                    fadeOutSpec = if (motion.animate) tween(AppTokens.Motion.interaction) else null,
                                    placementSpec = if (motion.animate && state.currentFilter.query.isBlank()) motion.spatial() else null
                                ),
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

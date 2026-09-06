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

    var showSortMenu by remember { mutableStateOf(false) }
    var showProjectFilterMenu by remember { mutableStateOf(false) }
    var showAutoRefreshDropdown by remember { mutableStateOf(false) }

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

    // 按会话数倒序排列的工程列表
    val sortedWorkspaces = remember(state.availableWorkspaces, workspaceSessionCounts) {
        state.availableWorkspaces.sortedWith(
            compareByDescending<String> { ws ->
                workspaceSessionCounts[WorkspacePathUtils.sanitizeWorkspacePath(ws)] ?: 0
            }.thenBy { ws ->
                File(ws.removePrefix("file://")).name.lowercase()
            }
        )
    }

    // Top 活跃常用工程 (优先展示当前宿主下有会话的活跃工程)
    val topWorkspaces = remember(sortedWorkspaces, workspaceSessionCounts) {
        sortedWorkspaces.filter { (workspaceSessionCounts[WorkspacePathUtils.sanitizeWorkspacePath(it)] ?: 0) > 0 }.take(8)
    }

    // 当前选定宿主平台下的总会话数
    val currentSourceTotalSessions = remember(state.sessions.size, state.ideCount, state.appCount, state.cliCount, state.activeSourceTab) {
        when (state.activeSourceTab) {
            null -> state.sessions.size
            SessionSourceType.IDE -> state.ideCount
            SessionSourceType.STANDALONE_APP -> state.appCount
            SessionSourceType.CLI -> state.cliCount
        }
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

    Column(
        modifier = modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 现代毛玻璃浮岛顶栏：全局检索与视图操作控制台 (高度 34dp 体系)
        StudioGlassSurface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                        vertical = StudioDesignTokens.Padding.topBarVertical
                    ),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧全局搜索框：舒适舒展居左，支持标题/ID/项目模糊检索
                StudioSearchField(
                    value = state.currentFilter.query,
                    onValueChange = { onIntent(SessionIntent.SearchQueryChanged(it)) },
                    placeholder = s.sessionsSearchPlaceholder,
                    modifier = Modifier
                        .widthIn(min = 260.dp, max = 340.dp)
                        .height(34.dp)
                )

                Spacer(Modifier.width(16.dp))

                // 右侧控制组：统一 34dp 规格，紧凑轻量
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    // 1. 排序规则下拉触发器
                    val sortLabel = when (state.currentFilter.sortOrder) {
                        SessionSortOrder.RECENT -> s.sessionsSortRecent
                        SessionSortOrder.INTERACTIONS -> s.sessionsSortInteractions
                        SessionSortOrder.TITLE -> s.sessionsSortTitle
                    }
                    val isSortCustom = state.currentFilter.sortOrder != SessionSortOrder.RECENT

                    Box {
                        StudioTooltip(text = s.sessionsSortTooltip(sortLabel), enabled = !showSortMenu) {
                            StudioDropdownTrigger(
                                text = sortLabel,
                                leadingIcon = Icons.AutoMirrored.Outlined.Sort,
                                isActive = isSortCustom,
                                onClick = { showSortMenu = !showSortMenu }
                            )
                        }

                        StudioDropdownMenu(
                            expanded = showSortMenu,
                            onDismissRequest = { showSortMenu = false },
                            modifier = Modifier.widthIn(min = 160.dp)
                        ) {
                            StudioDropdownMenuItem(
                                text = s.sessionsSortRecent,
                                isSelected = state.currentFilter.sortOrder == SessionSortOrder.RECENT,
                                onClick = {
                                    onIntent(SessionIntent.SetSortOrder(SessionSortOrder.RECENT))
                                    showSortMenu = false
                                }
                            )
                            StudioDropdownMenuItem(
                                text = s.sessionsSortInteractions,
                                isSelected = state.currentFilter.sortOrder == SessionSortOrder.INTERACTIONS,
                                onClick = {
                                    onIntent(SessionIntent.SetSortOrder(SessionSortOrder.INTERACTIONS))
                                    showSortMenu = false
                                }
                            )
                            StudioDropdownMenuItem(
                                text = s.sessionsSortTitle,
                                isSelected = state.currentFilter.sortOrder == SessionSortOrder.TITLE,
                                onClick = {
                                    onIntent(SessionIntent.SetSortOrder(SessionSortOrder.TITLE))
                                    showSortMenu = false
                                }
                            )
                        }
                    }

                    // 2. 动作分段微图标组 (清理规则 | 目录分组切换与展开折叠 | 批量管理模式，高 34dp)
                    val isGrouped = state.currentFilter.groupByPath
                    val isCustomActive = state.currentFilter.cleanupRule.isCustomActive
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
                        border = BorderStroke(
                            1.dp,
                            StudioGlassTokens.innerPanelBorderColor(isDark)
                        ),
                        modifier = Modifier.height(34.dp)
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            // 2.1 清理规则
                            StudioTooltip(text = if (isCustomActive) s.sessionsFilterCleanupActiveTooltip else s.sessionsFilterCleanupInactiveTooltip) {
                                Box(
                                    modifier = Modifier
                                        .size(34.dp)
                                        .background(if (isCustomActive) AppStatusColors.warning.copy(alpha = 0.15f) else Color.Transparent)
                                        .clickable(onClick = onOpenCleanupRuleDialog)
                                        .pointerHoverIcon(PointerIcon.Hand),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.FilterList,
                                        contentDescription = null,
                                        tint = if (isCustomActive) AppStatusColors.warning else MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }

                            VerticalDivider(
                                modifier = Modifier.height(18.dp),
                                thickness = 1.dp,
                                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                            )

                            // 2.2 目录分组 / 平铺视图切换
                            StudioTooltip(text = if (isGrouped) s.sessionsViewGroupedTooltip else s.sessionsViewFlatTooltip) {
                                Box(
                                    modifier = Modifier
                                        .size(34.dp)
                                        .background(if (isGrouped) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.35f) else Color.Transparent)
                                        .clickable { onIntent(SessionIntent.ToggleGroupByPath) }
                                        .pointerHoverIcon(PointerIcon.Hand),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = if (isGrouped) Icons.Outlined.AccountTree else Icons.AutoMirrored.Outlined.FormatListBulleted,
                                        contentDescription = null,
                                        tint = if (isGrouped) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }

                            // 2.3 当按工程目录分组激活时，无缝衔接一键折叠/展开全部（消除冗余外置大按钮）
                            if (isGrouped) {
                                val allExpanded = state.groups.isNotEmpty() && state.groups.all { it.isExpanded }
                                VerticalDivider(
                                    modifier = Modifier.height(18.dp),
                                    thickness = 1.dp,
                                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                                )
                                StudioTooltip(text = if (allExpanded) s.sessionsCollapseAll else s.sessionsExpandAll) {
                                    Box(
                                        modifier = Modifier
                                            .size(34.dp)
                                            .clickable { onIntent(SessionIntent.ToggleAllGroupsExpanded) }
                                            .pointerHoverIcon(PointerIcon.Hand),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = if (allExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(17.dp)
                                        )
                                    }
                                }
                            }

                            VerticalDivider(
                                modifier = Modifier.height(18.dp),
                                thickness = 1.dp,
                                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                            )

                            // 2.4 批量管理模式
                            StudioTooltip(text = if (state.isSelectionMode) s.sessionsBatchModeExitTooltip else s.sessionsBatchModeEnterTooltip) {
                                Box(
                                    modifier = Modifier
                                        .size(34.dp)
                                        .background(if (state.isSelectionMode) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.4f) else Color.Transparent)
                                        .clickable { onIntent(SessionIntent.ToggleBatchMode) }
                                        .pointerHoverIcon(PointerIcon.Hand),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = if (state.isSelectionMode) Icons.Outlined.Check else Icons.Outlined.Checklist,
                                        contentDescription = null,
                                        tint = if (state.isSelectionMode) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                        }
                    }

                    // 3. 一体化刷新组合组件 (左侧点击即时手动刷新，右侧微型下拉设置自动刷新频率)
                    val isAutoRefreshActive = state.autoRefreshIntervalSeconds > 0
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
                        border = BorderStroke(
                            1.dp,
                            StudioGlassTokens.innerPanelBorderColor(isDark)
                        ),
                        modifier = Modifier.height(34.dp)
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            StudioTooltip(text = s.sessionsRefresh) {
                                Box(
                                    modifier = Modifier
                                        .size(34.dp)
                                        .clickable { onIntent(SessionIntent.Refresh(force = true)) }
                                        .pointerHoverIcon(PointerIcon.Hand),
                                    contentAlignment = Alignment.Center
                                ) {
                                    if (state.isScanning) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(15.dp),
                                            strokeWidth = 2.dp,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    } else {
                                        Icon(
                                            imageVector = Icons.Outlined.Refresh,
                                            contentDescription = s.sessionsRefresh,
                                            modifier = Modifier.size(16.dp),
                                            tint = MaterialTheme.colorScheme.onSurface
                                        )
                                    }
                                }
                            }

                            VerticalDivider(
                                modifier = Modifier.height(18.dp),
                                thickness = 1.dp,
                                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                            )

                            Box {
                                StudioTooltip(
                                    text = if (isAutoRefreshActive) s.sessionsAutoRefreshActive(state.autoRefreshIntervalSeconds) else s.sessionsAutoRefreshInactive,
                                    enabled = !showAutoRefreshDropdown
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .height(34.dp)
                                            .background(
                                                if (isAutoRefreshActive) MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                                                else Color.Transparent
                                            )
                                            .clickable { showAutoRefreshDropdown = !showAutoRefreshDropdown }
                                            .padding(horizontal = 7.dp)
                                            .pointerHoverIcon(PointerIcon.Hand),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Timer,
                                            contentDescription = null,
                                            modifier = Modifier.size(14.dp),
                                            tint = if (isAutoRefreshActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                        if (isAutoRefreshActive) {
                                            Text(
                                                text = "${state.autoRefreshIntervalSeconds}s",
                                                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.SemiBold),
                                                color = MaterialTheme.colorScheme.primary
                                            )
                                        }
                                        Icon(
                                            imageVector = Icons.Outlined.ArrowDropDown,
                                            contentDescription = null,
                                            modifier = Modifier.size(14.dp),
                                            tint = if (isAutoRefreshActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                    }
                                }

                                StudioDropdownMenu(
                                    expanded = showAutoRefreshDropdown,
                                    onDismissRequest = { showAutoRefreshDropdown = false },
                                    modifier = Modifier.widthIn(min = 120.dp)
                                ) {
                                    listOf(0, 10, 30, 60, 300).forEach { intervalSec ->
                                        val itemLabel = if (intervalSec == 0) s.sessionsAutoRefreshOff else s.sessionsAutoRefreshSeconds(intervalSec)
                                        StudioDropdownMenuItem(
                                            text = itemLabel,
                                            isSelected = state.autoRefreshIntervalSeconds == intervalSec,
                                            onClick = {
                                                onIntent(SessionIntent.SetAutoRefreshInterval(intervalSec))
                                                showAutoRefreshDropdown = false
                                            }
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        // 2. 宿主与工程一体化联合分面过滤栏 (Unified Facet Filter Bar)
        val projectScrollState = rememberScrollState()
        StudioGlassSurface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 10.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 2.1 宿主平台分面 (固定占据自身空间，不滚动)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    FacetDimensionLabel(
                        icon = Icons.Outlined.Layers,
                        text = s.sessionsDimensionSource
                    )

                    val sourceTabs = remember(state.sessions.size, state.ideCount, state.appCount, state.cliCount, s) {
                        listOf(
                            StudioTabItem(key = null as SessionSourceType?, title = s.sessionsSourceAll, badge = state.sessions.size.toString()),
                            StudioTabItem(key = SessionSourceType.IDE as SessionSourceType?, title = "IDE", badge = state.ideCount.toString()),
                            StudioTabItem(key = SessionSourceType.STANDALONE_APP as SessionSourceType?, title = "App", badge = state.appCount.toString()),
                            StudioTabItem(key = SessionSourceType.CLI as SessionSourceType?, title = "CLI", badge = state.cliCount.toString())
                        )
                    }

                    StudioSlidingTabLayout(
                        items = sourceTabs,
                        selectedKey = state.activeSourceTab,
                        onSelect = { onIntent(SessionIntent.SwitchSourceTab(it)) },
                        tabHeight = 30.dp,
                        scrollable = false
                    )
                }

                // 细微垂直分割线
                VerticalDivider(
                    modifier = Modifier
                        .height(20.dp)
                        .padding(horizontal = 8.dp),
                    thickness = 1.dp,
                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
                )

                // 2.2 所属工程分面 (占满剩余空间：中间项目自主横向滚动，右侧固定“更多”不参与滚动)
                val currentCleanWs = state.currentFilter.selectedWorkspace?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }
                val isCurrentWsInTop = currentCleanWs != null && topWorkspaces.any { WorkspacePathUtils.sanitizeWorkspacePath(it) == currentCleanWs }

                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // 工程微标牌
                    FacetDimensionLabel(
                        icon = Icons.Outlined.Folder,
                        text = s.sessionsDimensionWorkspace,
                        modifier = Modifier.padding(end = 6.dp)
                    )

                    // 左侧固定常驻“全部”工程 Chip：不随中间项目滚动
                    QuickWorkspaceChip(
                        label = s.sessionsSourceAll,
                        count = currentSourceTotalSessions,
                        isSelected = currentCleanWs == null,
                        onClick = { onIntent(SessionIntent.SetWorkspaceFilter(null)) }
                    )

                    Spacer(Modifier.width(6.dp))

                    // 中间可滚动项目集群：只放具体工程项目，能显示几个就显示几个，超出的项目自主横向滚动
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .horizontalScroll(projectScrollState),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        topWorkspaces.forEach { ws ->
                            val clean = WorkspacePathUtils.sanitizeWorkspacePath(ws)
                            val name = File(ws.removePrefix("file://")).name.ifBlank { ws }
                            val count = workspaceSessionCounts[clean] ?: 0
                            QuickWorkspaceChip(
                                label = name,
                                count = count,
                               isSelected = currentCleanWs == clean,
                                onClick = { onIntent(SessionIntent.SetWorkspaceFilter(ws)) }
                            )
                        }

                        if (currentCleanWs != null && !isCurrentWsInTop) {
                            val name = File(state.currentFilter.selectedWorkspace!!.removePrefix("file://")).name.ifBlank { state.currentFilter.selectedWorkspace!! }
                            val count = workspaceSessionCounts[currentCleanWs] ?: 0
                            QuickWorkspaceChip(
                                label = name,
                                count = count,
                                isSelected = true,
                                onClick = {}
                            )
                        }
                    }

                    Spacer(Modifier.width(6.dp))

                    // 右侧固定常驻“更多”工程下拉选择器：不随中间项目滚动
                    Box {
                        val otherWorkspacesCount = (state.availableWorkspaces.size - topWorkspaces.size).coerceAtLeast(0)
                        QuickWorkspaceChip(
                            label = if (otherWorkspacesCount > 0) s.sessionsMoreWorkspaces(otherWorkspacesCount) else s.sessionsMore,
                            trailingIcon = Icons.Outlined.ArrowDropDown,
                            isSelected = showProjectFilterMenu || (currentCleanWs != null && !isCurrentWsInTop),
                            onClick = { showProjectFilterMenu = !showProjectFilterMenu }
                        )

                        WorkspaceFilterDropdown(
                            expanded = showProjectFilterMenu,
                            onDismissRequest = { showProjectFilterMenu = false },
                            currentWorkspace = state.currentFilter.selectedWorkspace,
                            availableWorkspaces = state.availableWorkspaces,
                            workspaceSessionCounts = workspaceSessionCounts,
                            totalSessionsCount = currentSourceTotalSessions,
                            onSelectWorkspace = {
                                onIntent(SessionIntent.SetWorkspaceFilter(it))
                                showProjectFilterMenu = false
                            }
                        )
                    }
                }
            }
        }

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
                        // 键盘方向键 (↑ / ↓) 毫秒级极速巡检导航
                        if (keyEvent.type == KeyEventType.KeyDown) {
                            when (keyEvent.key) {
                                Key.DirectionDown -> {
                                    if (visibleSessions.isNotEmpty()) {
                                        val currentIndex = visibleSessions.indexOfFirst { it.id == state.activeSession?.id }
                                        val nextIndex = if (currentIndex == -1) 0 else (currentIndex + 1).coerceAtMost(visibleSessions.lastIndex)
                                        if (nextIndex != currentIndex) {
                                            val target = visibleSessions[nextIndex]
                                            onIntent(SessionIntent.SelectSession(target.id))
                                            val scrollIndex = calculateScrollItemIndex(
                                                sessionId = target.id,
                                                groupByPath = state.currentFilter.groupByPath,
                                                groups = state.groups,
                                                filteredSessions = state.filteredSessions
                                            )
                                            coroutineScope.launch { listState.animateScrollToItem(scrollIndex) }
                                        }
                                    }
                                    true
                                }

                                Key.DirectionUp -> {
                                    if (visibleSessions.isNotEmpty()) {
                                        val currentIndex = visibleSessions.indexOfFirst { it.id == state.activeSession?.id }
                                        val prevIndex = if (currentIndex == -1) 0 else (currentIndex - 1).coerceAtLeast(0)
                                        if (prevIndex != currentIndex) {
                                            val target = visibleSessions[prevIndex]
                                            onIntent(SessionIntent.SelectSession(target.id))
                                            val scrollIndex = calculateScrollItemIndex(
                                                sessionId = target.id,
                                                groupByPath = state.currentFilter.groupByPath,
                                                groups = state.groups,
                                                filteredSessions = state.filteredSessions
                                            )
                                            coroutineScope.launch { listState.animateScrollToItem(scrollIndex) }
                                        }
                                    }
                                    true
                                }

                                Key.Delete, Key.Backspace -> {
                                    if (keyEvent.isMetaPressed || keyEvent.isCtrlPressed) {
                                        state.activeSession?.let { onOpenDeleteConfirmDialog(listOf(it.id)) }
                                        true
                                    } else false
                                }

                                Key.R -> {
                                    if (keyEvent.isMetaPressed || keyEvent.isCtrlPressed) {
                                        state.activeSession?.let { onOpenRenameDialog(it) }
                                        true
                                    } else false
                                }

                                Key.F2 -> {
                                    state.activeSession?.let { onOpenRenameDialog(it) }
                                    true
                                }

                                Key.M -> {
                                    if (keyEvent.isMetaPressed || keyEvent.isCtrlPressed) {
                                        state.activeSession?.let { onOpenMoveWorkspaceDialog(it) }
                                        true
                                    } else false
                                }

                                Key.C -> {
                                    if (keyEvent.isMetaPressed || keyEvent.isCtrlPressed) {
                                        state.activeSession?.let {
                                            onIntent(SessionIntent.CopySessionId(it.id))
                                            true
                                        } ?: false
                                    } else false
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
                                val groupSessionIds = group.items.map { it.id }.toSet()
                                val isAllGroupSelected = groupSessionIds.isNotEmpty() && state.selectedSessionIds.containsAll(groupSessionIds)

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
                                            onCopySessionId = { onIntent(SessionIntent.CopySessionId(it)) },
                                            currentTimeEpochMillis = state.currentTimeEpochMillis
                                        )
                                    }
                                }

                                item(key = "group_spacer_${group.groupKey}") {
                                    Spacer(Modifier.height(10.dp))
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
                                onCopySessionId = { onIntent(SessionIntent.CopySessionId(it)) },
                                currentTimeEpochMillis = state.currentTimeEpochMillis
                            )
                        }
                    }
                }
            }
        }
    }
}



/**
 * 常用工程快捷药丸 (QuickWorkspaceChip):
 * - 高度 26dp 舒适触控与视觉排版
 * - 字号提升至 11.5sp / 10.5sp，对比清晰
 * - 选中态科技蓝高光，未选中态干净容器底
 */
@Composable
private fun QuickWorkspaceChip(
    label: String,
    count: Int? = null,
    isSelected: Boolean = false,
    trailingIcon: androidx.compose.ui.graphics.vector.ImageVector? = null,
    onClick: () -> Unit
) {
    val isDark = MaterialTheme.isDark
    val chipBg = if (isSelected) {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.45f else 0.85f)
    } else {
        StudioGlassTokens.cardBackgroundColor(isDark)
    }
    val contentColor = if (isSelected) {
        MaterialTheme.colorScheme.primary
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    Surface(
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        color = chipBg,
        border = BorderStroke(
            if (isSelected) 1.dp else 0.8.dp,
            if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.60f)
            else StudioGlassTokens.cleanBorderColor(isDark, false)
        ),
        modifier = Modifier
            .clip(RoundedCornerShape(AppTokens.Radius.pill))
            .clickable(onClick = onClick)
            .pointerHoverIcon(PointerIcon.Hand)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 9.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium.copy(
                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium
                ),
                color = contentColor
            )
            if (count != null) {
                Text(
                    text = "$count",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal
                    ),
                    color = if (isSelected) contentColor else contentColor.copy(alpha = 0.80f)
                )
            }
            if (trailingIcon != null) {
                Icon(
                    imageVector = trailingIcon,
                    contentDescription = null,
                    modifier = Modifier.size(14.dp),
                    tint = contentColor
                )
            }
        }
    }
}

/**
 * 高级工作区筛选弹出层
 */
@Composable
private fun WorkspaceFilterDropdown(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    currentWorkspace: String?,
    availableWorkspaces: List<String>,
    workspaceSessionCounts: Map<String, Int>,
    totalSessionsCount: Int,
    onSelectWorkspace: (String?) -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val bg = if (isDark) MaterialTheme.colorScheme.surfaceContainer else MaterialTheme.colorScheme.surfaceContainerLow
    val borderClr = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.45f else 0.70f)
    var searchQuery by remember(expanded) { mutableStateOf("") }

    val cleanCurrentWs = currentWorkspace?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }

    val sortedWorkspaces = remember(availableWorkspaces, workspaceSessionCounts) {
        availableWorkspaces.sortedWith(
            compareByDescending<String> { ws ->
                workspaceSessionCounts[WorkspacePathUtils.sanitizeWorkspacePath(ws)] ?: 0
            }.thenBy { ws ->
                File(ws.removePrefix("file://")).name.lowercase()
            }
        )
    }

    val filteredWorkspaces = remember(sortedWorkspaces, searchQuery) {
        if (searchQuery.isBlank()) {
            sortedWorkspaces
        } else {
            val q = searchQuery.trim().lowercase()
            sortedWorkspaces.filter { ws ->
                val name = File(ws.removePrefix("file://")).name.lowercase()
                val path = ws.lowercase()
                name.contains(q) || path.contains(q)
            }
        }
    }

    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        modifier = Modifier
            .width(480.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(bg)
            .border(1.dp, borderClr, RoundedCornerShape(12.dp)),
        properties = PopupProperties(focusable = true)
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // 搜索框
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 10.dp, vertical = 8.dp)
            ) {
                BasicTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    singleLine = true,
                    textStyle = MaterialTheme.typography.bodySmall.copy(
                        color = MaterialTheme.colorScheme.onSurface
                    ),
                    cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                    decorationBox = { innerTextField ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(32.dp)
                                .clip(RoundedCornerShape(6.dp))
                                .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.40f else 0.65f))
                                .border(BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)), RoundedCornerShape(6.dp))
                                .padding(horizontal = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                Icons.Outlined.Search,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
                            )
                            Box(modifier = Modifier.weight(1f)) {
                                if (searchQuery.isEmpty()) {
                                    Text(
                                        s.sessionsSearchWorkspacePlaceholder,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                                    )
                                }
                                innerTextField()
                            }
                            if (searchQuery.isNotEmpty()) {
                                Box(
                                    modifier = Modifier
                                        .size(14.dp)
                                        .clip(CircleShape)
                                        .clickable { searchQuery = "" },
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        Icons.Outlined.Close,
                                        contentDescription = s.sessionsClear,
                                        modifier = Modifier.size(10.dp),
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }
                        }
                    }
                )
            }

            HorizontalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f),
                thickness = 0.8.dp
            )

            // 列表
            val scrollState = rememberScrollState()
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 340.dp)
                    .verticalScroll(scrollState)
                    .padding(horizontal = 6.dp, vertical = 4.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                if (searchQuery.isBlank() || s.sessionsFilterAllWorkspaces.contains(searchQuery.trim(), ignoreCase = true)) {
                    WorkspaceMenuItemRow(
                        title = s.sessionsFilterAllWorkspaces,
                        subtitle = s.sessionsViewAllSubtitle,
                        sessionCount = totalSessionsCount,
                        isSelected = cleanCurrentWs == null,
                        icon = Icons.Outlined.FolderCopy,
                        onClick = {
                            onSelectWorkspace(null)
                            onDismissRequest()
                        }
                    )
                    HorizontalDivider(
                        modifier = Modifier.padding(vertical = 2.dp, horizontal = 4.dp),
                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
                        thickness = 0.5.dp
                    )
                }

                if (filteredWorkspaces.isEmpty()) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 20.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            s.sessionsNoMatchingWorkspaces,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                        )
                    }
                } else {
                    filteredWorkspaces.forEach { ws ->
                        val cleanWs = WorkspacePathUtils.sanitizeWorkspacePath(ws)
                        val wsName = File(ws.removePrefix("file://")).name.ifBlank { ws }
                        val displayPath = formatDisplayPath(ws)
                        val count = workspaceSessionCounts[cleanWs] ?: 0
                        val isSelected = cleanCurrentWs == cleanWs

                        WorkspaceMenuItemRow(
                            title = wsName,
                            subtitle = displayPath,
                            sessionCount = count,
                            isSelected = isSelected,
                            icon = Icons.Outlined.Folder,
                            onClick = {
                                onSelectWorkspace(ws)
                                onDismissRequest()
                            }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun WorkspaceMenuItemRow(
    title: String,
    subtitle: String,
    sessionCount: Int,
    isSelected: Boolean,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    onClick: () -> Unit
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.isDark

    val itemBg = when {
        isSelected -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.70f)
        isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.75f)
        else -> Color.Transparent
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(6.dp))
            .background(itemBg)
            .hoverable(interactionSource)
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Row(
            modifier = Modifier.weight(1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(26.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .background(
                        if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)
                        else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f)
                    ),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    icon,
                    contentDescription = null,
                    modifier = Modifier.size(14.dp),
                    tint = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                    color = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        Spacer(Modifier.width(6.dp))

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Surface(
                shape = RoundedCornerShape(AppTokens.Radius.pill),
                color = if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)
                else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
            ) {
                Text(
                    text = "$sessionCount",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.Medium,
                    color = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                )
            }
            if (isSelected) {
                Icon(
                    Icons.Outlined.Check,
                    contentDescription = null,
                    modifier = Modifier.size(13.dp),
                    tint = MaterialTheme.colorScheme.primary
                )
            }
        }
    }
}

/**
 * 工程路径分组折叠头部
 */
@Composable
private fun SessionGroupHeader(
    group: SessionGroup,
    isSelectionMode: Boolean,
    isGroupChecked: Boolean,
    onToggleGroupCheck: () -> Unit,
    onToggleExpand: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val rotation by animateFloatAsState(
        targetValue = if (group.isExpanded) 90f else 0f,
        animationSpec = spring(stiffness = Spring.StiffnessMediumLow)
    )

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    // 悬停区域通栏背景色（实底平铺，消除下层内容穿透漏光，跟随主题浮岛规范）
    val groupBg by animateColorAsState(
        targetValue = when {
            isHovered -> if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surfaceContainer
            else -> StudioGlassTokens.topBarBackgroundColor(isDark)
        },
        animationSpec = tween(150),
        label = "GroupHeaderBg"
    )

    val bottomDividerColor = if (isDark) {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.50f)
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .clickable(interactionSource = interactionSource, indication = ripple(), onClick = onToggleExpand)
            .drawBehind {
                // 仅保留底部微分割线，彻底消除生硬笨拙的内嵌圆角边框
                val strokeWidth = 0.8.dp.toPx()
                drawLine(
                    color = bottomDividerColor,
                    start = Offset(0f, size.height),
                    end = Offset(size.width, size.height),
                    strokeWidth = strokeWidth
                )
            },
        shape = RectangleShape,
        color = groupBg,
        shadowElevation = 0.dp
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 6.dp, vertical = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.weight(1f)
            ) {
                if (isSelectionMode) {
                    StudioCheckbox(
                        checked = isGroupChecked,
                        onCheckedChange = { onToggleGroupCheck() },
                        modifier = Modifier.pointerHoverIcon(PointerIcon.Hand)
                    )
                }

                // 折叠 / 展开微箭头 (平滑旋转 0 -> 90)
                Icon(
                    Icons.Outlined.ChevronRight,
                    contentDescription = null,
                    modifier = Modifier
                        .size(16.dp)
                        .rotate(rotation),
                    tint = if (group.isExpanded) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                )

                // 文件夹专属质感底座 (24dp x 24dp)
                Surface(
                    shape = RoundedCornerShape(5.dp),
                    color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.60f),
                    border = BorderStroke(0.8.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.25f)),
                    modifier = Modifier.size(24.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            Icons.Outlined.Folder,
                            contentDescription = null,
                            modifier = Modifier.size(13.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    }
                }

                // 强化工程标题：清晰干练，无多余内嵌线框束缚
                Text(
                    text = group.label,
                    style = MaterialTheme.typography.titleMedium.copy(
                        fontWeight = FontWeight.SemiBold,
                        fontSize = 13.5.sp
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                    color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.60f),
                    border = BorderStroke(0.6.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.30f))
                ) {
                    Text(
                        text = s.sessionsGroupCount(group.items.size),
                        style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.SemiBold),
                        color = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                    )
                }
                Text(
                    text = formatBytes(group.totalSizeBytes),
                    style = MaterialTheme.typography.labelSmall.copy(fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.70f)
                )
            }
        }
    }
}

/**
 * 分面维度徽章标牌 (FacetDimensionLabel):
 * - 用于明确标识正交筛选维度（如“来源”、“工程”），采用微圆角矩形底座与语义图标
 * - 物理形态区别于可点击筛选的 Pill 药丸，强化标题层级与品牌科技感
 */
@Composable
private fun FacetDimensionLabel(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    text: String,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.isDark
    Surface(
        shape = RoundedCornerShape(7.dp),
        color = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.14f else 0.08f),
        border = BorderStroke(
            1.dp,
            MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.32f else 0.20f)
        ),
        modifier = modifier.height(28.dp)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(13.dp),
                tint = MaterialTheme.colorScheme.primary
            )
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 11.5.sp,
                    letterSpacing = 0.5.sp
                ),
                color = MaterialTheme.colorScheme.primary
            )
        }
    }
}

/**
 * 精确计算指定会话在 LazyColumn 中的真实 Item 绝对索引。
 * 在分组模式下，LazyColumn 包含了各分组的 stickyHeader 与折叠展开状态下的 items 及 group_spacer，
 * 本函数确保键盘导航上下滚动视口能够精准对齐到真实卡片位置，消除漂移。
 */
private fun calculateScrollItemIndex(
    sessionId: String,
    groupByPath: Boolean,
    groups: List<SessionGroup>,
    filteredSessions: List<SessionSummary>
): Int {
    if (!groupByPath) {
        val idx = filteredSessions.indexOfFirst { it.id == sessionId }
        return if (idx >= 0) idx else 0
    }
    var itemIndex = 0
    for (group in groups) {
        // stickyHeader(key = "group_${group.groupKey}") 占据 1 个 item 位置
        itemIndex++
        if (group.isExpanded) {
            val sessionIndexInGroup = group.items.indexOfFirst { it.id == sessionId }
            if (sessionIndexInGroup != -1) {
                return itemIndex + sessionIndexInGroup
            }
            itemIndex += group.items.size
            // item(key = "group_spacer_${group.groupKey}") 占据 1 个 item 位置
            itemIndex++
        }
    }
    return 0
}




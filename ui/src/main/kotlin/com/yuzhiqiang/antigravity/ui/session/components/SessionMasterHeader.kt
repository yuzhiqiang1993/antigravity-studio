package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.FormatListBulleted
import androidx.compose.material.icons.automirrored.outlined.Sort
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.SessionSortOrder
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionUiState
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils

@Composable
internal fun SessionMasterHeader(
    state: SessionUiState,
    workspaceSessionCounts: Map<String, Int> = emptyMap(),
    onIntent: (SessionIntent) -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    var showSortMenu by remember { mutableStateOf(false) }
    var showAutoRefreshDropdown by remember { mutableStateOf(false) }
    var showWorkspaceDropdown by remember { mutableStateOf(false) }

        StudioGlassSurface(
            modifier = modifier.fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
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
                // 左侧检索与过滤控制组：搜索框 + 规范工程选择器 + 跨端接力快捷药丸
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioSearchField(
                        value = state.currentFilter.query,
                        onValueChange = { onIntent(SessionIntent.SearchQueryChanged(it)) },
                        placeholder = s.sessionsSearchPlaceholder,
                        height = 34.dp,
                        fontSize = StudioDesignTokens.TextSize.label,
                        modifier = Modifier.widthIn(min = 180.dp, max = 240.dp)
                    )

                    // 1. 规范工程工作区下拉选择器 (解决 30+ 工程挤压横条的痛点，支持秒搜与一键重置)
                    val currentCleanWs = state.currentFilter.selectedWorkspace?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }
                    val selectedWsName = currentCleanWs?.let { WorkspacePathUtils.fileName(it).ifBlank { it } }
                    val selectedWsCount = currentCleanWs?.let { workspaceSessionCounts[it] } ?: 0

                    Box {
                        val wsLabel = if (currentCleanWs != null) {
                            "$selectedWsName ($selectedWsCount)"
                        } else {
                            "${s.sessionsDimensionWorkspace} (${state.availableWorkspaces.size})"
                        }

                        StudioDropdownTrigger(
                            text = wsLabel,
                            leadingIcon = Icons.Outlined.Folder,
                            isActive = currentCleanWs != null,
                            height = 34.dp,
                            onClick = { showWorkspaceDropdown = !showWorkspaceDropdown }
                        )

                        WorkspaceFilterDropdown(
                            expanded = showWorkspaceDropdown,
                            onDismissRequest = { showWorkspaceDropdown = false },
                            currentWorkspace = state.currentFilter.selectedWorkspace,
                            availableWorkspaces = state.availableWorkspaces,
                            workspaceSessionCounts = workspaceSessionCounts,
                            totalSessionsCount = state.sessions.size,
                            onSelectWorkspace = {
                                onIntent(SessionIntent.SetWorkspaceFilter(it))
                                showWorkspaceDropdown = false
                            }
                        )
                    }
                }

                Spacer(Modifier.width(12.dp))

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
                                height = 34.dp,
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

                    // 2. 视图组织区：平铺 vs 目录树双联文字分段 (清理已收归至批量栏，空间充裕大方)
                    val isGrouped = state.currentFilter.groupByPath
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surface,
                        border = BorderStroke(
                            1.dp,
                            if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.70f)
                        ),
                        modifier = Modifier.height(34.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(2.dp)
                        ) {
                            // 平铺列表
                            StudioTooltip(text = s.sessionsViewFlatTooltip) {
                                Row(
                                    modifier = Modifier
                                        .height(28.dp)
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(
                                            if (!isGrouped) MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.50f else 0.85f)
                                            else Color.Transparent
                                        )
                                        .clickable { if (isGrouped) onIntent(SessionIntent.ToggleGroupByPath) }
                                        .padding(horizontal = 10.dp)
                                        .pointerHoverIcon(PointerIcon.Hand),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Outlined.FormatListBulleted,
                                        contentDescription = null,
                                        tint = if (!isGrouped) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(14.dp)
                                    )
                                    Text(
                                        text = s.sessionsViewFlat,
                                        style = MaterialTheme.typography.labelMedium.copy(
                                            fontSize = StudioDesignTokens.TextSize.label,
                                            fontWeight = if (!isGrouped) FontWeight.SemiBold else FontWeight.Medium
                                        ),
                                        color = if (!isGrouped) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }

                            // 目录分组
                            StudioTooltip(text = s.sessionsViewGroupedTooltip) {
                                Row(
                                    modifier = Modifier
                                        .height(28.dp)
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(
                                            if (isGrouped) MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.50f else 0.85f)
                                            else Color.Transparent
                                        )
                                        .clickable { if (!isGrouped) onIntent(SessionIntent.ToggleGroupByPath) }
                                        .padding(horizontal = 10.dp)
                                        .pointerHoverIcon(PointerIcon.Hand),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.AccountTree,
                                        contentDescription = null,
                                        tint = if (isGrouped) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(14.dp)
                                    )
                                    Text(
                                        text = s.sessionsViewGrouped,
                                        style = MaterialTheme.typography.labelMedium.copy(
                                            fontSize = StudioDesignTokens.TextSize.label,
                                            fontWeight = if (isGrouped) FontWeight.SemiBold else FontWeight.Medium
                                        ),
                                        color = if (isGrouped) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }

                            // 激活目录分组时的折叠/展开按钮
                            if (isGrouped) {
                                val allExpanded = state.groups.isNotEmpty() && state.groups.all { it.isExpanded }
                                VerticalDivider(
                                    modifier = Modifier.height(16.dp).padding(horizontal = 2.dp),
                                    thickness = 1.dp,
                                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
                                )
                                StudioTooltip(text = if (allExpanded) s.sessionsCollapseAll else s.sessionsExpandAll) {
                                    Box(
                                        modifier = Modifier
                                            .size(28.dp)
                                            .clip(RoundedCornerShape(6.dp))
                                            .clickable { onIntent(SessionIntent.ToggleAllGroupsExpanded) }
                                            .pointerHoverIcon(PointerIcon.Hand),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = if (allExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }

                    // 3. 批量管理主操作按钮
                    if (state.isSelectionMode) {
                        val countText = if (state.selectedSessionIds.isNotEmpty()) " (" + state.selectedSessionIds.size + ")" else ""
                        Button(
                            onClick = { onIntent(SessionIntent.ToggleBatchMode) },
                            modifier = Modifier.height(34.dp),
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.primaryContainer,
                                contentColor = MaterialTheme.colorScheme.onPrimaryContainer
                            ),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Close,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(4.dp))
                            Text(
                                text = s.sessionsBatchModeExit + countText,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = StudioDesignTokens.TextSize.label,
                                    fontWeight = FontWeight.SemiBold
                                )
                            )
                        }
                    } else {
                        StudioOutlinedButton(
                            text = s.sessionsBatchMode,
                            icon = Icons.Outlined.Checklist,
                            onClick = { onIntent(SessionIntent.ToggleBatchMode) },
                            height = 34.dp
                        )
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
                                            modifier = Modifier.size(16.dp),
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
                                            .padding(horizontal = 8.dp)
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
                                                style = MaterialTheme.typography.labelMedium.copy(
                                                    fontSize = StudioDesignTokens.TextSize.label,
                                                    fontWeight = FontWeight.SemiBold
                                                ),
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

            // 极细水平分割线 (参考 AccountsTopBar 账号池调度栏过渡方式)
            HorizontalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                thickness = 1.dp
            )

            // 第二行：宿主工作台分面过滤栏 (高度 50dp，左右 padding 16dp，上下 padding 8dp)
            SessionFacetFilterBarRow(
                state = state,
                onIntent = onIntent
            )
        }
    }
}

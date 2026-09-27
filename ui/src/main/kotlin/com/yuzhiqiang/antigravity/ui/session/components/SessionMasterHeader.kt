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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.SessionSortOrder
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionUiState
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

import java.io.File
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils

@Composable
internal fun SessionMasterHeader(
    state: SessionUiState,
    workspaceSessionCounts: Map<String, Int> = emptyMap(),
    onIntent: (SessionIntent) -> Unit,
    onOpenCleanupRuleDialog: () -> Unit,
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
                // 左侧检索与过滤控制组：搜索框 + 规范工程选择器 + 跨端接力快捷药丸
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioSearchField(
                        value = state.currentFilter.query,
                        onValueChange = { onIntent(SessionIntent.SearchQueryChanged(it)) },
                        placeholder = s.sessionsSearchPlaceholder,
                        modifier = Modifier
                            .widthIn(min = 180.dp, max = 240.dp)
                            .height(34.dp)
                    )

                    // 1. 规范工程工作区下拉选择器 (解决 30+ 工程挤压横条的痛点，支持秒搜与一键重置)
                    val currentCleanWs = state.currentFilter.selectedWorkspace?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }
                    val selectedWsName = currentCleanWs?.let { File(it).name.ifBlank { it } }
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


}

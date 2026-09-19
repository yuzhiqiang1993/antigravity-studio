package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionUiState
import com.yuzhiqiang.antigravity.ui.components.StudioGlassSurface
import com.yuzhiqiang.antigravity.ui.components.StudioSlidingTabLayout
import com.yuzhiqiang.antigravity.ui.components.StudioTabItem
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import java.io.File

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



@Composable
internal fun SessionFacetFilterBar(
    state: SessionUiState,
    workspaceSessionCounts: Map<String, Int>,
    topWorkspaces: List<String>,
    currentSourceTotalSessions: Int,
    onIntent: (SessionIntent) -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val projectScrollState = rememberScrollState()
    var showProjectFilterMenu by remember { mutableStateOf(false) }
    StudioGlassSurface(
        modifier = modifier.fillMaxWidth(),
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

                    val sourceTabs = remember(state.sessions.size, state.ideCount, state.appCount, state.cliCount, state.extensionCount, s) {
                        listOf(
                            StudioTabItem(key = null as SessionSourceType?, title = s.sessionsSourceAll, badge = state.sessions.size.toString()),
                            StudioTabItem(key = SessionSourceType.IDE as SessionSourceType?, title = "IDE", badge = state.ideCount.toString()),
                            StudioTabItem(key = SessionSourceType.STANDALONE_APP as SessionSourceType?, title = "App", badge = state.appCount.toString()),
                            StudioTabItem(key = SessionSourceType.CLI as SessionSourceType?, title = "CLI", badge = state.cliCount.toString()),
                            StudioTabItem(key = SessionSourceType.VSCODE_EXTENSION as SessionSourceType?, title = "Plugin", badge = state.extensionCount.toString())
                        )
                    }

                    StudioSlidingTabLayout(
                        items = sourceTabs,
                        selectedKey = state.activeSourceTab,
                        onSelect = { onIntent(SessionIntent.SwitchSourceTab(it)) },
                        tabHeight = 30.dp,
                        scrollable = true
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

                        val selectedWs = state.currentFilter.selectedWorkspace
                        if (selectedWs != null && !isCurrentWsInTop) {
                            val name = File(selectedWs.removePrefix("file://")).name.ifBlank { selectedWs }
                            val count = currentCleanWs?.let { workspaceSessionCounts[it] } ?: 0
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


}

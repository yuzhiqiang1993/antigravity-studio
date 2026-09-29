package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import com.yuzhiqiang.antigravity.ui.components.StudioPopover
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.PopupProperties
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.ui.components.StudioSearchField
import androidx.compose.foundation.*
import androidx.compose.foundation.text.BasicTextField
import com.yuzhiqiang.antigravity.ui.components.StudioVerticalScrollbar
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import java.io.File

/**
 * 常用工程快捷药丸 (QuickWorkspaceChip):
 * - 高度 26dp 舒适触控与视觉排版
 * - 字号提升至 11.5sp / 10.5sp，对比清晰
 * - 选中态科技蓝高光，未选中态干净容器底
 */
@Composable
internal fun QuickWorkspaceChip(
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
internal fun WorkspaceFilterDropdown(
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
    var debouncedQuery by remember(expanded) { mutableStateOf("") }

    LaunchedEffect(searchQuery) {
        if (searchQuery.isBlank()) {
            debouncedQuery = ""
        } else {
            kotlinx.coroutines.delay(120L)
            debouncedQuery = searchQuery.trim().lowercase()
        }
    }

    val cleanCurrentWs = currentWorkspace?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }

    val sortedWorkspaces = remember(availableWorkspaces, workspaceSessionCounts) {
        availableWorkspaces.sortedWith(
            compareByDescending<String> { ws ->
                workspaceSessionCounts[WorkspacePathUtils.sanitizeWorkspacePath(ws)] ?: 0
            }.thenBy { ws ->
                File(WorkspacePathUtils.sanitizeWorkspacePath(ws)).name.lowercase()
            }
        )
    }

    val filteredWorkspaces = remember(sortedWorkspaces, debouncedQuery) {
        if (debouncedQuery.isBlank()) {
            sortedWorkspaces
        } else {
            sortedWorkspaces.filter { ws ->
                val name = File(WorkspacePathUtils.sanitizeWorkspacePath(ws)).name.lowercase()
                val path = ws.lowercase()
                name.contains(debouncedQuery) || path.contains(debouncedQuery)
            }
        }
    }

    StudioPopover(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        modifier = Modifier.width(480.dp)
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
                if (debouncedQuery.isBlank() || s.sessionsFilterAllWorkspaces.contains(debouncedQuery, ignoreCase = true)) {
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
                        val wsName = File(cleanWs).name.ifBlank { ws }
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

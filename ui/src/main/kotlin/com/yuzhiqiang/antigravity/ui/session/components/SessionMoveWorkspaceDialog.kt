package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.i18n.strings
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioDialogScaffold
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioTextField
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens


/**
 * 3. 迁移所属工作区对话框 (极速精准选择与统一检索)
 */
@Composable
fun SessionMoveWorkspaceDialog(
    targetSessions: List<SessionSummary>,
    availableWorkspaces: List<String>,
    workspaceSessionCounts: Map<String, Int> = emptyMap(),
    onDismiss: () -> Unit,
    onConfirmMove: (String) -> Unit
) {
    val s = strings()
    val platform = LocalDesktopPlatform.current
    val scope = rememberCoroutineScope()
    val isMultiple = targetSessions.size > 1
    val singleSession = targetSessions.firstOrNull()
    val originalClean = remember(singleSession) {
        singleSession?.workspacePath?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }.orEmpty()
    }
    val currentProjectName = remember(singleSession, originalClean) {
        singleSession?.workspaceName?.ifBlank { WorkspacePathUtils.fileName(originalClean).ifBlank { originalClean } } ?: originalClean
    }

    // 用户已选中的目标工程绝对路径
    var selectedTargetWorkspace by remember { mutableStateOf<String?>(null) }
    // 搜索过滤与直接路径输入
    var searchQuery by remember { mutableStateOf("") }

    // 格式化展示路径（将系统用户目录 /Users/xxx 智能简化为 ~）
    val userHome = platform.environment.userHome

    // 候选工程去重归一化与排序：当前工程排在首位以供对照，其余按会话数倒序
    val processedWorkspaces = remember(availableWorkspaces, workspaceSessionCounts, originalClean, isMultiple) {
        availableWorkspaces
            .map { WorkspacePathUtils.sanitizeWorkspacePath(it) }
            .filter { it.isNotBlank() }
            .distinct()
            .sortedWith(
                compareByDescending<String> { ws ->
                    if (!isMultiple && ws.equals(originalClean, ignoreCase = true)) 1 else 0
                }.thenByDescending { ws ->
                    workspaceSessionCounts[ws] ?: 0
                }.thenBy { ws ->
                    WorkspacePathUtils.fileName(ws).lowercase()
                }
            )
    }

    // 实时搜索过滤
    val queryTrimmed = searchQuery.trim()
    val filteredCandidates = remember(processedWorkspaces, queryTrimmed) {
        if (queryTrimmed.isBlank()) processedWorkspaces
        else {
            val q = queryTrimmed.lowercase()
            processedWorkspaces.filter { ws ->
                WorkspacePathUtils.fileName(ws).lowercase().contains(q) || ws.lowercase().contains(q)
            }
        }
    }

    // 判断用户当前输入的文本是否是一个不在列表中的自定义绝对路径
    val sanitizedCustomInput = remember(queryTrimmed) {
        WorkspacePathUtils.sanitizeWorkspacePath(queryTrimmed)
    }
    LaunchedEffect(searchQuery, platform) {
        val requestedInput = searchQuery
        val requestedPath = sanitizedCustomInput
        if (requestedPath.startsWith("/")) {
            val isDirectory = platform.isDirectory(requestedPath)
            currentCoroutineContext().ensureActive()
            // 输入或手动选择已变化时，旧目录探测不能覆盖当前目标。
            if (isDirectory && searchQuery == requestedInput && selectedTargetWorkspace == null) {
                selectedTargetWorkspace = requestedPath
            }
        }
    }
    val isCustomPathInput = remember(sanitizedCustomInput, processedWorkspaces) {
        sanitizedCustomInput.isNotBlank() &&
                (sanitizedCustomInput.startsWith("/") || sanitizedCustomInput.startsWith("~")) &&
                processedWorkspaces.none { it.equals(sanitizedCustomInput, ignoreCase = true) }
    }

    // 确认按钮是否可用
    val targetWorkspace = selectedTargetWorkspace
    val canConfirm = !targetWorkspace.isNullOrBlank() &&
            (isMultiple || !targetWorkspace.equals(originalClean, ignoreCase = true))

    StudioDialogScaffold(
        title = if (isMultiple) s.sessionsMoveWorkspaceBatchTitle else s.sessionsMoveWorkspaceTitle,
        subtitle = if (isMultiple) s.sessionsMoveWorkspaceBatchSubtitle(targetSessions.size) else s.sessionsMoveWorkspaceSingleSubtitle(currentProjectName),
        icon = Icons.AutoMirrored.Outlined.DriveFileMove,
        maxWidth = 520.dp,
        onDismiss = onDismiss,
        actions = {
            StudioOutlinedButton(
                text = s.sessionsBatchCancel,
                onClick = onDismiss
            )
            Spacer(Modifier.width(8.dp))
            StudioButton(
                text = if (isMultiple) s.sessionsMoveWorkspaceBatchConfirm(targetSessions.size) else s.commonConfirm,
                enabled = canConfirm,
                onClick = {
                    val target = selectedTargetWorkspace
                    if (target != null && canConfirm) {
                        onConfirmMove(target)
                    }
                }
            )
        }
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            // 1. 统一检索与工程路径快捷输入栏（遵循 App 统一 StudioTextField 紧凑规范）
            StudioTextField(
                value = searchQuery,
                onValueChange = { input ->
                    searchQuery = input
                    selectedTargetWorkspace = null
                },
                modifier = Modifier.fillMaxWidth(),
                placeholder = s.sessionsMoveWorkspaceSearchPlaceholder,
                singleLine = true,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Search,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                trailingIcon = {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        if (searchQuery.isNotBlank()) {
                            IconButton(
                                onClick = {
                                    searchQuery = ""
                                    selectedTargetWorkspace = null
                                },
                                modifier = Modifier.size(24.dp)
                            ) {
                                Icon(
                                    Icons.Outlined.Close,
                                    contentDescription = s.sessionsClear,
                                    modifier = Modifier.size(13.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }
                        StudioTooltip(text = s.sessionsMoveWorkspaceBrowseTooltip) {
                            IconButton(
                                onClick = {
                                    scope.launch {
                                        val picked = platform.pickPath(
                                            title = s.sessionsMoveWorkspacePickerTitle,
                                            forDirectory = true
                                        )
                                        currentCoroutineContext().ensureActive()
                                        if (picked != null) {
                                            val path = WorkspacePathUtils.sanitizeWorkspacePath(picked)
                                            selectedTargetWorkspace = path
                                            searchQuery = path
                                        }
                                    }
                                },
                                modifier = Modifier.size(24.dp)
                            ) {
                                Icon(
                                    Icons.Outlined.FolderOpen,
                                    contentDescription = s.sessionsMoveWorkspaceBrowseTooltip,
                                    modifier = Modifier.size(16.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                            }
                        }
                    }
                }
            )

            // 2. 状态小标头：指示选中目标或结果统计
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 2.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                val targetWs = selectedTargetWorkspace
                if (targetWs != null && !targetWs.equals(originalClean, ignoreCase = true)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = s.sessionsMoveWorkspaceSelectedTargetPrompt,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            text = WorkspacePathUtils.fileName(targetWs).ifBlank { targetWs },
                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                            color = MaterialTheme.colorScheme.primary
                        )
                    }
                } else {
                    Text(
                        text = s.sessionsMoveWorkspaceSelectPrompt,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                Text(
                    text = s.sessionsMoveWorkspaceCandidateCount(filteredCandidates.size),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f)
                )
            }

            // 3. 候选工程工作区核心列表区
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 260.dp, max = 340.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                // 自定义新路径提示项
                if (isCustomPathInput) {
                    val isCustomSelected = selectedTargetWorkspace?.equals(sanitizedCustomInput, ignoreCase = true) == true
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = if (isCustomSelected) {
                            MaterialTheme.colorScheme.primaryContainer
                        } else {
                            MaterialTheme.colorScheme.primary.copy(alpha = 0.08f)
                        },
                        border = BorderStroke(
                            if (isCustomSelected) 1.5.dp else 1.dp,
                            if (isCustomSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
                        ),
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { selectedTargetWorkspace = sanitizedCustomInput }
                            .pointerHoverIcon(PointerIcon.Hand)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                Icons.Outlined.CreateNewFolder,
                                contentDescription = null,
                                modifier = Modifier.size(18.dp),
                                tint = MaterialTheme.colorScheme.primary
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = WorkspacePathUtils.fileName(sanitizedCustomInput).ifBlank { sanitizedCustomInput },
                                        style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Bold),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)
                                    ) {
                                        Text(
                                            text = s.sessionsMoveWorkspaceCustomProject,
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                            color = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp)
                                        )
                                    }
                                }
                                Text(
                                    text = formatDisplayPath(sanitizedCustomInput, userHome),
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            if (isCustomSelected) {
                                Icon(
                                    Icons.Outlined.Check,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                            }
                        }
                    }
                }

                if (filteredCandidates.isEmpty() && !isCustomPathInput) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 32.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = s.sessionsMoveWorkspaceNoMatches,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                        )
                    }
                } else {
                    filteredCandidates.forEach { ws ->
                        val isCurrent = !isMultiple && ws.equals(originalClean, ignoreCase = true)
                        val isSelected = selectedTargetWorkspace?.equals(ws, ignoreCase = true) == true
                        val folderName = WorkspacePathUtils.fileName(ws).ifBlank { ws }
                        val displayPath = formatDisplayPath(ws, userHome)
                        val count = workspaceSessionCounts[ws]

                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = when {
                                isSelected -> MaterialTheme.colorScheme.primaryContainer
                                isCurrent -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.20f)
                                else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.40f)
                            },
                            border = BorderStroke(
                                if (isSelected) 1.5.dp else 1.dp,
                                when {
                                    isSelected -> MaterialTheme.colorScheme.primary
                                    isCurrent -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)
                                    else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
                                }
                            ),
                            modifier = Modifier
                                .fillMaxWidth()
                                .then(
                                    if (isCurrent) {
                                        Modifier
                                    } else {
                                        Modifier
                                            .clickable { selectedTargetWorkspace = ws }
                                            .pointerHoverIcon(PointerIcon.Hand)
                                    }
                                )
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(
                                    Icons.Outlined.Folder,
                                    contentDescription = null,
                                    modifier = Modifier.size(17.dp),
                                    tint = when {
                                        isSelected -> MaterialTheme.colorScheme.primary
                                        isCurrent -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                                    }
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(
                                            text = folderName,
                                            style = MaterialTheme.typography.bodySmall.copy(
                                                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.SemiBold
                                            ),
                                            color = when {
                                                isSelected -> MaterialTheme.colorScheme.onPrimaryContainer
                                                isCurrent -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.55f)
                                                else -> MaterialTheme.colorScheme.onSurface
                                            },
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (isCurrent) {
                                            Surface(
                                                shape = RoundedCornerShape(4.dp),
                                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                                            ) {
                                                Text(
                                                    text = s.sessionsMoveWorkspaceCurrentBadge,
                                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                                                )
                                            }
                                        }
                                    }
                                    Spacer(Modifier.height(1.dp))
                                    Text(
                                        text = displayPath,
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = when {
                                            isSelected -> MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.80f)
                                            isCurrent -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                            else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                                        },
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                if (isSelected) {
                                    Icon(
                                        Icons.Outlined.Check,
                                        contentDescription = null,
                                        modifier = Modifier.size(16.dp),
                                        tint = MaterialTheme.colorScheme.primary
                                    )
                                } else if (count != null && count > 0) {
                                    Text(
                                        text = s.sessionsMoveWorkspaceCount(count),
                                        style = MaterialTheme.typography.labelSmall,
                                        color = if (isCurrent) {
                                            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                        } else {
                                            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.70f)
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

/**
 * 3.1 兼容单会话调用重载
 */
@Composable
fun SessionMoveWorkspaceDialog(
    targetSession: SessionSummary,
    availableWorkspaces: List<String>,
    workspaceSessionCounts: Map<String, Int> = emptyMap(),
    onDismiss: () -> Unit,
    onConfirmMove: (String) -> Unit
) = SessionMoveWorkspaceDialog(
    targetSessions = listOf(targetSession),
    availableWorkspaces = availableWorkspaces,
    workspaceSessionCounts = workspaceSessionCounts,
    onDismiss = onDismiss,
    onConfirmMove = onConfirmMove
)

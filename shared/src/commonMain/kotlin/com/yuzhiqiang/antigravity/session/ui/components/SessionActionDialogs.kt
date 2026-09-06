package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.SessionCleanupRule
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioDialogScaffold
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioTextField
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.dialogs.ConfirmDialog
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.screens.models.AiTitleModelOption
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import java.io.File
import com.yuzhiqiang.antigravity.ui.screens.models.DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 1. 会话重命名与 AI 智能生成一体化对话框 (SessionRenameDialog):
 * - 支持用户手动键入与编辑微调
 * - 无缝集成 AI 智能提炼大模型能力，直接在当前弹窗中生成
 * - AI 提炼完成后自动填入输入框，提供重新生成、恢复原标题等多维支持
 */
@Composable
fun SessionRenameDialog(
    targetSession: SessionSummary,
    isAiGenerating: Boolean = false,
    suggestedTitle: String? = null,
    currentAiTitleModel: String = "gemini-3.8-flash-high",
    availableGeminiModels: List<AiTitleModelOption> = DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS,
    hasLoggedInAccount: Boolean = true,
    onNavigateToAccounts: () -> Unit = {},
    onUpdateAiTitleModel: ((String) -> Unit)? = null,
    onDismiss: () -> Unit,
    onConfirmRename: (String) -> Unit,
    onTriggerAiSuggest: () -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    var renameText by remember { mutableStateOf(targetSession.title) }

    // 1. 打开弹窗时，仅当已登录账号时自动执行 AI 智能提炼
    LaunchedEffect(targetSession.id, hasLoggedInAccount) {
        if (hasLoggedInAccount) {
            onTriggerAiSuggest()
        }
    }

    // 当 AI 提炼出新标题时，自动智能填入输入框供用户检阅与微调
    LaunchedEffect(suggestedTitle) {
        if (!suggestedTitle.isNullOrBlank()) {
            renameText = suggestedTitle
        }
    }

    StudioDialogScaffold(
        title = s.sessionsRenameDialogTitle,
        subtitle = s.sessionsRenameDialogSubtitle,
        icon = Icons.Outlined.Edit,
        maxWidth = 580.dp,
        contentPadding = PaddingValues(horizontal = 26.dp, vertical = 22.dp),
        onDismiss = onDismiss,
        actions = {
            // 左侧提供一键恢复原标题（若当前已被修改）
            if (renameText != targetSession.title) {
                TextButton(
                    onClick = { renameText = targetSession.title },
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                ) {
                    Text(
                        text = s.sessionsRenameRestoreOriginal,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
            Spacer(Modifier.weight(1f))
            StudioOutlinedButton(
                text = s.sessionsBatchCancel,
                onClick = onDismiss
            )
            Spacer(Modifier.width(8.dp))
            StudioButton(
                text = s.sessionsRenameConfirm,
                enabled = renameText.isNotBlank() && !isAiGenerating,
                onClick = {
                    if (renameText.isNotBlank()) {
                        onConfirmRename(renameText.trim())
                    }
                }
            )
        }
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
            // 1. 会话上下文与工程徽章提示（精致紧凑微卡片）
            Surface(
                shape = RoundedCornerShape(AppTokens.Radius.small),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.18f else 0.10f),
                        border = BorderStroke(0.8.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.25f))
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                Icons.Outlined.Folder,
                                contentDescription = null,
                                modifier = Modifier.size(12.dp),
                                tint = MaterialTheme.colorScheme.primary
                            )
                            Text(
                                text = targetSession.workspaceName.ifBlank { s.sessionsGeneralWorkspace },
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                    }

                    Text(
                        text = s.sessionsRenameOriginalLabel(cleanDisplayTitle(targetSession.title, targetSession.id)),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }
            }

            // 2. 核心编辑输入框 (手动输入与微调，严格单行防止高度跳动)
            OutlinedTextField(
                value = renameText,
                onValueChange = { renameText = it },
                modifier = Modifier.fillMaxWidth(),
                label = { Text(s.sessionsRenameInputLabel) },
                placeholder = { Text(s.sessionsRenameInputPlaceholder) },
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyMedium.copy(
                    fontWeight = FontWeight.Medium
                ),
                shape = RoundedCornerShape(AppTokens.Radius.small),
                trailingIcon = {
                    if (renameText.isNotEmpty()) {
                        IconButton(
                            onClick = { renameText = "" },
                            modifier = Modifier.size(24.dp)
                        ) {
                            Icon(
                                Icons.Outlined.Close,
                                contentDescription = s.sessionsClear,
                                modifier = Modifier.size(15.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                },
                colors = OutlinedTextFieldDefaults.colors(
                    focusedBorderColor = MaterialTheme.colorScheme.primary,
                    unfocusedBorderColor = MaterialTheme.colorScheme.outlineVariant
                )
            )

            // 3. AI 智能提炼微浮岛 (高度严格固定为单行稳定布局，消除生成前后高度跳变)
            Surface(
                shape = RoundedCornerShape(12.dp),
                color = if (isDark) {
                    MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.18f)
                } else {
                    MaterialTheme.colorScheme.primary.copy(alpha = 0.05f)
                },
                border = BorderStroke(
                    1.dp,
                    if (!suggestedTitle.isNullOrBlank()) MaterialTheme.colorScheme.primary.copy(alpha = 0.40f)
                    else MaterialTheme.colorScheme.primary.copy(alpha = 0.20f)
                ),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier
                            .weight(1f)
                            .padding(end = 12.dp)
                    ) {
                        if (!hasLoggedInAccount) {
                            Icon(
                                Icons.Outlined.AccountCircle,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                                tint = AppStatusColors.warning
                            )
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                modifier = Modifier.weight(1f, fill = false)
                            ) {
                                Text(
                                    text = s.sessionsRenameNotLoggedIn,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                Text(
                                    text = s.sessionsRenameGoToLogin,
                                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                    color = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(4.dp))
                                        .clickable {
                                            onDismiss()
                                            onNavigateToAccounts()
                                        }
                                )
                            }
                        } else if (isAiGenerating) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.primary
                            )
                            Text(
                                text = s.sessionsRenameAiGenerating,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.primary,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        } else {
                            Icon(
                                Icons.Outlined.AutoAwesome,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                                tint = MaterialTheme.colorScheme.primary
                            )
                            if (!suggestedTitle.isNullOrBlank()) {
                                if (renameText == suggestedTitle) {
                                    Text(
                                        text = s.sessionsRenameAiAutoFilled,
                                        style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold),
                                        color = MaterialTheme.colorScheme.primary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                } else {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(4.dp))
                                            .clickable { renameText = suggestedTitle }
                                    ) {
                                        Text(
                                            text = s.sessionsRenameAiSuggested(suggestedTitle),
                                            style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium),
                                            color = MaterialTheme.colorScheme.primary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false)
                                        )
                                        Text(
                                            text = s.sessionsRenameAiAdopt,
                                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                }
                            } else {
                                Text(
                                    text = s.sessionsRenameAiHint,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }

                    // 智能提炼操作区 (模型选择胶囊 + 提炼按钮，高度固定 32dp 保持视觉稳定)
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        var showModelMenu by remember { mutableStateOf(false) }
                        val activeModel = currentAiTitleModel.ifBlank { "gemini-3.8-flash-high" }
                        val currentOption = availableGeminiModels.find { it.id == activeModel }
                        val displayLabel = currentOption?.displayName ?: activeModel

                        Box {
                            StudioTooltip(text = s.sessionsRenameModelTooltip(displayLabel)) {
                                Surface(
                                    onClick = { if (!isAiGenerating) showModelMenu = !showModelMenu },
                                    shape = RoundedCornerShape(8.dp),
                                    color = if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surface,
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                                    modifier = Modifier.height(32.dp)
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 8.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Text(
                                            text = displayLabel,
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                            fontWeight = FontWeight.Medium,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1
                                        )
                                        Icon(
                                            Icons.Outlined.ArrowDropDown,
                                            contentDescription = null,
                                            modifier = Modifier.size(14.dp),
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                    }
                                }
                            }

                            StudioDropdownMenu(
                                expanded = showModelMenu,
                                onDismissRequest = { showModelMenu = false },
                                modifier = Modifier.widthIn(min = 220.dp)
                            ) {
                                availableGeminiModels.forEach { option ->
                                    StudioDropdownMenuItem(
                                        text = option.displayName,
                                        isSelected = activeModel == option.id,
                                        onClick = {
                                            onUpdateAiTitleModel?.invoke(option.id)
                                            showModelMenu = false
                                            if (hasLoggedInAccount) {
                                                onTriggerAiSuggest()
                                            }
                                        }
                                    )
                                }
                            }
                        }

                        val canGenerate = hasLoggedInAccount && !isAiGenerating
                        StudioTooltip(
                            text = if (!hasLoggedInAccount) s.sessionsRenameAiButtonLoginRequired else if (isAiGenerating) s.sessionsRenameAiButtonGenerating else s.sessionsRenameAiButtonGenerate,
                            enabled = !canGenerate
                        ) {
                            StudioTonalButton(
                                text = if (isAiGenerating) s.sessionsRenameAiButtonGenerating else if (!suggestedTitle.isNullOrBlank()) s.sessionsRenameAiButtonRegenerate else s.sessionsRenameAiButtonAiGenerate,
                                icon = if (!isAiGenerating && !suggestedTitle.isNullOrBlank()) Icons.Outlined.Refresh else null,
                                enabled = canGenerate,
                                onClick = {
                                    if (hasLoggedInAccount) onTriggerAiSuggest()
                                },
                                height = 32.dp
                            )
                        }
                    }
                }
            }
        }
    }
}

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
    val isMultiple = targetSessions.size > 1
    val singleSession = targetSessions.firstOrNull()
    val originalClean = remember(singleSession) {
        singleSession?.workspacePath?.let { WorkspacePathUtils.sanitizeWorkspacePath(it) }.orEmpty()
    }
    val currentProjectName = remember(singleSession, originalClean) {
        singleSession?.workspaceName?.ifBlank { File(originalClean).name.ifBlank { originalClean } } ?: originalClean
    }

    // 用户已选中的目标工程绝对路径
    var selectedTargetWorkspace by remember { mutableStateOf<String?>(null) }
    // 搜索过滤与直接路径输入
    var searchQuery by remember { mutableStateOf("") }

    // 格式化展示路径（将系统用户目录 /Users/xxx 智能简化为 ~）
    val userHome = remember { System.getProperty("user.home").orEmpty() }
    fun formatDisplayPath(path: String): String {
        if (path.isBlank()) return ""
        return if (userHome.isNotBlank() && path.startsWith(userHome)) {
            "~" + path.removePrefix(userHome)
        } else {
            path
        }
    }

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
                    File(ws).name.lowercase()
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
                File(ws).name.lowercase().contains(q) || ws.lowercase().contains(q)
            }
        }
    }

    // 判断用户当前输入的文本是否是一个不在列表中的自定义绝对路径
    val sanitizedCustomInput = remember(queryTrimmed) {
        WorkspacePathUtils.sanitizeWorkspacePath(queryTrimmed)
    }
    val isCustomPathInput = remember(sanitizedCustomInput, processedWorkspaces) {
        sanitizedCustomInput.isNotBlank() &&
                (sanitizedCustomInput.startsWith("/") || sanitizedCustomInput.startsWith("~")) &&
                processedWorkspaces.none { it.equals(sanitizedCustomInput, ignoreCase = true) }
    }

    // 确认按钮是否可用
    val canConfirm = selectedTargetWorkspace != null &&
            selectedTargetWorkspace!!.isNotBlank() &&
            (isMultiple || !selectedTargetWorkspace.equals(originalClean, ignoreCase = true))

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
                    val sanitized = WorkspacePathUtils.sanitizeWorkspacePath(input)
                    if (sanitized.startsWith("/") && File(sanitized).isDirectory) {
                        selectedTargetWorkspace = sanitized
                    }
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
                                onClick = { searchQuery = "" },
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
                                    val picked = DesktopPlatformService.pickPath(
                                        title = s.sessionsMoveWorkspacePickerTitle,
                                        forDirectory = true
                                    )
                                    if (picked != null) {
                                        val path = WorkspacePathUtils.sanitizeWorkspacePath(picked.absolutePath)
                                        selectedTargetWorkspace = path
                                        searchQuery = path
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
                if (selectedTargetWorkspace != null && !selectedTargetWorkspace.equals(originalClean, ignoreCase = true)) {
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
                            text = File(selectedTargetWorkspace!!).name.ifBlank { selectedTargetWorkspace!! },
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
                                        text = File(sanitizedCustomInput).name.ifBlank { sanitizedCustomInput },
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
                                    text = formatDisplayPath(sanitizedCustomInput),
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
                        val folderName = File(ws).name.ifBlank { ws }
                        val displayPath = formatDisplayPath(ws)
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

/**
 * 4. 自定义高级清理规则对话框
 */
@Composable
fun SessionCleanupRuleDialog(
    currentRule: SessionCleanupRule,
    allSessions: List<SessionSummary>,
    onDismiss: () -> Unit,
    onApplyRule: (SessionCleanupRule) -> Unit,
    onResetRule: () -> Unit
) {
    val s = strings()
    var inactiveEnabled by remember { mutableStateOf(currentRule.inactiveDaysEnabled) }
    var inactiveDays by remember { mutableIntStateOf(currentRule.inactiveDays) }
    var lowInteractionEnabled by remember { mutableStateOf(currentRule.lowInteractionEnabled) }
    var maxInteractions by remember { mutableIntStateOf(currentRule.maxInteractions) }
    var abnormalEnabled by remember { mutableStateOf(currentRule.abnormalEnabled) }

    val matchedSessions =
        remember(allSessions, inactiveEnabled, inactiveDays, lowInteractionEnabled, maxInteractions, abnormalEnabled) {
            val now = System.currentTimeMillis()
            val isRuleActive = inactiveEnabled || lowInteractionEnabled || abnormalEnabled
            if (!isRuleActive) {
                emptyList()
            } else {
                allSessions.filter { session ->
                    var match = false
                    if (inactiveEnabled) {
                        val days = (now - session.updatedAtEpochMillis) / 86_400_000L
                        if (days >= inactiveDays) match = true
                    }
                    if (lowInteractionEnabled) {
                        if (session.stepCount <= maxInteractions) match = true
                    }
                    if (abnormalEnabled) {
                        if (session.isAbnormal) match = true
                    }
                    match
                }
            }
        }
    val matchedCount = matchedSessions.size
    val matchedSizeBytes = remember(matchedSessions) { matchedSessions.sumOf { it.sizeBytes } }
    val isAnyRuleActive = inactiveEnabled || lowInteractionEnabled || abnormalEnabled

    StudioDialogScaffold(
        title = s.sessionsCleanupDialogTitle,
        subtitle = s.sessionsCleanupDialogSubtitle,
        icon = Icons.Outlined.Tune,
        onDismiss = onDismiss,
        maxWidth = 640.dp,
        modifier = Modifier.width(640.dp),
        actions = {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧实时命中统计胶囊（自适应宽度，防右侧按钮被挤压）
                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                    color = if (isAnyRuleActive && matchedCount > 0) MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                    else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f),
                    border = BorderStroke(
                        0.8.dp,
                        if (isAnyRuleActive && matchedCount > 0) MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
                        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
                    ),
                    modifier = Modifier.weight(1f, fill = false)
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            if (isAnyRuleActive) Icons.Outlined.CheckCircle else Icons.Outlined.Info,
                            contentDescription = null,
                            modifier = Modifier.size(14.dp),
                            tint = if (isAnyRuleActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            text = if (isAnyRuleActive) {
                                s.sessionsCleanupMatchedCount(matchedCount, formatBytes(matchedSizeBytes))
                            } else {
                                s.sessionsCleanupNoRuleActive(allSessions.size)
                            },
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.Medium,
                            color = if (isAnyRuleActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                Spacer(Modifier.width(12.dp))

                // 右侧操作按钮组：高度统一 32dp，标准间距 8dp，禁止折行
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioOutlinedButton(
                        text = s.sessionsClearFilter,
                        onClick = onResetRule
                    )
                    StudioButton(
                        text = s.sessionsApplyFilter,
                        onClick = {
                            onApplyRule(
                                SessionCleanupRule(
                                    inactiveDaysEnabled = inactiveEnabled,
                                    inactiveDays = inactiveDays,
                                    lowInteractionEnabled = lowInteractionEnabled,
                                    maxInteractions = maxInteractions,
                                    abnormalEnabled = abnormalEnabled
                                )
                            )
                        }
                    )
                }
            }
        }
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
            // 顶部快捷预设
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = s.sessionsCleanupQuickPresets,
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.Medium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                FilterPresetChip(
                    label = s.sessionsCleanupPreset30Days,
                    isSelected = inactiveEnabled && inactiveDays == 30 && !lowInteractionEnabled && !abnormalEnabled,
                    onClick = {
                        inactiveEnabled = true
                        inactiveDays = 30
                        lowInteractionEnabled = false
                        abnormalEnabled = false
                    }
                )
                FilterPresetChip(
                    label = s.sessionsCleanupPresetLowInteraction,
                    isSelected = lowInteractionEnabled && maxInteractions == 1 && !inactiveEnabled && !abnormalEnabled,
                    onClick = {
                        lowInteractionEnabled = true
                        maxInteractions = 1
                        inactiveEnabled = false
                        abnormalEnabled = false
                    }
                )
                FilterPresetChip(
                    label = s.sessionsCleanupPresetCorruptedOnly,
                    isSelected = abnormalEnabled && !inactiveEnabled && !lowInteractionEnabled,
                    onClick = {
                        abnormalEnabled = true
                        inactiveEnabled = false
                        lowInteractionEnabled = false
                    }
                )
            }

            HorizontalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                thickness = 0.8.dp
            )

            // 1. 长时间未活动规则
            FilterRuleCard(
                title = s.sessionsCleanupInactiveTitle,
                subtitle = s.sessionsCleanupInactiveSubtitle,
                icon = Icons.Outlined.History,
                isEnabled = inactiveEnabled,
                onToggle = { inactiveEnabled = it },
                content = {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf(7, 14, 30, 90).forEach { days ->
                            FilterSegmentChip(
                                label = s.sessionsCleanupDays(days),
                                isSelected = inactiveDays == days,
                                isParentActive = inactiveEnabled,
                                onClick = {
                                    inactiveDays = days
                                    inactiveEnabled = true
                                }
                            )
                        }
                    }
                }
            )

            // 2. 几乎没聊过规则
            FilterRuleCard(
                title = s.sessionsCleanupLowInteractionTitle,
                subtitle = s.sessionsCleanupLowInteractionSubtitle,
                icon = Icons.Outlined.ChatBubbleOutline,
                isEnabled = lowInteractionEnabled,
                onToggle = { lowInteractionEnabled = it },
                content = {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf(0, 1, 3, 5).forEach { count ->
                            FilterSegmentChip(
                                label = if (count == 0) s.sessionsCleanupStepZero else s.sessionsCleanupStepMax(count),
                                isSelected = maxInteractions == count,
                                isParentActive = lowInteractionEnabled,
                                onClick = {
                                    maxInteractions = count
                                    lowInteractionEnabled = true
                                }
                            )
                        }
                    }
                }
            )

            // 3. 损坏会话规则
            FilterRuleCard(
                title = s.sessionsCleanupAbnormalTitle,
                subtitle = s.sessionsCleanupAbnormalSubtitle,
                icon = Icons.Outlined.WarningAmber,
                isEnabled = abnormalEnabled,
                isWarning = true,
                onToggle = { abnormalEnabled = it }
            )
        }
    }
}

/**
 * 5. 删除确认对话框
 */
@Composable
fun SessionDeleteConfirmDialog(
    targetIds: List<String>,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit
) {
    val s = strings()
    ConfirmDialog(
        title = s.sessionsDeleteConfirmTitle,
        message = s.sessionsDeleteConfirmDesc,
        isDestructive = true,
        confirmLabel = s.sessionsBatchDeleteCount(targetIds.size),
        onConfirm = onConfirm,
        onDismiss = onDismiss
    )
}

@Composable
private fun FilterPresetChip(
    label: String,
    isSelected: Boolean,
    onClick: () -> Unit
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val chipBg by animateColorAsState(
        when {
            isSelected -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f)
            isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.65f)
            else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f)
        },
        animationSpec = tween(150)
    )
    val borderClr by animateColorAsState(
        when {
            isSelected -> MaterialTheme.colorScheme.primary.copy(alpha = 0.60f)
            isHovered -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.70f)
            else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
        },
        animationSpec = tween(150)
    )
    val contentColor = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant

    Surface(
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        color = chipBg,
        border = BorderStroke(0.8.dp, borderClr),
        modifier = Modifier
            .hoverable(interactionSource)
            .clip(RoundedCornerShape(AppTokens.Radius.pill))
            .clickable(onClick = onClick)
            .pointerHoverIcon(PointerIcon.Hand)
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = StudioDesignTokens.TextSize.caption
            ),
            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
            color = contentColor,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp)
        )
    }
}

@Composable
private fun FilterSegmentChip(
    label: String,
    isSelected: Boolean,
    isParentActive: Boolean,
    onClick: () -> Unit,
    activeColor: Color = MaterialTheme.colorScheme.primary
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val bg by animateColorAsState(
        when {
            isSelected && isParentActive -> activeColor.copy(alpha = if (isDark) 0.22f else 0.12f)
            isSelected -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.40f else 0.55f)
            isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f)
            else -> Color.Transparent
        },
        animationSpec = tween(150)
    )
    val borderClr by animateColorAsState(
        when {
            isSelected && isParentActive -> activeColor.copy(alpha = 0.65f)
            isSelected -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.60f)
            isHovered -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.80f)
            else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
        },
        animationSpec = tween(150)
    )
    val textColor = when {
        isSelected && isParentActive -> activeColor
        isSelected -> MaterialTheme.colorScheme.onSurface
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }

    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
        color = bg,
        border = BorderStroke(1.dp, borderClr),
        modifier = Modifier
            .height(28.dp)
            .hoverable(interactionSource)
            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
            .clickable(onClick = onClick)
            .pointerHoverIcon(PointerIcon.Hand)
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 10.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = StudioDesignTokens.TextSize.caption
                ),
                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                color = textColor
            )
        }
    }
}

@Composable
private fun FilterRuleCard(
    title: String,
    subtitle: String,
    icon: ImageVector,
    isEnabled: Boolean,
    onToggle: (Boolean) -> Unit,
    isWarning: Boolean = false,
    content: (@Composable () -> Unit)? = null
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val activeBorderClr = if (isWarning) AppStatusColors.warning else MaterialTheme.colorScheme.primary
    val cardBg by animateColorAsState(
        when {
            isEnabled && isWarning -> AppStatusColors.warning.copy(alpha = if (isDark) 0.12f else 0.08f)
            isEnabled -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.12f else 0.06f)
            isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f)
            else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.20f else 0.30f)
        },
        animationSpec = tween(150)
    )
    val cardBorder by animateColorAsState(
        when {
            isEnabled -> activeBorderClr.copy(alpha = 0.55f)
            isHovered -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)
            else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)
        },
        animationSpec = tween(150)
    )

    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
        color = cardBg,
        border = BorderStroke(1.dp, cardBorder),
        modifier = Modifier
            .fillMaxWidth()
            .hoverable(interactionSource)
            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.md))
            .clickable { onToggle(!isEnabled) }
            .pointerHoverIcon(PointerIcon.Hand)
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(32.dp)
                            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
                            .background(
                                if (isEnabled) activeBorderClr.copy(alpha = 0.15f)
                                else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                            ),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            icon,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                            tint = if (isEnabled) activeBorderClr else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = title,
                            style = MaterialTheme.typography.titleSmall.copy(
                                fontSize = StudioDesignTokens.TextSize.body
                            ),
                            fontWeight = FontWeight.SemiBold,
                            color = if (isEnabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(
                                alpha = 0.85f
                            )
                        )
                        Text(
                            text = subtitle,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = StudioDesignTokens.TextSize.caption
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                        )
                    }
                }

                StudioCheckbox(
                    checked = isEnabled,
                    onCheckedChange = onToggle,
                    checkedColor = activeBorderClr,
                    modifier = Modifier.pointerHoverIcon(PointerIcon.Hand)
                )
            }

            if (content != null) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 42.dp)
                        .alpha(if (isEnabled) 1.0f else 0.65f),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    content()
                }
            }
        }
    }
}

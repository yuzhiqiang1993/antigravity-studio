package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.input.key.*
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.ui.text.input.ImeAction
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.screens.models.AiTitleModelOption
import com.yuzhiqiang.antigravity.ui.screens.models.DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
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
    val language = LocalAppLanguage.current
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    var renameText by remember { mutableStateOf(targetSession.title) }

    // 1. 打开弹窗时，如果检测到已登录账号，默认自动调用大模型智能提炼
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
                        text = s.sessionsRenameOriginalLabel(cleanDisplayTitle(targetSession.title, targetSession.id, language)),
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
                modifier = Modifier
                    .fillMaxWidth()
                    .onPreviewKeyEvent { event ->
                        if (event.type == KeyEventType.KeyDown &&
                            (event.key == Key.Enter || event.key == Key.NumPadEnter)
                        ) {
                            if (renameText.isNotBlank() && !isAiGenerating) {
                                onConfirmRename(renameText.trim())
                                true
                            } else false
                        } else false
                    },
                label = { Text(s.sessionsRenameInputLabel) },
                placeholder = { Text(s.sessionsRenameInputPlaceholder) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(
                    imeAction = ImeAction.Done
                ),
                keyboardActions = KeyboardActions(
                    onDone = {
                        if (renameText.isNotBlank() && !isAiGenerating) {
                            onConfirmRename(renameText.trim())
                        }
                    }
                ),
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

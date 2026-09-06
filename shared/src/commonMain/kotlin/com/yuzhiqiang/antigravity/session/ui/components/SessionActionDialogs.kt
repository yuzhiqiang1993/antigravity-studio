package com.yuzhiqiang.antigravity.session.ui.components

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
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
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
    onDismiss: () -> Unit,
    onConfirmRename: (String) -> Unit,
    onTriggerAiSuggest: () -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    var renameText by remember { mutableStateOf(targetSession.title) }

    // 当 AI 提炼出新标题时，自动智能填入输入框供用户检阅与微调
    LaunchedEffect(suggestedTitle) {
        if (!suggestedTitle.isNullOrBlank()) {
            renameText = suggestedTitle
        }
    }

    StudioDialogScaffold(
        title = "修改会话标题",
        subtitle = "可以手动输入，也可以让 AI 根据内容自动起名",
        icon = Icons.Outlined.Edit,
        maxWidth = 500.dp,
        contentPadding = PaddingValues(horizontal = 24.dp, vertical = 20.dp),
        onDismiss = onDismiss,
        actions = {
            // 左侧提供一键恢复原标题（若当前已被修改）
            if (renameText != targetSession.title) {
                TextButton(
                    onClick = { renameText = targetSession.title },
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                ) {
                    Text(
                        text = "恢复原标题",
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
                text = "确认修改",
                enabled = renameText.isNotBlank() && !isAiGenerating,
                onClick = {
                    if (renameText.isNotBlank()) {
                        onConfirmRename(renameText.trim())
                    }
                }
            )
        }
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
            // 1. 会话上下文与工程徽章提示（精致紧凑微卡片）
            Surface(
                shape = RoundedCornerShape(AppTokens.Radius.small),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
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
                                text = targetSession.workspaceName.ifBlank { "通用工程" },
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                    }

                    Text(
                        text = "原标题: ${cleanDisplayTitle(targetSession.title, targetSession.id)}",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }
            }

            // 2. 核心编辑输入框 (手动输入与微调)
            OutlinedTextField(
                value = renameText,
                onValueChange = { renameText = it },
                modifier = Modifier.fillMaxWidth(),
                label = { Text("新会话标题") },
                placeholder = { Text("请输入会话标题...") },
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
                                contentDescription = "清空",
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

            // 3. AI 智能提炼微浮岛 (一体化集成在弹窗内，MD3 风格)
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
                Column(
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.weight(1f)
                        ) {
                            if (isAiGenerating) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.primary
                                )
                                Text(
                                    text = "AI 正在阅读对话，起标题中...",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.primary,
                                    fontWeight = FontWeight.Medium
                                )
                            } else {
                                Icon(
                                    Icons.Outlined.AutoAwesome,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                                Text(
                                    text = if (!suggestedTitle.isNullOrBlank()) {
                                        "已自动填入新标题，可直接保存或修改"
                                    } else {
                                        "不知道叫什么好？让 AI 帮你起一个"
                                    },
                                    style = MaterialTheme.typography.bodySmall.copy(
                                        fontWeight = if (!suggestedTitle.isNullOrBlank()) FontWeight.SemiBold else FontWeight.Normal
                                    ),
                                    color = if (!suggestedTitle.isNullOrBlank()) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface
                                )
                            }
                        }

                        // 智能提炼动作按钮
                        if (!isAiGenerating) {
                            StudioTonalButton(
                                text = if (!suggestedTitle.isNullOrBlank()) "重新提炼" else "✨ AI 生成",
                                icon = if (!suggestedTitle.isNullOrBlank()) Icons.Outlined.Refresh else null,
                                onClick = onTriggerAiSuggest,
                                height = 30.dp
                            )
                        }
                    }

                    // 如果已生成过 AI 标题且用户改动了输入框，展示推荐条目与重新采纳按钮
                    if (!suggestedTitle.isNullOrBlank() && !isAiGenerating && renameText != suggestedTitle) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(6.dp))
                                .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.60f))
                                .padding(horizontal = 8.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                modifier = Modifier.weight(1f)
                            ) {
                                Text(
                                    text = "AI建议:",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.primary
                                )
                                Text(
                                    text = suggestedTitle,
                                    style = MaterialTheme.typography.bodySmall,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            Text(
                                text = "重新采纳",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.primary,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(4.dp))
                                    .clickable { renameText = suggestedTitle }
                                    .padding(horizontal = 6.dp, vertical = 2.dp)
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * 3. 迁移所属工作区对话框
 */
@Composable
fun SessionMoveWorkspaceDialog(
    targetSession: SessionSummary,
    availableWorkspaces: List<String>,
    onDismiss: () -> Unit,
    onConfirmMove: (String) -> Unit
) {
    val s = strings()
    var moveWorkspacePathText by remember { mutableStateOf(targetSession.workspacePath) }

    StudioDialogScaffold(
        title = s.sessionsMoveWorkspaceTitle,
        subtitle = "更新该会话与工作区的归属绑定",
        icon = Icons.Outlined.DriveFileMove,
        onDismiss = onDismiss,
        actions = {
            StudioOutlinedButton(
                text = s.sessionsBatchCancel,
                onClick = onDismiss
            )
            Spacer(Modifier.width(8.dp))
            StudioButton(
                text = s.commonConfirm,
                enabled = moveWorkspacePathText.isNotBlank(),
                onClick = {
                    if (moveWorkspacePathText.isNotBlank()) {
                        onConfirmMove(moveWorkspacePathText.trim())
                    }
                }
            )
        }
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Text(
                text = "选择或输入目标工程目录，确认后将更新该会话的所属工程绑定：",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            OutlinedTextField(
                value = moveWorkspacePathText,
                onValueChange = { moveWorkspacePathText = it },
                modifier = Modifier.fillMaxWidth(),
                label = { Text("目标工程绝对路径") },
                singleLine = true,
                shape = RoundedCornerShape(AppTokens.Radius.small),
                colors = OutlinedTextFieldDefaults.colors(
                    focusedBorderColor = MaterialTheme.colorScheme.primary,
                    unfocusedBorderColor = MaterialTheme.colorScheme.outlineVariant
                )
            )

            if (availableWorkspaces.isNotEmpty()) {
                Text(
                    text = "已发现的候选工程工作区：",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    availableWorkspaces.take(6).forEach { ws ->
                        val isSelected = moveWorkspacePathText == ws
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = if (isSelected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                            border = BorderStroke(
                                1.dp,
                                if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                            ),
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { moveWorkspacePathText = ws }
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Icon(
                                    Icons.Outlined.Folder,
                                    contentDescription = null,
                                    modifier = Modifier.size(15.dp),
                                    tint = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                )
                                Text(
                                    text = ws,
                                    style = MaterialTheme.typography.bodySmall,
                                    fontWeight = if (isSelected) FontWeight.Medium else FontWeight.Normal,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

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

    val matchedSessions = remember(allSessions, inactiveEnabled, inactiveDays, lowInteractionEnabled, maxInteractions, abnormalEnabled) {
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
        title = "自定义筛选规则",
        subtitle = "按未活动天数、对话轮数或损坏状态，快速找出想清理的会话",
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
                                "已找出 $matchedCount 个会话 (${formatBytes(matchedSizeBytes)})"
                            } else {
                                "未开启任何规则（共 ${allSessions.size} 个）"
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
                    text = "快捷预设：",
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.Medium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                FilterPresetChip(
                    label = "30天未打开",
                    isSelected = inactiveEnabled && inactiveDays == 30 && !lowInteractionEnabled && !abnormalEnabled,
                    onClick = {
                        inactiveEnabled = true
                        inactiveDays = 30
                        lowInteractionEnabled = false
                        abnormalEnabled = false
                    }
                )
                FilterPresetChip(
                    label = "几乎没聊过 (最多1步)",
                    isSelected = lowInteractionEnabled && maxInteractions == 1 && !inactiveEnabled && !abnormalEnabled,
                    onClick = {
                        lowInteractionEnabled = true
                        maxInteractions = 1
                        inactiveEnabled = false
                        abnormalEnabled = false
                    }
                )
                FilterPresetChip(
                    label = "仅损坏会话",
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
                title = "长时间未活动",
                subtitle = "找出超过设定天数没有新对话的历史会话",
                icon = Icons.Outlined.History,
                isEnabled = inactiveEnabled,
                onToggle = { inactiveEnabled = it },
                content = {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf(7, 14, 30, 90).forEach { days ->
                            FilterSegmentChip(
                                label = "$days 天",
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
                title = "几乎没聊过",
                subtitle = "不小心点开建了、或只说了两三句就没再用的会话",
                icon = Icons.Outlined.ChatBubbleOutline,
                isEnabled = lowInteractionEnabled,
                onToggle = { lowInteractionEnabled = it },
                content = {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf(0, 1, 3, 5).forEach { count ->
                            FilterSegmentChip(
                                label = if (count == 0) "0 步 (空白)" else "最多 $count 步",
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
                title = "无法打开或损坏",
                subtitle = "历史记录丢失、数据库无法读取或文件损坏的会话",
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
        confirmLabel = "${s.sessionsDelete} (${targetIds.size})",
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
                            color = if (isEnabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.85f)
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

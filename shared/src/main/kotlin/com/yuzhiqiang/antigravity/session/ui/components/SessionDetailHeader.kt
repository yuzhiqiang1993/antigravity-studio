package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import com.yuzhiqiang.antigravity.session.domain.model.copyText
import com.yuzhiqiang.antigravity.session.domain.model.displayName
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.ui.utils.formatLastRefreshedText
import java.io.File

/**
 * 主舞台顶部常驻元数据 Header 与操作工具栏 (SessionDetailHeader):
 * - 由内存中 activeSession: SessionSummary 直接驱动（0ms 零延迟极速渲染，杜绝任何白屏/转圈闪烁）
 * - 第一行：来源胶囊 + 会话标题 + 完整操作工具栏（✨AI提炼、✏️重命名、📂迁移工程、🗑️物理删除）
 * - 第二行：Session ID 复制徽章、工程路径快捷定位、最近活跃时间
 */
@Composable
fun SessionDetailHeader(
    summary: SessionSummary,
    onSuggestAiTitle: () -> Unit,
    onRename: () -> Unit,
    onMoveWorkspace: () -> Unit,
    onDelete: () -> Unit,
    currentTimeEpochMillis: Long = 0L,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
        color = StudioGlassTokens.cardBackgroundColor(isDark),
        border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark)),
        modifier = modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 18.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            // 第一行：[会话大标题] ............... [精巧动作栏: AI提炼/重命名/迁移/访达/删除]
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 左侧标题与状态 (赋予 weight(1f)，最大化标题空间，杜绝截断)
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (summary.isPinned) {
                        Icon(
                            imageVector = Icons.Filled.PushPin,
                            contentDescription = "Pinned",
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    }

                    val titleText = cleanDisplayTitle(summary.title, summary.id)
                    Text(
                        text = titleText,
                        style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    if (summary.isAbnormal) {
                        StatusBadge(
                            text = s.sessionsCleanupAbnormal,
                            tone = BadgeTone.WARNING
                        )
                    }
                }

                Spacer(Modifier.width(12.dp))

                // 右侧紧凑桌面操作栏 (Icon Action Bar，轻量精致)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    // 1. ✏️ 修改会话标题 (内部无缝集成手动修改与 AI 智能提炼)
                    StudioTooltip(text = s.sessionsRename) {
                        HeaderIconButton(
                            icon = Icons.Outlined.Edit,
                            onClick = onRename
                        )
                    }

                    // 2. 📂 迁移工程
                    StudioTooltip(text = s.sessionsMoveWorkspace) {
                        HeaderIconButton(
                            icon = Icons.AutoMirrored.Outlined.DriveFileMove,
                            onClick = onMoveWorkspace
                        )
                    }

                    // 4. 📂 打开所属项目
                    if (summary.workspacePath.isNotBlank()) {
                        StudioTooltip(text = s.sessionsOpenWorkspace) {
                            HeaderIconButton(
                                icon = Icons.AutoMirrored.Outlined.OpenInNew,
                                onClick = {
                                    val clean = summary.workspacePath.removePrefix("file://")
                                    val file = File(clean)
                                    val parent = file.parentFile
                                    if (file.exists()) {
                                        DesktopPlatformService.openDirectory(file)
                                    } else if (parent?.exists() == true) {
                                        DesktopPlatformService.openDirectory(parent)
                                    }
                                }
                            )
                        }
                    }

                    // 5. 🗑️ 物理删除
                    StudioTooltip(text = s.sessionsDelete) {
                        HeaderIconButton(
                            icon = Icons.Outlined.Delete,
                            isDestructive = true,
                            onClick = onDelete
                        )
                    }
                }
            }

            // 第二行：元数据横向流动条 (来源胶囊 • ID • 路径 • 更新时间)
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                // 1) 来源标识
                val sourceLabel = summary.sourceType.displayName(summary.hostDetail)
                val (sourceIcon, sourceColor) = when (summary.sourceType) {
                    SessionSourceType.STANDALONE_APP -> Pair(Icons.Outlined.Apps, MaterialTheme.colorScheme.primary)
                    SessionSourceType.IDE -> Pair(Icons.Outlined.Computer, MaterialTheme.colorScheme.secondary)
                    SessionSourceType.CLI -> Pair(Icons.Outlined.Terminal, MaterialTheme.colorScheme.tertiary)
                    SessionSourceType.VSCODE,
                    @Suppress("DEPRECATION")
                    SessionSourceType.VSCODE_EXTENSION -> Pair(Icons.Outlined.Code, AppTokens.Brand.vsCode)
                    SessionSourceType.INTELLIJ_IDEA -> Pair(Icons.Outlined.Terminal, AppTokens.Brand.intelliJ)
                    SessionSourceType.ANDROID_STUDIO -> Pair(Icons.Outlined.Android, AppTokens.Brand.androidStudio)
                    SessionSourceType.XCODE -> Pair(Icons.Outlined.Code, AppTokens.Brand.xcode)
                    SessionSourceType.JETBRAINS -> Pair(Icons.Outlined.Terminal, AppTokens.Brand.intelliJ)
                    SessionSourceType.ZED -> Pair(Icons.Outlined.EditNote, AppTokens.Brand.zed)
                }
                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                    color = sourceColor.copy(alpha = if (isDark) 0.20f else 0.10f),
                    border = BorderStroke(0.8.dp, sourceColor.copy(alpha = if (isDark) 0.45f else 0.30f))
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Icon(
                            imageVector = sourceIcon,
                            contentDescription = null,
                            modifier = Modifier.size(11.dp),
                            tint = sourceColor
                        )
                        Text(
                            text = sourceLabel,
                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                            color = sourceColor
                        )
                    }
                }

                // 2) 短 Session ID (点击复制完整 ID 及绝对路径)
                StudioTooltip(text = s.sessionsCopySessionId) {
                    Surface(
                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
                        border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)),
                        modifier = Modifier.clickable { copyToClipboard(summary.copyText) }
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = "ID: ${summary.id.take(8)}",
                                style = MaterialTheme.typography.labelSmall.copy(fontFamily = FontFamily.Monospace),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            Icon(
                                imageVector = Icons.Outlined.ContentCopy,
                                contentDescription = null,
                                modifier = Modifier.size(10.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f)
                            )
                        }
                    }
                }

                // 3) 工程路径 (智能缩写)
                val displayPath = formatDisplayPath(summary.workspacePath.ifBlank { summary.workspaceName })
                if (displayPath.isNotBlank()) {
                    StudioTooltip(
                        text = s.sessionsCopyWorkspacePathTooltip(summary.workspacePath),
                        maxWidth = StudioTooltipDefaults.WideMaxWidth
                    ) {
                        Surface(
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
                            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)),
                            modifier = Modifier.clickable {
                                if (summary.workspacePath.isNotBlank()) copyToClipboard(summary.workspacePath)
                            }
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Folder,
                                    contentDescription = null,
                                    modifier = Modifier.size(11.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                                Text(
                                    text = displayPath,
                                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Medium),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.widthIn(max = 240.dp)
                                )
                            }
                        }
                    }
                }

                // 4) 活跃时间 (加 maxLines 杜绝垂直折行)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Schedule,
                        contentDescription = null,
                        modifier = Modifier.size(11.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f)
                    )
                    Text(
                        text = s.sessionsUpdatedTime(formatLastRefreshedText(summary.updatedAtEpochMillis, now = if (currentTimeEpochMillis > 0L) currentTimeEpochMillis else System.currentTimeMillis())),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }
}

@Composable
private fun HeaderIconButton(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    onClick: () -> Unit,
    isDestructive: Boolean = false
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val bg = when {
        isHovered && isDestructive -> MaterialTheme.colorScheme.errorContainer.copy(alpha = if (isDark) 0.35f else 0.8f)
        isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.5f else 0.8f)
        else -> androidx.compose.ui.graphics.Color.Transparent
    }
    val iconTint = when {
        isDestructive && isHovered -> MaterialTheme.colorScheme.error
        isDestructive -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }

    Box(
        modifier = Modifier
            .size(28.dp)
            .clip(RoundedCornerShape(6.dp))
            .background(bg)
            .hoverable(interactionSource)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            modifier = Modifier.size(15.dp),
            tint = iconTint
        )
    }
}

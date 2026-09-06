package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.ui.graphics.vector.ImageVector
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.ui.utils.formatLastRefreshedText
import java.io.File

/**
 * 桌面端紧凑会话卡片 (CompactSessionCard):
 * - 专为左侧 360dp~420dp 紧凑列表优化（高度约 72dp，双行集约布局）
 * - 激活态具备左侧 3.5dp 纯偶数主色指示条与高亮容器底色
 * - 完美集成桌面原生右键上下文菜单（右键立即聚焦并唤出菜单）
 * - 第一行：置顶图钉 + 清洗后标题 + 步数徽章 + 异常告警
 * - 第二行：所属工程胶囊 + 相对时间 + 紧凑 Monospace 会话 ID
 */
@Composable
fun CompactSessionCard(
    session: SessionSummary,
    isActive: Boolean,
    isSelectionMode: Boolean,
    isChecked: Boolean,
    isGeneratingTitle: Boolean,
    onCardClick: () -> Unit,
    onToggleCheck: () -> Unit,
    onRename: () -> Unit,
    onMoveWorkspace: () -> Unit,
    onDelete: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    // 智能微轮廓过渡 (柔和高级质感，清晰区分选中态与默认态)
    val targetBorderColor = when {
        isChecked -> MaterialTheme.colorScheme.primary.copy(alpha = 0.80f)
        isActive -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.70f else 0.65f)
        session.isPinned -> MaterialTheme.colorScheme.primary.copy(alpha = if (isHovered) 0.55f else 0.30f)
        isHovered -> if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.70f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.50f)
        else -> if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f)
    }
    val animatedBorderColor by animateColorAsState(targetBorderColor, tween(150), label = "CardBorder")
    val borderWidth = if (isChecked || isActive) 1.2.dp else 0.8.dp

    // 背景底色过渡 (纯净立体容器质感，白底与深底对比强烈)
    val targetBgColor = when {
        isChecked -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.16f else 0.08f)
        isActive -> if (isDark) {
            MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.28f)
        } else {
            MaterialTheme.colorScheme.primary.copy(alpha = 0.07f)
        }
        session.isPinned -> if (isHovered) {
            MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.20f else 0.22f)
        } else {
            MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.12f else 0.14f)
        }
        isHovered -> if (isDark) MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.40f) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f)
        else -> if (isDark) MaterialTheme.colorScheme.surfaceContainer.copy(alpha = 0.75f) else Color.White
    }
    val animatedBgColor by animateColorAsState(targetBgColor, tween(150), label = "CardBg")

    SessionContextMenuArea(
        session = session,
        onSelect = onCardClick,
        onRename = onRename,
        onMoveWorkspace = onMoveWorkspace,
        onDelete = onDelete,
        modifier = modifier.fillMaxWidth()
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(10.dp))
                .clickable(
                    interactionSource = interactionSource,
                    indication = ripple(),
                    onClick = onCardClick
                )
                .hoverable(interactionSource)
                .pointerHoverIcon(PointerIcon.Hand),
            shape = RoundedCornerShape(10.dp),
            color = animatedBgColor,
            border = BorderStroke(borderWidth, animatedBorderColor)
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min),
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左边缘主色激活指示条 (3.5dp 优雅胶囊指示条)
                Box(
                    modifier = Modifier
                        .width(3.5.dp)
                        .fillMaxHeight()
                        .clip(RoundedCornerShape(topStart = 10.dp, bottomStart = 10.dp))
                        .background(
                            if (isActive) MaterialTheme.colorScheme.primary
                            else if (isChecked) MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)
                            else Color.Transparent
                        )
                )

                Row(
                    modifier = Modifier
                        .weight(1f)
                        .padding(horizontal = 14.dp, vertical = 11.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    // 批量模式下的复选框
                    if (isSelectionMode) {
                        Checkbox(
                            checked = isChecked,
                            onCheckedChange = { onToggleCheck() },
                            modifier = Modifier.size(StudioDesignTokens.Sizes.checkboxSize)
                        )
                    }

                    // 核心卡片信息排布 (双行流式结构，呼吸感充足)
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(7.dp)
                    ) {
                        // 第一行：[置顶] [AI Loading] [主标题 14sp] ............ [操作按钮工具栏] [步数 Badge]
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (session.isPinned) {
                                Icon(
                                    imageVector = Icons.Filled.PushPin,
                                    contentDescription = "Pinned",
                                    modifier = Modifier.size(13.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                            }

                            if (isGeneratingTitle) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(13.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.primary
                                )
                            }

                            val displayTitle = cleanDisplayTitle(session.title, session.id)
                            Text(
                                text = displayTitle,
                                fontSize = 14.sp,
                                fontWeight = if (isActive) FontWeight.Bold else FontWeight.SemiBold,
                                color = if (isActive) {
                                    if (isDark) Color(0xFF38BDF8) else MaterialTheme.colorScheme.primary
                                } else {
                                    if (isDark) Color(0xFFF8FAFC) else Color(0xFF0F172A)
                                },
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )

                            // 操作按钮工具栏 (微边框微背景实体胶囊组，清晰易点击)
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                // 1. 📂 修改所属工作区
                                CardActionIconButton(
                                    icon = Icons.AutoMirrored.Outlined.DriveFileMove,
                                    tooltip = "修改所属工作区",
                                    onClick = onMoveWorkspace
                                )

                                // 2. ✏️ 修改会话标题 (内部集成手动修改与 AI 智能提炼)
                                CardActionIconButton(
                                    icon = Icons.Outlined.Edit,
                                    tooltip = "修改会话标题",
                                    onClick = onRename
                                )

                                // 3. 🔍 在文件管理器中打开
                                if (session.workspacePath.isNotBlank()) {
                                    val openLabel = if (DesktopPlatformService.isMac) "在访达中显示" else "在资源管理器中显示"
                                    CardActionIconButton(
                                        icon = Icons.AutoMirrored.Outlined.OpenInNew,
                                        tooltip = openLabel,
                                        onClick = {
                                            val cleanPath = session.workspacePath.removePrefix("file://")
                                            val file = File(cleanPath)
                                            if (file.exists()) {
                                                DesktopPlatformService.revealInFileManager(file)
                                            } else if (file.parentFile?.exists() == true) {
                                                DesktopPlatformService.revealInFileManager(file.parentFile!!)
                                            }
                                        }
                                    )
                                }

                                // 5. 🗑️ 删除会话
                                CardActionIconButton(
                                    icon = Icons.Outlined.DeleteOutline,
                                    tooltip = "删除会话",
                                    isDestructive = true,
                                    onClick = onDelete
                                )
                            }

                            Spacer(Modifier.width(2.dp))

                            if (session.isAbnormal) {
                                StatusBadge(
                                    text = s.sessionsCleanupAbnormal,
                                    tone = BadgeTone.WARNING
                                )
                            } else {
                                StatusBadge(
                                    text = s.sessionsStepsCount(session.stepCount),
                                    tone = if (session.stepCount > 0) BadgeTone.INFO else BadgeTone.NEUTRAL
                                )
                            }
                        }

                        // 第二行：[工程名微胶囊] · [相对更新时间] ............ [物理存储体积微胶囊]
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            // 工程微胶囊标签
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = if (isDark) Color(0xFF1E293B) else Color(0xFFF1F5F9),
                                border = BorderStroke(
                                    0.8.dp,
                                    if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
                                    else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.60f)
                                )
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Folder,
                                        contentDescription = null,
                                        modifier = Modifier.size(12.dp),
                                        tint = MaterialTheme.colorScheme.primary
                                    )
                                    Text(
                                        text = session.workspaceName.ifBlank { "通用工程" },
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = if (isDark) Color(0xFFE2E8F0) else Color(0xFF334155),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }

                            // 相对时间带时钟微图标
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Schedule,
                                    contentDescription = null,
                                    modifier = Modifier.size(12.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f)
                                )
                                Text(
                                    text = formatLastRefreshedText(session.updatedAtEpochMillis),
                                    fontSize = 11.5.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                                    maxLines = 1
                                )
                            }

                            // 物理存储体积微徽章
                            if (session.sizeBytes > 0L) {
                                Spacer(Modifier.weight(1f))

                                val isLargeFile = session.sizeBytes >= 50 * 1024 * 1024L
                                val badgeBg = if (isLargeFile) {
                                    AppStatusColors.warning.copy(alpha = if (isDark) 0.18f else 0.10f)
                                } else {
                                    if (isDark) Color(0xFF1E293B) else Color(0xFFF1F5F9)
                                }
                                val badgeBorder = if (isLargeFile) {
                                    AppStatusColors.warning.copy(alpha = 0.35f)
                                } else {
                                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.30f else 0.50f)
                                }
                                val badgeColor = if (isLargeFile) {
                                    AppStatusColors.warning
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                                }

                                Surface(
                                    shape = RoundedCornerShape(4.dp),
                                    color = badgeBg,
                                    border = BorderStroke(0.6.dp, badgeBorder)
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Storage,
                                            contentDescription = null,
                                            modifier = Modifier.size(11.dp),
                                            tint = badgeColor
                                        )
                                        Text(
                                            text = formatBytes(session.sizeBytes),
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = badgeColor,
                                            maxLines = 1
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
}

/**
 * 卡片行级常驻操作图标按钮 (CardActionIconButton):
 * - 采用 26dp x 26dp 实体微胶囊造型，具微妙浅底与边框，点击明确
 * - 悬停时平滑过渡到科技蓝或警示红高光底
 * - 图标提升至 14.5dp，高对比度不灰暗
 */
@Composable
private fun CardActionIconButton(
    icon: ImageVector,
    tooltip: String,
    onClick: () -> Unit,
    isDestructive: Boolean = false,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val normalTint = if (isDark) Color(0xFF94A3B8) else Color(0xFF475569)
    val hoverTint = if (isDestructive) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
    val animatedTint by animateColorAsState(
        if (isHovered) hoverTint else normalTint,
        tween(120),
        label = "CardActionTint"
    )

    val targetBg = when {
        isHovered && isDestructive -> MaterialTheme.colorScheme.error.copy(alpha = if (isDark) 0.20f else 0.12f)
        isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.20f else 0.12f)
        else -> if (isDark) MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f) else Color(0xFFF1F5F9)
    }
    val animatedBg by animateColorAsState(targetBg, tween(120), label = "CardActionBg")

    val targetBorder = when {
        isHovered && isDestructive -> MaterialTheme.colorScheme.error.copy(alpha = 0.40f)
        isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = 0.40f)
        else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.50f)
    }
    val animatedBorder by animateColorAsState(targetBorder, tween(120), label = "CardActionBorder")

    StudioTooltip(text = tooltip) {
        Box(
            modifier = modifier
                .size(26.dp)
                .clip(RoundedCornerShape(5.dp))
                .background(animatedBg)
                .border(BorderStroke(0.6.dp, animatedBorder), RoundedCornerShape(5.dp))
                .hoverable(interactionSource)
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(
                    interactionSource = interactionSource,
                    indication = null,
                    onClick = onClick
                ),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = icon,
                contentDescription = tooltip,
                modifier = Modifier.size(14.5.dp),
                tint = animatedTint
            )
        }
    }
}

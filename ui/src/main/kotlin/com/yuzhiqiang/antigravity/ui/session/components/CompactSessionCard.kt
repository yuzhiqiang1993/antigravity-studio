package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.animateDpAsState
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
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import com.yuzhiqiang.antigravity.ui.theme.isDark
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.unit.sp
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.ui.graphics.vector.ImageVector
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.i18n.strings
import kotlinx.coroutines.launch
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.domain.model.session.copyText
import com.yuzhiqiang.antigravity.domain.model.session.displayName
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 桌面端紧凑会话卡片 (CompactSessionCard):
 * - 专为左侧 360dp~420dp 紧凑列表优化（高度约 72dp，双行集约布局）
 * - 激活态具备左侧 3.5dp 纯偶数主色指示条与高亮容器底色
 * - 完美集成桌面原生右键上下文菜单（右键立即聚焦并唤出菜单）
 * - 第一行：置顶图钉 + 清洗后标题 + 步数徽章 + 异常告警
 * - 第二行：所属工程胶囊 + 宿主来源微胶囊 + 相对时间 + 紧凑 Monospace 会话 ID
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
    onCopySessionId: ((String) -> Unit)? = null,
    showWorkspaceBadge: Boolean = true,
    showSourceBadge: Boolean = false,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val platform = LocalDesktopPlatform.current
    val scope = rememberCoroutineScope()
    val language = LocalAppLanguage.current
    val isDark = MaterialTheme.isDark

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    // 智能微轮廓过渡 (柔和高级质感，统一消费全局 StudioGlassTokens 标准，清晰区分选中态与默认态)
    val targetBorderColor = when {
        isChecked -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.85f else 0.80f)
        isActive -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.85f else 0.80f)
        session.isPinned -> MaterialTheme.colorScheme.primary.copy(alpha = if (isHovered) 0.55f else 0.30f)
        else -> StudioGlassTokens.cleanBorderColor(isDark, isHovered)
    }
    val animatedBorderColor by animateColorAsState(targetBorderColor, tween(AppTokens.Motion.hover), label = "CardBorder")
    val borderWidth = if (isChecked || isActive) 2.dp else 1.dp

    val primaryColor = MaterialTheme.colorScheme.primary

    // 背景底色过渡：与全局所有页面卡片严格保持一致，消费当前主题的 surfaceContainer 浮岛规范
    val targetBgColor = when {
        isActive -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.22f else 0.40f)
        isHovered -> MaterialTheme.colorScheme.surfaceContainerHigh
        else -> StudioGlassTokens.cardBackgroundColor(isDark)
    }
    val animatedBgColor by animateColorAsState(targetBgColor, tween(AppTokens.Motion.hover), label = "CardBg")

    val hoverLift = animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "SessionCardHoverLift"
    )
    val hoverElevation by animateDpAsState(
        targetValue = if (isHovered) 4.dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "SessionCardHoverElevation"
    )

    SessionContextMenuArea(
        session = session,
        onSelect = onCardClick,
        onRename = onRename,
        onMoveWorkspace = onMoveWorkspace,
        onDelete = onDelete,
        onCopySessionId = {
            if (onCopySessionId != null) {
                onCopySessionId(session.id)
            } else {
                platform.copyToClipboard(session.copyText)
            }
        },
        modifier = modifier.fillMaxWidth()
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .offset { IntOffset(0, hoverLift.value.roundToPx()) }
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
            border = BorderStroke(borderWidth, animatedBorderColor),
            shadowElevation = hoverElevation
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .drawBehind {
                        if (isActive) {
                            drawRect(
                                color = primaryColor,
                                size = Size(4.dp.toPx(), size.height)
                            )
                        }
                    }
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                    // 批量模式下的复选框 (丝滑平滑水平展开与淡入淡出，彻底告别瞬间跳变与掉帧)
                    AnimatedVisibility(
                        visible = isSelectionMode,
                        enter = fadeIn(tween(AppTokens.Motion.containerExit, easing = FastOutSlowInEasing)) +
                                expandHorizontally(
                                    animationSpec = spring(
                                        dampingRatio = 0.88f,
                                        stiffness = Spring.StiffnessMediumLow
                                    ),
                                    expandFrom = Alignment.Start
                                ),
                        exit = fadeOut(tween(AppTokens.Motion.interaction, easing = FastOutLinearInEasing)) +
                                shrinkHorizontally(
                                    animationSpec = tween(AppTokens.Motion.stepTransitionExit, easing = FastOutLinearInEasing),
                                    shrinkTowards = Alignment.Start
                                )
                    ) {
                        Box(modifier = Modifier.padding(end = 2.dp)) {
                            StudioCheckbox(
                                checked = isChecked,
                                onCheckedChange = { onToggleCheck() },
                                modifier = Modifier.pointerHoverIcon(PointerIcon.Hand)
                            )
                        }
                    }

                    // 核心卡片信息排布 (双行流式结构，呼吸感充足)
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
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
                                    modifier = Modifier.size(14.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                            }

                            if (isGeneratingTitle) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(14.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.primary
                                )
                            }

                            val displayTitle = remember(session.title, session.id, language) {
                                cleanDisplayTitle(session.title, session.id, language)
                            }
                            Text(
                                text = displayTitle,
                                style = MaterialTheme.typography.titleSmall.copy(
                                    fontWeight = if (isActive) FontWeight.Bold else FontWeight.SemiBold
                                ),
                                color = if (isActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )

                            // 操作按钮工具栏 (微边框微背景实体胶囊组，清晰易点击)
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                // 1. 📂 修改所属工作区
                                CardActionIconButton(
                                    icon = Icons.AutoMirrored.Outlined.DriveFileMove,
                                    tooltip = s.sessionsMoveWorkspace,
                                    onClick = onMoveWorkspace
                                )

                                // 2. ✏️ 修改会话标题 (内部集成手动修改与 AI 智能提炼)
                                CardActionIconButton(
                                    icon = Icons.Outlined.Edit,
                                    tooltip = s.sessionsRename,
                                    onClick = onRename
                                )

                                // 3. 📂 打开所属项目
                                if (session.workspacePath.isNotBlank()) {
                                    CardActionIconButton(
                                        icon = Icons.AutoMirrored.Outlined.OpenInNew,
                                        tooltip = s.sessionsOpenWorkspace,
                                        onClick = {
                                            val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(session.workspacePath)
                                            scope.launch { platform.openDirectoryOrParent(cleanPath) }
                                        }
                                    )
                                }

                                // 4. 🗑️ 删除会话
                                CardActionIconButton(
                                    icon = Icons.Outlined.DeleteOutline,
                                    tooltip = s.sessionsDelete,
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
                            // 工程微胶囊标签 (仅在需要时展示，分组模式下由母体头部承载故可省去)
                            if (showWorkspaceBadge) {
                                Surface(
                                    shape = RoundedCornerShape(AppTokens.Radius.xs),
                                    color = MaterialTheme.colorScheme.surfaceContainerHigh,
                                    border = BorderStroke(
                                        1.dp,
                                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.50f)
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
                                            text = session.workspaceName.ifBlank { s.sessionsGeneralWorkspace },
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            }

                            // 宿主来源微胶囊 (在全部视角下清晰指示会话所属真实宿主)
                            if (showSourceBadge) {
                                val sourceLabel = session.sourceType.displayName(session.hostDetail)
                                val (sourceIcon, sourceColor) = when (session.sourceType) {
                                    SessionSourceType.STANDALONE_APP -> Pair(Icons.Outlined.Apps, MaterialTheme.colorScheme.primary)
                                    SessionSourceType.IDE -> Pair(Icons.Outlined.Computer, MaterialTheme.colorScheme.secondary)
                                    SessionSourceType.CLI -> Pair(Icons.Outlined.Terminal, MaterialTheme.colorScheme.tertiary)
                                    SessionSourceType.VSCODE -> Pair(Icons.Outlined.Code, AppTokens.Brand.vsCode)
                                    SessionSourceType.INTELLIJ_IDEA -> Pair(Icons.Outlined.Terminal, AppTokens.Brand.intelliJ)
                                    SessionSourceType.ANDROID_STUDIO -> Pair(Icons.Outlined.Android, AppTokens.Brand.androidStudio)
                                    SessionSourceType.XCODE -> Pair(Icons.Outlined.Code, AppTokens.Brand.xcode)
                                    SessionSourceType.JETBRAINS -> Pair(Icons.Outlined.Terminal, AppTokens.Brand.intelliJ)
                                    SessionSourceType.ZED -> Pair(Icons.Outlined.EditNote, AppTokens.Brand.zed)
                                }
                                Surface(
                                    shape = RoundedCornerShape(AppTokens.Radius.xs),
                                    color = sourceColor.copy(alpha = if (isDark) 0.16f else 0.08f),
                                    border = BorderStroke(1.dp, sourceColor.copy(alpha = if (isDark) 0.35f else 0.25f))
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Icon(
                                            imageVector = sourceIcon,
                                            contentDescription = null,
                                            modifier = Modifier.size(10.dp),
                                            tint = sourceColor
                                        )
                                        Text(
                                            text = sourceLabel,
                                            style = MaterialTheme.typography.labelSmall.copy(
                                                fontSize = StudioDesignTokens.TextSize.micro,
                                                fontWeight = FontWeight.SemiBold
                                            ),
                                            color = sourceColor
                                        )
                                    }
                                }
                            }

                            // 相对时间带时钟微图标
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Schedule,
                                    contentDescription = null,
                                    modifier = Modifier.size(12.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                                SessionRelativeTimeText(
                                    updatedAtEpochMillis = session.updatedAtEpochMillis
                                )
                            }

                            // 紧凑 Monospace 会话 ID 药丸微徽章（严格对齐插件 conv-id-badge 体验）
                            SessionIdBadge(
                                sessionId = session.id,
                                brainPath = session.brainPath,
                                onClick = {
                                    if (onCopySessionId != null) {
                                        onCopySessionId(session.id)
                                    } else {
                                        platform.copyToClipboard(session.copyText)
                                    }
                                }
                            )

                            // 物理存储体积微徽章
                            if (session.sizeBytes > 0L) {
                                Spacer(Modifier.weight(1f))

                                val isLargeFile = session.sizeBytes >= 50 * 1024 * 1024L
                                val badgeBg = if (isLargeFile) {
                                    AppStatusColors.warningContainer.copy(alpha = if (isDark) 0.35f else 0.55f)
                                } else {
                                    MaterialTheme.colorScheme.surfaceContainerHigh
                                }
                                val badgeBorder = if (isLargeFile) {
                                    AppStatusColors.warning.copy(alpha = 0.40f)
                                } else {
                                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.30f else 0.50f)
                                }
                                val badgeColor = if (isLargeFile) {
                                    AppStatusColors.warning
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                }

                                Surface(
                                    shape = RoundedCornerShape(AppTokens.Radius.xs),
                                    color = badgeBg,
                                    border = BorderStroke(1.dp, badgeBorder)
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Storage,
                                            contentDescription = null,
                                            modifier = Modifier.size(12.dp),
                                            tint = badgeColor
                                        )
                                        Text(
                                            text = formatBytes(session.sizeBytes),
                                            style = MaterialTheme.typography.labelSmall.copy(fontFamily = FontFamily.Monospace),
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
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val normalTint = MaterialTheme.colorScheme.onSurfaceVariant
    val hoverTint = if (isDestructive) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
    val animatedTint by animateColorAsState(
        if (isHovered) hoverTint else normalTint,
        tween(AppTokens.Motion.interaction),
        label = "CardActionTint"
    )

    val targetBg = when {
        isHovered && isDestructive -> MaterialTheme.colorScheme.errorContainer.copy(alpha = if (isDark) 0.35f else 0.60f)
        isHovered -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.60f)
        else -> MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val animatedBg by animateColorAsState(targetBg, tween(AppTokens.Motion.interaction), label = "CardActionBg")

    val targetBorder = when {
        isHovered && isDestructive -> MaterialTheme.colorScheme.error.copy(alpha = 0.45f)
        isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
        else -> if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.50f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.50f)
    }
    val animatedBorder by animateColorAsState(targetBorder, tween(AppTokens.Motion.interaction), label = "CardActionBorder")

    StudioTooltip(text = tooltip) {
        Box(
            modifier = modifier
                .size(26.dp)
                .clip(RoundedCornerShape(6.dp))
                .background(animatedBg)
                .border(BorderStroke(1.dp, animatedBorder), RoundedCornerShape(6.dp))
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
                modifier = Modifier.size(14.dp),
                tint = animatedTint
            )
        }
    }
}

/**
 * 紧凑 Monospace 会话 ID 药丸微徽章 (SessionIdBadge):
 * - 严格对齐 IDE 插件 conv-id-badge 样式与交互规范
 * - 采用 Monospace 字体呈现截取的前 8 位 ID，尾部内嵌复制微小图标
 * - 悬停时平滑过渡为主题主色浅底与主色边框，点击一键复制完整会话 ID 及其实体绝对物理路径
 */
@Composable
private fun SessionIdBadge(
    sessionId: String,
    brainPath: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val platform = LocalDesktopPlatform.current
    val scope = rememberCoroutineScope()
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val targetBg = when {
        isHovered -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.55f)
        else -> MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val animatedBg by animateColorAsState(targetBg, tween(AppTokens.Motion.interaction), label = "SessionIdBadgeBg")

    val targetBorder = when {
        isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.55f else 0.40f)
        else -> if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.45f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
    }
    val animatedBorder by animateColorAsState(targetBorder, tween(AppTokens.Motion.interaction), label = "SessionIdBadgeBorder")

    val targetColor = when {
        isHovered -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    val animatedColor by animateColorAsState(targetColor, tween(AppTokens.Motion.interaction), label = "SessionIdBadgeColor")

    StudioTooltip(text = s.sessionsCopySessionId) {
        Surface(
            shape = RoundedCornerShape(AppTokens.Radius.xs),
            color = animatedBg,
            border = BorderStroke(1.dp, animatedBorder),
            modifier = modifier
                .hoverable(interactionSource)
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(
                    interactionSource = interactionSource,
                    indication = ripple(),
                    onClick = onClick
                )
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = "ID: ${sessionId.take(8)}",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = StudioDesignTokens.TextSize.micro,
                        fontWeight = FontWeight.Medium
                    ),
                    color = animatedColor,
                    maxLines = 1
                )
                Icon(
                    imageVector = Icons.Outlined.ContentCopy,
                    contentDescription = null,
                    modifier = Modifier.size(10.dp),
                    tint = animatedColor.copy(alpha = if (isHovered) 1f else 0.65f)
                )
            }
        }
    }
}

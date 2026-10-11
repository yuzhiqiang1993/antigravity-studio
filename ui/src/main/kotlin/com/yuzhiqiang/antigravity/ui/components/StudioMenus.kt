package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.ui.draw.rotate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.PopupProperties
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 桌面端高质感统一弹出菜单容器 (StudioDropdownMenu)：
 * - 紧凑桌面端圆角 (8.dp)
 * - 与设计系统统一的边框与底色
 * - 支持深浅色模式自适应
 */
@Composable
fun StudioDropdownMenu(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    modifier: Modifier = Modifier,
    offset: DpOffset = DpOffset(0.dp, 4.dp),
    content: @Composable ColumnScope.() -> Unit
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val bg = if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surface
    val borderClr = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.45f else 0.75f)

    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        offset = offset,
        shape = RoundedCornerShape(10.dp),
        containerColor = bg,
        shadowElevation = 10.dp,
        tonalElevation = 0.dp,
        border = androidx.compose.foundation.BorderStroke(1.dp, borderClr),
        modifier = modifier.widthIn(min = 120.dp),
        properties = PopupProperties(focusable = true)
    ) {
        Column(
            modifier = Modifier.padding(vertical = 4.dp, horizontal = 4.dp),
            content = content
        )
    }
}

/**
 * 桌面端高质感统一气泡浮层容器 (StudioPopover)：
 * 专为富内容卡片、数据仪表、复杂面板量身打造。
 * - 12dp 平滑圆角
 * - 纯净微边框与层次分明的背景底色 (0 脏色 TonalElevation)
 * - 细腻的 12.dp 柔和环境投影
 */
@Composable
fun StudioPopover(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    modifier: Modifier = Modifier,
    offset: DpOffset = DpOffset(0.dp, 6.dp),
    content: @Composable ColumnScope.() -> Unit
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val bg = if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surface
    val borderClr = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.45f else 0.75f)

    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        offset = offset,
        shape = RoundedCornerShape(12.dp),
        containerColor = bg,
        shadowElevation = 12.dp,
        tonalElevation = 0.dp,
        border = androidx.compose.foundation.BorderStroke(1.dp, borderClr),
        modifier = modifier,
        properties = PopupProperties(focusable = true)
    ) {
        content()
    }
}

/**
 * 桌面端高质感统一弹出菜单项组件 (StudioDropdownMenuItem)：
 * - 统一高度 32~36.dp 紧凑桌面尺寸
 * - 悬停优雅淡灰底背景动画
 * - 支持自定义前置 Icon、后置快捷键/说明 Text、选中状态勾选指示、副标题
 */
@Composable
fun StudioDropdownMenuItem(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    leadingIcon: (@Composable () -> Unit)? = null,
    trailingText: String? = null,
    trailingIcon: (@Composable () -> Unit)? = null,
    trailingContent: (@Composable () -> Unit)? = null,
    subtitle: String? = null,
    isSelected: Boolean = false,
    showCheckSlot: Boolean = false,
    isDestructive: Boolean = false,
    enabled: Boolean = true,
    fontSize: TextUnit = StudioDesignTokens.TextSize.label,
    fontFamily: FontFamily? = null
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val textColor by animateColorAsState(
        targetValue = when {
            !enabled -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.38f)
            isDestructive -> MaterialTheme.colorScheme.error
            isSelected -> MaterialTheme.colorScheme.primary
            isHovered -> MaterialTheme.colorScheme.onSurface
            else -> MaterialTheme.colorScheme.onSurfaceVariant
        },
        animationSpec = tween(durationMillis = AppTokens.Motion.interaction),
        label = "itemTextColor"
    )

    val iconColor by animateColorAsState(
        targetValue = when {
            !enabled -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.38f)
            isDestructive -> MaterialTheme.colorScheme.error
            isSelected -> MaterialTheme.colorScheme.primary
            isHovered -> MaterialTheme.colorScheme.onSurface
            else -> MaterialTheme.colorScheme.onSurfaceVariant
        },
        animationSpec = tween(durationMillis = AppTokens.Motion.interaction),
        label = "itemIconColor"
    )

    val targetItemBg = when {
        !enabled -> Color.Transparent
        isHovered && isDestructive -> if (isDark) MaterialTheme.colorScheme.error.copy(alpha = 0.16f) else MaterialTheme.colorScheme.error.copy(alpha = 0.08f)
        isHovered && isSelected -> if (isDark) MaterialTheme.colorScheme.primary.copy(alpha = 0.22f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
        isHovered -> MaterialTheme.colorScheme.onSurface.copy(alpha = if (isDark) 0.12f else 0.06f)
        isSelected -> if (isDark) MaterialTheme.colorScheme.primary.copy(alpha = 0.14f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.08f)
        else -> Color.Transparent
    }
    val animatedItemBg by animateColorAsState(
        targetValue = targetItemBg,
        animationSpec = tween(durationMillis = AppTokens.Motion.interaction, easing = androidx.compose.animation.core.FastOutSlowInEasing),
        label = "StudioDropdownMenuItemBg"
    )

    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(if (subtitle.isNullOrBlank()) 32.dp else 44.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(animatedItemBg)
            .hoverable(interactionSource = interactionSource)
            .pointerHoverIcon(if (enabled) PointerIcon.Hand else PointerIcon.Default)
            .clickable(
                enabled = enabled,
                onClick = onClick,
                interactionSource = interactionSource,
                indication = null
            )
            .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 左侧主要区域（图标/勾选槽 + 文本）
        Row(
            modifier = Modifier.weight(1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (showCheckSlot) {
                Box(
                    modifier = Modifier.size(16.dp),
                    contentAlignment = Alignment.Center
                ) {
                    if (isSelected) {
                        Icon(
                            imageVector = Icons.Outlined.Check,
                            contentDescription = null,
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    }
                }
            } else if (leadingIcon != null) {
                CompositionLocalProvider(LocalContentColor provides iconColor) {
                    leadingIcon.invoke()
                }
            }
            Column(verticalArrangement = Arrangement.Center) {
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelMedium.copy(
                        fontSize = fontSize,
                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                        fontFamily = fontFamily
                    ),
                    color = textColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = StudioDesignTokens.TextSize.caption
                        ),
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // 仅在存在后置内容时渲染间隔与右侧区域
        val hasTrailing = trailingContent != null || !trailingText.isNullOrBlank() || trailingIcon != null || (isSelected && !showCheckSlot)
        if (hasTrailing) {
            Spacer(modifier = Modifier.width(10.dp))
            if (trailingContent != null) {
                trailingContent()
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (!trailingText.isNullOrBlank()) {
                        Text(
                            text = trailingText,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = StudioDesignTokens.TextSize.caption,
                                fontFamily = FontFamily.Monospace
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    if (trailingIcon != null) {
                        trailingIcon.invoke()
                    } else if (isSelected && !showCheckSlot) {
                        Icon(
                            imageVector = Icons.Outlined.Check,
                            contentDescription = null,
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    }
                }
            }
        }
    }
}

/**
 * 桌面端高质感统一弹出复选框菜单项组件 (StudioDropdownCheckboxItem)：
 * - 统一高度 32~40.dp 紧凑桌面尺寸
 * - 前置优雅 StudioCheckbox，杜绝原生 Checkbox 48dp 冗余边距
 * - 支持多选列表连续切换且不主动关闭下拉菜单
 */
@Composable
fun StudioDropdownCheckboxItem(
    text: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    trailingText: String? = null,
    enabled: Boolean = true,
    fontSize: TextUnit = StudioDesignTokens.TextSize.label
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val textColor by animateColorAsState(
        targetValue = when {
            !enabled -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.38f)
            checked -> MaterialTheme.colorScheme.primary
            isHovered -> MaterialTheme.colorScheme.onSurface
            else -> MaterialTheme.colorScheme.onSurfaceVariant
        },
        animationSpec = tween(durationMillis = AppTokens.Motion.interaction),
        label = "checkboxTextColor"
    )

    val targetItemBg = when {
        !enabled -> Color.Transparent
        isHovered && checked -> if (isDark) MaterialTheme.colorScheme.primary.copy(alpha = 0.22f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
        isHovered -> MaterialTheme.colorScheme.onSurface.copy(alpha = if (isDark) 0.12f else 0.06f)
        checked -> if (isDark) MaterialTheme.colorScheme.primary.copy(alpha = 0.14f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.07f)
        else -> Color.Transparent
    }
    val animatedItemBg by animateColorAsState(
        targetValue = targetItemBg,
        animationSpec = tween(durationMillis = AppTokens.Motion.interaction, easing = androidx.compose.animation.core.FastOutSlowInEasing),
        label = "StudioDropdownCheckboxItemBg"
    )

    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(if (subtitle.isNullOrBlank()) 36.dp else 46.dp)
            .clip(RoundedCornerShape(6.dp))
            .background(animatedItemBg)
            .hoverable(interactionSource = interactionSource)
            .pointerHoverIcon(if (enabled) PointerIcon.Hand else PointerIcon.Default)
            .clickable(
                enabled = enabled,
                role = Role.Checkbox,
                onClick = { onCheckedChange(!checked) },
                interactionSource = interactionSource,
                indication = null
            )
            .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Row(
            modifier = Modifier.weight(1f, fill = false),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            StudioCheckbox(
                checked = checked,
                onCheckedChange = null,
                enabled = enabled
            )
            Column(verticalArrangement = Arrangement.Center) {
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelMedium.copy(
                        fontSize = fontSize,
                        fontWeight = if (checked) FontWeight.SemiBold else FontWeight.Medium
                    ),
                    color = textColor,
                    maxLines = 1
                )
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = StudioDesignTokens.TextSize.caption
                        ),
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                        maxLines = 1
                    )
                }
            }
        }

        if (!trailingText.isNullOrBlank()) {
            Text(
                text = trailingText,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = StudioDesignTokens.TextSize.caption,
                    fontFamily = FontFamily.Monospace
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

/**
 * 桌面端高质感统一弹出触发按钮 (StudioDropdownTrigger)：
 * 遵循 MD3 FilterChip / Outlined Dropdown 规范 (12sp 交互标签)
 */
@Composable
fun StudioDropdownTrigger(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    leadingIcon: androidx.compose.ui.graphics.vector.ImageVector? = null,
    isActive: Boolean = false,
    enabled: Boolean = true,
    fillWidth: Boolean = false,
    height: Dp = StudioDesignTokens.Sizes.topButtonHeight,
    fontSize: TextUnit = StudioDesignTokens.TextSize.label,
    fontFamily: FontFamily? = null
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val arrowRotation by animateFloatAsState(
        targetValue = if (isActive) 180f else 0f,
        animationSpec = tween(durationMillis = AppTokens.Motion.interaction),
        label = "StudioDropdownTriggerArrowRotation"
    )

    val containerColor = when {
        !enabled -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.15f)
        isActive -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.45f else 0.75f)
        isHovered -> if (isDark) MaterialTheme.colorScheme.surfaceContainerHighest else MaterialTheme.colorScheme.surfaceContainer
        else -> if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surface
    }

    val borderColor = when {
        !enabled -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.15f)
        isActive -> MaterialTheme.colorScheme.primary
        isHovered -> if (isDark) MaterialTheme.colorScheme.outlineVariant else MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)
        else -> if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f)
    }

    Surface(
        onClick = onClick,
        enabled = enabled,
        shape = RoundedCornerShape(8.dp),
        color = containerColor,
        border = androidx.compose.foundation.BorderStroke(1.dp, borderColor),
        interactionSource = interactionSource,
        modifier = modifier
            .height(height)
            .pointerHoverIcon(if (enabled) PointerIcon.Hand else PointerIcon.Default)
    ) {
        Row(
            modifier = Modifier
                .then(if (fillWidth) Modifier.fillMaxWidth() else Modifier)
                .padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = if (fillWidth) Arrangement.SpaceBetween else Arrangement.spacedBy(6.dp)
        ) {
            Row(
                modifier = if (fillWidth) Modifier.weight(1f, fill = false) else Modifier,
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (leadingIcon != null) {
                    Icon(
                        imageVector = leadingIcon,
                        contentDescription = null,
                        modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                        tint = if (isActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelMedium.copy(
                        fontSize = fontSize,
                        fontWeight = if (isActive) FontWeight.SemiBold else FontWeight.Medium,
                        fontFamily = fontFamily
                    ),
                    color = if (isActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Icon(
                imageVector = Icons.Outlined.KeyboardArrowDown,
                contentDescription = null,
                modifier = Modifier
                    .size(StudioDesignTokens.Sizes.cardActionIconSize)
                    .rotate(arrowRotation),
                tint = if (isActive) MaterialTheme.colorScheme.primary.copy(alpha = 0.85f) else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
            )
        }
    }
}

/**
 * 菜单分割线
 */
@Composable
fun StudioMenuDivider(modifier: Modifier = Modifier) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    HorizontalDivider(
        modifier = modifier.padding(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 4.dp),
        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.55f),
        thickness = 1.dp
    )
}

/**
 * 桌面端高质感弹出菜单分组小标题 (StudioMenuSectionHeader)：
 * 用于对菜单项进行逻辑分类，提升信息扫描效率与层次感。
 */
@Composable
fun StudioMenuSectionHeader(
    text: String,
    modifier: Modifier = Modifier
) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall.copy(
            fontSize = 11.5.sp,
            fontWeight = FontWeight.Bold,
            letterSpacing = 0.2.sp
        ),
        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.85f),
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 10.dp, vertical = 6.dp),
        maxLines = 1
    )
}


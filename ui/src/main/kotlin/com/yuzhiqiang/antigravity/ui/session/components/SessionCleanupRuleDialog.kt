package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.session.SessionCleanupRule
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.textColors

/**
 * 快速筛选与清理规则对话框 (SessionCleanupRuleDialog):
 * - 默认即呈现 30天未打开 + 最多5步几乎没聊过 + 无法打开或损坏的全套推荐筛选状态
 * - 优雅呼吸感配色，告别刺眼高饱和度红粉描边，提供轻量通透的卡片与分段器质感
 */
@Composable
fun SessionCleanupRuleDialog(
    currentRule: SessionCleanupRule,
    allSessions: List<SessionSummary>,
    onDismiss: () -> Unit,
    onApplyRule: (SessionCleanupRule) -> Unit,
    onApplyAndBatchSelect: (SessionCleanupRule, Set<String>) -> Unit = { _, _ -> },
    onResetRule: () -> Unit
) {
    val s = strings()

    // 默认即为推荐的选中状态：30天未活动 + 最多5步 + 损坏会话全部勾选
    val initialRule = remember(currentRule) {
        if (currentRule.isCustomActive) {
            currentRule
        } else {
            SessionCleanupRule(
                inactiveDaysEnabled = true,
                inactiveDays = 30,
                lowInteractionEnabled = true,
                maxInteractions = 5,
                abnormalEnabled = true
            )
        }
    }

    var inactiveEnabled by remember { mutableStateOf(initialRule.inactiveDaysEnabled) }
    var inactiveDays by remember { mutableIntStateOf(initialRule.inactiveDays) }
    var lowInteractionEnabled by remember { mutableStateOf(initialRule.lowInteractionEnabled) }
    var maxInteractions by remember { mutableIntStateOf(initialRule.maxInteractions) }
    var abnormalEnabled by remember { mutableStateOf(initialRule.abnormalEnabled) }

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

    val ruleToApply = SessionCleanupRule(
        inactiveDaysEnabled = inactiveEnabled,
        inactiveDays = inactiveDays,
        lowInteractionEnabled = lowInteractionEnabled,
        maxInteractions = maxInteractions,
        abnormalEnabled = abnormalEnabled
    )

    StudioDialogScaffold(
        title = s.sessionsCleanupDialogTitle,
        subtitle = s.sessionsCleanupDialogSubtitle,
        icon = Icons.Outlined.FilterAlt,
        onDismiss = onDismiss,
        maxWidth = 640.dp,
        modifier = Modifier.width(640.dp),
        actions = {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧实时命中统计胶囊（优雅半透明柔光，自适应宽度）
                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                    color = if (isAnyRuleActive && matchedCount > 0) MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                    else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.40f),
                    border = BorderStroke(
                        1.dp,
                        if (isAnyRuleActive && matchedCount > 0) MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
                        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)
                    ),
                    modifier = Modifier.weight(1f, fill = false)
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            if (isAnyRuleActive && matchedCount > 0) Icons.Outlined.CheckCircle else Icons.Outlined.Info,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = if (isAnyRuleActive && matchedCount > 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            text = if (isAnyRuleActive) {
                                s.sessionsCleanupMatchedCount(matchedCount, formatBytes(matchedSizeBytes))
                            } else {
                                s.sessionsCleanupNoRuleActive(allSessions.size)
                            },
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                            fontWeight = FontWeight.SemiBold,
                            color = if (isAnyRuleActive && matchedCount > 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                Spacer(Modifier.width(12.dp))

                // 右侧操作按钮组：高度统一 34dp，间距 8dp
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioOutlinedButton(
                        text = s.sessionsClearFilter,
                        onClick = {
                            inactiveEnabled = false
                            lowInteractionEnabled = false
                            abnormalEnabled = false
                            onResetRule()
                        },
                        height = 34.dp
                    )

                    StudioButton(
                        text = s.sessionsApplyFilter,
                        icon = Icons.Outlined.FilterAlt,
                        enabled = isAnyRuleActive,
                        height = 34.dp,
                        onClick = {
                            if (isAnyRuleActive && matchedCount > 0) {
                                onApplyAndBatchSelect(ruleToApply, matchedSessions.map { it.id }.toSet())
                            } else {
                                onApplyRule(ruleToApply)
                            }
                        }
                    )
                }
            }
        }
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            // 顶部快捷预设栏
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = s.sessionsCleanupQuickPresets,
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp),
                    fontWeight = FontWeight.Medium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )

                // 推荐组合预设 (30天 + 5步 + 损坏全选)
                val isDefaultPresetActive = inactiveEnabled && inactiveDays == 30 &&
                        lowInteractionEnabled && maxInteractions == 5 &&
                        abnormalEnabled
                FilterPresetChip(
                    label = s.sessionsCleanupPresetRecommended,
                    isSelected = isDefaultPresetActive,
                    onClick = {
                        inactiveEnabled = true
                        inactiveDays = 30
                        lowInteractionEnabled = true
                        maxInteractions = 5
                        abnormalEnabled = true
                    }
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
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
                thickness = 1.dp
            )

            // 1. 长时间未活动规则卡片
            FilterRuleCard(
                title = s.sessionsCleanupInactiveTitle,
                subtitle = s.sessionsCleanupInactiveSubtitle,
                icon = Icons.Outlined.History,
                isEnabled = inactiveEnabled,
                onToggle = { inactiveEnabled = it },
                content = {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 2.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        listOf(7, 14, 30, 90).forEach { days ->
                            FilterSegmentChip(
                                label = s.sessionsCleanupDays(days),
                                isSelected = inactiveDays == days,
                                isParentActive = inactiveEnabled,
                                onClick = {
                                    inactiveDays = days
                                    inactiveEnabled = true
                                },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }
            )

            // 2. 几乎没聊过规则卡片
            FilterRuleCard(
                title = s.sessionsCleanupLowInteractionTitle,
                subtitle = s.sessionsCleanupLowInteractionSubtitle,
                icon = Icons.Outlined.ChatBubbleOutline,
                isEnabled = lowInteractionEnabled,
                onToggle = { lowInteractionEnabled = it },
                content = {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 2.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        listOf(0, 1, 3, 5).forEach { count ->
                            FilterSegmentChip(
                                label = if (count == 0) s.sessionsCleanupStepZero else s.sessionsCleanupStepMax(count),
                                isSelected = maxInteractions == count,
                                isParentActive = lowInteractionEnabled,
                                onClick = {
                                    maxInteractions = count
                                    lowInteractionEnabled = true
                                },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }
            )

            // 3. 损坏会话规则卡片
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
 * 顶部快捷预设微胶囊 (FilterPresetChip)
 */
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
            isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.50f else 0.65f)
            else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.40f)
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "presetBg"
    )
    val borderClr by animateColorAsState(
        when {
            isSelected -> MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)
            isHovered -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)
            else -> if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.50f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.50f)
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "presetBorder"
    )
    val contentColor = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant

    Surface(
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        color = chipBg,
        border = BorderStroke(1.dp, borderClr),
        modifier = Modifier
            .hoverable(interactionSource)
            .clip(RoundedCornerShape(AppTokens.Radius.pill))
            .clickable(onClick = onClick)
            .pointerHoverIcon(PointerIcon.Hand)
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = 12.sp
            ),
            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
            color = contentColor,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp)
        )
    }
}

/**
 * 卡片内部选项分段器 (FilterSegmentChip):
 * - 紧凑高质感微按钮，支持权重均分排列
 */
@Composable
private fun FilterSegmentChip(
    label: String,
    isSelected: Boolean,
    isParentActive: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    activeColor: Color = MaterialTheme.colorScheme.primary
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val bg by animateColorAsState(
        when {
            isSelected && isParentActive -> activeColor.copy(alpha = if (isDark) 0.20f else 0.12f)
            isSelected -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.60f)
            isHovered -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f)
            else -> Color.Transparent
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "segmentBg"
    )
    val borderClr by animateColorAsState(
        when {
            isSelected && isParentActive -> activeColor.copy(alpha = 0.55f)
            isSelected -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.60f)
            isHovered -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.70f)
            else -> if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.50f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.50f)
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "segmentBorder"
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
        modifier = modifier
            .height(30.dp)
            .hoverable(interactionSource)
            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
            .clickable(onClick = onClick)
            .pointerHoverIcon(PointerIcon.Hand)
    ) {
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier.fillMaxSize()
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 12.sp
                ),
                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                color = textColor
            )
        }
    }
}

/**
 * 筛选规则选项卡片 (FilterRuleCard):
 * - 柔和品牌微高光，告别刺眼浓艳描边
 * - 结构紧凑，图标底座精致，右侧集成原生交互 Checkbox
 */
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

    val accentColor = if (isWarning) AppStatusColors.warning else MaterialTheme.colorScheme.primary

    val cardBg by animateColorAsState(
        when {
            isEnabled && isWarning -> AppStatusColors.warning.copy(alpha = if (isDark) 0.08f else 0.04f)
            isEnabled -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.08f else 0.035f)
            isHovered -> if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh else MaterialTheme.colorScheme.surfaceContainer
            else -> if (isDark) MaterialTheme.colorScheme.surfaceContainer else MaterialTheme.colorScheme.surface
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "cardBg"
    )
    val cardBorder by animateColorAsState(
        when {
            isEnabled -> accentColor.copy(alpha = if (isDark) 0.55f else 0.40f)
            isHovered -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)
            else -> if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.50f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "cardBorder"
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
                            .size(34.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(
                                if (isEnabled) accentColor.copy(alpha = 0.12f)
                                else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f)
                            ),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            icon,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                            tint = if (isEnabled) accentColor else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = title,
                            style = MaterialTheme.typography.titleSmall.copy(
                                fontSize = 14.sp
                            ),
                            fontWeight = FontWeight.SemiBold,
                            color = if (isEnabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f)
                        )
                        Text(
                            text = subtitle,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = StudioDesignTokens.TextSize.micro
                            ),
                            color = MaterialTheme.textColors.secondary
                        )
                    }
                }

                StudioCheckbox(
                    checked = isEnabled,
                    onCheckedChange = onToggle,
                    checkedColor = accentColor,
                    modifier = Modifier.pointerHoverIcon(PointerIcon.Hand)
                )
            }

            if (content != null) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 44.dp)
                        .alpha(if (isEnabled) 1.0f else 0.45f)
                ) {
                    content()
                }
            }
        }
    }
}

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
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.SessionCleanupRule
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioDialogScaffold
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioTextField
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens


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

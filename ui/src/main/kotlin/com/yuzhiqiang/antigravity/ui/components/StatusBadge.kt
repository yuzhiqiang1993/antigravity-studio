package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.animation.animateColorAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.ripple
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

enum class BadgeTone {
    SUCCESS,
    WARNING,
    ERROR,
    INFO,
    NEUTRAL
}

@Composable
fun StatusBadge(
    text: String,
    isActive: Boolean,
    modifier: Modifier = Modifier,
    showDot: Boolean = true,
    pulse: Boolean = false
) {
    val tone = if (isActive) BadgeTone.SUCCESS else BadgeTone.NEUTRAL
    StatusBadge(
        text = text,
        tone = tone,
        modifier = modifier,
        showDot = showDot,
        pulse = pulse && isActive
    )
}

@Composable
fun StatusBadge(
    text: String,
    tone: BadgeTone,
    modifier: Modifier = Modifier,
    showDot: Boolean = true,
    pulse: Boolean = false
) {
    val statusColors = AppStatusColors

    val (bgColor, textColor, dotColor) = when (tone) {
        BadgeTone.SUCCESS -> Triple(
            statusColors.successContainer,
            statusColors.onSuccessContainer,
            statusColors.success
        )
        BadgeTone.WARNING -> Triple(
            statusColors.warningContainer,
            statusColors.onWarningContainer,
            statusColors.warning
        )
        BadgeTone.ERROR -> Triple(
            statusColors.errorContainer,
            statusColors.onErrorContainer,
            statusColors.error
        )
        BadgeTone.INFO -> Triple(
            statusColors.infoContainer,
            statusColors.onInfoContainer,
            statusColors.info
        )
        BadgeTone.NEUTRAL -> Triple(
            MaterialTheme.colorScheme.surfaceVariant,
            MaterialTheme.colorScheme.onSurfaceVariant,
            MaterialTheme.colorScheme.outline
        )
    }

    val shouldPulse = pulse && showDot && com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current.repeat
    val pulseAlpha = if (shouldPulse) {
        val infiniteTransition = rememberInfiniteTransition(label = "statusBadgePulse")
        infiniteTransition.animateFloat(
            initialValue = 1f,
            targetValue = 0.35f,
            animationSpec = infiniteRepeatable(
                animation = tween(AppTokens.Motion.badgePulse, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "pulseAlpha"
        )
    } else {
        null
    }

    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    Row(
        modifier = modifier
            .clip(RoundedCornerShape(AppTokens.Radius.pill))
            .background(if (isDark) bgColor.copy(alpha = 0.55f) else bgColor.copy(alpha = 0.65f))
            .border(
                1.dp,
                dotColor.copy(alpha = if (isDark) 0.22f else 0.18f),
                RoundedCornerShape(AppTokens.Radius.pill)
            )
            .padding(horizontal = 8.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        if (showDot) {
            val dotModifier = if (pulseAlpha != null) {
                Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .graphicsLayer { alpha = pulseAlpha.value }
                    .background(dotColor)
            } else {
                Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(dotColor)
            }
            Box(modifier = dotModifier)
        }
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold
            ),
            color = textColor,
            maxLines = 1,
            softWrap = false
        )
    }
}

/**
 * 统一紧凑 Monospace 会话 ID 药丸微徽章 (StudioSessionIdBadge):
 * - 规范全应用会话 ID 呈现（12sp Monospace，padding 8dp x 2.5dp，圆角 4dp）
 * - 悬停时平滑过渡为主色浅底与主色边框，点击一键触发复制
 */
@Composable
fun StudioSessionIdBadge(
    sessionId: String,
    onClick: () -> Unit,
    tooltip: String? = null,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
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

    val badgeContent = @Composable {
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
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = "ID: ${sessionId.take(8)}",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = StudioDesignTokens.TextSize.label,
                        fontWeight = FontWeight.Medium
                    ),
                    color = animatedColor,
                    maxLines = 1
                )
                Icon(
                    imageVector = Icons.Outlined.ContentCopy,
                    contentDescription = null,
                    modifier = Modifier.size(12.dp),
                    tint = animatedColor.copy(alpha = if (isHovered) 1f else 0.65f)
                )
            }
        }
    }

    if (!tooltip.isNullOrBlank()) {
        StudioTooltip(text = tooltip) {
            badgeContent()
        }
    } else {
        badgeContent()
    }
}


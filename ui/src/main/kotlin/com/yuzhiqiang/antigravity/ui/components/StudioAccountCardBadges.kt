package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.ui.animation.studioMarqueeBorder
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import androidx.compose.animation.animateColorAsState

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.graphics.graphicsLayer
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.theme.isDark
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Autorenew
import com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Link
import androidx.compose.ui.draw.clip
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TooltipAnchorPosition
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.animation.studioRotating
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 账号卡片高品质轻量操作按钮 (支持 Hover 点亮，高对比度默认态，拒绝假禁用态)
 */
@Composable
internal fun StudioCardActionButton(
    icon: ImageVector? = null,
    painter: Painter? = null,
    tooltip: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isDestructive: Boolean = false,
    rotating: Boolean = false,
    iconSize: Dp = StudioDesignTokens.Sizes.cardActionIconSize
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val baseTint = if (isDestructive) MaterialTheme.colorScheme.error.copy(alpha = 0.85f) else MaterialTheme.colorScheme.onSurfaceVariant
    val hoverTint = if (isDestructive) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
    val animatedTint by animateColorAsState(
        if (isHovered && enabled) hoverTint else baseTint,
        tween(AppTokens.Motion.hover),
        label = "CardActionTint"
    )

    StudioTooltip(text = tooltip) {
        IconButton(
            onClick = onClick,
            enabled = enabled,
            interactionSource = interactionSource,
            modifier = modifier.size(StudioDesignTokens.Sizes.cardActionSize)
        ) {
            val iconModifier = Modifier
                .size(iconSize)
                .then(if (rotating) Modifier.studioRotating(true) else Modifier)

            if (painter != null) {
                Icon(
                    painter = painter,
                    contentDescription = tooltip,
                    modifier = iconModifier,
                    tint = animatedTint
                )
            } else if (icon != null) {
                Icon(
                    imageVector = icon,
                    contentDescription = tooltip,
                    modifier = iconModifier,
                    tint = animatedTint
                )
            }
        }
    }
}
@Deprecated(
    message = "Use Modifier.studioMarqueeBorder directly for cross-module consistency",
    replaceWith = ReplaceWith("this.studioMarqueeBorder(primaryColor = primaryColor, accentColor = accentColor)", "com.yuzhiqiang.antigravity.ui.animation.studioMarqueeBorder")
)
@Composable
internal fun Modifier.servingBorder(
    primaryColor: Color = MaterialTheme.colorScheme.primary,
    accentColor: Color = primaryColor.copy(alpha = 0.60f)
): Modifier = this.studioMarqueeBorder(
    primaryColor = primaryColor,
    accentColor = accentColor
)

/**
 * 账号卡片绑定的会话徽章（支持悬浮展示会话标题与点击跳转到会话管理高亮）
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun SessionBoundBadge(
    boundSessions: List<Pair<String, String>>,
    boundSessionCount: Int,
    isDark: Boolean,
    onNavigateToSession: ((String) -> Unit)?,
    s: Strings
) {
    val count = if (boundSessions.isNotEmpty()) boundSessions.size else boundSessionCount
    if (count <= 0) return

    val tooltipText = remember(boundSessions, count, s) {
        if (boundSessions.isEmpty()) {
            s.accountsBadgeSessionBoundTooltip(count)
        } else if (boundSessions.size == 1) {
            val (sid, title) = boundSessions.first()
            val displayTitle = title.takeIf { it.isNotBlank() } ?: sid
            if (onNavigateToSession != null) {
                "$displayTitle\n${s.accountsClickToViewSession}"
            } else {
                displayTitle
            }
        } else {
            buildString {
                append(s.accountsBadgeSessionBoundTooltip(count))
                append(":\n")
                boundSessions.take(5).forEach { (_, title) ->
                    append("• ")
                    append(title.take(30))
                    append("\n")
                }
                if (boundSessions.size > 5) {
                    if (s === com.yuzhiqiang.antigravity.i18n.StringsEn) {
                        append("... and ${boundSessions.size} sessions\n")
                    } else {
                        append("... 等 ${boundSessions.size} 个会话\n")
                    }
                }

                if (onNavigateToSession != null) {
                    append(s.accountsClickToViewSession)
                }
            }.trimEnd()
        }
    }

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isClickable = onNavigateToSession != null && boundSessions.isNotEmpty()

    val bg = if (isClickable && isHovered) {
        MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.85f else 0.95f)
    } else {
        MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.55f else 0.75f)
    }
    val border = if (isClickable && isHovered) {
        MaterialTheme.colorScheme.secondary.copy(alpha = 0.85f)
    } else {
        MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
    }

    StudioTooltip(
        text = tooltipText,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = bg,
            border = BorderStroke(1.dp, border),
            modifier = if (isClickable) {
                Modifier
                    .hoverable(interactionSource)
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(
                        interactionSource = interactionSource,
                        indication = null
                    ) {
                        onNavigateToSession(boundSessions.first().first)
                    }
            } else {
                Modifier.hoverable(interactionSource)
            }
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Link,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = s.accountsBadgeSessionBound(count),
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSecondaryContainer
                )
            }
        }
    }
}

/**
 * 负载均衡池成员徽章
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun RoundRobinPoolBadge(
    isDark: Boolean,
    s: Strings
) {
    StudioTooltip(
        text = s.accountsBadgeRoundRobinPoolTooltip,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f))
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Autorenew,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = s.accountsBadgeRoundRobinPool,
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.primary
                )
            }
        }
    }
}

/**
 * 主备接力服务中徽章
 */
@Composable
internal fun RelayServingBadge(
    isDark: Boolean,
    s: Strings
) {
    val servingBadgeStyle = StudioBadgeColors.relayServingBadge(isDark)
    StudioTooltip(
        text = s.accountsBadgeRelayServingTooltip,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = servingBadgeStyle.bg,
            border = BorderStroke(1.dp, servingBadgeStyle.border)
        ) {
            Text(
                text = s.accountsBadgeRelayServing,
                fontSize = 10.sp,
                fontWeight = FontWeight.Bold,
                color = servingBadgeStyle.text,
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
            )
        }
    }
}

/**
 * 临期优先代跑服务中徽章
 */
@Composable
internal fun ExpiringServingBadge(
    isDark: Boolean,
    s: Strings
) {
    val servingBadgeStyle = StudioBadgeColors.relayServingBadge(isDark)
    StudioTooltip(
        text = s.accountsBadgeExpiringServingTooltip,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = servingBadgeStyle.bg,
            border = BorderStroke(1.dp, servingBadgeStyle.border)
        ) {
            Text(
                text = s.accountsBadgeExpiringServing,
                fontSize = 10.sp,
                fontWeight = FontWeight.Bold,
                color = servingBadgeStyle.text,
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
            )
        }
    }
}


/**
 * 账号专属代理配置微徽章 (点击可唤起代理配置弹窗)
 */
@Composable
internal fun ProxyConfigBadge(
    proxy: AccountProxyConfig,
    isDark: Boolean,
    s: Strings,
    onConfigureProxy: (() -> Unit)?
) {
    val proxyBadgeStyle = StudioBadgeColors.hostBadge(isDualActive = false, isIdeActive = true, isDark = isDark)
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    StudioTooltip(text = "${s.accountsProxyConfigTitle}: ${proxy.protocol.name}://${proxy.host}:${proxy.port}") {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = if (onConfigureProxy != null && isHovered) proxyBadgeStyle.bg.copy(alpha = 0.90f) else proxyBadgeStyle.bg,
            border = BorderStroke(1.dp, proxyBadgeStyle.border),
            modifier = if (onConfigureProxy != null) {
                Modifier
                    .hoverable(interactionSource)
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(
                        interactionSource = interactionSource,
                        indication = null
                    ) { onConfigureProxy() }
            } else {
                Modifier
            }
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Dns,
                    contentDescription = null,
                    tint = proxyBadgeStyle.text,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = "${proxy.protocol.name} ${proxy.port}",
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    color = proxyBadgeStyle.text
                )
            }
        }
    }
}

/**
 * 开发者模式紧迫性得分微徽章 (Debug 模式专用：鼠标悬停查看各维度详细得分与梯队裁决)
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun UrgencyScoreBadge(
    diagnosis: AccountUrgencyDiagnosis,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val s = LocalStrings.current
    val isEnglish = s === com.yuzhiqiang.antigravity.i18n.StringsEn
    val badgeStyle = StudioBadgeColors.debugUrgencyBadge(tier = diagnosis.tier, isDark = isDark)
    val tooltipText = remember(diagnosis, isEnglish) {
        buildString {
            if (isEnglish) {
                append("[Weekly Reset Priority Diagnosis (Debug)]\n")
                append("• Account: ${diagnosis.email}\n")
                append("• Reset Priority Score: ${diagnosis.formattedWeeklyResetPriorityScore()} pts (higher means earlier reset)\n")
                append("• Reset Countdown: ${diagnosis.weeklyResetSec?.let { "${it / 3600}h" } ?: "None"}\n")
                append("• Eligibility: Weekly quota > 0, future reset time, 5h quota >= threshold, not in 429 cooldown\n")
                append("• 5h Quota Score: ${diagnosis.formattedFiveHourScore()} (diagnostic only)\n")
                append("• Eligibility Tier: ${diagnosis.tier.label}\n")
                append("• Reason: ${diagnosis.description}")
            } else {
                append("【周重置优先诊断 (Debug)】\n")
                append("• 账号: ${diagnosis.email}\n")
                append("• 周重置优先分: ${diagnosis.formattedWeeklyResetPriorityScore()} 分 (越高代表周额度越早重置)\n")
                append("• 周重置倒计时: ${diagnosis.weeklyResetSec?.let { "${it / 3600}小时" } ?: "无"}\n")
                append("• 选号资格: 周额度 > 0、存在未来重置时间、5 小时余量 > 阈值且不在 429 冷却；评分本身不代表资格通过\n")
                append("• 5 小时配额分: ${diagnosis.formattedFiveHourScore()} (仅作诊断，不参与周重置优先排序)\n")
                append("• 当前资格梯队: ${diagnosis.tier.label}\n")
                append("• 裁决说明: ${diagnosis.description}")
            }
        }
    }

    StudioTooltip(
        text = tooltipText,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = badgeStyle.bg,
            border = BorderStroke(1.dp, badgeStyle.border),
            modifier = modifier
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
            ) {
                // 紧迫度指示微圆点 (根据紧迫梯队自适应色彩)
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(badgeStyle.text)
                )

                if (diagnosis.isNearDeath) {
                    Text(
                        text = diagnosis.unavailableBadgeText(isEnglish),
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = badgeStyle.text
                    )
                } else {
                    // 核心分数值 (等宽数字加粗)
                    Text(
                        text = diagnosis.formattedWeeklyResetPriorityScore(),
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.Bold,
                        color = badgeStyle.text
                    )

                    // 单位弱化字样
                    Text(
                        text = if (isEnglish) "pts" else "分",
                        fontSize = 10.sp,
                        fontWeight = FontWeight.Normal,
                        color = badgeStyle.text.copy(alpha = 0.70f)
                    )
                }
            }
        }
    }
}

/**
 * 账号异常状态微徽章 (异常色 Tag，鼠标悬浮展示原始报错，点击唤起操作建议弹窗)
 */
@Composable
internal fun AccountAnomalyBadge(
    anomaly: AccountAnomaly,
    isDark: Boolean,
    s: Strings,
    onClick: () -> Unit
) {
    val badgeStyle = StudioBadgeColors.errorBadge(isDark)
    val contentColor = MaterialTheme.colorScheme.inverseOnSurface
    val hintColor = MaterialTheme.colorScheme.inversePrimary

    StudioTooltip(
        tooltip = {
            Column(
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = anomaly.rawError,
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    ),
                    color = contentColor,
                    maxLines = 6,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = s.accountsAnomalyViewMoreHint,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 10.sp,
                        fontWeight = FontWeight.Medium
                    ),
                    color = hintColor
                )
            }
        },
        positioning = TooltipAnchorPosition.Below,
        maxWidth = 360.dp
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = badgeStyle.bg,
            border = BorderStroke(1.dp, badgeStyle.border),
            modifier = Modifier
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(onClick = onClick)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.ErrorOutline,
                    contentDescription = null,
                    tint = badgeStyle.text,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = anomaly.badgeLabel,
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    color = badgeStyle.text
                )
            }
        }
    }
}

/**
 * 模型服务中微标 (微观层：“服务中”状态微标)
 * 纯文字圆角矩形，微型字号加粗呈现，伴随克制优雅的微光呼吸。
 */
@Composable
fun ModelServingBadge(
    modelColor: Color,
    modifier: Modifier = Modifier,
    isDark: Boolean = MaterialTheme.isDark
) {
    val s = LocalStrings.current
    val motion = LocalStudioMotion.current
    val breatheTransition = rememberInfiniteTransition(label = "modelServingBadgeBreathe")
    val breatheAlpha by if (motion.repeat) {
        breatheTransition.animateFloat(
            initialValue = 0.82f,
            targetValue = 1.0f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = AppTokens.Motion.cardBreathing, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "modelServingBadgeAlpha"
        )
    } else {
        rememberUpdatedState(1.0f)
    }

    Surface(
        shape = RoundedCornerShape(4.dp),
        color = modelColor.copy(alpha = if (isDark) 0.16f else 0.10f),
        border = BorderStroke(
            width = 1.dp,
            color = modelColor.copy(alpha = if (isDark) 0.45f else 0.32f)
        ),
        modifier = modifier.graphicsLayer { alpha = breatheAlpha }
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 4.5.dp, vertical = 1.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = s.accountsModelServing,
                fontSize = 10.sp,
                fontWeight = FontWeight.Bold,
                color = modelColor,
                maxLines = 1
            )
        }
    }
}

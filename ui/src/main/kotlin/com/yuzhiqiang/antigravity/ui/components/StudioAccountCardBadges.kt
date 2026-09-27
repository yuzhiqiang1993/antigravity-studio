package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Autorenew
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.animation.studioRotating
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.statusColors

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
        tween(150),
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

@Composable
internal fun servingBorder(
    primaryColor: Color = MaterialTheme.colorScheme.primary,
    accentColor: Color = MaterialTheme.colorScheme.tertiary
): Modifier {
    val infiniteTransition = rememberInfiniteTransition(label = "servingBorder")
    val phase by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 3200, easing = LinearEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "servingBorderPhase"
    )
    val radius = StudioDesignTokens.CornerRadius.card
    return Modifier.drawWithCache {
        val coreStrokeWidth = 2.dp.toPx()
        val glowStrokeWidth = 7.dp.toPx()
        val inset = coreStrokeWidth / 2f
        val path = Path().apply {
            addRoundRect(
                RoundRect(
                    left = inset,
                    top = inset,
                    right = size.width - inset,
                    bottom = size.height - inset,
                    cornerRadius = CornerRadius((radius.toPx() - inset).coerceAtLeast(0f))
                )
            )
        }
        val measure = PathMeasure().apply { setPath(path, true) }
        val totalLength = measure.length

        // 流光长度占总周长比例 (约 24% 的大气彗尾)
        val beamRatio = 0.24f
        val totalBeamLength = totalLength * beamRatio
        // 无缝微元切片数 (连续采样，杜绝间断锯齿)
        val sliceCount = 32
        val sliceLength = totalBeamLength / sliceCount

        val segment = Path()

        onDrawWithContent {
            drawContent()

            fun drawSubPath(startDist: Float, endDist: Float, strokeColor: Color, strokeWidth: Float) {
                if (startDist < endDist) {
                    segment.reset()
                    measure.getSegment(startDist, endDist, segment)
                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                } else {
                    // 跨越终点无缝回到起点
                    segment.reset()
                    measure.getSegment(startDist, totalLength, segment)
                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                    segment.reset()
                    measure.getSegment(0f, endDist, segment)
                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                }
            }

            val head = (phase * totalLength) % totalLength

            // 顺时针巡航：从 tail (i=0) 到 head (i=sliceCount-1)
            for (i in 0 until sliceCount) {
                val progress = (i + 1f) / sliceCount
                val intensity = progress * progress * progress
                val beamColor = lerp(accentColor, primaryColor, progress)

                val distFromHeadStart = (sliceCount - i) * sliceLength
                val distFromHeadEnd = (sliceCount - 1 - i) * sliceLength

                val origStart = ((head - distFromHeadStart) % totalLength + totalLength) % totalLength
                val origEnd = ((head - distFromHeadEnd) % totalLength + totalLength) % totalLength

                val startDist = ((totalLength - origEnd) % totalLength + totalLength) % totalLength
                val endDist = ((totalLength - origStart) % totalLength + totalLength) % totalLength

                // 1. 底层：环境柔和漫射光晕 (Ambient Glow)
                drawSubPath(
                    startDist = startDist,
                    endDist = endDist,
                    strokeColor = beamColor.copy(alpha = intensity * 0.35f),
                    strokeWidth = glowStrokeWidth
                )

                // 2. 顶层：清晰顺滑核心流光轨 (Core Beam)
                drawSubPath(
                    startDist = startDist,
                    endDist = endDist,
                    strokeColor = beamColor.copy(alpha = intensity * 0.95f),
                    strokeWidth = coreStrokeWidth
                )

                // 3. 彗核聚焦高光 (Head Sparkle): 最尖端叠加纯净微白亮辉
                if (i >= sliceCount - 2) {
                    val sparkleAlpha = (i - (sliceCount - 3)) / 2f
                    drawSubPath(
                        startDist = startDist,
                        endDist = endDist,
                        strokeColor = Color.White.copy(alpha = sparkleAlpha * 0.85f),
                        strokeWidth = coreStrokeWidth
                    )
                }
            }
        }
    }
}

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
                    append("... 等 ${boundSessions.size} 个会话\n")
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
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Link,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = s.accountsBadgeSessionBound(count),
                    fontSize = 10.5.sp,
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
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Autorenew,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = s.accountsBadgeRoundRobinPool,
                    fontSize = 10.5.sp,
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
    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
        color = servingBadgeStyle.bg,
        border = BorderStroke(1.dp, servingBadgeStyle.border)
    ) {
        Text(
            text = s.accountsBadgeRelayServing,
            fontSize = 10.5.sp,
            fontWeight = FontWeight.Bold,
            color = servingBadgeStyle.text,
            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
        )
    }
}

/**
 * 主备接力待命候补徽章
 */
@Composable
internal fun RelayStandbyBadge(
    label: String,
    isDark: Boolean
) {
    val standbyBadgeStyle = StudioBadgeColors.relayStandbyBadge(isDark)
    StudioTooltip(text = strings().accountsGeminiStandbyHint) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = standbyBadgeStyle.bg,
            border = BorderStroke(1.dp, standbyBadgeStyle.border)
        ) {
            Text(
                text = label,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.Bold,
                color = standbyBadgeStyle.text,
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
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
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Dns,
                    contentDescription = null,
                    tint = proxyBadgeStyle.text,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = "${proxy.protocol.name} ${proxy.port}",
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = proxyBadgeStyle.text
                )
            }
        }
    }
}

/**
 * 账号异常诊断信息模型
 */
internal data class AccountAnomaly(
    val badgeLabel: String,
    val title: String,
    val rawError: String,
    val suggestion: String
)

/**
 * 根据账号模型与实时配额快照，综合诊断账号异常状态
 */
internal fun resolveAccountAnomaly(
    account: AccountInfo,
    snapshot: AccountQuotaSnapshot?,
    s: Strings
): AccountAnomaly? {
    // 1. 优先判定 Google 403 Forbidden（安全验证/风控拦截）
    if (snapshot?.isForbidden == true) {
        val specificError = snapshot.errorMessage?.takeIf { it.isNotBlank() }
            ?: "HTTP 403 Forbidden"
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeRestricted,
            title = s.accountsAnomalyRestrictedTitle,
            rawError = specificError,
            suggestion = s.accountsAnomalyRestrictedSuggestion
        )
    }

    // 2. 账号凭据失效 (401 / EXPIRED)
    val isExpiredToken = account.status == AccountStatus.EXPIRED ||
            snapshot?.errorMessage?.contains("401", ignoreCase = true) == true ||
            snapshot?.errorMessage?.contains("Token", ignoreCase = true) == true
    if (isExpiredToken) {
        val errorMsg = snapshot?.errorMessage ?: account.lastErrorMessage
            ?: "HTTP 401 Unauthorized"
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeExpired,
            title = s.accountsAnomalyExpiredTitle,
            rawError = errorMsg,
            suggestion = s.accountsAnomalyExpiredSuggestion
        )
    }

    // 3. 通用配额拉取错误 / 网络异常 (isError / ERROR)
    if (snapshot?.isError == true || account.status == AccountStatus.ERROR) {
        val errorMsg = snapshot?.errorMessage ?: account.lastErrorMessage
            ?: s.commonFetchFailed
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeError,
            title = s.accountsAnomalyErrorTitle,
            rawError = errorMsg,
            suggestion = s.accountsAnomalyErrorSuggestion
        )
    }

    return null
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
    val hintColor = Color(0xFF60A5FA)

    StudioTooltip(
        tooltip = {
            Column(
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = anomaly.rawError,
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontSize = 11.5.sp,
                        lineHeight = 16.sp
                    ),
                    color = contentColor,
                    maxLines = 6,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = s.accountsAnomalyViewMoreHint,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 10.5.sp,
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
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.ErrorOutline,
                    contentDescription = null,
                    tint = badgeStyle.text,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = anomaly.badgeLabel,
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = badgeStyle.text
                )
            }
        }
    }
}

/**
 * 账号异常详情与操作建议弹窗 (点击异常 Tag 唤起)
 */
@Composable
internal fun AccountAnomalyDialog(
    anomaly: AccountAnomaly,
    accountEmail: String,
    onDismiss: () -> Unit,
    onRefresh: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val s = strings()
    StudioDialogScaffold(
        title = anomaly.title,
        onDismiss = onDismiss,
        modifier = modifier.width(480.dp),
        actions = {
            StudioOutlinedButton(
                text = s.accountsAnomalyCopyError,
                onClick = {
                    copyToClipboard(anomaly.rawError)
                }
            )
            if (onRefresh != null) {
                Spacer(Modifier.width(8.dp))
                StudioOutlinedButton(
                    text = s.accountsAnomalyRefreshAccount,
                    onClick = {
                        onRefresh()
                        onDismiss()
                    }
                )
            }
            Spacer(Modifier.width(8.dp))
            StudioButton(
                text = s.accountsAnomalyAcknowledge,
                onClick = onDismiss
            )
        }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            // 受影响账号
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = s.accountsAnomalyAffectedAccountLabel,
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                Text(
                    text = accountEmail,
                    style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.onSurface
                )
            }

            // 原始报错框
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = s.accountsAnomalyRawErrorLabel,
                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.error
                )
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.25f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.35f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text(
                        text = anomaly.rawError,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontFamily = FontFamily.Monospace,
                            fontSize = 11.5.sp,
                            lineHeight = 16.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier
                            .padding(12.dp)
                            .heightIn(max = 240.dp)
                            .verticalScroll(rememberScrollState())
                    )
                }
            }

            // 后续操作建议
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = s.accountsAnomalySuggestionLabel,
                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.primary
                )
                Text(
                    text = anomaly.suggestion,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontSize = 13.sp,
                        lineHeight = 20.sp
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
    }
}

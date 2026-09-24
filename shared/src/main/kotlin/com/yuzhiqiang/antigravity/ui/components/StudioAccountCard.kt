package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.graphics.Brush
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.painter.Painter
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.shadow

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.animation.*
import androidx.compose.foundation.BorderStroke
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.LocalAppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors

/**
 * Antigravity Studio 现代化账号卡片组件（1:1 对齐插件经典环形进度仪表盘）：
 * - 环形进度圈 (Circular Quota Ring) 与百分比右侧绝对对齐，彻底消除线性进度条参差不齐的硬伤
 * - 左侧清晰呈现额度窗口标题与自然语言重置倒计时文案
 * - 备注自然融合在身份行（无备注不占行），更多操作收拢于下拉菜单 ⋮
 * - 严格遵循 MD3 偶数与 4dp/8dp 网格体系
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun StudioAccountCard(
    account: AccountInfo,
    quotaSnapshot: AccountQuotaSnapshot?,
    isRefreshing: Boolean = false,
    isPrivacyMode: Boolean,
    isIdeActive: Boolean = false,
    isAppCliActive: Boolean = false,
    isAppActive: Boolean = false,
    isCliActive: Boolean = false,
    isSwitching: Boolean = false,
    isRelayServing: Boolean = false,
    isHostSuspended: Boolean = false,
    relayStandbyLabel: String? = null,
    strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
    boundSessionCount: Int = 0,
    isInPool: Boolean = false,
    isActivelyServing: Boolean = false,
    onSetActive: () -> Unit,
    onRefresh: () -> Unit,
    onCopyToken: () -> Unit,
    onDelete: () -> Unit,
    onCopyEmail: (() -> Unit)? = null,
    onResetToHost: (() -> Unit)? = null,
    onConfigureProxy: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val effectiveAppCliActive = isAppCliActive || isAppActive || isCliActive
    val isDualActive = isIdeActive && effectiveAppCliActive
    val isAnyActive = isIdeActive || effectiveAppCliActive
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val isEffectiveFailover = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY || (strategy == null && isRelayServing)
    val isRealFailoverServing = isRelayServing && isEffectiveFailover
    val effectiveHostSuspended = isHostSuspended && isEffectiveFailover

    // 负载均衡：在池健康成员
    val isEffectiveRoundRobin = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN
    val isRoundRobinPoolMember = isEffectiveRoundRobin && isInPool

    // 会话隔离：已绑定会话与空闲待分配
    val isEffectiveSticky = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION
    val isStickyBound = isEffectiveSticky && boundSessionCount > 0
    val isStickyIdle = isEffectiveSticky && isInPool && boundSessionCount == 0

    // 1. 卡片整体背景 (与全局所有页面卡片严格保持一致)
    val targetCardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    val animatedCardBg by androidx.compose.animation.animateColorAsState(
        targetValue = targetCardBg,
        animationSpec = androidx.compose.animation.core.tween(durationMillis = 200)
    )

    val cardInteractionSource = remember { MutableInteractionSource() }
    val isCardHovered by cardInteractionSource.collectIsHoveredAsState()

    val isSelected = isAnyActive || isActivelyServing || isRealFailoverServing || isRoundRobinPoolMember || isStickyBound || relayStandbyLabel != null

    val targetBorderWidth = if (isSelected) {
        StudioGlassTokens.activeBorderWidth
    } else {
        StudioGlassTokens.borderWidth
    }

    val animatedBorderWidth by androidx.compose.animation.core.animateDpAsState(
        targetValue = targetBorderWidth,
        animationSpec = androidx.compose.animation.core.tween(150)
    )

    val status = MaterialTheme.statusColors
    val targetBorderColor = when {
        isDualActive -> {
            if (effectiveHostSuspended) {
                status.warning.copy(alpha = if (isCardHovered) 0.60f else 0.35f)
            } else {
                if (isCardHovered) status.success else status.success.copy(alpha = if (isDark) 0.75f else 0.65f)
            }
        }
        isAnyActive -> {
            if (effectiveHostSuspended) {
                status.warning.copy(alpha = if (isCardHovered) 0.60f else 0.35f)
            } else {
                if (isDark) {
                    if (isCardHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.primary.copy(alpha = 0.80f)
                } else {
                    if (isCardHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.primary.copy(alpha = 0.70f)
                }
            }
        }
        isRealFailoverServing -> status.success.copy(alpha = if (isCardHovered) 0.85f else 0.55f) // 接力中: 绿色高亮流光边框
        isStickyBound -> MaterialTheme.colorScheme.secondary.copy(alpha = if (isCardHovered) 0.75f else 0.45f) // 会话隔离绑定: 稳态青蓝
        isRoundRobinPoolMember -> MaterialTheme.colorScheme.primary.copy(alpha = if (isCardHovered) 0.70f else 0.40f) // 负载均衡在池: 稳态微蓝紫
        isActivelyServing -> MaterialTheme.colorScheme.primary.copy(alpha = if (isCardHovered) 0.85f else 0.65f) // 独立处于活跃服务态
        relayStandbyLabel != null || isStickyIdle -> {
            // 待命候补 / 会话待分配账号: 优雅灰色边框
            if (isDark) {
                if (isCardHovered) StudioThemeColors.NeutralBorderDark else StudioThemeColors.NeutralBorderLight.copy(alpha = 0.50f)
            } else {
                if (isCardHovered) StudioThemeColors.NeutralBorderLight else StudioThemeColors.NeutralBorderDark.copy(alpha = 0.50f)
            }
        }
        else -> {
            // 普通账号: 默认微轮廓边框
            StudioGlassTokens.cleanBorderColor(isDark, isCardHovered)
        }
    }

    val animatedBorderColor by androidx.compose.animation.animateColorAsState(
        targetValue = targetBorderColor,
        animationSpec = androidx.compose.animation.core.tween(150)
    )

    val hoverLift by androidx.compose.animation.core.animateDpAsState(
        targetValue = if (isCardHovered) (-2).dp else 0.dp,
        animationSpec = androidx.compose.animation.core.tween(150),
        label = "AccountCardHoverLift"
    )

    val cardElevation by androidx.compose.animation.core.animateDpAsState(
        targetValue = if (isCardHovered) 3.dp else 0.dp,
        animationSpec = androidx.compose.animation.core.tween(150),
        label = "AccountCardElevation"
    )

    val displayEmail = if (isPrivacyMode) account.maskedEmail() else account.email

    // 活跃呼吸动效 (Breathing Glow for Active Serving)
    val breathingTransition = rememberInfiniteTransition(label = "cardBreathing")
    val breathingCycle by breathingTransition.animateFloat(
        initialValue = 0.035f,
        targetValue = 0.125f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 1800, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "cardBreathingCycle"
    )

    // 活跃状态切换时平滑淡入/淡出呼吸 (350ms 优雅过渡)
    val activeBreathingAlpha by androidx.compose.animation.core.animateFloatAsState(
        targetValue = if (isActivelyServing) breathingCycle else 0f,
        animationSpec = androidx.compose.animation.core.tween(durationMillis = 350),
        label = "activeBreathingAlpha"
    )
    val breathingColor = MaterialTheme.colorScheme.primary

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .offset(y = hoverLift)
            .border(
                width = animatedBorderWidth,
                color = animatedBorderColor,
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card)
            )
            .then(if (isActivelyServing) servingBorder() else Modifier)
            .hoverable(cardInteractionSource),
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
        color = animatedCardBg,
        shadowElevation = cardElevation,
        tonalElevation = 0.dp
    ) {

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .then(
                    if (activeBreathingAlpha > 0.001f) {
                        Modifier.drawBehind {
                            drawRect(
                                brush = Brush.verticalGradient(
                                    colors = listOf(
                                        breathingColor.copy(alpha = activeBreathingAlpha * 1.25f),
                                        breathingColor.copy(alpha = activeBreathingAlpha * 0.40f),
                                        Color.Transparent
                                    ),
                                    startY = 0f,
                                    endY = size.height * 0.85f
                                )
                            )
                        }
                    } else Modifier
                )
                .padding(StudioDesignTokens.Padding.cardInner),
            verticalArrangement = Arrangement.spacedBy(StudioDesignTokens.Padding.spaceBetweenRows)
        ) {

            // 1. 顶部身份行: [邮箱] [当前激活] [PRO/FREE]
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                val emailInteractionSource = remember { MutableInteractionSource() }
                val isEmailHovered by emailInteractionSource.collectIsHoveredAsState()

                Row(
                    modifier = Modifier.weight(1f, fill = false).padding(end = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    StudioTooltip(
                        text = s.accountsEmailTooltip(account.email),
                        positioning = TooltipAnchorPosition.Below
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier
                                .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.xs))
                                .background(
                                    if (isEmailHovered) {
                                        MaterialTheme.colorScheme.onSurface.copy(alpha = if (isDark) 0.10f else 0.06f)
                                    } else {
                                        Color.Transparent
                                    }
                                )
                                .pointerHoverIcon(PointerIcon.Hand)
                                .clickable(
                                    interactionSource = emailInteractionSource,
                                    indication = null
                                ) {
                                    if (copyToClipboard(account.email)) {
                                        onCopyEmail?.invoke()
                                    }
                                }
                                .padding(start = 0.dp, end = 6.dp, top = 2.dp, bottom = 2.dp)
                        ) {
                            Text(
                                text = displayEmail,
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 15.sp,
                                    letterSpacing = (-0.2).sp
                                ),
                                color = if (isEmailHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }

                // 右侧状态徽章组
                Row(
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    val activeHostLabel = when {
                        isDualActive -> "IDE & App & CLI"
                        isIdeActive -> "IDE"
                        effectiveAppCliActive -> "App & CLI"
                        else -> null
                    }
                    if (activeHostLabel != null) {
                        val hostBadgeStyle = StudioBadgeColors.hostBadge(
                            isDualActive = isDualActive,
                            isIdeActive = isIdeActive,
                            isDark = isDark
                        )
                        Surface(
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            color = hostBadgeStyle.bg,
                            border = if (hostBadgeStyle.border != Color.Transparent) BorderStroke(
                                1.dp,
                                hostBadgeStyle.border
                            ) else null
                        ) {
                            Text(
                                text = activeHostLabel,
                                fontSize = StudioDesignTokens.TextSize.badge,
                                fontWeight = FontWeight.Bold,
                                color = hostBadgeStyle.text,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                            )
                        }

                        // 宿主仅在主备接力模式下因额度不足被接力代跑时，展示独立的挂起状态 Tag
                        if (effectiveHostSuspended) {
                            val suspendedBadgeStyle = StudioBadgeColors.suspendedBadge(isDark)
                            StudioTooltip(
                                text = s.accountsBadgeHostSuspendedTooltip,
                                positioning = TooltipAnchorPosition.Below
                            ) {
                                Surface(
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                    color = suspendedBadgeStyle.bg,
                                    border = BorderStroke(1.dp, suspendedBadgeStyle.border)
                                ) {
                                    Text(
                                        text = s.accountsBadgeSuspended,
                                        fontSize = StudioDesignTokens.TextSize.badge,
                                        fontWeight = FontWeight.Bold,
                                        color = suspendedBadgeStyle.text,
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    )
                                }
                            }
                        }

                        // 负载均衡下，若宿主主账号也参与全池协同轮询，展示均衡池徽章
                        if (isEffectiveRoundRobin && isInPool) {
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
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Autorenew,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(10.dp)
                                        )
                                        Text(
                                            text = s.accountsBadgeRoundRobinPool,
                                            fontSize = StudioDesignTokens.TextSize.badge,
                                            fontWeight = FontWeight.Bold,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                }
                            }
                        }

                        // 会话隔离下，若宿主主账号也分配绑定了会话，一并展示绑定会话数
                        if (isEffectiveSticky && boundSessionCount > 0) {
                            StudioTooltip(
                                text = s.accountsBadgeSessionBoundTooltip(boundSessionCount),
                                positioning = TooltipAnchorPosition.Below
                            ) {
                                Surface(
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                    color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.55f else 0.75f),
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f))
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(3.dp),
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Link,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.onSecondaryContainer,
                                            modifier = Modifier.size(10.dp)
                                        )
                                        Text(
                                            text = s.accountsBadgeSessionBound(boundSessionCount),
                                            fontSize = StudioDesignTokens.TextSize.badge,
                                            fontWeight = FontWeight.Bold,
                                            color = MaterialTheme.colorScheme.onSecondaryContainer
                                        )
                                    }
                                }
                            }
                        }
                    }

                    if (activeHostLabel == null) {
                        when {
                            isRealFailoverServing -> {
                                val servingBadgeStyle = StudioBadgeColors.relayServingBadge(isDark)
                                Surface(
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                    color = servingBadgeStyle.bg,
                                    border = BorderStroke(1.dp, servingBadgeStyle.border)
                                ) {
                                    Text(
                                        text = s.accountsBadgeRelayServing,
                                        fontSize = StudioDesignTokens.TextSize.badge,
                                        fontWeight = FontWeight.Bold,
                                        color = servingBadgeStyle.text,
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    )
                                }
                            }
                            isRoundRobinPoolMember -> {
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
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                        ) {
                                            Icon(
                                                imageVector = Icons.Outlined.Autorenew,
                                                contentDescription = null,
                                                tint = MaterialTheme.colorScheme.primary,
                                                modifier = Modifier.size(10.dp)
                                            )
                                            Text(
                                                text = s.accountsBadgeRoundRobinPool,
                                                fontSize = StudioDesignTokens.TextSize.badge,
                                                fontWeight = FontWeight.Bold,
                                                color = MaterialTheme.colorScheme.primary
                                            )
                                        }
                                    }
                                }
                            }
                            isEffectiveSticky -> {
                                if (boundSessionCount > 0) {
                                    StudioTooltip(
                                        text = s.accountsBadgeSessionBoundTooltip(boundSessionCount),
                                        positioning = TooltipAnchorPosition.Below
                                    ) {
                                        Surface(
                                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                            color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.55f else 0.75f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f))
                                        ) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(3.dp),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Outlined.Link,
                                                    contentDescription = null,
                                                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                                                    modifier = Modifier.size(10.dp)
                                                )
                                                Text(
                                                    text = s.accountsBadgeSessionBound(boundSessionCount),
                                                    fontSize = StudioDesignTokens.TextSize.badge,
                                                    fontWeight = FontWeight.Bold,
                                                    color = MaterialTheme.colorScheme.onSecondaryContainer
                                                )
                                            }
                                        }
                                    }
                                } else if (isStickyIdle) {
                                    val standbyBadgeStyle = StudioBadgeColors.relayStandbyBadge(isDark)
                                    StudioTooltip(
                                        text = s.accountsBadgeStandbyIdleTooltip,
                                        positioning = TooltipAnchorPosition.Below
                                    ) {
                                        Surface(
                                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                            color = standbyBadgeStyle.bg,
                                            border = BorderStroke(1.dp, standbyBadgeStyle.border)
                                        ) {
                                            Text(
                                                text = s.accountsBadgeStandbyIdle,
                                                fontSize = StudioDesignTokens.TextSize.badge,
                                                fontWeight = FontWeight.Bold,
                                                color = standbyBadgeStyle.text,
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            )
                                        }
                                    }
                                }
                            }
                            relayStandbyLabel != null -> {
                                val standbyBadgeStyle = StudioBadgeColors.relayStandbyBadge(isDark)
                                Surface(
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                    color = standbyBadgeStyle.bg,
                                    border = BorderStroke(1.dp, standbyBadgeStyle.border)
                                ) {
                                    Text(
                                        text = relayStandbyLabel,
                                        fontSize = StudioDesignTokens.TextSize.badge,
                                        fontWeight = FontWeight.Bold,
                                        color = standbyBadgeStyle.text,
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    )
                                }
                            }
                        }
                    }

                    if (account.proxyConfig?.isValid() == true) {
                        val proxy = account.proxyConfig
                        val proxyBadgeStyle = StudioBadgeColors.hostBadge(isDualActive = false, isIdeActive = true, isDark = isDark)
                        StudioTooltip(text = "${s.accountsProxyConfigTitle}: ${proxy.protocol.name}://${proxy.host}:${proxy.port}") {
                            Surface(
                                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                color = proxyBadgeStyle.bg,
                                border = BorderStroke(1.dp, proxyBadgeStyle.border),
                                modifier = if (onConfigureProxy != null) Modifier.clickable { onConfigureProxy() } else Modifier
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.dp),
                                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Dns,
                                        contentDescription = null,
                                        tint = proxyBadgeStyle.text,
                                        modifier = Modifier.size(10.dp)
                                    )
                                    Text(
                                        text = "${proxy.protocol.name} ${proxy.port}",
                                        fontSize = StudioDesignTokens.TextSize.badge,
                                        fontWeight = FontWeight.Bold,
                                        color = proxyBadgeStyle.text
                                    )
                                }
                            }
                        }
                    }

                    val tier: AccountTier = when {
                        quotaSnapshot?.tier == AccountTier.ULTRA ||
                                quotaSnapshot?.tierName?.contains("ultra", ignoreCase = true) == true ||
                                account.profile.tier == AccountTier.ULTRA -> AccountTier.ULTRA

                        quotaSnapshot?.tier == AccountTier.ENTERPRISE ||
                                quotaSnapshot?.tierName?.contains("enterprise", ignoreCase = true) == true ||
                                account.profile.tier == AccountTier.ENTERPRISE -> AccountTier.ENTERPRISE

                        quotaSnapshot?.tier == AccountTier.PRO ||
                                quotaSnapshot?.isPro == true ||
                                quotaSnapshot?.tierName?.contains("pro", ignoreCase = true) == true ||
                                account.profile.tier == AccountTier.PRO -> AccountTier.PRO

                        else -> AccountTier.FREE
                    }

                    val tierBadgeStyle = StudioBadgeColors.tierBadge(tier, isDark)
                    val badgeLabel = when (tier) {
                        AccountTier.ULTRA -> "Ultra"
                        AccountTier.PRO -> "Pro"
                        AccountTier.ENTERPRISE -> "Enterprise"
                        AccountTier.FREE -> "Free"
                    }

                    Surface(
                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                        color = tierBadgeStyle.bg,
                        border = if (tierBadgeStyle.border != Color.Transparent) BorderStroke(
                            1.dp,
                            tierBadgeStyle.border
                        ) else null
                    ) {
                        Text(
                            text = badgeLabel,
                            fontSize = StudioDesignTokens.TextSize.badge,
                            fontWeight = FontWeight.Bold,
                            color = tierBadgeStyle.text,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }

                }
            }

            // 2. 核心配额面板 (对齐插件官方经典：环形进度圈仪表盘，右侧绝对对齐)
            val displayGroups = quotaSnapshot?.normalizedDisplayGroups().orEmpty()
            RingQuotaMatrixBlock(
                groups = displayGroups,
                isDark = isDark,
                isRefreshing = isRefreshing,
                claudeStatus = account.claudeStatus
            )

            // 3. 底部元数据与极简操作栏
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                val lastUpdated = quotaSnapshot?.fetchedAt ?: account.lastRefreshedAt
                val timeStr = if (lastUpdated > 0L) {
                    val date = java.util.Date(lastUpdated)
                    java.text.SimpleDateFormat("yyyy/MM/dd HH:mm", java.util.Locale.getDefault()).format(date)
                } else {
                    "--"
                }

                StudioTooltip(text = s.accountsLastSyncTime(timeStr)) {
                    Text(
                        text = timeStr,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontFamily = FontFamily.Monospace,
                            fontSize = StudioDesignTokens.TextSize.caption,
                            fontWeight = FontWeight.Medium
                        ),
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                // 右侧核心操作组与更多操作下拉菜单: [设为激活/切号] + [刷新配额] + [更多操作 ⋮]
                Row(
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs - 1.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    var showMoreMenu by remember(account.id) { mutableStateOf(false) }

                    // 1. 高频操作：设为激活 / 切号（单客户端激活时仍允许同步到另一客户端）
                    if (!isDualActive) {
                        StudioCardActionButton(
                            painter = painterResource(Res.drawable.ic_switch_account),
                            tooltip = if (isAnyActive) s.accountsSyncToOtherHost else s.accountsSetAsActiveTooltip,
                            enabled = !isSwitching,
                            onClick = onSetActive
                        )
                    }

                    // 2. 高频操作：刷新配额 (复用 studioRotating 规范动效)
                    StudioCardActionButton(
                        icon = Icons.Outlined.Refresh,
                        tooltip = if (isRefreshing) s.accountsRefreshingTooltip else s.accountsRefreshThisTooltip,
                        enabled = !isRefreshing,
                        rotating = isRefreshing,
                        onClick = { if (!isRefreshing) onRefresh() }
                    )

                    // 3. 低频与破坏性操作收拢于下拉菜单 ⋮
                    Box {
                        StudioCardActionButton(
                            icon = Icons.Outlined.MoreVert,
                            tooltip = if (showMoreMenu) "" else s.accountsMoreActionsTooltip,
                            onClick = { showMoreMenu = true }
                        )

                        StudioDropdownMenu(
                            expanded = showMoreMenu,
                            onDismissRequest = { showMoreMenu = false }
                        ) {
                            // 复制 Token (钥匙图标增强语义)
                            StudioDropdownMenuItem(
                                text = s.accountsCopyToken,
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Outlined.Key,
                                        contentDescription = null,
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                    )
                                },
                                onClick = {
                                    showMoreMenu = false
                                    onCopyToken()
                                }
                            )

                            // 配置专属代理
                            if (onConfigureProxy != null) {
                                StudioDropdownMenuItem(
                                    text = s.accountsProxyConfigTitle,
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Outlined.Dns,
                                            contentDescription = null,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                        )
                                    },
                                    onClick = {
                                        showMoreMenu = false
                                        onConfigureProxy()
                                    }
                                )
                            }

                            // 恢复主号（正在主备接力代跑时）
                            if (isRealFailoverServing && onResetToHost != null) {
                                StudioDropdownMenuItem(
                                    text = s.accountsRelaySwitchToHost,
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Outlined.Restore,
                                            contentDescription = null,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                        )
                                    },
                                    onClick = {
                                        showMoreMenu = false
                                        onResetToHost()
                                    }
                                )
                            }

                            StudioMenuDivider()

                            // 破坏性操作：删除账号
                            StudioDropdownMenuItem(
                                text = s.accountsDeleteThisTooltip,
                                isDestructive = true,
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Outlined.Delete,
                                        contentDescription = null,
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                    )
                                },
                                onClick = {
                                    showMoreMenu = false
                                    onDelete()
                                }
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * 账号卡片高品质轻量操作按钮 (支持 Hover 点亮，高对比度默认态，拒绝假禁用态)
 */
@Composable
private fun StudioCardActionButton(
    icon: ImageVector? = null,
    painter: Painter? = null,
    tooltip: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isDestructive: Boolean = false,
    rotating: Boolean = false,
    iconSize: androidx.compose.ui.unit.Dp = StudioDesignTokens.Sizes.cardActionIconSize
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val baseTint = if (isDestructive) MaterialTheme.colorScheme.error.copy(alpha = 0.85f) else MaterialTheme.colorScheme.onSurfaceVariant
    val hoverTint = if (isDestructive) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
    val animatedTint by androidx.compose.animation.animateColorAsState(
        if (isHovered && enabled) hoverTint else baseTint,
        androidx.compose.animation.core.tween(150),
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
private fun servingBorder(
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
                // progress: 0f (彗尾尾梢) -> 1f (彗星头部)
                val progress = (i + 1f) / sliceCount
                // 3次幂非线性曲线：尾部如轻烟般薄雾淡入，头部迅速凝聚高光
                val intensity = progress * progress * progress
                val beamColor = lerp(accentColor, primaryColor, progress)

                // 紧密无缝咬合的切片区间
                val distFromHeadStart = (sliceCount - i) * sliceLength
                val distFromHeadEnd = (sliceCount - 1 - i) * sliceLength

                val origStart = ((head - distFromHeadStart) % totalLength + totalLength) % totalLength
                val origEnd = ((head - distFromHeadEnd) % totalLength + totalLength) % totalLength

                // 改为正向转动（沿圆角矩形外框正向/顺时针流光巡航）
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

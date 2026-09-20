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
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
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
import com.yuzhiqiang.antigravity.ui.icons.StudioIcons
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

    // 1. 卡片整体背景 (与全局所有页面卡片严格保持一致)
    val targetCardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    val animatedCardBg by androidx.compose.animation.animateColorAsState(
        targetValue = targetCardBg,
        animationSpec = androidx.compose.animation.core.tween(durationMillis = 200)
    )

    val cardInteractionSource = remember { MutableInteractionSource() }
    val isCardHovered by cardInteractionSource.collectIsHoveredAsState()

    val isSelected = isAnyActive || isRelayServing || relayStandbyLabel != null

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
        isRelayServing -> status.success.copy(alpha = if (isCardHovered) 0.85f else 0.55f) // 接力中: 绿色高亮边框
        relayStandbyLabel != null -> {
            // 待命候补账号: 优雅灰色边框
            if (isDark) {
                if (isCardHovered) StudioThemeColors.NeutralBorderDark else StudioThemeColors.NeutralBorderLight.copy(alpha = 0.50f)
            } else {
                if (isCardHovered) StudioThemeColors.NeutralBorderLight else StudioThemeColors.NeutralBorderDark.copy(alpha = 0.50f)
            }
        }
        isDualActive -> {
            if (isHostSuspended) {
                status.warning.copy(alpha = if (isCardHovered) 0.60f else 0.35f)
            } else {
                if (isCardHovered) status.success else status.success.copy(alpha = if (isDark) 0.75f else 0.65f)
            }
        }
        isAnyActive -> {
            if (isHostSuspended) {
                status.warning.copy(alpha = if (isCardHovered) 0.60f else 0.35f)
            } else {
                if (isDark) {
                    if (isCardHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.primary.copy(alpha = 0.80f)
                } else {
                    if (isCardHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.primary.copy(alpha = 0.70f)
                }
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

    val displayEmail = if (isPrivacyMode) account.maskedEmail() else account.email

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .border(
                width = animatedBorderWidth,
                color = animatedBorderColor,
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card)
            )
            .then(if (isRelayServing) servingBorder() else Modifier)
            .hoverable(cardInteractionSource),
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
        color = animatedCardBg,
        shadowElevation = 0.dp,
        tonalElevation = 0.dp
    ) {

        Column(
            modifier = Modifier
                .fillMaxWidth()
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
                    StudioTooltip(text = s.accountsEmailTooltip(account.email)) {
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

                        // 宿主因额度不足被接力代跑时，展示独立的挂起状态 Tag
                        if (isHostSuspended) {
                            val suspendedBadgeStyle = StudioBadgeColors.suspendedBadge(isDark)
                            StudioTooltip(text = s.accountsBadgeHostSuspendedTooltip) {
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
                    }

                    if (isRelayServing) {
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
                    } else if (relayStandbyLabel != null && activeHostLabel == null) {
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

                // 右侧平铺展开操作组: [切换账号 🔀] + [复制 Token 📋] + [刷新配额 🔄] + [删除账号 🗑️]
                Row(
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs - 1.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // 单客户端激活时仍允许将账号同步到另一客户端。
                    if (!isDualActive) {
                        StudioCardActionButton(
                            icon = StudioIcons.SwitchAccount,
                            tooltip = if (isAnyActive) s.accountsSyncToOtherHost else s.accountsSetAsActiveTooltip,
                            enabled = !isSwitching,
                            onClick = onSetActive
                        )
                    }

                    if (isRelayServing && onResetToHost != null) {
                        // 正在接力时，直接外露鲜明的【恢复主号】快捷动作
                        StudioCardActionButton(
                            icon = Icons.Outlined.Restore,
                            tooltip = s.accountsRelaySwitchToHost,
                            onClick = onResetToHost
                        )
                    }

                    // 2. 复制 Token (使用钥匙图标增强语义)
                    StudioCardActionButton(
                        icon = Icons.Outlined.Key,
                        tooltip = s.accountsCopyToken,
                        iconSize = StudioDesignTokens.Sizes.cardActionIconSize - 1.dp,
                        onClick = onCopyToken
                    )

                    // 4. 刷新 (复用 studioRotating 规范动效)
                    StudioCardActionButton(
                        icon = Icons.Outlined.Refresh,
                        tooltip = if (isRefreshing) s.accountsRefreshingTooltip else s.accountsRefreshThisTooltip,
                        enabled = !isRefreshing,
                        rotating = isRefreshing,
                        onClick = { if (!isRefreshing) onRefresh() }
                    )

                    // 4.5. 配置专属代理
                    if (onConfigureProxy != null) {
                        StudioCardActionButton(
                            icon = Icons.Outlined.Dns,
                            tooltip = s.accountsProxyConfigTitle,
                            onClick = onConfigureProxy
                        )
                    }

                    // 5. 删除账号
                    StudioCardActionButton(
                        icon = Icons.Outlined.Delete,
                        tooltip = s.accountsDeleteThisTooltip,
                        isDestructive = true,
                        onClick = onDelete
                    )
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
    icon: ImageVector,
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
            Icon(
                imageVector = icon,
                contentDescription = tooltip,
                modifier = Modifier
                    .size(iconSize)
                    .then(if (rotating) Modifier.studioRotating(true) else Modifier),
                tint = animatedTint
            )
        }
    }
}



@Composable
private fun servingBorder(): Modifier {
    val phase = rememberInfiniteTransition(label = "servingBorder").animateFloat(
        initialValue = 1f,
        targetValue = 0f,
        animationSpec = infiniteRepeatable(tween(3600, easing = LinearEasing)),
        label = "servingBorderPhase"
    )
    val color = MaterialTheme.colorScheme.primary
    val radius = StudioDesignTokens.CornerRadius.card
    return Modifier.drawWithCache {
        val width = 2.dp.toPx()
        val inset = width / 2
        val path = Path().apply {
            addRoundRect(RoundRect(
                left = inset, top = inset,
                right = size.width - inset, bottom = size.height - inset,
                cornerRadius = CornerRadius((radius.toPx() - inset).coerceAtLeast(0f))
            ))
        }
        val measure = PathMeasure().apply { setPath(path, true) }
        val segment = Path()
        onDrawWithContent {
            drawContent()
            // 分段渐亮的短光带顺时针沿圆角路径移动，跨过路径起点时保持连续。
            repeat(12) { index ->
                val start = (phase.value + (11 - index) * 0.012f) % 1f * measure.length
                val end = start + measure.length * 0.013f
                segment.reset()
                measure.getSegment(start, minOf(end, measure.length), segment)
                if (end > measure.length) {
                    measure.getSegment(0f, end - measure.length, segment)
                }
                drawPath(segment, color.copy(alpha = (index + 1) / 12f), style = Stroke(width, cap = StrokeCap.Round))
            }
        }
    }
}

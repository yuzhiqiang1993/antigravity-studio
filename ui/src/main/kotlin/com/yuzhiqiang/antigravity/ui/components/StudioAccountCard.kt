package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.ui.animation.studioMarqueeBorder
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.*
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.graphics.Brush
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.clip

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.ui.i18n.strings

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.ui.animation.*
import androidx.compose.foundation.BorderStroke
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.textColors
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val ACCOUNT_CARD_DATE_FORMATTER = DateTimeFormatter.ofPattern("yyyy/MM/dd HH:mm")
    .withZone(ZoneId.systemDefault())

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
    state: AccountCardState,
    actions: AccountCardActions,
    modifier: Modifier = Modifier
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val motion = LocalStudioMotion.current
    val initialRefreshResult = remember(account.id) { state.refreshFeedback?.takeUnless { it.running }?.id }
    val initialSwitchResult = remember(account.id) { state.switchFeedback?.takeUnless { it.running }?.id }
    val refreshFeedback = state.refreshFeedback?.takeUnless { it.id == initialRefreshResult }
    val switchFeedback = state.switchFeedback?.takeUnless { it.id == initialSwitchResult }
    val operationFeedback = listOfNotNull(switchFeedback, refreshFeedback).maxByOrNull { it.id }
    val isRefreshing = state.isRefreshing || refreshFeedback?.running == true
    val isPrivacyMode = state.isPrivacyMode
    val isIdeActive = state.isIdeActive
    val isAppCliActive = state.isAppCliActive
    val isAppActive = state.isAppActive
    val isSwitching = state.isSwitching
    val isRelayServing = state.isRelayServing
    val isHostSuspended = state.isHostSuspended
    val strategy = state.strategy
    val boundSessionCount = state.boundSessionCount
    val boundSessions = state.boundSessions
    val isInPool = state.isInPool
    val isActivelyServing = state.isActivelyServing
    val servingModelFamily = state.servingModelFamily

    val onSetActive = actions.onSetActive
    val onRefresh = actions.onRefresh
    val onCopyToken = actions.onCopyToken
    val onDelete = actions.onDelete
    val onCopyEmail = actions.onCopyEmail
    val onResetToHost = actions.onResetToHost
    val onConfigureProxy = actions.onConfigureProxy
    val onNavigateToSession = actions.onNavigateToSession
    val onWake = actions.onWake
    val effectiveAppCliActive = isAppCliActive || isAppActive
    val isDualActive = isIdeActive && effectiveAppCliActive
    val isAnyActive = isIdeActive || effectiveAppCliActive
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    val isEffectiveFailover = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY || (strategy == null && isRelayServing)
    val isRealFailoverServing = isRelayServing && isEffectiveFailover
    val isEffectiveExpiring = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST && isInPool
    val effectiveHostSuspended = isHostSuspended && (isEffectiveFailover || isEffectiveExpiring)
    val isExpiringServing = isRelayServing && isEffectiveExpiring

    // 负载均衡：在池健康成员
    val isEffectiveRoundRobin = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN
    val isRoundRobinPoolMember = isEffectiveRoundRobin && isInPool

    // 会话隔离：已绑定会话与空闲待分配
    val effectiveBoundCount = if (boundSessions.isNotEmpty()) boundSessions.size else boundSessionCount
    val isEffectiveSticky = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION
    val isStickyBound = isEffectiveSticky && effectiveBoundCount > 0
    val isStickyIdle = isEffectiveSticky && isInPool && effectiveBoundCount == 0

    val activeHostLabel = when {
        isDualActive -> "IDE & App"
        isIdeActive -> "IDE"
        effectiveAppCliActive -> "App & CLI"
        else -> null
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

    // 1. 卡片整体背景 (与全局所有页面卡片严格保持一致)
    val targetCardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    val animatedCardBg by androidx.compose.animation.animateColorAsState(
        targetValue = targetCardBg,
        animationSpec = tween(durationMillis = AppTokens.Motion.containerEnter)
    )

    val cardInteractionSource = remember { MutableInteractionSource() }
    val isCardHovered by cardInteractionSource.collectIsHoveredAsState()

    var showAnomalyDialog by remember { mutableStateOf(false) }
    val anomaly = remember(account, quotaSnapshot, s) {
        resolveAccountAnomaly(account = account, snapshot = quotaSnapshot, s = s)
    }
    val isRestricted = anomaly?.badgeLabel == s.accountsBadgeRestricted
    val isAnomaly = anomaly != null

    val isSelected = isAnyActive || isActivelyServing || isRealFailoverServing || isExpiringServing || isRoundRobinPoolMember || isStickyBound || isAnomaly

    val targetBorderWidth = if (isSelected) {
        StudioGlassTokens.activeBorderWidth
    } else {
        StudioGlassTokens.borderWidth
    }

    val animatedBorderWidth by animateDpAsState(
        targetValue = targetBorderWidth,
        animationSpec = tween(AppTokens.Motion.hover)
    )

    val defaultPrimary = MaterialTheme.colorScheme.primary
    val defaultTertiary = MaterialTheme.colorScheme.tertiary
    val servingGlow = remember(servingModelFamily, isDark, defaultPrimary, defaultTertiary) {
        StudioThemeColors.servingGlowColors(
            modelFamily = servingModelFamily,
            isDark = isDark,
            defaultPrimary = defaultPrimary,
            defaultTertiary = defaultTertiary
        )
    }

    val status = MaterialTheme.statusColors
    val targetBorderColor = when {
        isRestricted -> {
            // 受限账号: 强警示异常色边框 (深绯红 / 优先于激活态)
            if (isCardHovered) status.error else status.error.copy(alpha = if (isDark) 0.90f else 0.80f)
        }
        isAnomaly -> {
            // 其他异常账号 (失效/错误): 异常色边框
            if (isCardHovered) status.error else status.error.copy(alpha = if (isDark) 0.80f else 0.65f)
        }
        isActivelyServing -> {
            // 处于活跃服务态: 静态边框颜色精确区分 Gemini 科技蓝 与 Claude 琥珀金 (或默认主题色)
            servingGlow.baseBorder.copy(alpha = if (isCardHovered) 0.85f else 0.65f)
        }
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
        isExpiringServing -> status.warning.copy(alpha = if (isCardHovered) 0.85f else 0.55f) // 临期代跑: 琥珀金高亮边框
        isStickyBound -> MaterialTheme.colorScheme.secondary.copy(alpha = if (isCardHovered) 0.75f else 0.45f) // 会话隔离绑定: 稳态青蓝
        isRoundRobinPoolMember -> MaterialTheme.colorScheme.primary.copy(alpha = if (isCardHovered) 0.70f else 0.40f) // 负载均衡在池: 稳态微蓝紫
        isStickyIdle -> {
            // 会话待分配账号: 优雅灰色边框
            if (isDark) {
                if (isCardHovered) StudioThemeColors.NeutralBorderDark else StudioThemeColors.NeutralBorderDark.copy(alpha = 0.65f)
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
        animationSpec = tween(AppTokens.Motion.hover)
    )

    val hoverLift = animateDpAsState(
        targetValue = if (isCardHovered && motion.animate) (-2).dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "AccountCardHoverLift"
    )

    val cardElevation by animateDpAsState(
        targetValue = if (isCardHovered) 4.dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "AccountCardElevation"
    )

    val displayEmail = if (isPrivacyMode) account.maskedEmail() else account.email

    // 活跃呼吸动效 (Breathing Glow for Active Serving) —— 仅在活跃且非受限时创建无限动画，避免空闲卡片每帧空转
    val shouldBreathe = isActivelyServing && !isRestricted && motion.repeat
    val breathingCycle = if (shouldBreathe) {
        val breathingTransition = rememberInfiniteTransition(label = "cardBreathing")
        breathingTransition.animateFloat(
            initialValue = 0.02f,
            targetValue = 0.055f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = AppTokens.Motion.cardBreathing, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "cardBreathingCycle"
        )
    } else {
        rememberUpdatedState(0.02f)
    }

    // 活跃状态变化只控制透明度包络，循环值在绘制阶段读取。
    val activeBreathingAlpha = animateFloatAsState(
        targetValue = if (shouldBreathe) 1f else 0f,
        animationSpec = tween(durationMillis = motion.duration(AppTokens.Motion.durationShort)),
        label = "activeBreathingAlpha"
    )
    val breathingColor = if (isActivelyServing) servingGlow.breathingGlow else MaterialTheme.colorScheme.primary
    val cardShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card)

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .offset { IntOffset(0, hoverLift.value.roundToPx()) }
            .hoverable(cardInteractionSource)
            .studioMarqueeBorder(
                enabled = isActivelyServing,
                cornerRadius = StudioDesignTokens.CornerRadius.card
            ),
        shape = cardShape,
        color = animatedCardBg,
        shadowElevation = cardElevation,
        tonalElevation = 0.dp
    ) {

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .border(BorderStroke(animatedBorderWidth, animatedBorderColor), cardShape)
                .drawBehind {
                    val alpha = activeBreathingAlpha.value * breathingCycle.value
                    if (alpha > 0.001f) {
                        drawRect(
                            brush = Brush.verticalGradient(
                                colors = listOf(
                                    breathingColor.copy(alpha = alpha * 1.25f),
                                    breathingColor.copy(alpha = alpha * 0.40f),
                                    Color.Transparent
                                ),
                                startY = 0f,
                                endY = size.height * 0.85f
                            )
                        )
                    }
                }
                .padding(StudioDesignTokens.Padding.cardInner),
            verticalArrangement = Arrangement.spacedBy(StudioDesignTokens.Padding.spaceBetweenRows)
        ) {

            // 1. 顶部身份行: [邮箱 + 备注 (左)] + [状态徽章组 (右)]
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧：邮箱地址与备注 (占据剩余宽度)
                val emailInteractionSource = remember { MutableInteractionSource() }
                val isEmailHovered by emailInteractionSource.collectIsHoveredAsState()

                Row(
                    modifier = Modifier.weight(1f, fill = false).padding(end = 4.dp),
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
                                        MaterialTheme.colorScheme.onSurface.copy(alpha = if (isDark) 0.08f else 0.05f)
                                    } else {
                                        Color.Transparent
                                    }
                                )
                                .pointerHoverIcon(PointerIcon.Hand)
                                .clickable(
                                    interactionSource = emailInteractionSource,
                                    indication = null
                                ) {
                                    if (platform.copyToClipboard(account.email)) {
                                        onCopyEmail?.invoke()
                                    }
                                }
                                .padding(horizontal = 2.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = displayEmail,
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = StudioDesignTokens.TextSize.cardTitle,
                                ),
                                color = if (isEmailHovered) MaterialTheme.colorScheme.primary else MaterialTheme.textColors.primary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            val customNote = account.customNote?.trim()
                            if (!customNote.isNullOrEmpty()) {
                                Spacer(modifier = Modifier.width(4.dp))
                                Text(
                                    text = "($customNote)",
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = StudioDesignTokens.TextSize.bodySmall,
                                        fontWeight = FontWeight.Medium
                                    ),
                                    color = MaterialTheme.textColors.secondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }

                // 右侧状态与属性徽章组 (极致紧凑排版)
                Row(
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (state.hasUncertainSession && !isActivelyServing) {
                        StudioTooltip(text = s.accountsSessionStateUnknownTooltip, positioning = TooltipAnchorPosition.Below) {
                            Surface(
                                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                color = MaterialTheme.colorScheme.surfaceVariant
                            ) {
                                Text(
                                    text = s.accountsSessionStateUnknown,
                                    fontSize = StudioDesignTokens.TextSize.micro,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                )
                            }
                        }
                    }
                    // 1. 宿主激活徽章 (IDE / App & CLI)
                    if (activeHostLabel != null) {
                        val hostBadgeStyle = StudioBadgeColors.hostBadge(
                            isDualActive = isDualActive,
                            isIdeActive = isIdeActive,
                            isDark = isDark
                        )
                        val hostTooltip = when {
                            isDualActive -> s.accountsHostTooltipAll
                            isIdeActive -> s.accountsHostTooltipIde
                            effectiveAppCliActive -> s.accountsHostTooltipAppCli
                            else -> null
                        }
                        StudioTooltip(
                            text = hostTooltip ?: activeHostLabel,
                            positioning = TooltipAnchorPosition.Below
                        ) {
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
                                    fontSize = StudioDesignTokens.TextSize.micro,
                                    fontWeight = FontWeight.Bold,
                                    color = hostBadgeStyle.text,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                )
                            }
                        }

                        // 挂起状态
                        if (effectiveHostSuspended) {
                            val suspendedBadgeStyle = StudioBadgeColors.suspendedBadge(label = state.suspendedBadgeLabel, isDark = isDark)
                            StudioTooltip(
                                text = state.suspendedTooltip ?: s.accountsBadgeSuspendedQuotaLow,
                                positioning = TooltipAnchorPosition.Below
                            ) {
                                Surface(
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                    color = suspendedBadgeStyle.bg,
                                    border = BorderStroke(1.dp, suspendedBadgeStyle.border)
                                ) {
                                    Text(
                                        text = state.suspendedBadgeLabel ?: s.accountsBadgeSuspended,
                                        fontSize = StudioDesignTokens.TextSize.micro,
                                        fontWeight = FontWeight.Bold,
                                        color = suspendedBadgeStyle.text,
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    )
                                }
                            }
                        }
                    }

                    // 2. 负载均衡池徽章
                    if (isEffectiveRoundRobin && isInPool) {
                        RoundRobinPoolBadge(isDark = isDark, s = s)
                    }

                    // 3. 会话绑定徽章 (🔗 1 个会话)
                    if (isEffectiveSticky && effectiveBoundCount > 0) {
                        SessionBoundBadge(
                            boundSessions = boundSessions,
                            boundSessionCount = effectiveBoundCount,
                            isDark = isDark,
                            onNavigateToSession = onNavigateToSession,
                            s = s
                        )
                    }

                    // 4. 接力中服务态 (非宿主) 或 重置抢跑态
                    if (isRealFailoverServing && activeHostLabel == null) {
                        RelayServingBadge(isDark = isDark, s = s)
                    } else if ((isExpiringServing && activeHostLabel == null) || (isEffectiveExpiring && activeHostLabel != null && !effectiveHostSuspended)) {
                        ExpiringServingBadge(isDark = isDark, s = s)
                    }

                    // 5. 专属代理微徽章
                    val proxy = account.proxyConfig
                    if (proxy?.isValid() == true) {
                        ProxyConfigBadge(
                            proxy = proxy,
                            isDark = isDark,
                            s = s,
                            onConfigureProxy = onConfigureProxy
                        )
                    }

                    // 6.5 异常状态徽章 (受限 / 失效 / 异常)
                    if (anomaly != null) {
                        AccountAnomalyBadge(
                            anomaly = anomaly,
                            isDark = isDark,
                            s = s,
                            onClick = { showAnomalyDialog = true }
                        )
                    }

                    // 7. 账号订阅级别 (Ultra, Pro, Enterprise, Free)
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
                            fontSize = StudioDesignTokens.TextSize.micro,
                            fontWeight = FontWeight.SemiBold,
                            color = tierBadgeStyle.text,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                }
            }

            // 2. 核心配额面板 (对齐插件官方经典：环形进度圈仪表盘，右侧绝对对齐)
            val displayGroups = remember(quotaSnapshot) {
                quotaSnapshot?.normalizedDisplayGroups().orEmpty()
            }
            RingQuotaMatrixBlock(
                groups = displayGroups,
                isDark = isDark,
                isRefreshing = isRefreshing,
                geminiStatus = account.geminiStatus,
                claudeStatus = account.claudeStatus,
                isForbidden = isRestricted,
                isError = (quotaSnapshot?.isError == true) || (isAnomaly && !isRestricted),
                isDebugMode = state.isDebugMode,
                geminiUrgencyDiagnosis = state.geminiUrgencyDiagnosis,
                claudeUrgencyDiagnosis = state.claudeUrgencyDiagnosis
            )

            // 3. 底部元数据与极简操作栏
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                val lastUpdated = quotaSnapshot?.fetchedAt ?: account.lastRefreshedAt
                val timeStr = remember(lastUpdated) {
                    if (lastUpdated > 0L) {
                        try {
                            ACCOUNT_CARD_DATE_FORMATTER.format(Instant.ofEpochMilli(lastUpdated))
                        } catch (_: Exception) {
                            "--"
                        }
                    } else {
                        "--"
                    }
                }

                Box(Modifier.weight(1f)) {
                    Crossfade(
                        targetState = operationFeedback,
                        animationSpec = tween(motion.duration(AppTokens.Motion.interaction)),
                        label = "accountOperationFeedback"
                    ) { feedback ->
                        StudioTooltip(text = feedback?.message ?: s.accountsLastSyncTime(timeStr)) {
                            Text(
                                text = feedback?.message ?: timeStr,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = StudioDesignTokens.TextSize.caption,
                                    fontWeight = FontWeight.Medium
                                ),
                                color = when (feedback?.kind) {
                                    NoticeKind.SUCCESS -> MaterialTheme.statusColors.success
                                    NoticeKind.WARNING -> MaterialTheme.statusColors.warning
                                    NoticeKind.ERROR -> MaterialTheme.statusColors.error
                                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                                }
                            )
                        }
                    }
                }

                // 右侧核心操作组与更多操作下拉菜单: [设为激活/切号] + [刷新配额] + [更多操作 ⋮]
                Row(
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs - 1.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    var showMoreMenu by remember(account.id) { mutableStateOf(false) }

                    // 1. 高频操作：设为激活 / 切号（单客户端激活时仍允许同步到另一客户端）
                    if (!isDualActive || switchFeedback != null) {
                        StudioCardActionButton(
                            painter = if (switchFeedback == null) painterResource(Res.drawable.ic_switch_account) else null,
                            icon = switchFeedback?.let { operationFeedbackIcon(it) },
                            rotating = switchFeedback?.running == true,
                            tooltip = switchFeedback?.message ?: if (isAnyActive) s.accountsSyncToOtherHost else s.accountsSetAsActiveTooltip,
                            enabled = !isSwitching,
                            onClick = onSetActive
                        )
                    }

                    // 2. 高频操作：刷新配额 (复用 studioRotating 规范动效)
                    StudioCardActionButton(
                        icon = refreshFeedback?.let { operationFeedbackIcon(it) } ?: Icons.Outlined.Refresh,
                        tooltip = refreshFeedback?.message ?: if (isRefreshing) s.accountsRefreshingTooltip else s.accountsRefreshThisTooltip,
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
                            // 管理账号标签与备注
                            if (actions.onManageTags != null) {
                                StudioDropdownMenuItem(
                                    text = s.accountsTagManage,
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Outlined.LocalOffer,
                                            contentDescription = null,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                        )
                                    },
                                    onClick = {
                                        showMoreMenu = false
                                        actions.onManageTags.invoke()
                                    }
                                )
                            }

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

                            // 唤醒额度 (微型探测激活 5 小时滚动窗口)
                            if (onWake != null) {
                                StudioDropdownMenuItem(
                                    text = s.accountsWakeMenuLabel,
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Outlined.Bolt,
                                            contentDescription = null,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                        )
                                    },
                                    onClick = {
                                        showMoreMenu = false
                                        onWake()
                                    }
                                )
                            }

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

                            // 恢复主号（正在主备接力或临期优先代跑时）
                            if ((isRealFailoverServing || isExpiringServing) && onResetToHost != null) {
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

    StudioDialogHost(value = anomaly?.takeIf { showAnomalyDialog }) { displayedAnomaly ->
        AccountAnomalyDialog(
            anomaly = displayedAnomaly,
            accountEmail = account.email,
            onDismiss = { showAnomalyDialog = false },
            onRefresh = actions.onRefresh
        )
    }
}

/**
 * 账号卡片传统多参数委托兼容方法（入参自动封包为强类型 State 与 Actions 数据类）。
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
    isSwitching: Boolean = false,
    isRelayServing: Boolean = false,
    isHostSuspended: Boolean = false,
    suspendedTooltip: String? = null,
    strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
    boundSessionCount: Int = 0,
    boundSessions: List<Pair<String, String>> = emptyList(),
    onNavigateToSession: ((String) -> Unit)? = null,
    isInPool: Boolean = false,
    isActivelyServing: Boolean = false,
    servingModelFamily: String? = null,
    onSetActive: () -> Unit,
    onRefresh: () -> Unit,
    onCopyToken: () -> Unit,
    onDelete: () -> Unit,
    onCopyEmail: (() -> Unit)? = null,
    onResetToHost: (() -> Unit)? = null,
    onConfigureProxy: (() -> Unit)? = null,
    onWake: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    StudioAccountCard(
        account = account,
        quotaSnapshot = quotaSnapshot,
        state = AccountCardState(
            isRefreshing = isRefreshing,
            isPrivacyMode = isPrivacyMode,
            isIdeActive = isIdeActive,
            isAppCliActive = isAppCliActive,
            isAppActive = isAppActive,
            isSwitching = isSwitching,
            isRelayServing = isRelayServing,
            isHostSuspended = isHostSuspended,
            suspendedTooltip = suspendedTooltip,
            strategy = strategy,
            boundSessionCount = boundSessionCount,
            boundSessions = boundSessions,
            isInPool = isInPool,
            isActivelyServing = isActivelyServing,
            servingModelFamily = servingModelFamily
        ),
        actions = AccountCardActions(
            onSetActive = onSetActive,
            onRefresh = onRefresh,
            onCopyToken = onCopyToken,
            onDelete = onDelete,
            onCopyEmail = onCopyEmail,
            onResetToHost = onResetToHost,
            onConfigureProxy = onConfigureProxy,
            onNavigateToSession = onNavigateToSession,
            onWake = onWake
        ),
        modifier = modifier
    )
}


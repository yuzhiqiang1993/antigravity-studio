package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.ui.animation.studioMarqueeBorder
import com.yuzhiqiang.antigravity.ui.dialogs.AccountAnomalyDialog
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

import com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.ui.animation.*
import androidx.compose.foundation.BorderStroke
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.textColors
import com.yuzhiqiang.antigravity.ui.utils.formatAccountCardDate

/**
 * Antigravity Studio 现代化账号卡片组件（1:1 对齐插件经典环形进度仪表盘）：
 * - 环形进度圈 (Circular Quota Ring) 与百分比右侧绝对对齐，彻底消除线性进度条参差不齐的硬伤
 * - 左侧清晰呈现额度窗口标题与自然语言重置倒计时文案
 * - 备注自然融合在身份行（无备注不占行），更多操作收拢于下拉菜单 ⋮
 * - 严格遵循 MD3 偶数与 4dp/8dp 网格体系
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun StudioAccountCard(
    account: AccountCardUiModel,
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
    val isServingInCurrentTab = state.isServingInCurrentTab
    val servingModelFamily = state.servingModelFamily
    val isGeminiActive = isActivelyServing && state.effectiveGeminiActive
    val isClaudeActive = isActivelyServing && state.effectiveClaudeActive
    val isDualModelServing = isActivelyServing && state.isDualModelServing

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
    val isRealFailoverServing = isServingInCurrentTab && isRelayServing && isEffectiveFailover
    val isEffectiveExpiring = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST && isInPool
    val effectiveHostSuspended = isHostSuspended && (isEffectiveFailover || isEffectiveExpiring)
    val isExpiringServing = isServingInCurrentTab && isRelayServing && isEffectiveExpiring

    // 负载均衡：在池健康成员
    val isEffectiveRoundRobin = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN
    val effectiveBoundCount = if (boundSessions.isNotEmpty()) boundSessions.size else boundSessionCount
    val isEffectiveSticky = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION

    val activeHostLabel = when {
        isDualActive -> "IDE & App"
        isIdeActive -> "IDE"
        effectiveAppCliActive -> "App & CLI"
        else -> null
    }

    val tier: AccountTier = remember(account, quotaSnapshot) {
        when {
            quotaSnapshot?.tier == AccountTier.ULTRA ||
                    quotaSnapshot?.tierName?.contains("ultra", ignoreCase = true) == true ||
                    account.tier == AccountTier.ULTRA -> AccountTier.ULTRA

            quotaSnapshot?.tier == AccountTier.ENTERPRISE ||
                    quotaSnapshot?.tierName?.contains("enterprise", ignoreCase = true) == true ||
                    account.tier == AccountTier.ENTERPRISE -> AccountTier.ENTERPRISE

            quotaSnapshot?.tier == AccountTier.PRO ||
                    quotaSnapshot?.isPro == true ||
                    quotaSnapshot?.tierName?.contains("pro", ignoreCase = true) == true ||
                    account.tier == AccountTier.PRO -> AccountTier.PRO

            else -> AccountTier.FREE
        }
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

    val isSelected = isServingInCurrentTab

    val targetBorderWidth = if (isSelected) {
        1.2.dp
    } else {
        StudioGlassTokens.borderWidth
    }

    val animatedBorderWidth by animateDpAsState(
        targetValue = targetBorderWidth,
        animationSpec = tween(AppTokens.Motion.hover)
    )

    val defaultPrimary = if (state.modelTab == com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE) {
        AppTokens.Brand.claude.accent
    } else {
        MaterialTheme.colorScheme.primary
    }
    val defaultTertiary = MaterialTheme.colorScheme.tertiary
    val geminiColor = StudioThemeColors.geminiModelColor(isDark)
    val claudeColor = StudioThemeColors.claudeModelColor(isDark)
    val activeTabFamily = state.modelTab.familyKey
    val servingGlow = remember(servingModelFamily, isDark, defaultPrimary, defaultTertiary, state.modelTab) {
        val effectiveFamily = if (isDualModelServing) {
            activeTabFamily
        } else {
            servingModelFamily ?: activeTabFamily
        }
        StudioThemeColors.servingGlowColors(
            modelFamily = effectiveFamily,
            isDark = isDark,
            defaultPrimary = defaultPrimary,
            defaultTertiary = defaultTertiary
        )
    }

    val targetBorderColor = if (isServingInCurrentTab) {
        servingGlow.baseBorder.copy(
            alpha = if (isDark) {
                if (isCardHovered) 0.75f else 0.60f
            } else {
                if (isCardHovered) 0.55f else 0.40f
            }
        )
    } else {
        StudioGlassTokens.cleanBorderColor(isDark)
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

    val displayEmail = if (isPrivacyMode) account.maskedEmail() else account.email

    // 活跃呼吸动效 (Breathing Glow for Active Serving) —— 仅在活跃且非受限时创建无限动画，避免空闲卡片每帧空转
    val shouldBreathe = isServingInCurrentTab && !isRestricted && motion.repeat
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
    val breathingColor = if (state.modelTab == com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE) {
        AppTokens.Brand.claude.accent
    } else {
        MaterialTheme.colorScheme.primary
    }
    val cardShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card)

    CompositionLocalProvider(LocalContentColor provides contentColorFor(animatedCardBg)) {
        Column(
            modifier = modifier
                .fillMaxWidth()
                .offset { IntOffset(0, hoverLift.value.roundToPx()) }
                .hoverable(cardInteractionSource)
                .studioMarqueeBorder(
                    enabled = isServingInCurrentTab,
                    cornerRadius = StudioDesignTokens.CornerRadius.card,
                    primaryColor = servingGlow.headBeam,
                    accentColor = servingGlow.tailBeam
                )
                .border(BorderStroke(animatedBorderWidth, animatedBorderColor), cardShape)
                .background(animatedCardBg, cardShape)
                .drawBehind {
                    val alpha = activeBreathingAlpha.value * breathingCycle.value
                    if (alpha > 0.001f) {
                        val r = StudioDesignTokens.CornerRadius.card.toPx()
                        drawRoundRect(
                            brush = Brush.verticalGradient(
                                colors = listOf(
                                    breathingColor.copy(alpha = alpha * 1.25f),
                                    breathingColor.copy(alpha = alpha * 0.40f),
                                    Color.Transparent
                                ),
                                startY = 0f,
                                endY = size.height * 0.85f
                            ),
                            cornerRadius = androidx.compose.ui.geometry.CornerRadius(r, r)
                        )
                    }
                }
                .padding(StudioDesignTokens.Padding.cardInner),
            verticalArrangement = Arrangement.spacedBy(StudioDesignTokens.Padding.spaceBetweenRows)
        ) {

            // 1. 顶部身份与运行态分组 (双行自然呼吸流：第一行邮箱与等级舒展，第二行状态标签从容下沉)
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                // 第 1 行：身份层 [邮箱 + 备注 (左)] + [订阅级别徽章 (右)]
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // 左侧：邮箱地址与备注 (全宽舒展，最大化可视空间)
                    val emailInteractionSource = remember { MutableInteractionSource() }
                    val isEmailHovered by emailInteractionSource.collectIsHoveredAsState()

                    Row(
                        modifier = Modifier.weight(1f, fill = false).padding(end = 6.dp),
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
                                        fontSize = StudioDesignTokens.TextSize.bodyPrimary,
                                    ),
                                    color = if (isEmailHovered) MaterialTheme.colorScheme.primary else MaterialTheme.textColors.primary,
                                    maxLines = 1,
                                    softWrap = false,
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
                                        softWrap = false,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                        }
                    }

                    // 右侧：账号订阅级别 (Ultra, Pro, Enterprise, Free)
                    // 核心防御：当账号处于认证失败（凭据失效 401 等）或未授权时，无法准确获取真实订阅状态，直接隐藏订阅徽章，恢复正常后再显示
                    val isAuthFailed = account.status == AccountStatus.EXPIRED ||
                            quotaSnapshot.isCredentialExpired ||
                            anomaly?.badgeLabel == s.accountsBadgeExpired

                    if (!isAuthFailed) {
                        val channelTier: AccountProChannelTier = remember(account, quotaSnapshot) {
                            val snapshotTier = quotaSnapshot?.effectiveProChannelTier ?: quotaSnapshot?.proChannelTier
                            when {
                                snapshotTier != null && snapshotTier != AccountProChannelTier.FREE ->
                                    snapshotTier
                                account.proChannelTier != AccountProChannelTier.FREE ->
                                    account.proChannelTier
                                tier == AccountTier.PRO && (account.claudeStatus == ModelAvailabilityStatus.RESTRICTED || account.tags.any { it.equals("jio", ignoreCase = true) }) ->
                                    AccountProChannelTier.PROMO_GEMINI_ONLY
                                tier == AccountTier.PRO && quotaSnapshot != null ->
                                    AccountProChannelTier.COMMERCIAL_PAID
                                else ->
                                    AccountProChannelTier.FREE
                            }
                        }

                        val (badgeLabel, badgeStyle, badgeTooltip) = when (tier) {
                            AccountTier.ULTRA -> Triple("Ultra", StudioBadgeColors.tierBadge(AccountTier.ULTRA, isDark), null)
                            AccountTier.ENTERPRISE -> Triple("Enterprise", StudioBadgeColors.tierBadge(AccountTier.ENTERPRISE, isDark), null)
                            AccountTier.PRO -> {
                                val isPaid = channelTier == AccountProChannelTier.COMMERCIAL_PAID
                                val style = if (isPaid) StudioBadgeColors.proPaidBadge(isDark) else StudioBadgeColors.proStandardBadge(isDark)
                                val tooltip = when (channelTier) {
                                    AccountProChannelTier.COMMERCIAL_PAID -> s.accountsTierProPaidTooltip
                                    AccountProChannelTier.PROMO_EXPIRING -> s.accountsTierProExpiringTooltip
                                    AccountProChannelTier.PROMO_GEMINI_ONLY -> s.accountsTierProGeminiOnlyTooltip
                                    AccountProChannelTier.FREE -> s.accountsTierProPaidTooltip
                                }
                                Triple("Pro", style, tooltip)
                            }
                            AccountTier.FREE -> Triple("Free", StudioBadgeColors.tierBadge(AccountTier.FREE, isDark), null)
                        }

                        val badgeContent = @Composable {
                            val shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs)
                            val borderModifier = if (badgeStyle.border != Color.Transparent) {
                                Modifier.border(BorderStroke(1.dp, badgeStyle.border), shape)
                            } else Modifier
                            val bgModifier = if (badgeStyle.brush != null) {
                                Modifier.background(badgeStyle.brush, shape)
                            } else {
                                Modifier.background(badgeStyle.bg, shape)
                            }

                            Box(
                                modifier = Modifier
                                    .clip(shape)
                                    .then(bgModifier)
                                    .then(borderModifier)
                                    .padding(horizontal = 6.dp, vertical = 2.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = badgeLabel,
                                    fontSize = StudioDesignTokens.TextSize.micro,
                                    fontWeight = if (tier == AccountTier.PRO && channelTier.isPaidPro) FontWeight.Bold else FontWeight.SemiBold,
                                    color = badgeStyle.text,
                                    letterSpacing = if (tier == AccountTier.PRO && channelTier.isPaidPro) 0.3.sp else 0.sp
                                )
                            }
                        }

                        if (badgeTooltip != null) {
                            StudioTooltip(
                                text = badgeTooltip,
                                positioning = TooltipAnchorPosition.Below
                            ) {
                                badgeContent()
                            }
                        } else {
                            badgeContent()
                        }
                    }
                }

                // 第 2 行：运行时状态与属性徽章组 (宿主、调度池、服务态、代理、异常)
                val proxy = account.proxyConfig
                val hasRuntimeBadges = activeHostLabel != null ||
                        (isServingInCurrentTab && isEffectiveRoundRobin && isInPool) ||
                        (isServingInCurrentTab && isEffectiveSticky && effectiveBoundCount > 0) ||
                        (isServingInCurrentTab && isRealFailoverServing && activeHostLabel == null) ||
                        (isServingInCurrentTab && isEffectiveExpiring && !effectiveHostSuspended) ||
                        (proxy?.isValid() == true) ||
                        (anomaly != null)

                if (hasRuntimeBadges) {
                    FlowRow(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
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
                                        modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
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
                                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
                                        )
                                    }
                                }
                            }
                        }

                        // 2. 负载均衡池徽章
                        if (isServingInCurrentTab && isEffectiveRoundRobin && isInPool) {
                            RoundRobinPoolBadge(isDark = isDark, s = s)
                        }

                        // 3. 会话绑定徽章 (🔗 1 个会话)
                        if (isServingInCurrentTab && isEffectiveSticky && effectiveBoundCount > 0) {
                            SessionBoundBadge(
                                boundSessions = boundSessions,
                                boundSessionCount = effectiveBoundCount,
                                isDark = isDark,
                                onNavigateToSession = onNavigateToSession,
                                s = s
                            )
                        }

                        // 4. 接力中服务态 (非宿主) 或 临期服务态 (使用中)
                        if (isServingInCurrentTab && isRealFailoverServing && activeHostLabel == null) {
                            RelayServingBadge(isDark = isDark, s = s)
                        } else if (isServingInCurrentTab && isEffectiveExpiring && !effectiveHostSuspended) {
                            ExpiringServingBadge(isDark = isDark, s = s)
                        }

                        // 5. 专属代理微徽章
                        if (proxy?.isValid() == true) {
                            ProxyConfigBadge(
                                proxy = proxy,
                                isDark = isDark,
                                s = s,
                                onConfigureProxy = onConfigureProxy
                            )
                        }

                        // 6. 异常状态徽章 (受限 / 失效 / 异常)
                        if (anomaly != null) {
                            AccountAnomalyBadge(
                                anomaly = anomaly,
                                isDark = isDark,
                                s = s,
                                onClick = { showAnomalyDialog = true }
                            )
                        }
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
                modelTab = state.modelTab,
                isRefreshing = isRefreshing,
                geminiStatus = account.geminiStatus,
                claudeStatus = account.claudeStatus,
                isForbidden = isRestricted,
                isError = (quotaSnapshot?.isError == true) || (isAnomaly && !isRestricted),
                isDebugMode = state.isDebugMode,
                geminiUrgencyDiagnosis = state.geminiUrgencyDiagnosis,
                claudeUrgencyDiagnosis = state.claudeUrgencyDiagnosis,
                isGeminiActive = isGeminiActive,
                isClaudeActive = isClaudeActive
            )

            // 3. 底部元数据与极简操作栏
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                val lastUpdated = quotaSnapshot?.fetchedAt ?: account.lastUpdated
                val timeStr = remember(lastUpdated) {
                    formatAccountCardDate(lastUpdated)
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

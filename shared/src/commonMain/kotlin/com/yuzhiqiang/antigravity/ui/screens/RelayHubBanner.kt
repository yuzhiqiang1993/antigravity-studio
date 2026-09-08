package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.*

/**
 * 账号智能接力看板 (Smart Relay Hub Banner)
 * 采用现代紧凑仪表盘式设计，严格消费系统主题令牌 (Theme Tokens)，层次分明：
 * 1. 顶部状态与控制栏：动态状态微指示灯、状态标题、策略标签、快捷操作工具组
 * 2. 底部备用队伍卡片组 (Standby Relay Cards)：明确体现每个账号当前是【待命中】还是【接力承接中】，并展示配额健康度
 */
@Composable
internal fun RelayHubBanner(
    isCurrentlyRelaying: Boolean,
    currentRelayAccount: AccountInfo?,
    nextRelayAccount: AccountInfo?,
    quotas: Map<String, AccountQuotaSnapshot>,
    threshold: Int,
    enablePreemptive: Boolean,
    isPrivacyMode: Boolean,
    isDark: Boolean,
    s: Strings,
    onResetToHost: () -> Unit,
    onOpenSettings: () -> Unit,
    onCopyEmail: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    val cardInteractionSource = remember { MutableInteractionSource() }
    val isCardHovered by cardInteractionSource.collectIsHoveredAsState()

    // 容器底色与边框：
    // 待命中：遵循 StudioGlassTokens 内嵌面板标准底色与智能微轮廓
    // 接力中：消费当前主题 primaryContainer 与 primary 高亮，完美同频呼应
    val containerBg = if (isCurrentlyRelaying) {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.28f else 0.20f)
    } else {
        StudioGlassTokens.innerPanelBackgroundColor(isDark)
    }

    val borderColor = if (isCurrentlyRelaying) {
        if (isCardHovered) MaterialTheme.colorScheme.primary
        else MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.70f else 0.55f)
    } else {
        StudioGlassTokens.cleanBorderColor(isDark, isCardHovered)
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .hoverable(cardInteractionSource),
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
        border = BorderStroke(1.dp, borderColor),
        color = containerBg,
        shadowElevation = 0.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            // 1. 顶部状态与控制栏
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 左侧：状态指示器 + 标题 + 规则胶囊
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.weight(1f, fill = false)
                ) {
                    // 状态微图标 Pill (消费主题色)
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
                            .background(
                                if (isCurrentlyRelaying) StudioBadgeColors.relayServingBadge(isDark).bg
                                else MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.45f else 0.70f)
                            ),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = if (isCurrentlyRelaying) Icons.Outlined.Bolt else Icons.Outlined.SyncAlt,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = if (isCurrentlyRelaying) StudioBadgeColors.relayServingBadge(isDark).text
                            else MaterialTheme.colorScheme.primary
                        )
                    }

                    // 呼吸式运行态小圆点 (消费全局配额健康主色与主题色)
                    val indicatorDotColor = if (isCurrentlyRelaying) {
                        StudioBadgeColors.relayServingBadge(isDark).text
                    } else {
                        MaterialTheme.quotaColors.full.main
                    }
                    Box(
                        modifier = Modifier.size(12.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Box(
                            modifier = Modifier
                                .size(12.dp)
                                .clip(CircleShape)
                                .background(indicatorDotColor.copy(alpha = 0.25f))
                        )
                        Box(
                            modifier = Modifier
                                .size(6.dp)
                                .clip(CircleShape)
                                .background(indicatorDotColor)
                        )
                    }

                    // 状态标题
                    Text(
                        text = if (isCurrentlyRelaying) s.accountsRelayBannerRunning else s.accountsRelayBannerReady,
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        color = if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface
                    )

                    // 触发规则标签 (跟随主题 surfaceVariant)
                    val ruleText = if (enablePreemptive && threshold > 0) {
                        s.accountsRelayRuleThreshold(threshold)
                    } else {
                        s.accountsRelayRule429
                    }
                    Surface(
                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.65f),
                        border = BorderStroke(
                            1.dp,
                            StudioGlassTokens.innerPanelBorderColor(isDark)
                        )
                    ) {
                        Text(
                            text = ruleText,
                            fontSize = StudioDesignTokens.TextSize.caption,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                        )
                    }
                }

                // 右侧：快捷操作组 (恢复自动选择 + 接力设置)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (isCurrentlyRelaying) {
                        val servingBadge = StudioBadgeColors.relayServingBadge(isDark)
                        Surface(
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                            color = servingBadge.bg,
                            border = BorderStroke(1.dp, servingBadge.border),
                            modifier = Modifier
                                .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
                                .clickable { onResetToHost() }
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Refresh,
                                    contentDescription = null,
                                    modifier = Modifier.size(14.dp),
                                    tint = servingBadge.text
                                )
                                Text(
                                    text = s.accountsRelaySwitchToHost,
                                    fontSize = StudioDesignTokens.TextSize.body,
                                    fontWeight = FontWeight.Medium,
                                    color = servingBadge.text
                                )
                            }
                        }
                    }

                    // 接力设置快捷入口 (消费全局卡片与微轮廓标准)
                    val settingsInteractionSource = remember { MutableInteractionSource() }
                    val isSettingsHovered by settingsInteractionSource.collectIsHoveredAsState()
                    StudioTooltip(text = s.accountsRelaySettingsContentDesc) {
                        Surface(
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                            color = StudioGlassTokens.cardBackgroundColor(isDark),
                            border = BorderStroke(
                                1.dp,
                                StudioGlassTokens.cleanBorderColor(isDark, isSettingsHovered)
                            ),
                            modifier = Modifier
                                .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
                                .hoverable(settingsInteractionSource)
                                .clickable { onOpenSettings() }
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Settings,
                                    contentDescription = null,
                                    modifier = Modifier.size(14.dp),
                                    tint = if (isSettingsHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                )
                                Text(
                                    text = s.accountsRelaySettingsBtn,
                                    fontSize = StudioDesignTokens.TextSize.body,
                                    fontWeight = FontWeight.Medium,
                                    color = if (isSettingsHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface
                                )
                            }
                        }
                    }
                }
            }

            // 2. 底部备用接力队伍卡片组
            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
                itemVerticalAlignment = Alignment.CenterVertically
            ) {
                // 卡片 1: 首选备用
                RelayAccountCard(
                    account = currentRelayAccount,
                    roleTitle = s.accountsBadgePrimaryStandby,
                    roleBadgeStyle = StudioBadgeColors.relayStandbyBadge(isDark),
                    isServing = isCurrentlyRelaying,
                    isPrivacyMode = isPrivacyMode,
                    isDark = isDark,
                    quotaSnapshot = currentRelayAccount?.id?.let { quotas[it] },
                    fallbackEmptyText = s.accountsRelayNoAccount,
                    s = s,
                    onClickCopy = onCopyEmail,
                    modifier = Modifier.widthIn(min = 280.dp, max = 420.dp)
                )

                // 流向连接符
                if (nextRelayAccount != null) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Outlined.ArrowForward,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                    )

                    // 卡片 2: 候选备用
                    RelayAccountCard(
                        account = nextRelayAccount,
                        roleTitle = s.accountsBadgeNextStandby,
                        roleBadgeStyle = StudioBadgeColors.relayStandbyBadge(isDark),
                        isServing = false,
                        isPrivacyMode = isPrivacyMode,
                        isDark = isDark,
                        quotaSnapshot = nextRelayAccount.id.let { quotas[it] },
                        fallbackEmptyText = s.accountsRelayNextNone,
                        s = s,
                        onClickCopy = onCopyEmail,
                        modifier = Modifier.widthIn(min = 280.dp, max = 420.dp)
                    )
                }
            }
        }
    }
}

/**
 * 备用账号运行态卡片 (Relay Standby Account Card)
 * 严格消费系统主题令牌与全局配额色阶：
 * 1. 顺位徽章：消费 StudioBadgeColors.relayStandbyBadge 与下方卡片严格同色
 * 2. 运行状态徽章：待命中消费 MaterialTheme.quotaColors.full，接力中消费 StudioBadgeColors.relayServingBadge
 * 3. 卡片表面：消费 StudioGlassTokens.cardBackgroundColor 与 cleanBorderColor
 * 4. 配额摘要：消费 MaterialTheme.quotaColors 色阶
 */
@Composable
private fun RelayAccountCard(
    account: AccountInfo?,
    roleTitle: String,
    roleBadgeStyle: BadgeStyle,
    isServing: Boolean,
    isPrivacyMode: Boolean,
    isDark: Boolean,
    quotaSnapshot: AccountQuotaSnapshot?,
    fallbackEmptyText: String,
    s: Strings,
    onClickCopy: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    if (account == null) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
            color = StudioGlassTokens.cardBackgroundColor(isDark).copy(alpha = 0.50f),
            border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark, false)),
            modifier = modifier
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Surface(
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f),
                    border = BorderStroke(1.dp, StudioGlassTokens.innerPanelBorderColor(isDark))
                ) {
                    Text(
                        text = roleTitle,
                        fontSize = StudioDesignTokens.TextSize.caption,
                        fontWeight = FontWeight.Medium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.70f),
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                    )
                }
                Text(
                    text = fallbackEmptyText,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f)
                )
            }
        }
        return
    }

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val rawEmail = account.email
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(rawEmail) else rawEmail
    val tooltipText = "$roleTitle: $displayEmail (点击复制)"

    // 卡片背景与边框：严格消费全局卡片规范与主题色
    // 待命中：StudioGlassTokens.cardBackgroundColor(isDark)，悬停消费微轮廓高光
    // 接力中：琥珀暖色或主题 primaryContainer 高亮
    val cardBg = when {
        isServing -> {
            if (isDark) StudioBadgeColors.relayServingBadge(true).bg.copy(alpha = 0.40f)
            else StudioBadgeColors.relayServingBadge(false).bg.copy(alpha = 0.65f)
        }
        isHovered -> {
            if (isDark) MaterialTheme.colorScheme.surfaceContainerHigh
            else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f)
        }
        else -> StudioGlassTokens.cardBackgroundColor(isDark)
    }

    val cardBorder = when {
        isServing -> {
            if (isHovered) StudioBadgeColors.relayServingBadge(isDark).border
            else StudioBadgeColors.relayServingBadge(isDark).border.copy(alpha = 0.75f)
        }
        else -> StudioGlassTokens.cleanBorderColor(isDark, isHovered)
    }

    // 计算配额摘要文本
    val quotaText = remember(quotaSnapshot) {
        if (quotaSnapshot == null) {
            s.accountsRelayQuotaUnknown
        } else {
            val groups = quotaSnapshot.normalizedDisplayGroups()
            val geminiBucket = groups.firstOrNull { it.family == "gemini" }?.buckets?.firstOrNull()
            val claudeBucket = groups.firstOrNull { it.family == "claude" }?.buckets?.firstOrNull()
            val parts = mutableListOf<String>()
            if (geminiBucket != null) parts.add("Gemini ${geminiBucket.percentage}%")
            if (claudeBucket != null) parts.add("Claude ${claudeBucket.percentage}%")
            if (parts.isNotEmpty()) parts.joinToString(" · ") else "配额 ${quotaSnapshot.lowestQuotaPct()}%"
        }
    }

    StudioTooltip(text = tooltipText) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
            color = cardBg,
            border = BorderStroke(1.dp, cardBorder),
            modifier = modifier
                .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.md))
                .hoverable(interactionSource)
                .clickable { onClickCopy(rawEmail) }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                // 1. 顶部：顺位徽章 (左) + 核心运行状态徽章 (右)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    // 左侧：顺位徽章 (首选备用 / 候选备用) - 消费 StudioBadgeColors.relayStandbyBadge
                    Surface(
                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                        color = roleBadgeStyle.bg,
                        border = if (roleBadgeStyle.border != Color.Transparent) BorderStroke(1.dp, roleBadgeStyle.border) else null
                    ) {
                        Text(
                            text = roleTitle,
                            fontSize = StudioDesignTokens.TextSize.caption,
                            fontWeight = FontWeight.Bold,
                            color = roleBadgeStyle.text,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }

                    // 右侧：核心运行状态徽章 (待命中消费 quotaColors.full，接力中消费 relayServingBadge)
                    if (isServing) {
                        val servingBadge = StudioBadgeColors.relayServingBadge(isDark)
                        Surface(
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            color = servingBadge.bg,
                            border = BorderStroke(1.dp, servingBadge.border)
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Bolt,
                                    contentDescription = null,
                                    modifier = Modifier.size(12.dp),
                                    tint = servingBadge.text
                                )
                                Text(
                                    text = s.accountsBadgeServingActive,
                                    fontSize = StudioDesignTokens.TextSize.caption,
                                    fontWeight = FontWeight.Bold,
                                    color = servingBadge.text
                                )
                            }
                        }
                    } else {
                        val fullQuotaStyle = MaterialTheme.quotaColors.full
                        Surface(
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            color = fullQuotaStyle.container,
                            border = BorderStroke(1.dp, fullQuotaStyle.main.copy(alpha = if (isDark) 0.40f else 0.28f))
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .clip(CircleShape)
                                        .background(fullQuotaStyle.main)
                                )
                                Text(
                                    text = s.accountsBadgeStandbyReady,
                                    fontSize = StudioDesignTokens.TextSize.caption,
                                    fontWeight = FontWeight.Bold,
                                    color = fullQuotaStyle.onContainer
                                )
                            }
                        }
                    }
                }

                // 2. 中间：账号邮箱 + 复制图标
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = displayEmail,
                        maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                        style = MaterialTheme.typography.bodyMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 6.dp)
                    )
                    Icon(
                        imageVector = Icons.Outlined.ContentCopy,
                        contentDescription = null,
                        modifier = Modifier.size(14.dp),
                        tint = if (isHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                    )
                }

                // 3. 底部：配额健康度摘要 (消费全局 quotaColors 色阶)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    val lowestPct = quotaSnapshot?.lowestQuotaPct() ?: 100
                    val dotColor = when {
                        lowestPct >= 50 -> MaterialTheme.quotaColors.full.main
                        lowestPct >= 20 -> MaterialTheme.quotaColors.warning.main
                        else -> MaterialTheme.quotaColors.critical.main
                    }
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .clip(CircleShape)
                            .background(dotColor)
                    )
                    Text(
                        text = quotaText,
                        fontSize = StudioDesignTokens.TextSize.caption,
                        fontWeight = FontWeight.Medium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
        }
    }
}


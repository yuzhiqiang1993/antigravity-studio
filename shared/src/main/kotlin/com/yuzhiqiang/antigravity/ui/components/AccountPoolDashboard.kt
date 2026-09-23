package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.presentation.PoolFamilyQuotaSummary
import com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator
import com.yuzhiqiang.antigravity.ui.presentation.PoolWindowQuota
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.statusColors

/**
 * 账号页调度状态栏：控制中枢、状态微胶囊、按需查看的微型双轨仪表。
 */
@Composable
fun AccountPoolDashboard(
    accounts: List<AccountInfo>,
    quotas: Map<String, AccountQuotaSnapshot>,
    relayConfig: AccountPoolRelayConfig,
    hostAccount: AccountInfo?,
    servingAccount: AccountInfo?,
    standbyAccounts: List<AccountInfo>,
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    onOpenSettings: () -> Unit,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectStrategy: ((AccountPoolRelayStrategy) -> Unit)? = null,
    boundAccountCounts: Map<String, Int> = emptyMap(),
    modifier: Modifier = Modifier,
    wrapInCard: Boolean = true
) {
    val summaries = remember(accounts, quotas, relayConfig.excludedAccountIds) {
        PoolQuotaAggregator.calculate(
            accounts = accounts,
            quotas = quotas,
            excludedAccountIds = relayConfig.excludedAccountIds.toSet()
        )
    }

    val content = @Composable {
        BoxWithConstraints(
            modifier = Modifier
                .fillMaxWidth()
                .padding(
                    horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                    vertical = 6.dp
                )
        ) {
            val availableWidth = maxWidth
            if (availableWidth >= 700.dp) {
                // 正常桌面窗口：左侧控制中枢与状态胶囊紧凑平铺在同一行，绝不换行，右侧双轨仪表靠右
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        PoolControls(
                            relayConfig = relayConfig,
                            onOpenSettings = onOpenSettings,
                            onToggleEnabled = onToggleEnabled,
                            onSelectStrategy = onSelectStrategy
                        )
                        PoolStatus(
                            accounts = accounts,
                            strategy = relayConfig.strategy,
                            enabled = relayConfig.enabled,
                            servingAccount = servingAccount,
                            standbyAccounts = standbyAccounts,
                            isRelaying = isRelaying,
                            isPrivacyMode = isPrivacyMode,
                            boundAccountCounts = boundAccountCounts
                        )
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        VerticalDivider(
                            modifier = Modifier.height(26.dp),
                            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
                        )
                        PoolQuotaAction(summaries)
                    }
                }
            } else {
                // 极小窄窗口场景：结构规整的双行
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        PoolControls(
                            relayConfig = relayConfig,
                            onOpenSettings = onOpenSettings,
                            onToggleEnabled = onToggleEnabled,
                            onSelectStrategy = onSelectStrategy,
                            showTitle = availableWidth >= 520.dp
                        )
                        PoolQuotaAction(summaries)
                    }
                    PoolStatus(
                        accounts = accounts,
                        strategy = relayConfig.strategy,
                        enabled = relayConfig.enabled,
                        servingAccount = servingAccount,
                        standbyAccounts = standbyAccounts,
                        isRelaying = isRelaying,
                        isPrivacyMode = isPrivacyMode,
                        boundAccountCounts = boundAccountCounts
                    )
                }
            }
        }
    }

    if (wrapInCard) {
        StudioCard(
            modifier = modifier.fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card)
        ) {
            content()
        }
    } else {
        Box(modifier = modifier.fillMaxWidth()) {
            content()
        }
    }
}

/**
 * 调度控制中枢：标题 + StudioSwitch 微型开关 + 策略选择胶囊 + 设置微按钮
 */
@Composable
private fun PoolControls(
    relayConfig: AccountPoolRelayConfig,
    onOpenSettings: () -> Unit,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectStrategy: ((AccountPoolRelayStrategy) -> Unit)?,
    showTitle: Boolean = true
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val strategyName = when (relayConfig.strategy) {
        AccountPoolRelayStrategy.FAILOVER_RELAY -> s.accountsPoolStrategyRelay
        AccountPoolRelayStrategy.ROUND_ROBIN -> s.accountsPoolStrategyRoundRobin
        AccountPoolRelayStrategy.STICKY_SESSION -> s.accountsPoolStrategySticky
    }
    var showStrategyMenu by remember { mutableStateOf(false) }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // 标题与图标
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(20.dp)
                    .clip(CircleShape)
                    .background(
                        if (relayConfig.enabled) MaterialTheme.colorScheme.primaryContainer
                        else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.6f else 0.8f)
                    ),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                    contentDescription = null,
                    tint = if (relayConfig.enabled) MaterialTheme.colorScheme.primary
                    else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                    modifier = Modifier.size(13.dp)
                )
            }
            Text(
                text = if (showTitle) s.accountsAggregatePoolTitle else s.accountsAggregatePoolShortTitle,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 12.5.sp
                ),
                maxLines = 1,
                color = MaterialTheme.colorScheme.onSurface
            )
        }

        // 精致桌面端微型开关 (38dp x 22dp)
        StudioSwitch(
            checked = relayConfig.enabled,
            onCheckedChange = onToggleEnabled
        )

        // 策略下拉切换微胶囊 (高度 28dp)
        Box {
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.65f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.4f else 0.5f)),
                modifier = Modifier
                    .height(28.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .clickable {
                        if (onSelectStrategy == null) onOpenSettings() else showStrategyMenu = true
                    }
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Text(
                        text = strategyName,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 11.5.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1
                    )
                    Icon(
                        imageVector = Icons.Default.ArrowDropDown,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }

            if (showStrategyMenu && onSelectStrategy != null) {
                StudioDropdownMenu(
                    expanded = showStrategyMenu,
                    onDismissRequest = { showStrategyMenu = false }
                ) {
                    AccountPoolRelayStrategy.values().forEach { strategy ->
                        val label = when (strategy) {
                            AccountPoolRelayStrategy.FAILOVER_RELAY -> s.accountsPoolStrategyRelay
                            AccountPoolRelayStrategy.ROUND_ROBIN -> s.accountsPoolStrategyRoundRobin
                            AccountPoolRelayStrategy.STICKY_SESSION -> s.accountsPoolStrategySticky
                        }
                        val isSelected = strategy == relayConfig.strategy
                        StudioDropdownMenuItem(
                            text = label,
                            isSelected = isSelected,
                            showCheckSlot = true,
                            onClick = {
                                showStrategyMenu = false
                                onSelectStrategy.invoke(strategy)
                            }
                        )
                    }
                }
            }
        }

        // 规则配置微按钮 (高度 28dp)
        StudioTooltip(text = s.accountsRelayConfigureBtn) {
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.45f)),
                modifier = Modifier
                    .size(28.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .clickable(onClick = onOpenSettings)
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        imageVector = Icons.Outlined.Settings,
                        contentDescription = s.accountsRelayConfigureBtn,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }
        }
    }
}

/**
 * 调度实时状态微胶囊 (告别裸露悬空文本)
 */
@Composable
private fun PoolStatus(
    accounts: List<AccountInfo>,
    strategy: AccountPoolRelayStrategy,
    enabled: Boolean,
    servingAccount: AccountInfo?,
    standbyAccounts: List<AccountInfo>,
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    boundAccountCounts: Map<String, Int>,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val status = MaterialTheme.statusColors

    Box(modifier = modifier, contentAlignment = Alignment.CenterStart) {
        when {
            !enabled -> {
                StatusPill(
                    text = s.accountsPoolDisabledStatus,
                    leadingDotColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                )
            }
            strategy == AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                val servingEmail = servingAccount?.email?.let {
                    if (isPrivacyMode) AppLog.maskEmail(it) else it
                }
                val standbyEmail = standbyAccounts.firstOrNull()?.email?.let {
                    if (isPrivacyMode) AppLog.maskEmail(it) else it
                }

                if (isRelaying && servingEmail != null) {
                    StatusPill(
                        text = "${s.accountsPoolStatusRelaying} · $servingEmail",
                        leadingDotColor = status.success,
                        backgroundColor = status.successContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                        borderColor = status.success.copy(alpha = 0.4f),
                        textColor = status.onSuccessContainer
                    )
                } else if (standbyAccounts.isEmpty()) {
                    StatusPill(
                        text = s.accountsPoolNoStandby,
                        leadingDotColor = status.warning,
                        backgroundColor = status.warningContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                        borderColor = status.warning.copy(alpha = 0.45f),
                        textColor = status.onWarningContainer
                    )
                } else {
                    StudioTooltip(
                        text = if (standbyEmail != null) {
                            "${s.accountsPipelineRolePrimaryStandby} · $standbyEmail"
                        } else null
                    ) {
                        StatusPill(
                            text = s.accountsPoolStatusRelayStandby,
                            leadingDotColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
                        )
                    }
                }
            }
            strategy == AccountPoolRelayStrategy.ROUND_ROBIN -> {
                StatusPill(
                    text = s.accountsPoolStatusRoundRobin,
                    leadingDotColor = MaterialTheme.colorScheme.primary
                )
            }
            else -> {
                var showBindings by remember { mutableStateOf(false) }
                val bindingCount = boundAccountCounts.values.sum()
                Box {
                    StatusPill(
                        text = s.accountsPoolBindingCount(bindingCount),
                        leadingDotColor = Color(0xFF8B5CF6),
                        trailingContent = {
                            Icon(
                                imageVector = Icons.Default.ArrowDropDown,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        },
                        onClick = { showBindings = true }
                    )

                    StudioPopover(
                        expanded = showBindings,
                        onDismissRequest = { showBindings = false },
                        modifier = Modifier.width(310.dp)
                    ) {
                        Column(
                            modifier = Modifier.padding(12.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = s.accountsPoolBindingDetails,
                                style = MaterialTheme.typography.titleSmall.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 13.sp
                                )
                            )
                            if (boundAccountCounts.isEmpty()) {
                                Text(
                                    text = s.accountsPoolBindingCount(0),
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            } else {
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    boundAccountCounts.entries.sortedByDescending { it.value }.forEach { (accountId, count) ->
                                        val email = accounts.firstOrNull { it.id == accountId }?.email
                                        val emailLabel = email?.let {
                                            if (isPrivacyMode) AppLog.maskEmail(it) else it
                                        } ?: s.commonUnknown
                                        Surface(
                                            shape = RoundedCornerShape(6.dp),
                                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                                            modifier = Modifier.fillMaxWidth()
                                        ) {
                                            Row(
                                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.SpaceBetween
                                            ) {
                                                Text(
                                                    text = emailLabel,
                                                    style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f)
                                                )
                                                Text(
                                                    text = s.accountsPoolBindingAccountCount(count),
                                                    style = MaterialTheme.typography.labelSmall.copy(
                                                        fontWeight = FontWeight.SemiBold,
                                                        fontSize = 11.sp
                                                    ),
                                                    color = MaterialTheme.colorScheme.primary
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * 统一状态胶囊基类 (28dp 高度，6dp 微圆角，带状态微光小圆点)
 */
@Composable
private fun StatusPill(
    text: String,
    modifier: Modifier = Modifier,
    leadingDotColor: Color? = null,
    backgroundColor: Color? = null,
    borderColor: Color? = null,
    textColor: Color? = null,
    trailingContent: (@Composable () -> Unit)? = null,
    onClick: (() -> Unit)? = null
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val defaultBg = backgroundColor ?: MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.40f else 0.55f)
    val defaultBorder = borderColor ?: MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.45f)
    val defaultText = textColor ?: MaterialTheme.colorScheme.onSurface

    Surface(
        shape = RoundedCornerShape(6.dp),
        color = defaultBg,
        border = BorderStroke(1.dp, defaultBorder),
        modifier = modifier
            .height(28.dp)
            .clip(RoundedCornerShape(6.dp))
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            if (leadingDotColor != null) {
                Box(
                    modifier = Modifier
                        .size(5.5.dp)
                        .clip(CircleShape)
                        .background(leadingDotColor)
                )
            }
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.Medium
                ),
                color = defaultText,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            if (trailingContent != null) {
                trailingContent()
            }
        }
    }
}

/**
 * 微型双轨仪表胶囊：带微型彩色进度条与百分比，点击弹出全景大盘
 */
@Composable
private fun PoolQuotaAction(
    summaries: List<PoolFamilyQuotaSummary>,
    modifier: Modifier = Modifier
) {
    var showQuotaDetails by remember { mutableStateOf(false) }
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val gemini = summaries.firstOrNull { it.family == "gemini" }?.fiveHour
    val claude = summaries.firstOrNull { it.family == "claude" }?.fiveHour

    Box(modifier = modifier) {
        Surface(
            shape = RoundedCornerShape(8.dp),
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.45f)),
            modifier = Modifier
                .width(280.dp)
                .clip(RoundedCornerShape(8.dp))
                .clickable { showQuotaDetails = true }
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(2.5.dp)
                ) {
                    PoolFiveHourSummaryRow(
                        label = "Gemini",
                        quota = gemini,
                        accent = if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
                    )
                    PoolFiveHourSummaryRow(
                        label = "Claude",
                        quota = claude,
                        accent = if (isDark) Color(0xFFFB923C) else Color(0xFFD97706)
                    )
                }
                Icon(
                    imageVector = Icons.Default.ArrowDropDown,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                    modifier = Modifier.size(15.dp)
                )
            }
        }

        StudioPopover(
            expanded = showQuotaDetails,
            onDismissRequest = { showQuotaDetails = false }
        ) {
            PoolQuotaRunway(summaries)
        }
    }
}

/**
 * 仪表胶囊单行：品牌名 + 微型进度条 + 点数/总点数 + 百分比
 */
@Composable
private fun PoolFiveHourSummaryRow(
    label: String,
    quota: PoolWindowQuota?,
    accent: Color
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val percent = quota?.overallPercentage ?: 0
    val quotaColor = getQuotaBarColor(percent, isDark)

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        // 品牌微圆点 + 品牌名
        Row(
            modifier = Modifier.width(52.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.5.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(5.dp)
                    .clip(CircleShape)
                    .background(accent)
            )
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 11.sp
                ),
                color = accent,
                maxLines = 1
            )
        }

        Text(
            text = s.accountsPoolQuotaFiveHourLabel,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = 10.5.sp,
                fontWeight = FontWeight.Medium
            ),
            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
            maxLines = 1
        )

        // 微型进度条 (宽度 42dp, 高度 4.5dp)
        MiniQuotaBar(
            percent = percent,
            modifier = Modifier.width(42.dp)
        )

        // 分子/分母点数 (等宽对齐)
        Text(
            text = quota?.let { "${it.remainingPercentSum}/${it.maxPercentSum}" } ?: s.accountsPoolQuotaNoData,
            style = MaterialTheme.typography.labelSmall.copy(
                fontFamily = FontFamily.Monospace,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.SemiBold
            ),
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
            textAlign = androidx.compose.ui.text.style.TextAlign.End
        )

        // 百分比高亮
        Text(
            text = quota?.let { "${it.overallPercentage}%" } ?: "",
            style = MaterialTheme.typography.labelSmall.copy(
                fontFamily = FontFamily.Monospace,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.Bold
            ),
            color = quotaColor,
            maxLines = 1,
            modifier = Modifier.width(30.dp),
            textAlign = androidx.compose.ui.text.style.TextAlign.End
        )
    }
}

/**
 * 微型进度条
 */
@Composable
private fun MiniQuotaBar(
    percent: Int,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val fillColor = getQuotaBarColor(percent, isDark)
    val trackColor = if (isDark) Color(0xFF334155).copy(alpha = 0.8f) else Color(0xFFE2E8F0)
    val fraction = (percent / 100f).coerceIn(0f, 1f)

    Box(
        modifier = modifier
            .height(4.5.dp)
            .clip(RoundedCornerShape(2.5.dp))
            .background(trackColor)
    ) {
        Box(
            modifier = Modifier
                .fillMaxHeight()
                .fillMaxWidth(fraction)
                .clip(RoundedCornerShape(2.5.dp))
                .background(fillColor)
        )
    }
}

private fun getQuotaBarColor(percent: Int, isDark: Boolean): Color {
    return when {
        percent > 50 -> if (isDark) Color(0xFF34D399) else Color(0xFF10B981) // 翡翠绿
        percent > 20 -> if (isDark) Color(0xFFFBBF24) else Color(0xFFF59E0B) // 琥珀黄
        else -> if (isDark) Color(0xFFF87171) else Color(0xFFEF4444) // 警示红
    }
}

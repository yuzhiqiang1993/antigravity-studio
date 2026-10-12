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
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.animation.StudioCircularGauge
import com.yuzhiqiang.antigravity.ui.presentation.PoolFamilyQuotaSummary
import com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator
import com.yuzhiqiang.antigravity.ui.presentation.PoolWindowQuota
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import com.yuzhiqiang.antigravity.ui.theme.textColors

/**
 * 账号页调度状态栏：控制中枢、状态微胶囊、按需查看的微型双轨仪表。
 */
@Composable
fun AccountPoolDashboard(
    accounts: List<AccountInfo>,
    quotas: Map<String, AccountQuotaSnapshot>,
    relayConfig: AccountPoolRelayConfig,
    onOpenSettings: () -> Unit,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectStrategy: ((AccountPoolRelayStrategy) -> Unit)? = null,
    onUpdateCandidateMinPercent: ((Int) -> Unit)? = null,
    modelTab: com.yuzhiqiang.antigravity.ui.screens.AccountModelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI,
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
            if (availableWidth >= 560.dp) {
                // 正常桌面窗口：左侧控制中枢与配置按钮紧凑平铺在同一行，右侧双轨仪表靠右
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
                            onToggleEnabled = onToggleEnabled,
                            onSelectStrategy = onSelectStrategy,
                            modelTab = modelTab
                        )
                        PoolThresholdBadge(
                            relayConfig = relayConfig,
                            onUpdateCandidateMinPercent = onUpdateCandidateMinPercent
                        )
                        PoolSettingsButton(onOpenSettings = onOpenSettings)
                    }

                    PoolQuotaAction(
                        summaries = summaries,
                        modelTab = modelTab
                    )
                }
            } else {
                // 极窄窗口场景（< 560dp）：自适应双行
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        PoolControls(
                            relayConfig = relayConfig,
                            onToggleEnabled = onToggleEnabled,
                            onSelectStrategy = onSelectStrategy,
                            modelTab = modelTab,
                            showTitle = availableWidth >= 420.dp
                        )
                        PoolQuotaAction(
                            summaries = summaries,
                            modelTab = modelTab
                        )
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        PoolThresholdBadge(
                            relayConfig = relayConfig,
                            onUpdateCandidateMinPercent = onUpdateCandidateMinPercent
                        )
                        PoolSettingsButton(onOpenSettings = onOpenSettings)
                    }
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
 * 调度控制中枢：标题 + StudioSwitch 微型开关 + 策略选择胶囊
 */
@Composable
private fun PoolControls(
    relayConfig: AccountPoolRelayConfig,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectStrategy: ((AccountPoolRelayStrategy) -> Unit)?,
    modelTab: com.yuzhiqiang.antigravity.ui.screens.AccountModelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI,
    showTitle: Boolean = true
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val isClaudeTab = modelTab == com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE
    val strategyName = when (relayConfig.strategy) {
        AccountPoolRelayStrategy.RESET_FIRST -> s.accountsPoolStrategyResetFirst
        AccountPoolRelayStrategy.FAILOVER_RELAY -> s.accountsPoolStrategyRelay
        AccountPoolRelayStrategy.ROUND_ROBIN -> s.accountsPoolStrategyRoundRobin
        AccountPoolRelayStrategy.STICKY_SESSION -> s.accountsPoolStrategySticky
    }
    var showStrategyMenu by remember { mutableStateOf(false) }

    val titleText = if (isClaudeTab) {
        if (showTitle) s.accountsAggregatePoolClaudeTitle else s.accountsAggregatePoolClaudeShortTitle
    } else {
        if (showTitle) s.accountsAggregatePoolTitle else s.accountsAggregatePoolShortTitle
    }

    val iconAccent = if (isClaudeTab) AppTokens.Brand.claude.accent else MaterialTheme.colorScheme.primary
    val iconContainerColor = if (relayConfig.enabled) {
        if (isClaudeTab) iconAccent.copy(alpha = if (isDark) 0.25f else 0.15f)
        else MaterialTheme.colorScheme.primaryContainer
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.6f else 0.8f)
    }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // 标题与图标
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(20.dp)
                    .clip(CircleShape)
                    .background(iconContainerColor),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                    contentDescription = null,
                    tint = if (relayConfig.enabled) iconAccent
                    else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                    modifier = Modifier.size(14.dp)
                )
            }
            Text(
                text = titleText,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 12.sp
                ),
                maxLines = 1,
                color = if (isClaudeTab) iconAccent else MaterialTheme.colorScheme.onSurface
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
                        if (onSelectStrategy != null) showStrategyMenu = true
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
                            fontSize = 12.sp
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
                    AccountPoolRelayStrategy.entries.forEach { strategy ->
                        val label = when (strategy) {
                            AccountPoolRelayStrategy.RESET_FIRST -> s.accountsPoolStrategyResetFirst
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
    }
}

/**
 * 规则配置微按钮 (高度 28dp，放置在右侧大盘与操作区)
 */
@Composable
private fun PoolSettingsButton(
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    StudioTooltip(text = s.accountsRelayConfigureBtn) {
        Surface(
            shape = RoundedCornerShape(6.dp),
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.45f)),
            modifier = modifier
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

/**
 * 换号额度阈值微胶囊 (高度 28dp，支持悬停查看触发说明与点击快速下拉调整)
 */
@Composable
private fun PoolThresholdBadge(
    relayConfig: AccountPoolRelayConfig,
    onUpdateCandidateMinPercent: ((Int) -> Unit)?,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    var showMenu by remember { mutableStateOf(false) }

    StudioTooltip(text = s.accountsPoolThresholdTooltip(relayConfig.candidateMinPercent)) {
        Box(modifier = modifier) {
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.65f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.4f else 0.5f)),
                modifier = Modifier
                    .height(28.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .then(
                        if (onUpdateCandidateMinPercent != null) {
                            Modifier.clickable { showMenu = true }
                        } else Modifier
                    )
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Text(
                        text = s.accountsPoolThresholdPrefix,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontWeight = FontWeight.Medium,
                            fontSize = 12.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1
                    )
                    val status = MaterialTheme.statusColors
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = status.warningContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                        border = BorderStroke(1.dp, status.warning.copy(alpha = if (isDark) 0.45f else 0.35f)),
                        modifier = Modifier.padding(horizontal = 1.dp)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(1.dp)
                        ) {
                            Text(
                                text = "${relayConfig.candidateMinPercent}%",
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 12.sp
                                ),
                                color = status.onWarningContainer,
                                maxLines = 1
                            )
                            if (onUpdateCandidateMinPercent != null) {
                                Icon(
                                    imageVector = Icons.Default.ArrowDropDown,
                                    contentDescription = null,
                                    tint = status.onWarningContainer,
                                    modifier = Modifier.size(13.dp)
                                )
                            }
                        }
                    }
                    if (s.accountsPoolThresholdSuffix.isNotBlank()) {
                        Text(
                            text = s.accountsPoolThresholdSuffix,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.Medium,
                                fontSize = 12.sp
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1
                        )
                    }
                }
            }

            if (showMenu && onUpdateCandidateMinPercent != null) {
                StudioDropdownMenu(
                    expanded = showMenu,
                    onDismissRequest = { showMenu = false }
                ) {
                    AccountPoolRelayConfig.PRESET_CANDIDATE_MIN_PERCENTS.forEach { pct ->
                        val isSelected = pct == relayConfig.candidateMinPercent
                        StudioDropdownMenuItem(
                            text = "$pct%${if (pct == AccountPoolRelayConfig.DEFAULT_CANDIDATE_MIN_PERCENT) " (${s.accountsPoolThresholdDefaultSuffix})" else ""}",
                            isSelected = isSelected,
                            showCheckSlot = true,
                            onClick = {
                                showMenu = false
                                onUpdateCandidateMinPercent(pct)
                            }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun PoolQuotaAction(
    summaries: List<PoolFamilyQuotaSummary>,
    modelTab: com.yuzhiqiang.antigravity.ui.screens.AccountModelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI,
    modifier: Modifier = Modifier
) {
    var showQuotaDetails by remember { mutableStateOf(false) }
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val s = strings()
    val isClaudeActive = modelTab == com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE
    val activeFamily = if (isClaudeActive) "claude" else "gemini"
    val activeLabel = if (isClaudeActive) "Claude" else "Gemini"
    val activeAccent = if (isClaudeActive) AppTokens.Brand.claude.accent else AppTokens.Brand.gemini.accent
    val activeSummary = summaries.firstOrNull { it.family == activeFamily }
    val fiveHour = activeSummary?.fiveHour ?: activeSummary?.effectiveCapacity
    val weekly = activeSummary?.weekly

    Box(modifier = modifier) {
        StudioTooltip(text = s.accountsPoolQuotaTooltip) {
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.45f)),
                modifier = Modifier
                    .height(28.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .clickable { showQuotaDetails = true }
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(7.dp)
                ) {
                    // 1. 品牌微标识与名称
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(7.dp)
                                .clip(CircleShape)
                                .background(activeAccent)
                        )
                        Text(
                            text = activeLabel,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.Bold,
                                fontSize = 12.sp
                            ),
                            color = MaterialTheme.textColors.primary,
                            maxLines = 1
                        )
                    }

                    // 优雅细分割线
                    Box(
                        modifier = Modifier
                            .width(1.dp)
                            .height(12.dp)
                            .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.5f))
                    )

                    // 2. 5 小时配额微指标
                    PoolWindowCompactIndicator(
                        label = s.accountsPoolQuotaFiveHourFullLabel,
                        quota = fiveHour,
                        isDark = isDark
                    )

                    // 3. 周配额微指标
                    PoolWindowCompactIndicator(
                        label = s.accountsPoolQuotaWeeklyFullLabel,
                        quota = weekly,
                        isDark = isDark
                    )

                    Icon(
                        imageVector = Icons.Default.ArrowDropDown,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                        modifier = Modifier.size(14.dp)
                    )
                }
            }
        }

        StudioPopover(
            expanded = showQuotaDetails,
            onDismissRequest = { showQuotaDetails = false }
        ) {
            PoolQuotaRunway(
                summaries = summaries,
                activeTab = modelTab
            )
        }
    }
}

/**
 * 顶栏单周期微指标（5小时或周额度）：名称 + 百分比 + 环形进度圈
 */
@Composable
private fun PoolWindowCompactIndicator(
    label: String,
    quota: PoolWindowQuota?,
    isDark: Boolean
) {
    val percent = quota?.overallPercentage ?: 0
    val quotaColor = getQuotaBarColor(percent, isDark)

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = 11.sp,
                fontWeight = FontWeight.Medium
            ),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1
        )

        Text(
            text = quota?.let { "$percent%" } ?: "--",
            style = MaterialTheme.typography.labelSmall.copy(
                fontFamily = FontFamily.Monospace,
                fontSize = 12.sp,
                fontWeight = FontWeight.Bold
            ),
            color = if (quota != null) quotaColor else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f),
            maxLines = 1
        )

        StudioCircularGauge(
            percentage = if (quota != null) percent else 0,
            barColor = if (quota != null) quotaColor else Color.Transparent,
            size = 14.dp,
            strokeWidth = 2.dp
        )
    }
}

private fun getQuotaBarColor(percent: Int, isDark: Boolean): Color {
    return StudioThemeColors.quotaColor(percent, isDark)
}

/**
 * 活跃接管账号 UI 展示模型
 */
data class ActiveRelayAccountUiModel(
    val account: AccountInfo,
    val families: List<String> = emptyList(),
    val hostAccountIds: List<String> = emptyList()
)


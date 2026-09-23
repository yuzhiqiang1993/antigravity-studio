package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.outlined.AccountTree
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Info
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
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import com.yuzhiqiang.antigravity.session.domain.model.displayName
import com.yuzhiqiang.antigravity.ui.animation.StudioCircularGauge
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.PoolFamilyQuotaSummary
import com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator
import com.yuzhiqiang.antigravity.ui.presentation.PoolWindowQuota
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard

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
    sessionServingAccounts: Map<String, String> = emptyMap(),
    sessions: List<SessionSummary> = emptyList(),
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
                // 正常桌面窗口：左侧控制中枢、状态微胶囊与配置按钮紧凑平铺在同一行，右侧双轨仪表靠右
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
                            onSelectStrategy = onSelectStrategy
                        )
                        PoolStatus(
                            accounts = accounts,
                            relayConfig = relayConfig,
                            servingAccount = servingAccount,
                            standbyAccounts = standbyAccounts,
                            isRelaying = isRelaying,
                            isPrivacyMode = isPrivacyMode,
                            boundAccountCounts = boundAccountCounts,
                            sessionServingAccounts = sessionServingAccounts,
                            sessions = sessions,
                            snapshots = quotas.values.toList()
                        )
                        PoolSettingsButton(onOpenSettings = onOpenSettings)
                    }

                    PoolQuotaAction(summaries)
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
                            onToggleEnabled = onToggleEnabled,
                            onSelectStrategy = onSelectStrategy,
                            showTitle = availableWidth >= 520.dp
                        )
                        PoolQuotaAction(summaries)
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        PoolStatus(
                            accounts = accounts,
                            relayConfig = relayConfig,
                            servingAccount = servingAccount,
                            standbyAccounts = standbyAccounts,
                            isRelaying = isRelaying,
                            isPrivacyMode = isPrivacyMode,
                            boundAccountCounts = boundAccountCounts,
                            sessionServingAccounts = sessionServingAccounts,
                            sessions = sessions,
                            snapshots = quotas.values.toList()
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

internal data class AssignedSessionUiModel(
    val sessionId: String,
    val title: String,
    val clientSource: String?,
    val accountId: String,
    val accountEmail: String?,
    val updatedAtEpochMillis: Long,
    val isSubagent: Boolean = false
)

/**
 * 调度实时状态微胶囊 (告别裸露悬空文本)
 */
private fun AccountQuotaSnapshot?.effectiveFiveHourRatio(): Int? =
    this?.primaryQuotas()?.firstOrNull()?.percentage ?: this?.models?.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }?.percentage

private fun isSubagentFast(sessionId: String): Boolean {
    if (sessionId.isBlank()) return false
    val userHome = System.getProperty("user.home") ?: ""
    val brainDir = java.io.File(userHome, ".gemini/antigravity/brain/$sessionId")
    if (brainDir.exists()) {
        val transcript = java.io.File(brainDir, ".system_generated/logs/transcript.jsonl")
        if (transcript.exists() && transcript.length() > 0L) {
            try {
                transcript.useLines { lines ->
                    var count = 0
                    for (line in lines) {
                        if (line.contains("reply to your parent") ||
                            line.contains("You are a specialized") ||
                            line.contains("You are an agent") ||
                            line.contains("pipeline coordinator") ||
                            (line.contains("**Task**:") && line.contains("**Additional Context**:"))
                        ) {
                            return true
                        }
                        count++
                        if (count >= 5) break
                    }
                }
            } catch (_: Throwable) {}
        }
    }
    return false
}

/**
 * 调度实时状态微胶囊与详情浮层
 */
@Composable
private fun PoolStatus(
    accounts: List<AccountInfo>,
    relayConfig: AccountPoolRelayConfig,
    servingAccount: AccountInfo?,
    standbyAccounts: List<AccountInfo>,
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    boundAccountCounts: Map<String, Int>,
    sessionServingAccounts: Map<String, String> = emptyMap(),
    sessions: List<SessionSummary> = emptyList(),
    snapshots: List<AccountQuotaSnapshot> = emptyList(),
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val status = MaterialTheme.statusColors

    Box(modifier = modifier, contentAlignment = Alignment.CenterStart) {
        when {
            !relayConfig.enabled -> {
                StatusPill(
                    text = s.accountsPoolDisabledStatus,
                    leadingDotColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                )
            }
            relayConfig.strategy == AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                var showRelayDetails by remember { mutableStateOf(false) }
                val servingEmail = servingAccount?.email?.let {
                    if (isPrivacyMode) AppLog.maskEmail(it) else it
                }

                Box {
                    if (isRelaying && servingEmail != null) {
                        StatusPill(
                            text = "${s.accountsPoolStatusRelaying} · $servingEmail",
                            leadingDotColor = status.success,
                            backgroundColor = status.successContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                            borderColor = status.success.copy(alpha = 0.4f),
                            textColor = status.onSuccessContainer,
                            trailingContent = {
                                Icon(
                                    imageVector = Icons.Default.ArrowDropDown,
                                    contentDescription = null,
                                    modifier = Modifier.size(14.dp),
                                    tint = status.onSuccessContainer
                                )
                            },
                            onClick = { showRelayDetails = true }
                        )
                    } else if (standbyAccounts.isEmpty()) {
                        StatusPill(
                            text = s.accountsPoolNoStandby,
                            leadingDotColor = status.warning,
                            backgroundColor = status.warningContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                            borderColor = status.warning.copy(alpha = 0.45f),
                            textColor = status.onWarningContainer,
                            trailingContent = {
                                Icon(
                                    imageVector = Icons.Default.ArrowDropDown,
                                    contentDescription = null,
                                    modifier = Modifier.size(14.dp),
                                    tint = status.onWarningContainer
                                )
                            },
                            onClick = { showRelayDetails = true }
                        )
                    } else {
                        StatusPill(
                            text = s.accountsPoolStatusRelayStandby,
                            leadingDotColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.8f),
                            trailingContent = {
                                Icon(
                                    imageVector = Icons.Default.ArrowDropDown,
                                    contentDescription = null,
                                    modifier = Modifier.size(14.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            },
                            onClick = { showRelayDetails = true }
                        )
                    }

                    StudioPopover(
                        expanded = showRelayDetails,
                        onDismissRequest = { showRelayDetails = false },
                        modifier = Modifier.width(480.dp)
                    ) {
                        val threshold = if (relayConfig?.enablePreemptiveRelay == true && relayConfig.preemptiveThresholdPercent > 0) {
                            relayConfig.preemptiveThresholdPercent
                        } else {
                            0
                        }
                        RelayDispatchPopoverContent(
                            servingAccount = servingAccount,
                            standbyAccounts = standbyAccounts,
                            summaries = snapshots,
                            isRelaying = isRelaying,
                            isPrivacyMode = isPrivacyMode,
                            threshold = threshold,
                            isDark = isDark
                        )
                    }
                }
            }
            relayConfig.strategy == AccountPoolRelayStrategy.ROUND_ROBIN -> {
                var showRoundRobinDetails by remember { mutableStateOf(false) }

                Box {
                    StatusPill(
                        text = s.accountsPoolStatusRoundRobin,
                        leadingDotColor = MaterialTheme.colorScheme.primary,
                        trailingContent = {
                            Icon(
                                imageVector = Icons.Default.ArrowDropDown,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        },
                        onClick = { showRoundRobinDetails = true }
                    )

                    StudioPopover(
                        expanded = showRoundRobinDetails,
                        onDismissRequest = { showRoundRobinDetails = false },
                        modifier = Modifier.width(480.dp)
                    ) {
                        RoundRobinPoolPopoverContent(
                            accounts = accounts,
                            summaries = snapshots,
                            relayConfig = relayConfig,
                            isPrivacyMode = isPrivacyMode,
                            isDark = isDark
                        )
                    }
                }
            }
            else -> {
                var showBindings by remember { mutableStateOf(false) }

                // 解析已分配会话列表
                val assignedSessions = remember(sessionServingAccounts, accounts, sessions) {
                    if (sessionServingAccounts.isEmpty()) {
                        emptyList()
                    } else {
                        val sessionToAccount = sessionServingAccounts.mapKeys { it.key.substringBeforeLast(':') }
                        val sessionsMap = sessions.associateBy { it.id }
                        sessionToAccount.map { (sessionId, accId) ->
                            val summary = sessionsMap[sessionId]
                            val isSubagent = summary?.isSubagent ?: isSubagentFast(sessionId)
                            val clientSource = summary?.sourceType?.displayName(summary.hostDetail)
                            val title = when {
                                summary != null && summary.title.isNotBlank() && summary.title != sessionId -> summary.title
                                isSubagent -> s.accountsPoolSubagentTitle(sessionId.take(8))
                                else -> sessionId
                            }
                            val account = accounts.firstOrNull { it.id == accId }
                            AssignedSessionUiModel(
                                sessionId = sessionId,
                                title = title,
                                clientSource = clientSource,
                                accountId = accId,
                                accountEmail = account?.email,
                                updatedAtEpochMillis = summary?.updatedAtEpochMillis ?: 0L,
                                isSubagent = isSubagent
                            )
                        }.sortedByDescending { it.updatedAtEpochMillis }
                    }
                }

                val bindingCount = if (assignedSessions.isNotEmpty()) assignedSessions.size else boundAccountCounts.values.sum()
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
                        modifier = Modifier.width(500.dp)
                    ) {
                        SessionIsolationPopoverContent(
                            assignedSessions = assignedSessions,
                            boundAccountCounts = boundAccountCounts,
                            accounts = accounts,
                            bindingCount = bindingCount,
                            isPrivacyMode = isPrivacyMode,
                            isDark = isDark
                        )
                    }
                }
            }
        }
    }
}

/**
 * 主备接力详情浮层内容
 */
@Composable
internal fun RelayDispatchPopoverContent(
    servingAccount: AccountInfo?,
    standbyAccounts: List<AccountInfo>,
    summaries: List<AccountQuotaSnapshot>,
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    threshold: Int,
    isDark: Boolean
) {
    val s = strings()
    val status = MaterialTheme.statusColors

    Column(
        modifier = Modifier.padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        // 头部：标题 + 策略状态徽章
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = s.accountsPoolRelayDetails,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 13.5.sp
                ),
                color = MaterialTheme.colorScheme.onSurface
            )
            Surface(
                shape = RoundedCornerShape(4.dp),
                color = if (isRelaying) status.successContainer.copy(alpha = 0.7f)
                else MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.5f else 0.7f)
            ) {
                Text(
                    text = if (isRelaying) s.accountsPoolRelayingBadge else s.accountsPoolStrategyRelay,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = if (isRelaying) status.onSuccessContainer else MaterialTheme.colorScheme.primary,
                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
        }

        // 区域 1：当前服务账号
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            Text(
                text = s.accountsPoolRelayServingSection,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontWeight = FontWeight.Medium,
                    fontSize = 11.sp
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
            )

            val currentServing = servingAccount
            val servingEmail = currentServing?.email?.let {
                if (isPrivacyMode) AppLog.maskEmail(it) else it
            } ?: s.commonUnknown

            val servingSummary = summaries.firstOrNull { it.accountId == currentServing?.id }
            val servingRatio = servingSummary.effectiveFiveHourRatio()

            Surface(
                shape = RoundedCornerShape(8.dp),
                color = if (isRelaying) status.successContainer.copy(alpha = if (isDark) 0.25f else 0.35f)
                else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                border = BorderStroke(
                    1.dp,
                    if (isRelaying) status.success.copy(alpha = 0.3f)
                    else MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.4f)
                ),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 9.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier.weight(1f, fill = false)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .clip(CircleShape)
                                    .background(if (isRelaying) status.success else MaterialTheme.colorScheme.primary)
                            )
                            Text(
                                text = servingEmail,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 12.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (servingRatio != null) {
                                Surface(
                                    shape = RoundedCornerShape(4.dp),
                                    color = MaterialTheme.colorScheme.surface.copy(alpha = 0.6f),
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                                ) {
                                    Text(
                                        text = s.accountsPoolQuotaRemaining(servingRatio),
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.Medium
                                        ),
                                        color = if (servingRatio <= threshold) status.warning else MaterialTheme.colorScheme.primary,
                                        modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                                    )
                                }
                            }
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = if (isRelaying) status.success.copy(alpha = 0.15f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                            ) {
                                Text(
                                    text = if (isRelaying) s.accountsPoolRelayingBadge else s.accountsPoolPrimaryBadge,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.SemiBold),
                                    color = if (isRelaying) status.success else MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
                                )
                            }
                        }
                    }

                    Text(
                        text = if (isRelaying) s.accountsPoolRelayServingRelayDesc else s.accountsPoolRelayServingHostDesc,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                    )
                }
            }
        }

        // 区域 2：待命备用队列
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = s.accountsPoolRelayStandbySection,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontWeight = FontWeight.Medium,
                        fontSize = 11.sp
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                )
                Text(
                    text = s.accountsPoolRelayStandbyCount(standbyAccounts.size),
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.Normal
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
                )
            }

            if (standbyAccounts.isNotEmpty()) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 200.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    standbyAccounts.forEachIndexed { index, standby ->
                        val standbyEmail = if (isPrivacyMode) AppLog.maskEmail(standby.email) else standby.email
                        val standbySummary = summaries.firstOrNull { it.accountId == standby.id }
                        val standbyRatio = standbySummary.effectiveFiveHourRatio()

                        Surface(
                            shape = RoundedCornerShape(6.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.3f else 0.4f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.35f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    modifier = Modifier.weight(1f, fill = false)
                                ) {
                                    Text(
                                        text = "#${index + 1}",
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.Bold
                                        ),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                                    )
                                    Text(
                                        text = standbyEmail,
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }

                                if (standbyRatio != null) {
                                    Text(
                                        text = s.accountsPoolQuotaRemaining(standbyRatio),
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.Medium
                                        ),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                }
                            }
                        }
                    }
                }
            } else {
                PopoverEmptyBanner(s.accountsPoolRelayNoStandbyDesc, isDark)
            }
        }

        // 底部提示条：触发规则说明
        PopoverTipBar(s.accountsPoolRelayRuleTip(threshold), isDark)
    }
}

/**
 * 负载均衡详情浮层内容
 */
@Composable
internal fun RoundRobinPoolPopoverContent(
    accounts: List<AccountInfo>,
    summaries: List<AccountQuotaSnapshot>,
    relayConfig: AccountPoolRelayConfig?,
    isPrivacyMode: Boolean,
    isDark: Boolean
) {
    val s = strings()
    val healthyMembers = remember(accounts, relayConfig) {
        accounts.filter {
            it.status != AccountStatus.ERROR &&
                it.status != AccountStatus.EXPIRED &&
                (relayConfig == null || !relayConfig.excludedAccountIds.contains(it.id))
        }
    }

    Column(
        modifier = Modifier.padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        // 头部：标题 + 成员计数微徽章
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = s.accountsPoolRoundRobinDetails,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 13.5.sp
                ),
                color = MaterialTheme.colorScheme.onSurface
            )
            Surface(
                shape = RoundedCornerShape(4.dp),
                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.5f else 0.7f)
            ) {
                Text(
                    text = s.accountsPoolRoundRobinMemberCount(healthyMembers.size),
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
        }

        // 成员列表
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            Text(
                text = s.accountsPoolRoundRobinMembersSection,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontWeight = FontWeight.Medium,
                    fontSize = 11.sp
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
            )

            if (healthyMembers.isNotEmpty()) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 240.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    healthyMembers.forEachIndexed { index, member ->
                        val emailLabel = if (isPrivacyMode) AppLog.maskEmail(member.email) else member.email
                        val summary = summaries.firstOrNull { it.accountId == member.id }
                        val ratio = summary.effectiveFiveHourRatio()

                        Surface(
                            shape = RoundedCornerShape(6.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                            border = BorderStroke(
                                1.dp,
                                MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.4f)
                            ),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    modifier = Modifier.weight(1f, fill = false)
                                ) {
                                    Text(
                                        text = "#${index + 1}",
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.Bold
                                        ),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                                    )
                                    Text(
                                        text = emailLabel,
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }

                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    if (ratio != null) {
                                        Text(
                                            text = s.accountsPoolQuotaRemaining(ratio),
                                            style = MaterialTheme.typography.labelSmall.copy(
                                                fontSize = 10.5.sp,
                                                fontWeight = FontWeight.Medium
                                            ),
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.4f else 0.6f)
                                    ) {
                                        Text(
                                            text = s.accountsPoolStatusReady,
                                            style = MaterialTheme.typography.labelSmall.copy(
                                                fontSize = 9.5.sp,
                                                fontWeight = FontWeight.SemiBold
                                            ),
                                            color = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            } else {
                PopoverEmptyBanner(s.accountsPoolRoundRobinNoMembers, isDark)
            }
        }

        // 底部提示条：轮询分摊与冷却说明
        PopoverTipBar(s.accountsPoolRoundRobinRuleTip, isDark)
    }
}

@Composable
private fun PopoverTipBar(text: String, isDark: Boolean) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.35f),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 9.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Icon(
                imageVector = Icons.Outlined.Info,
                contentDescription = null,
                modifier = Modifier.size(13.dp),
                tint = MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
            )
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
            )
        }
    }
}

@Composable
private fun PopoverEmptyBanner(text: String, isDark: Boolean) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.2f else 0.3f),
        modifier = Modifier.fillMaxWidth()
    ) {
        Box(
            modifier = Modifier.padding(vertical = 12.dp, horizontal = 10.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
            )
        }
    }
}

/**
 * 会话隔离详情浮层内容 (500dp 宽度，大气舒展排版)
 */
@Composable
internal fun SessionIsolationPopoverContent(
    assignedSessions: List<AssignedSessionUiModel>,
    boundAccountCounts: Map<String, Int>,
    accounts: List<AccountInfo>,
    bindingCount: Int,
    isPrivacyMode: Boolean,
    isDark: Boolean
) {
    val s = strings()

    Column(
        modifier = Modifier.padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        // 头部：标题 + 总数微徽章
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = s.accountsPoolBindingDetails,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 13.5.sp
                ),
                color = MaterialTheme.colorScheme.onSurface
            )
            Surface(
                shape = RoundedCornerShape(4.dp),
                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.5f else 0.7f)
            ) {
                Text(
                    text = s.accountsPoolBindingAccountCount(bindingCount),
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
        }

        when {
            assignedSessions.isNotEmpty() -> {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    assignedSessions.forEach { item ->
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                            border = BorderStroke(
                                1.dp,
                                MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.4f)
                            ),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Column(
                                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                                verticalArrangement = Arrangement.spacedBy(7.dp)
                            ) {
                                // 第一行：来源客户端微徽章 + 完整会话标题 (整行通栏独占，长标题不截断)
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(7.dp)
                                ) {
                                    if (!item.clientSource.isNullOrBlank()) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.4f else 0.6f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.25f))
                                        ) {
                                            Text(
                                                text = item.clientSource,
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = 10.sp,
                                                    fontWeight = FontWeight.Medium
                                                ),
                                                color = MaterialTheme.colorScheme.primary,
                                                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
                                            )
                                        }
                                    }
                                    if (item.isSubagent) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.3f))
                                        ) {
                                            Text(
                                                text = s.accountsPoolBadgeSubagent,
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = 10.sp,
                                                    fontWeight = FontWeight.SemiBold
                                                ),
                                                color = MaterialTheme.colorScheme.onTertiaryContainer,
                                                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
                                            )
                                        }
                                    }
                                    StudioTooltip(text = item.title) {
                                        Text(
                                            text = item.title,
                                            style = MaterialTheme.typography.bodySmall.copy(
                                                fontWeight = FontWeight.SemiBold,
                                                fontSize = 12.5.sp
                                            ),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            color = MaterialTheme.colorScheme.onSurface,
                                            modifier = Modifier.weight(1f)
                                        )
                                    }
                                }

                                // 第二行：分配目标账号胶囊 (清晰居左，带动作语义)
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    val emailLabel = item.accountEmail?.let {
                                        if (isPrivacyMode) AppLog.maskEmail(it) else it
                                    } ?: s.commonUnknown
                                    Surface(
                                        shape = RoundedCornerShape(12.dp),
                                        color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.45f else 0.6f),
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.3f))
                                    ) {
                                        Row(
                                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.5.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(5.dp)
                                                    .clip(CircleShape)
                                                    .background(MaterialTheme.colorScheme.secondary)
                                            )
                                            Text(
                                                text = s.accountsPoolAssignedToAccount(emailLabel),
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = 10.5.sp,
                                                    fontWeight = FontWeight.Medium
                                                ),
                                                color = MaterialTheme.colorScheme.onSecondaryContainer,
                                                maxLines = 1
                                            )
                                        }
                                    }
                                }

                                // 第三行：等宽会话 ID 代码芯片 + 快捷复制按钮
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.5f else 0.7f),
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))
                                    ) {
                                        Row(
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                                        ) {
                                            Text(
                                                text = "ID: ${item.sessionId}",
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontFamily = FontFamily.Monospace,
                                                    fontSize = 10.5.sp
                                                ),
                                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f),
                                                maxLines = 1
                                            )
                                        }
                                    }

                                    StudioTooltip(text = s.accountsPoolAssignedSessionIdCopied) {
                                        Box(
                                            modifier = Modifier
                                                .size(22.dp)
                                                .clip(RoundedCornerShape(4.dp))
                                                .clickable {
                                                    if (copyToClipboard(item.sessionId)) {
                                                        UiEventBus.showNotice(s.accountsPoolAssignedSessionIdCopied, NoticeKind.SUCCESS)
                                                    }
                                                },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Outlined.ContentCopy,
                                                contentDescription = "Copy ID",
                                                tint = MaterialTheme.colorScheme.primary.copy(alpha = 0.8f),
                                                modifier = Modifier.size(12.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
            boundAccountCounts.isNotEmpty() -> {
                // 兼容仅有账号计数的场景（如老测试用例）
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
            else -> {
                // 精致空状态
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 18.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.AccountTree,
                            contentDescription = null,
                            modifier = Modifier.size(26.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                        )
                        Text(
                            text = s.accountsPoolNoAssignedSessions,
                            style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            text = s.accountsPoolNoAssignedSessionsHint,
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
                        )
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
 * 微型双轨仪表胶囊：高度严格对齐顶栏 28dp 规范，并排展示 Gemini/Claude 健康度圆环与百分比，点击弹出全景大盘
 */
@Composable
private fun PoolQuotaAction(
    summaries: List<PoolFamilyQuotaSummary>,
    modifier: Modifier = Modifier
) {
    var showQuotaDetails by remember { mutableStateOf(false) }
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val s = strings()
    val gemini = summaries.firstOrNull { it.family == "gemini" }?.fiveHour
    val claude = summaries.firstOrNull { it.family == "claude" }?.fiveHour

    val tooltipText = buildString {
        append(s.accountsPoolQuotaOverview)
        val details = mutableListOf<String>()
        if (gemini != null) {
            details.add("Gemini ${gemini.remainingPercentSum}/${gemini.maxPercentSum} (${gemini.overallPercentage}%)")
        }
        if (claude != null) {
            details.add("Claude ${claude.remainingPercentSum}/${claude.maxPercentSum} (${claude.overallPercentage}%)")
        }
        if (details.isNotEmpty()) {
            append(" · ")
            append(details.joinToString(" · "))
        }
    }

    Box(modifier = modifier) {
        StudioTooltip(text = tooltipText) {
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
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    // Gemini 紧凑微指标
                    PoolModelCompactIndicator(
                        label = "Gemini",
                        quota = gemini,
                        accent = if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7),
                        isDark = isDark
                    )

                    // 优雅细分割线
                    Box(
                        modifier = Modifier
                            .width(1.dp)
                            .height(11.dp)
                            .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.5f))
                    )

                    // Claude 紧凑微指标
                    PoolModelCompactIndicator(
                        label = "Claude",
                        quota = claude,
                        accent = if (isDark) Color(0xFFFB923C) else Color(0xFFD97706),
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
            PoolQuotaRunway(summaries)
        }
    }
}

/**
 * 顶栏单模型微指标：品牌彩色点 + 名称 + 百分比 + 环形进度圈
 */
@Composable
private fun PoolModelCompactIndicator(
    label: String,
    quota: PoolWindowQuota?,
    accent: Color,
    isDark: Boolean
) {
    val percent = quota?.overallPercentage ?: 0
    val quotaColor = getQuotaBarColor(percent, isDark)

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        // 品牌微圆点
        Box(
            modifier = Modifier
                .size(5.dp)
                .clip(CircleShape)
                .background(accent)
        )

        // 品牌名
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall.copy(
                fontWeight = FontWeight.SemiBold,
                fontSize = 11.sp
            ),
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.9f),
            maxLines = 1
        )

        // 百分比
        Text(
            text = quota?.let { "$percent%" } ?: "--",
            style = MaterialTheme.typography.labelSmall.copy(
                fontFamily = FontFamily.Monospace,
                fontSize = 11.sp,
                fontWeight = FontWeight.Bold
            ),
            color = if (quota != null) quotaColor else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f),
            maxLines = 1
        )

        // 环形进度圈
        if (quota != null) {
            StudioCircularGauge(
                percentage = percent,
                barColor = quotaColor,
                size = 13.dp,
                strokeWidth = 2.dp
            )
        } else {
            StudioCircularGauge(
                percentage = 0,
                barColor = Color.Transparent,
                size = 13.dp,
                strokeWidth = 2.dp
            )
        }
    }
}

private fun getQuotaBarColor(percent: Int, isDark: Boolean): Color {
    return when {
        percent > 50 -> if (isDark) Color(0xFF34D399) else Color(0xFF10B981) // 翡翠绿
        percent > 20 -> if (isDark) Color(0xFFFBBF24) else Color(0xFFF59E0B) // 琥珀黄
        else -> if (isDark) Color(0xFFF87171) else Color(0xFFEF4444) // 警示红
    }
}

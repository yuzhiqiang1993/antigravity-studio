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
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.domain.model.session.displayName
import com.yuzhiqiang.antigravity.ui.animation.StudioCircularGauge
import com.yuzhiqiang.antigravity.ui.presentation.PoolFamilyQuotaSummary
import com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator
import com.yuzhiqiang.antigravity.ui.presentation.PoolWindowQuota
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import com.yuzhiqiang.antigravity.ui.theme.textColors
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * 账号页调度状态栏：控制中枢、状态微胶囊、按需查看的微型双轨仪表。
 */
@Composable
fun AccountPoolDashboard(
    accounts: List<AccountInfo>,
    quotas: Map<String, AccountQuotaSnapshot>,
    relayConfig: AccountPoolRelayConfig,
    hostAccount: AccountInfo?,
    servingAccount: AccountInfo? = null,
    activeRelayAccounts: List<ActiveRelayAccountUiModel> = emptyList(),
    standbyAccounts: List<AccountInfo> = emptyList(),
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    onOpenSettings: () -> Unit,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectStrategy: ((AccountPoolRelayStrategy) -> Unit)? = null,
    onUpdateCandidateMinPercent: ((Int) -> Unit)? = null,
    boundAccountCounts: Map<String, Int> = emptyMap(),
    sessionServingAccounts: Map<String, String> = emptyMap(),
    sessions: List<SessionSummary> = emptyList(),
    activeSessionIds: Set<String> = emptySet(),
    resolveParentSessionId: (String?) -> String? = { null },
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
                            activeRelayAccounts = activeRelayAccounts,
                            standbyAccounts = standbyAccounts,
                            isRelaying = isRelaying,
                            isPrivacyMode = isPrivacyMode,
                            boundAccountCounts = boundAccountCounts,
                            sessionServingAccounts = sessionServingAccounts,
                            sessions = sessions,
                            snapshots = quotas.values.toList(),
                            activeSessionIds = activeSessionIds,
                            resolveParentSessionId = resolveParentSessionId
                        )
                        PoolThresholdBadge(
                            relayConfig = relayConfig,
                            onUpdateCandidateMinPercent = onUpdateCandidateMinPercent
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
                            activeRelayAccounts = activeRelayAccounts,
                            standbyAccounts = standbyAccounts,
                            isRelaying = isRelaying,
                            isPrivacyMode = isPrivacyMode,
                            boundAccountCounts = boundAccountCounts,
                            sessionServingAccounts = sessionServingAccounts,
                            sessions = sessions,
                            snapshots = quotas.values.toList(),
                            activeSessionIds = activeSessionIds,
                            resolveParentSessionId = resolveParentSessionId
                        )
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
    showTitle: Boolean = true
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val strategyName = when (relayConfig.strategy) {
        AccountPoolRelayStrategy.RESET_FIRST -> s.accountsPoolStrategyResetFirst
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
            horizontalArrangement = Arrangement.spacedBy(6.dp)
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
                    modifier = Modifier.size(14.dp)
                )
            }
            Text(
                text = if (showTitle) s.accountsAggregatePoolTitle else s.accountsAggregatePoolShortTitle,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 12.sp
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
                        text = s.accountsPoolThresholdBadge(relayConfig.candidateMinPercent),
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 12.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1
                    )
                    if (onUpdateCandidateMinPercent != null) {
                        Icon(
                            imageVector = Icons.Default.ArrowDropDown,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(14.dp)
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

internal data class AssignedSessionUiModel(
    val sessionId: String,
    val title: String,
    val clientSource: String?,
    val accountId: String,
    val accountEmail: String?,
    val updatedAtEpochMillis: Long,
    val isSubagent: Boolean = false
)


private suspend fun isSubagentFast(sessionId: String, platform: DesktopPlatform): Boolean {
    // sessionId 来自外部请求；不得让路径分隔符穿出会话目录。
    if (sessionId.isBlank() || sessionId == "." || sessionId == ".." || sessionId.any { it == '/' || it == '\\' }) return false
    val transcript = "${platform.environment.userHome}/.gemini/antigravity/brain/$sessionId/.system_generated/logs/transcript.jsonl"
    return try {
        platform.readFirstLines(transcript, 5).any { line ->
            line.contains("reply to your parent") ||
                line.contains("You are a specialized") ||
                line.contains("You are an agent") ||
                line.contains("pipeline coordinator") ||
                (line.contains("**Task**:") && line.contains("**Additional Context**:"))
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        AppLog.w("AccountPoolDashboard", e) { "读取会话来源标记失败" }
        false
    }
}

/**
 * 调度实时状态微胶囊与详情浮层
 */
@Composable
private fun PoolStatus(
    accounts: List<AccountInfo>,
    relayConfig: AccountPoolRelayConfig,
    servingAccount: AccountInfo?,
    activeRelayAccounts: List<ActiveRelayAccountUiModel> = emptyList(),
    standbyAccounts: List<AccountInfo>,
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    boundAccountCounts: Map<String, Int>,
    sessionServingAccounts: Map<String, String> = emptyMap(),
    sessions: List<SessionSummary> = emptyList(),
    snapshots: List<AccountQuotaSnapshot> = emptyList(),
    activeSessionIds: Set<String> = emptySet(),
    resolveParentSessionId: (String?) -> String? = { null },
    modifier: Modifier = Modifier
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val status = MaterialTheme.statusColors

    val effectiveActiveRelays = if (activeRelayAccounts.isNotEmpty()) {
        activeRelayAccounts
    } else {
        listOfNotNull(servingAccount?.let { ActiveRelayAccountUiModel(it, listOf("gemini")) })
    }
    val relayCount = effectiveActiveRelays.size
    val primaryServingEmail = effectiveActiveRelays.firstOrNull()?.account?.email?.let {
        if (isPrivacyMode) AppLog.maskEmail(it) else it
    }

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

                Box {
                    if (isRelaying && effectiveActiveRelays.isNotEmpty()) {
                        val pillText = if (relayCount > 1) {
                            s.accountsPoolStatusRelayingMulti(relayCount)
                        } else {
                            "${s.accountsPoolStatusRelaying} · $primaryServingEmail"
                        }
                        StatusPill(
                            text = pillText,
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
                        val threshold = if (relayConfig.enablePreemptiveRelay && relayConfig.preemptiveThresholdPercent > 0) {
                            relayConfig.preemptiveThresholdPercent
                        } else {
                            0
                        }
                        RelayDispatchPopoverContent(
                            servingAccount = servingAccount,
                            activeRelayAccounts = effectiveActiveRelays,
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
            relayConfig.strategy == AccountPoolRelayStrategy.RESET_FIRST -> {
                var showRelayDetails by remember { mutableStateOf(false) }

                Box {
                    if (isRelaying && effectiveActiveRelays.isNotEmpty()) {
                        val pillText = if (relayCount > 1) {
                            "${s.accountsPoolStatusResetRelaying} · $relayCount"
                        } else {
                            "${s.accountsPoolStatusResetRelaying} · $primaryServingEmail"
                        }
                        StatusPill(
                            text = pillText,
                            leadingDotColor = status.warning,
                            backgroundColor = status.warningContainer.copy(alpha = if (isDark) 0.45f else 0.65f),
                            borderColor = status.warning.copy(alpha = 0.4f),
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
                        val topStandbyEmail = standbyAccounts.firstOrNull()?.email?.let {
                            if (isPrivacyMode) AppLog.maskEmail(it) else it
                        }
                        val standbyText = if (topStandbyEmail != null) {
                            "${s.accountsPoolStatusResetStandby} · $topStandbyEmail"
                        } else {
                            s.accountsPoolStatusResetStandby
                        }
                        StatusPill(
                            text = standbyText,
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
                        val threshold = if (relayConfig.enablePreemptiveRelay && relayConfig.preemptiveThresholdPercent > 0) {
                            relayConfig.preemptiveThresholdPercent
                        } else {
                            0
                        }
                        RelayDispatchPopoverContent(
                            servingAccount = servingAccount,
                            activeRelayAccounts = effectiveActiveRelays,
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

                // 解析已分配会话列表（仅保留活跃会话，过滤子代理）
                var assignedSessions by remember { mutableStateOf<List<AssignedSessionUiModel>>(emptyList()) }
                LaunchedEffect(sessionServingAccounts, accounts, sessions, activeSessionIds, platform) {
                    assignedSessions = withContext(Dispatchers.IO) {
                        if (sessionServingAccounts.isEmpty()) {
                            emptyList()
                        } else {
                            val sessionToAccount = sessionServingAccounts.mapKeys { it.key.substringBeforeLast(':') }
                            val sessionsMap = sessions.associateBy { it.id }
                            sessionToAccount.mapNotNull { (sessionId, accId) ->
                                if (sessionId.isBlank() ||
                                    sessionId.equals("default_session", ignoreCase = true) ||
                                    sessionId.equals("Antigravity 2.0", ignoreCase = true) ||
                                    sessionId.equals("VS Code", ignoreCase = true) ||
                                    sessionId.equals("VS Code Extension", ignoreCase = true) ||
                                    sessionId.equals("CLI", ignoreCase = true)
                                ) {
                                    return@mapNotNull null
                                }
                                val summary = sessionsMap[sessionId]
                                // 三层子代理检测（任一命中即过滤）：
                                // 1.会话元数据标记 2.transcript特征匹配 3.父子关系数据库查表（终极兜底）
                                val isSubagent = (summary?.isSubagent == true)
                                    || isSubagentFast(sessionId, platform)
                                    || resolveParentSessionId(sessionId) != null
                                // 与会话管理列表保持一致：子代理会话不独立展示
                                if (isSubagent) return@mapNotNull null
                                // 仅保留有活跃请求的会话（自身活跃，或其派生的子会话处于活跃状态）
                                val isSessionActive = sessionId in activeSessionIds || activeSessionIds.any {
                                    resolveParentSessionId(it) == sessionId
                                }
                                if (!isSessionActive) return@mapNotNull null
                                val clientSource = summary?.sourceType?.displayName(summary.hostDetail)
                                val title = when {
                                    summary != null && summary.title.isNotBlank() && summary.title != sessionId -> summary.title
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
                                    isSubagent = false
                                )
                            }.sortedByDescending { it.updatedAtEpochMillis }
                        }
                    }
                }

                val bindingCount = assignedSessions.size
                Box {
                    StatusPill(
                        text = s.accountsPoolBindingCount(bindingCount),
                        leadingDotColor = AppTokens.Brand.extension,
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

// 浮层内容已抽取至 AccountPoolPopovers.kt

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
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            if (leadingDotColor != null) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(leadingDotColor)
                )
            }
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 12.sp,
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
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    // Gemini 紧凑微指标
                    PoolModelCompactIndicator(
                        label = "Gemini",
                        quota = gemini,
                        accent = AppTokens.Brand.gemini.accent,
                        isDark = isDark
                    )

                    // 优雅细分割线
                    Box(
                        modifier = Modifier
                            .width(1.dp)
                            .height(12.dp)
                            .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.5f))
                    )

                    // Claude 紧凑微指标
                    PoolModelCompactIndicator(
                        label = "Claude",
                        quota = claude,
                        accent = AppTokens.Brand.claude.accent,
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
                .size(6.dp)
                .clip(CircleShape)
                .background(accent)
        )

        // 品牌名
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall.copy(
                fontWeight = FontWeight.SemiBold,
                fontSize = 12.sp
            ),
            color = MaterialTheme.textColors.primary,
            maxLines = 1
        )

        // 百分比
        Text(
            text = quota?.let { "$percent%" } ?: "--",
            style = MaterialTheme.typography.labelSmall.copy(
                fontFamily = FontFamily.Monospace,
                fontSize = 12.sp,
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
                size = 16.dp,
                strokeWidth = 2.dp
            )
        } else {
            StudioCircularGauge(
                percentage = 0,
                barColor = Color.Transparent,
                size = 16.dp,
                strokeWidth = 2.dp
            )
        }
    }
}

private fun getQuotaBarColor(percent: Int, isDark: Boolean): Color {
    return StudioThemeColors.quotaColor(percent, isDark)
}

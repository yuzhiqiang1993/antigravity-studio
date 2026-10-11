package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.automirrored.outlined.HelpOutline
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.animation.StudioDialog as Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.ui.presentation.AccountPoolMembership
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.components.StudioTooltipDefaults
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource

// 子组件与辅助类已抽取至 AccountPoolRelayDialogComponents.kt

/**
 * 智能切号与自动接力配置对话框（严格遵循 Antigravity Studio 桌面端弹窗排版规范）
 */
@Composable
fun AccountPoolRelayConfigDialog(
    config: AccountPoolRelayConfig,
    accounts: List<AccountInfo>,
    hostAccounts: List<AccountInfo> = emptyList(),
    servingAccountId: String? = null,
    hostServingAccounts: Map<String, String> = emptyMap(),
    topRelayAccounts: List<AccountInfo> = emptyList(),
    ideActiveEmail: String? = null,
    appCliActiveEmail: String? = null,
    quotas: Map<String, AccountQuotaSnapshot> = emptyMap(),
    isPrivacyMode: Boolean = false,
    onSave: (AccountPoolRelayConfig) -> Unit,
    onDismiss: () -> Unit
) {
    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        AccountPoolRelayPanel(
            config = config,
            accounts = accounts,
            hostAccounts = hostAccounts,
            servingAccountId = servingAccountId,
            hostServingAccounts = hostServingAccounts,
            topRelayAccounts = topRelayAccounts,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            quotas = quotas,
            isPrivacyMode = isPrivacyMode,
            onSave = onSave,
            onDismiss = onDismiss
        )
    }
}

/**
 * 弹窗内容主体：与窗口容器解耦，便于预览与快照自检。
 */
@Composable
internal fun AccountPoolRelayPanel(
    config: AccountPoolRelayConfig,
    accounts: List<AccountInfo>,
    hostAccounts: List<AccountInfo> = emptyList(),
    servingAccountId: String? = null,
    hostServingAccounts: Map<String, String> = emptyMap(),
    topRelayAccounts: List<AccountInfo> = emptyList(),
    ideActiveEmail: String? = null,
    appCliActiveEmail: String? = null,
    quotas: Map<String, AccountQuotaSnapshot> = emptyMap(),
    isPrivacyMode: Boolean = false,
    onSave: (AccountPoolRelayConfig) -> Unit,
    onDismiss: () -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    var strategy by remember { mutableStateOf(config.strategy) }
    var candidateMinPercent by remember { mutableStateOf(config.effectiveCandidateMinPercent) }
    var excludedIds by remember { mutableStateOf(config.excludedAccountIds.toSet()) }
    var searchQuery by remember { mutableStateOf("") }
    var filterOnlyClaudeAvailable by remember { mutableStateOf(false) }
    var selectedTag by remember { mutableStateOf<String?>(null) }

    // 宿主账号防御性回退，确保即使调用方未传 hostAccounts 也能从上下文解析 (G2)
    val effectiveHostAccounts = remember(hostAccounts, accounts, ideActiveEmail, appCliActiveEmail) {
        if (hostAccounts.isNotEmpty()) {
            hostAccounts
        } else {
            val list = mutableListOf<AccountInfo>()
            if (!ideActiveEmail.isNullOrBlank()) {
                accounts.firstOrNull { it.email.equals(ideActiveEmail, ignoreCase = true) }?.let { list.add(it) }
            }
            val appCliAccount = if (!appCliActiveEmail.isNullOrBlank()) {
                accounts.firstOrNull { it.email.equals(appCliActiveEmail, ignoreCase = true) }
            } else {
                accounts.firstOrNull { it.isActive }
            }
            if (appCliAccount != null) {
                list.add(appCliAccount)
            }
            if (list.isEmpty() && accounts.isNotEmpty()) {
                list.add(accounts.first())
            }
            list.distinctBy { it.id }
        }
    }

    val hostIds = remember(effectiveHostAccounts) { effectiveHostAccounts.map { it.id }.toSet() }
    val candidateAccounts = remember(accounts, hostIds) {
        accounts.filter { !hostIds.contains(it.id) }
    }

    val candidateTags = remember(candidateAccounts) {
        candidateAccounts.flatMap { it.tags }.distinct()
    }
    val candidateTagCounts = remember(candidateAccounts) {
        candidateAccounts.flatMap { it.tags }.groupingBy { it }.eachCount()
    }

    val hasScreenedClaude = remember(candidateAccounts) {
        candidateAccounts.any { it.claudeStatus != ClaudeStatus.UNTESTED }
    }
    val availableClaudeCount = remember(candidateAccounts) {
        candidateAccounts.count { it.claudeStatus == ClaudeStatus.AVAILABLE }
    }

    val servingIds = remember(servingAccountId, hostServingAccounts) {
        val set = mutableSetOf<String>()
        if (servingAccountId != null) set.add(servingAccountId)
        set.addAll(hostServingAccounts.values)
        set
    }


    // 搜索过滤、Tag 标签与 Claude 可用性快捷筛选
    val filteredCandidates = remember(candidateAccounts, searchQuery, filterOnlyClaudeAvailable, selectedTag) {
        var baseList = if (filterOnlyClaudeAvailable) {
            candidateAccounts.filter { it.claudeStatus == ClaudeStatus.AVAILABLE }
        } else {
            candidateAccounts
        }
        if (!selectedTag.isNullOrBlank()) {
            baseList = baseList.filter { it.tags.contains(selectedTag) }
        }
        if (searchQuery.isBlank()) {
            baseList
        } else {
            baseList.filter { acc -> acc.matchesSearchQuery(searchQuery) }
        }
    }

    val isFiltered = searchQuery.isNotBlank() || filterOnlyClaudeAvailable || selectedTag != null
    val targetCandidates = if (isFiltered) filteredCandidates else candidateAccounts
    // 凭据失效账号自动退出账号池，全选/取消全选都跳过它们，避免写入无意义的排除配置
    val toggleableCandidateIds = remember(targetCandidates, quotas) {
        targetCandidates.filterNot { isTokenInvalid(it, quotas) }.map { it.id }.toSet()
    }
    val selectedCandidateCount = remember(candidateAccounts, excludedIds, quotas) {
        candidateAccounts.count { AccountPoolMembership.isMember(it, quotas[it.id], excludedIds) }
    }

    // 计算单一待命首选：优先对齐引擎 topRelayAccounts，且优先挑选满足候选门槛的账号；全池均不足时自适应退守
    val includedCandidates = remember(candidateAccounts, excludedIds, quotas) {
        candidateAccounts.filter { AccountPoolMembership.isMember(it, quotas[it.id], excludedIds) }
    }
    val standbyOrderedIds = remember(includedCandidates, quotas, servingIds, topRelayAccounts, candidateMinPercent) {
        val eligible = includedCandidates.filter { acc ->
            !servingIds.contains(acc.id) &&
                !isTokenInvalid(acc, quotas) &&
                isAccountAvailable(acc, quotas)
        }
        val healthy = eligible.filter { acc ->
            val minPct = getAccountMinPercent(acc, quotas)
            minPct == null || minPct > candidateMinPercent
        }
        val targetPool = if (healthy.isNotEmpty()) healthy else eligible
        val engineRankMap = topRelayAccounts.mapIndexed { idx, acc -> acc.id to idx }.toMap()
        targetPool
            .sortedWith { a, b ->
                val rankA = engineRankMap[a.id] ?: Int.MAX_VALUE
                val rankB = engineRankMap[b.id] ?: Int.MAX_VALUE
                if (rankA != rankB) {
                    rankA.compareTo(rankB)
                } else {
                    val aWeekly = getAccountWeeklyPercent(a, quotas) ?: 100
                    val bWeekly = getAccountWeeklyPercent(b, quotas) ?: 100
                    if (aWeekly != bWeekly) {
                        bWeekly.compareTo(aWeekly)
                    } else {
                        val a5h = getAccountFiveHourPercent(a, quotas) ?: 100
                        val b5h = getAccountFiveHourPercent(b, quotas) ?: 100
                        b5h.compareTo(a5h)
                    }
                }
            }
            .map { it.id }
    }
    val primaryStandbyId = standbyOrderedIds.firstOrNull()

    StudioDialogSurface(
            modifier = Modifier
                .widthIn(min = 780.dp, max = 920.dp)
                .heightIn(min = 600.dp, max = 840.dp)
                .fillMaxWidth(0.92f)
                .fillMaxHeight(0.88f)
                .padding(16.dp),
            shape = RoundedCornerShape(24.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(horizontal = 22.dp, vertical = 16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                // 1. 顶部 Header (总开关与状态一体化 G1)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier
                            .weight(1f, fill = false)
                            .padding(end = 16.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(34.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.6f else 0.8f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(20.dp)
                            )
                        }
                        Column(
                            verticalArrangement = Arrangement.spacedBy(2.dp),
                            modifier = Modifier.weight(1f, fill = false)
                        ) {
                            Text(
                                text = s.relayDialogTitle,
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 18.sp
                                ),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Text(
                                text = s.relayDialogSubtitle,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    // 右侧：关闭按钮
                    IconButton(onClick = onDismiss, modifier = Modifier.size(32.dp)) {
                        Icon(
                            imageVector = Icons.Outlined.Close,
                            contentDescription = s.commonClose,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))

                // 2. 调度策略与换号规则面板
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.16f else 0.25f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.22f else 0.35f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    // 调度策略与换号规则表单（定宽标签 + 紧凑预设胶囊）
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                            // 行 1: 调度策略胶囊组（左）+ 换号桌面通知开关（右）
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    modifier = Modifier
                                        .weight(1f, fill = false)
                                        .padding(end = 12.dp)
                                ) {
                                    Text(
                                        text = s.relayDialogStrategyLabel,
                                        style = MaterialTheme.typography.bodyMedium.copy(
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 12.sp
                                        )
                                    )
                                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        listOf(
                                            Triple(AccountPoolRelayStrategy.FAILOVER_RELAY, s.relayDialogStrategyFailover, s.relayDialogStrategyFailoverTooltip),
                                            Triple(AccountPoolRelayStrategy.RESET_FIRST, s.relayDialogStrategyResetFirst, s.relayDialogStrategyResetFirstTooltip),
                                            Triple(AccountPoolRelayStrategy.STICKY_SESSION, s.relayDialogStrategySticky, s.relayDialogStrategyStickyTooltip),
                                            Triple(AccountPoolRelayStrategy.ROUND_ROBIN, s.relayDialogStrategyRoundRobin, s.relayDialogStrategyRoundRobinTooltip)
                                        ).forEach { (st, label, tooltipText) ->
                                            RelayPresetChip(
                                                selected = strategy == st,
                                                label = label,
                                                tooltip = tooltipText,
                                                isRecommended = st == AccountPoolRelayStrategy.FAILOVER_RELAY || st == AccountPoolRelayStrategy.RESET_FIRST,
                                                onClick = { strategy = st }
                                            )
                                        }
                                    }
                                }

                                var showThresholdMenu by remember { mutableStateOf(false) }
                                StudioTooltip(text = s.relayDialogCandidateThresholdTooltip) {
                                    Box {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .clickable { showThresholdMenu = true }
                                                .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f))
                                                .border(
                                                    1.dp,
                                                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.45f),
                                                    RoundedCornerShape(6.dp)
                                                )
                                                .padding(horizontal = 8.dp, vertical = 4.dp)
                                        ) {
                                            Text(
                                                text = s.accountsPoolThresholdPrefix,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.Medium,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant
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
                                                        text = "$candidateMinPercent%",
                                                        fontSize = 12.sp,
                                                        fontWeight = FontWeight.Bold,
                                                        color = status.onWarningContainer
                                                    )
                                                    Icon(
                                                        imageVector = Icons.Default.ArrowDropDown,
                                                        contentDescription = null,
                                                        modifier = Modifier.size(14.dp),
                                                        tint = status.onWarningContainer
                                                    )
                                                }
                                            }
                                            if (s.accountsPoolThresholdSuffix.isNotBlank()) {
                                                Text(
                                                    text = s.accountsPoolThresholdSuffix,
                                                    fontSize = 12.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                                )
                                            }
                                        }

                                        StudioDropdownMenu(
                                            expanded = showThresholdMenu,
                                            onDismissRequest = { showThresholdMenu = false }
                                        ) {
                                            AccountPoolRelayConfig.PRESET_CANDIDATE_MIN_PERCENTS.forEach { pct ->
                                                StudioDropdownMenuItem(
                                                    text = "$pct%${if (pct == AccountPoolRelayConfig.DEFAULT_CANDIDATE_MIN_PERCENT) " (${s.accountsPoolThresholdDefaultSuffix})" else ""}",
                                                    isSelected = candidateMinPercent == pct,
                                                    showCheckSlot = true,
                                                    onClick = {
                                                        candidateMinPercent = pct
                                                        showThresholdMenu = false
                                                    }
                                                )
                                            }
                                        }
                                    }
                                }
                            }

                            // 动态策略选号机制说明（单行紧凑摘要 + 规则说明浮层）
                            Surface(
                                shape = RoundedCornerShape(6.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.20f else 0.35f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.15f else 0.25f)),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Info,
                                        contentDescription = null,
                                        modifier = Modifier.size(13.dp),
                                        tint = MaterialTheme.colorScheme.primary.copy(alpha = 0.9f)
                                    )
                                    Text(
                                        text = s.strategySelectionLogicSummary(strategy),
                                        fontSize = 11.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )

                                    // 悬停气泡查看详细调度规则
                                    StudioTooltip(
                                        maxWidth = StudioTooltipDefaults.WideMaxWidth,
                                        tooltip = {
                                            Column(
                                                modifier = Modifier.padding(vertical = 2.dp),
                                                verticalArrangement = Arrangement.spacedBy(5.dp)
                                            ) {
                                                Text(
                                                    text = s.strategySelectionLogicTitle(strategy),
                                                    style = MaterialTheme.typography.labelMedium.copy(
                                                        fontWeight = FontWeight.Bold,
                                                        fontSize = 12.sp
                                                    ),
                                                    color = MaterialTheme.colorScheme.inverseOnSurface
                                                )
                                                Column(
                                                    verticalArrangement = Arrangement.spacedBy(3.dp),
                                                    modifier = Modifier.padding(top = 1.dp)
                                                ) {
                                                    s.strategySelectionLogicRules(strategy).forEach { (label, detail) ->
                                                        Row(
                                                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                                                            verticalAlignment = Alignment.Top
                                                        ) {
                                                            Text(
                                                                text = "•",
                                                                fontSize = 11.sp,
                                                                fontWeight = FontWeight.Bold,
                                                                color = MaterialTheme.colorScheme.inversePrimary
                                                            )
                                                            Text(
                                                                text = "$label：$detail",
                                                                fontSize = 11.sp,
                                                                color = MaterialTheme.colorScheme.inverseOnSurface.copy(alpha = 0.92f),
                                                                lineHeight = 15.sp
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(4.dp))
                                                .padding(horizontal = 4.dp, vertical = 2.dp)
                                        ) {
                                            Text(
                                                text = s.relayDialogStrategyRulesHelp,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.Medium,
                                                color = MaterialTheme.colorScheme.primary
                                            )
                                            Icon(
                                                imageVector = Icons.AutoMirrored.Outlined.HelpOutline,
                                                contentDescription = null,
                                                modifier = Modifier.size(12.dp),
                                                tint = MaterialTheme.colorScheme.primary
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }

                // 4. 中间备用账号候选池 (G4, G6, G7 - 自适应撑满全部可用剩余空间)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    // Toolbar 行
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = s.relayDialogCandidateSectionTitle,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 14.sp
                                )
                            )
                            Surface(
                                shape = RoundedCornerShape(6.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.4f else 0.6f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))
                            ) {
                                Text(
                                    text = s.relayDialogCandidateCount(selectedCandidateCount, candidateAccounts.size),
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                )
                            }
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (hasScreenedClaude) {
                                val chipLabel = if (availableClaudeCount > 0) {
                                    "${s.relayDialogFilterClaudeAvailable} ($availableClaudeCount)"
                                } else {
                                    s.relayDialogFilterClaudeAvailable
                                }
                                RelayFilterChip(
                                    label = chipLabel,
                                    selected = filterOnlyClaudeAvailable,
                                    onClick = { filterOnlyClaudeAvailable = !filterOnlyClaudeAvailable },
                                    isDark = isDark,
                                    tooltip = s.relayDialogFilterClaudeAvailableTooltip,
                                    leadingIcon = {
                                        Icon(
                                            painter = painterResource(Res.drawable.ic_claude),
                                            contentDescription = null,
                                            modifier = Modifier.size(14.dp),
                                            tint = Color.Unspecified
                                        )
                                    }
                                )
                            }

                            RelayToolbarButton(
                                label = s.relayDialogSelectAll,
                                onClick = {
                                    excludedIds = excludedIds - toggleableCandidateIds
                                },
                                isDark = isDark
                            )

                            RelayToolbarButton(
                                label = s.relayDialogDeselectAll,
                                onClick = {
                                    excludedIds = excludedIds + toggleableCandidateIds
                                },
                                isDark = isDark
                            )

                            RelaySearchField(
                                value = searchQuery,
                                onValueChange = { searchQuery = it },
                                placeholder = s.relayDialogSearchPlaceholder,
                                isDark = isDark,
                                modifier = Modifier
                                    .width(180.dp)
                                    .height(28.dp)
                            )
                        }
                    }

                    // 5. 候选池 Tag 标签快速筛选栏
                    if (candidateTags.isNotEmpty()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Text(
                                text = s.accountsTagSection + ":",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                fontWeight = FontWeight.Medium
                            )

                            RelayFilterChip(
                                label = "${s.accountsTagAll} (${candidateAccounts.size})",
                                selected = selectedTag == null,
                                onClick = { selectedTag = null },
                                isDark = isDark
                            )

                            candidateTags.forEach { tag ->
                                val count = candidateTagCounts[tag] ?: 0
                                RelayFilterChip(
                                    label = "$tag ($count)",
                                    selected = selectedTag == tag,
                                    onClick = {
                                        selectedTag = if (selectedTag == tag) null else tag
                                    },
                                    isDark = isDark
                                )
                            }
                        }
                    }

                    // 空候选安全防御警示 (G7)
                    if (config.enabled && selectedCandidateCount == 0) {
                        val status = MaterialTheme.statusColors
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = status.warningContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
                            border = BorderStroke(1.dp, status.warning.copy(alpha = if (isDark) 0.5f else 0.4f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.WarningAmber,
                                    contentDescription = null,
                                    tint = status.warning,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = s.relayDialogEmptyCandidateWarning,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = status.onWarningContainer
                                )
                            }
                        }
                    }

                    // 独立固定视口与内部滚动条 (G6)
                    val candidateScrollState = rememberScrollState()
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.15f else 0.22f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.20f else 0.35f)),
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f)
                    ) {
                        if (candidateAccounts.isEmpty()) {
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(20.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = s.relayDialogCandidateEmptyList,
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        } else if (filteredCandidates.isEmpty()) {
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(20.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                val emptyMsg = when {
                                    filterOnlyClaudeAvailable && searchQuery.isBlank() && selectedTag == null -> s.relayDialogEmptyClaudeAvailable
                                    selectedTag != null && searchQuery.isBlank() -> s.relayDialogEmptyTagCandidate
                                    else -> s.relayDialogCandidateEmptySearch
                                }
                                Text(
                                    text = emptyMsg,
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        } else {
                            Column(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .verticalScroll(candidateScrollState)
                                    .padding(horizontal = 8.dp, vertical = 4.dp)
                            ) {
                                val hasSufficientCandidate = remember(includedCandidates, quotas, candidateMinPercent) {
                                    includedCandidates.any { acc ->
                                        val p = getAccountMinPercent(acc, quotas)
                                        p == null || p > candidateMinPercent
                                    }
                                }
                                filteredCandidates.forEachIndexed { index, acc ->
                                    // 凭据失效账号自动退出账号池：勾选框强制呈现为未选中且不可操作
                                    val isIncluded = AccountPoolMembership.isMember(acc, quotas[acc.id], excludedIds)
                                    val isCurrentServing = servingIds.contains(acc.id)
                                    val tokenInvalid = isTokenInvalid(acc, quotas)
                                    val minPct = getAccountMinPercent(acc, quotas)
                                    val isExhausted = minPct != null && (if (hasSufficientCandidate) minPct <= candidateMinPercent else minPct <= 0)

                                    val rank = when {
                                        tokenInvalid -> StandbyRank.INVALID_TOKEN
                                        isCurrentServing -> StandbyRank.SERVING
                                        !isIncluded -> StandbyRank.EXCLUDED
                                        isExhausted -> StandbyRank.LOW_QUOTA
                                        acc.id == primaryStandbyId -> StandbyRank.PRIMARY
                                        else -> StandbyRank.STANDBY
                                    }

                                    CandidateAccountRow(
                                        account = acc,
                                        quotas = quotas,
                                        isPrivacyMode = isPrivacyMode,
                                        isIncluded = isIncluded,
                                        isCurrentServing = isCurrentServing,
                                        standbyRank = rank,
                                        strategy = strategy,
                                        isTokenInvalid = tokenInvalid,
                                        onToggleIncluded = { checked ->
                                            excludedIds = if (checked) excludedIds - acc.id else excludedIds + acc.id
                                        },
                                        isDark = isDark,
                                        s = s,
                                        onSelectTag = { tag ->
                                            selectedTag = if (selectedTag == tag) null else tag
                                        }
                                    )
                                    if (index < filteredCandidates.size - 1) {
                                        HorizontalDivider(
                                            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.15f),
                                            modifier = Modifier.padding(horizontal = 6.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

                // 5. 底部固定操作栏
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.End),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    TextButton(onClick = onDismiss) {
                        Text(s.commonCancel, fontSize = 12.sp)
                    }

                    Button(
                        onClick = {
                            onSave(
                                config.copy(
                                    strategy = strategy,
                                    excludedAccountIds = excludedIds.toList(),
                                    candidateMinPercent = candidateMinPercent
                                )
                            )
                            onDismiss()
                        },
                        shape = RoundedCornerShape(8.dp),
                        contentPadding = PaddingValues(horizontal = 18.dp, vertical = 0.dp),
                        modifier = Modifier.height(34.dp)
                    ) {
                        Text(s.commonSave, fontSize = 12.sp, fontWeight = FontWeight.Bold)
                    }
                }
            }
        }
}

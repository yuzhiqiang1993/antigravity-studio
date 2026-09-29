package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.VisibilityThreshold
import androidx.compose.animation.core.spring
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.unit.IntOffset
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.AccountCardActions
import com.yuzhiqiang.antigravity.ui.components.AccountCardState
import com.yuzhiqiang.antigravity.ui.components.ActiveRelayAccountUiModel
import com.yuzhiqiang.antigravity.ui.presentation.AccountDisplaySorter
import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.AccountPoolDashboard
import com.yuzhiqiang.antigravity.ui.components.PageHeader
import com.yuzhiqiang.antigravity.ui.components.StudioAccountCard
import com.yuzhiqiang.antigravity.ui.components.StudioGlassSurface
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioSearchField
import com.yuzhiqiang.antigravity.ui.components.StudioTextField
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.dialogs.AccountSwitchDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AccountProxyConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AddAccountDialog
import com.yuzhiqiang.antigravity.ui.dialogs.QuotaRefreshConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AccountPoolRelayConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.ClaudeScreeningDialog
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.HostViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.BadgeStyle
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.quotaColors
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard

import java.io.File

private enum class AccountsViewMode {
    GRID,
    LIST
}

enum class AccountsSortMode {
    DEFAULT,
    CLAUDE_PRIORITY,
    GEMINI_FIVE_HOUR_QUOTA_DESC,
    GEMINI_WEEKLY_QUOTA_DESC,
    GEMINI_FIVE_HOUR_RESET_ASC,
    GEMINI_WEEKLY_RESET_ASC,
    CLAUDE_AVAILABILITY,
    EMAIL_ASC;

    val defaultDirection: AccountsSortDirection
        get() = when (this) {
            DEFAULT, CLAUDE_PRIORITY,
            GEMINI_FIVE_HOUR_QUOTA_DESC, GEMINI_WEEKLY_QUOTA_DESC -> AccountsSortDirection.DESC
            else -> AccountsSortDirection.ASC
        }
}

enum class AccountsSortDirection {
    ASC,
    DESC;

    val opposite: AccountsSortDirection
        get() = if (this == ASC) DESC else ASC
}

enum class AccountsScope { ALL, UNRESTRICTED, RESTRICTED }

internal data class AccountsHeaderCounts(
    val badge: String,
    val normalCount: Int,
    val restrictedCount: Int
)

internal fun calculateAccountsHeaderCounts(
    accounts: List<AccountInfo>,
    quotas: Map<String, AccountQuotaSnapshot>,
    searchQuery: String,
    displayCount: Int,
    scope: AccountsScope = AccountsScope.ALL
): AccountsHeaderCounts {
    val restrictedCount = accounts.count { quotas[it.id]?.isForbidden == true }
    return AccountsHeaderCounts(
        badge = if (searchQuery.isNotBlank() || scope != AccountsScope.ALL) "$displayCount/${accounts.size}" else "${accounts.size}",
        // 正常仅表示未标记整账号风控受限，不代表凭据、网络或模型额度可用。
        normalCount = accounts.size - restrictedCount,
        restrictedCount = restrictedCount
    )
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun AccountsScreen(
    onNavigateToSession: (String) -> Unit = {},
    accountViewModel: AccountViewModel = org.koin.compose.viewmodel.koinViewModel(),
    hostViewModel: HostViewModel = org.koin.compose.viewmodel.koinViewModel(),
    activityViewModel: com.yuzhiqiang.antigravity.ui.presentation.ActivityViewModel = org.koin.compose.viewmodel.koinViewModel(),
    modifier: Modifier = Modifier
) {
    val s = strings()
    val tourManager = LocalSpotlightTourManager.current
    val accounts by accountViewModel.accounts.collectAsState()
    val accountLoadError by accountViewModel.accountLoadError.collectAsState()
    val activeAccount by accountViewModel.activeAccount.collectAsState()
    val appCliActiveEmail by accountViewModel.appCliActiveEmail.collectAsState()
    val ideActiveEmail by accountViewModel.ideActiveEmail.collectAsState()
    val quotas by accountViewModel.accountQuotas.collectAsState()
    val isRefreshingQuotas by accountViewModel.isRefreshingQuotas.collectAsState()
    val isPrivacyMode by activityViewModel.isPrivacyMode.collectAsState()
    val config by accountViewModel.config.collectAsState()
    val refreshingAccountIds by accountViewModel.refreshingAccountIds.collectAsState()
    val isIdeRunning by hostViewModel.isIdeRunning.collectAsState()
    val isAppRunning by hostViewModel.isAppRunning.collectAsState()
    val isIdeInstalled by hostViewModel.isIdeInstalled.collectAsState()
    val isAppInstalled by hostViewModel.isAppInstalled.collectAsState()
    val isCliInstalled by hostViewModel.isCliInstalled.collectAsState()
    val isExtensionInstalled by hostViewModel.isExtensionInstalled.collectAsState()
    val isExtensionRunning by hostViewModel.isExtensionRunning.collectAsState()
    val isAccountSwitching by accountViewModel.isAccountSwitching.collectAsState()
    val hostServingAccounts by accountViewModel.hostServingAccounts.collectAsState()
    val allServingAccountIds by accountViewModel.allServingAccountIds.collectAsState()
    val activeRelayAssignments by accountViewModel.activeRelayAssignments.collectAsState()
    val sessionServingAccounts by accountViewModel.sessionServingAccounts.collectAsState()
    val activeServingAccountIds by activityViewModel.activeServingAccountIds.collectAsState()
    val activeAccountStartTimes by activityViewModel.activeAccountStartTimes.collectAsState()
    val sessions by accountViewModel.sessions.collectAsState(initial = emptyList())
    val lastSwitchApplyToIde = config.lastSwitchApplyToIde
    val lastSwitchApplyToAppCli = config.lastSwitchApplyToAppCli

    LaunchedEffect(Unit) {
        accountViewModel.syncHostAccounts()
    }

    var showClaudeScreeningDialog by remember { mutableStateOf(false) }

    val searchQuery by accountViewModel.searchQuery.collectAsState()
    var viewMode by remember { mutableStateOf(AccountsViewMode.GRID) }

    val sortMode by accountViewModel.sortMode.collectAsState()
    val sortDirection by accountViewModel.sortDirection.collectAsState()
    val scope by accountViewModel.scope.collectAsState()
    val pinActive by accountViewModel.pinActive.collectAsState()

    var showAddDialog by remember { mutableStateOf(false) }
    var showQuotaRefreshConfigDialog by remember { mutableStateOf(false) }
    var showAccountPoolRelayConfigDialog by remember { mutableStateOf(false) }
    var accountToSwitch by remember { mutableStateOf<AccountInfo?>(null) }
    var accountToConfigureProxy by remember { mutableStateOf<AccountInfo?>(null) }

    val isDark = MaterialTheme.isDark

    // 自动换号运行态状态与候选排序
    val isRelayEnabled = config.accountPoolRelayConfig.enabled
    val effectiveHostAccount = activeAccount ?: accounts.firstOrNull()
    val hostAccounts = remember(accounts, ideActiveEmail, appCliActiveEmail, activeAccount) {
        val list = mutableListOf<AccountInfo>()
        if (!ideActiveEmail.isNullOrBlank()) {
            accounts.firstOrNull { it.email.equals(ideActiveEmail, ignoreCase = true) }?.let { list.add(it) }
        }
        val appCliAccount = if (!appCliActiveEmail.isNullOrBlank()) {
            accounts.firstOrNull { it.email.equals(appCliActiveEmail, ignoreCase = true) }
        } else {
            activeAccount
        }
        if (appCliAccount != null) {
            list.add(appCliAccount)
        }
        if (list.isEmpty() && accounts.isNotEmpty()) {
            list.add(accounts.first())
        }
        list.distinctBy { it.id }
    }
    // 看板展示一组实际接力，卡片仍按各自宿主映射独立判断。
    val dashboardHostAccount = accounts.firstOrNull { it.id in hostServingAccounts } ?: effectiveHostAccount
    val servingAccountId = hostServingAccounts[dashboardHostAccount?.id]
    val topRelayAccounts = remember(accounts, quotas, config.accountPoolRelayConfig, dashboardHostAccount, hostServingAccounts) {
        if (isRelayEnabled) {
            accountViewModel.getTopRelayBackupAccounts(dashboardHostAccount?.id)
        } else {
            emptyList()
        }
    }
    val isFailoverRelayStrategy = isRelayEnabled && config.accountPoolRelayConfig.strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY

    val activeRelayAccounts = remember(activeRelayAssignments, accounts, isFailoverRelayStrategy, servingAccountId, dashboardHostAccount) {
        if (!isFailoverRelayStrategy) {
            emptyList()
        } else {
            val list = activeRelayAssignments
                .filter { it.servingAccountId != it.hostAccountId }
                .groupBy { it.servingAccountId }
                .mapNotNull { (servingId, assignments) ->
                    val acc = accounts.firstOrNull { it.id == servingId } ?: return@mapNotNull null
                    val families = assignments.map { it.family.lowercase() }.distinct()
                    val hostIds = assignments.map { it.hostAccountId }.distinct()
                    ActiveRelayAccountUiModel(
                        account = acc,
                        families = families,
                        hostAccountIds = hostIds
                    )
                }
            if (list.isEmpty() && servingAccountId != null && servingAccountId != dashboardHostAccount?.id) {
                accounts.firstOrNull { it.id == servingAccountId }?.let {
                    listOf(ActiveRelayAccountUiModel(account = it, families = listOf("gemini"), hostAccountIds = listOfNotNull(dashboardHostAccount?.id)))
                } ?: emptyList()
            } else {
                list
            }
        }
    }

    val isCurrentlyRelaying = isFailoverRelayStrategy && activeRelayAccounts.isNotEmpty()

    val currentRelayAccount: AccountInfo? = topRelayAccounts.firstOrNull()
    val nextRelayAccount: AccountInfo? = topRelayAccounts.getOrNull(1)

    val servingAccountIds = remember(isFailoverRelayStrategy, hostServingAccounts, activeRelayAccounts, allServingAccountIds) {
        if (isFailoverRelayStrategy) {
            (hostServingAccounts.values + activeRelayAccounts.map { it.account.id } + allServingAccountIds).toSet()
        } else {
            emptySet()
        }
    }
    val activeSessionIds by activityViewModel.activeSessionIds.collectAsState()
    val boundCounts = remember(sessionServingAccounts, activeSessionIds) {
        // 只统计有活跃请求的会话绑定（若主会话自身活跃，或其有子会话活跃，均计入）
        sessionServingAccounts.entries
            .filter { entry ->
                val sid = entry.key.substringBeforeLast(':')
                sid in activeSessionIds || activeSessionIds.any {
                    accountViewModel.resolveParentSessionId(it) == sid
                }
            }
            .groupingBy { it.value }
            .eachCount()
    }
    val accountBoundSessionsMap = remember(sessionServingAccounts, activeSessionIds, sessions) {
        val sessionsMap = sessions.associateBy { it.id }
        val result = mutableMapOf<String, MutableList<Pair<String, String>>>()

        sessionServingAccounts.forEach { (key, accountId) ->
            val sid = key.substringBeforeLast(':')
            if (sid.isBlank() || sid.equals("Antigravity 2.0", true) || sid.equals("VS Code", true) || sid.equals("CLI", true)) {
                return@forEach
            }
            val isSessionActive = sid in activeSessionIds || activeSessionIds.any {
                accountViewModel.resolveParentSessionId(it) == sid
            }
            if (!isSessionActive) return@forEach

            val summary = sessionsMap[sid]
            val isSubagent = (summary?.isSubagent == true) ||
                    accountViewModel.resolveParentSessionId(sid) != null
            if (isSubagent) return@forEach

            val title = when {
                summary != null && summary.title.isNotBlank() && summary.title != sid -> summary.title
                else -> sid
            }
            val list = result.getOrPut(accountId) { mutableListOf() }
            if (list.none { it.first == sid }) {
                list.add(sid to title)
            }
        }
        result
    }
    val excludedAccountIds = remember(config.accountPoolRelayConfig.excludedAccountIds) {
        config.accountPoolRelayConfig.excludedAccountIds.toSet()
    }
    val poolAccountIds = remember(accounts, excludedAccountIds) {
        accounts.asSequence().map { it.id }.filterNot { it in excludedAccountIds }.toSet()
    }

    // 过滤与排序 (交由纯函数计算，解耦 UI 渲染层)
    val activeKeyForSort = if (pinActive) activeServingAccountIds else emptySet<String>()
    val activeTimesKeyForSort = if (pinActive) activeAccountStartTimes else emptyMap<String, Long>()

    val displayAccounts = remember(
        accounts,
        searchQuery,
        sortMode,
        sortDirection,
        scope,
        pinActive,
        quotas,
        effectiveHostAccount,
        appCliActiveEmail,
        ideActiveEmail,
        isRelayEnabled,
        servingAccountIds,
        topRelayAccounts,
        poolAccountIds,
        boundCounts,
        config.accountPoolRelayConfig.strategy,
        activeKeyForSort,
        activeTimesKeyForSort
    ) {
        val now = System.currentTimeMillis() / 1000L
        AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = searchQuery,
            sortMode = sortMode,
            direction = sortDirection,
            quotas = quotas,
            effectiveHostAccount = effectiveHostAccount,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            isRelayEnabled = isRelayEnabled,
            servingAccountIds = servingAccountIds,
            topRelayAccounts = topRelayAccounts,
            poolAccountIds = poolAccountIds,
            strategy = config.accountPoolRelayConfig.strategy,
            boundAccountIds = boundCounts.keys,
            boundAccountCounts = boundCounts,
            currentlyActiveAccountIds = activeServingAccountIds,
            activeAccountStartTimes = activeAccountStartTimes,
            scope = scope,
            pinActive = pinActive,
            nowEpochSeconds = now,
            candidateMinPercent = config.accountPoolRelayConfig.effectiveCandidateMinPercent
        )
    }


    Box(modifier = modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // 1. 顶部主标题
            val counts = remember(accounts, quotas, searchQuery, displayAccounts.size, scope) {
                calculateAccountsHeaderCounts(accounts, quotas, searchQuery, displayAccounts.size, scope)
            }
            PageHeader(
                title = s.navAccounts,
                badge = counts.badge,
                badgeContent = if (counts.restrictedCount > 0) {
                    {
                        Surface(
                            shape = RoundedCornerShape(AppTokens.Radius.pill),
                            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.2f))
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                Text(
                                    text = counts.badge,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                        .then(
                                            if (scope != AccountsScope.ALL) {
                                                Modifier
                                                    .pointerHoverIcon(PointerIcon.Hand)
                                                    .clickable { accountViewModel.updateScope(AccountsScope.ALL) }
                                            } else {
                                                Modifier
                                            }
                                        )
                                        .padding(horizontal = 3.dp),
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold, fontSize = 12.sp),
                                    color = MaterialTheme.colorScheme.primary
                                )
                                Text(
                                    text = "·",
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold, fontSize = 12.sp),
                                    color = MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                                )
                                val normalSelected = scope == AccountsScope.UNRESTRICTED
                                val normalInteractive = counts.normalCount > 0 || normalSelected
                                Text(
                                    text = "${s.accountsCountNormal} ${counts.normalCount}",
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                        .background(
                                            if (normalSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.16f)
                                            else Color.Transparent
                                        )
                                        .then(
                                            if (normalInteractive) {
                                                Modifier
                                                    .pointerHoverIcon(PointerIcon.Hand)
                                                    .clickable {
                                                        accountViewModel.updateScope(
                                                            if (normalSelected) AccountsScope.ALL else AccountsScope.UNRESTRICTED
                                                        )
                                                    }
                                            } else {
                                                Modifier
                                            }
                                        )
                                        .padding(horizontal = 4.dp),
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold, fontSize = 12.sp),
                                    color = MaterialTheme.colorScheme.primary.copy(
                                        alpha = if (scope == AccountsScope.RESTRICTED) 0.55f else 1f
                                    )
                                )
                                Text(
                                    text = "·",
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold, fontSize = 12.sp),
                                    color = MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                                )
                                val restrictedSelected = scope == AccountsScope.RESTRICTED
                                Text(
                                    text = "${s.accountsBadgeRestricted} ${counts.restrictedCount}",
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                        .background(
                                            if (restrictedSelected) MaterialTheme.colorScheme.error.copy(alpha = 0.16f)
                                            else Color.Transparent
                                        )
                                        .pointerHoverIcon(PointerIcon.Hand)
                                        .clickable {
                                            accountViewModel.updateScope(
                                                if (restrictedSelected) AccountsScope.ALL else AccountsScope.RESTRICTED
                                            )
                                        }
                                        .padding(horizontal = 4.dp),
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold, fontSize = 12.sp),
                                    color = MaterialTheme.colorScheme.error.copy(
                                        alpha = if (scope == AccountsScope.UNRESTRICTED) 0.55f else 1f
                                    )
                                )
                            }
                        }
                    }
                } else null
            )

            accountLoadError?.let { error ->
                Text(text = "${s.accountsStorageWarning}\n$error", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
            }

            // 只有账号数量不少于 2 个时才允许展示调度看板；单账号时调度策略自动关闭且不显示。
            // 导览处于账号相关步骤时必须渲染看板，以便让 Step 5 (ACCOUNTS_SCHEDULING) 能精准聚焦锚点
            val shouldShowRelayDashboard = accounts.size >= 2 || (tourManager.isActive && tourManager.currentStep.tab == NavTab.ACCOUNTS)

            val poolQuotaSummaries = remember(accounts, quotas, config.accountPoolRelayConfig.excludedAccountIds) {
                com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator.calculate(
                    accounts = accounts,
                    quotas = quotas,
                    excludedAccountIds = config.accountPoolRelayConfig.excludedAccountIds.toSet()
                )
            }

            // 2. 现代毛玻璃浮岛顶栏操作栏 (两行一体化合并：上行检索工具与配额大盘，下行账号调度，零卡片缝隙)
            AccountsTopBar(
                searchQuery = searchQuery,
                onSearchQueryChange = accountViewModel::updateSearchQuery,
                sortMode = sortMode,
                onSortModeChange = accountViewModel::updateSortMode,
                direction = sortDirection,
                onDirectionChange = accountViewModel::updateSortDirection,
                scope = scope,
                onScopeChange = accountViewModel::updateScope,
                pinActive = pinActive,
                onPinActiveChange = accountViewModel::updatePinActive,
                onAddAccountClick = { showAddDialog = true },
                isRefreshingQuotas = isRefreshingQuotas,
                onRefreshAllQuotas = { accountViewModel.refreshAllQuotas() },
                config = config,
                onOpenQuotaRefreshConfigDialog = { showQuotaRefreshConfigDialog = true },
                isPrivacyMode = isPrivacyMode,
                onTogglePrivacyMode = { activityViewModel.togglePrivacyMode() },
                viewModel = accountViewModel,
                s = s,
                totalCount = accounts.size,
                normalCount = counts.normalCount,
                restrictedCount = counts.restrictedCount,
                onOpenClaudeScreeningDialog = { showClaudeScreeningDialog = true },
                tourManager = tourManager,
                poolRelayContent = if (shouldShowRelayDashboard) {
                    {
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = config.accountPoolRelayConfig,
                            hostAccount = dashboardHostAccount,
                            servingAccount = accounts.firstOrNull { it.id == servingAccountId },
                            activeRelayAccounts = activeRelayAccounts,
                            standbyAccounts = topRelayAccounts,
                            isRelaying = isCurrentlyRelaying,
                            isPrivacyMode = isPrivacyMode,
                            boundAccountCounts = boundCounts,
                            sessionServingAccounts = sessionServingAccounts,
                            sessions = sessions,
                            activeSessionIds = activeSessionIds,
                            onOpenSettings = { showAccountPoolRelayConfigDialog = true },
                            onToggleEnabled = { accountViewModel.toggleAccountPoolRelay(it) },
                            onSelectStrategy = { accountViewModel.updateRelayStrategy(it) },
                            onUpdateCandidateMinPercent = { accountViewModel.updateCandidateMinPercent(it) },
                            resolveParentSessionId = accountViewModel::resolveParentSessionId,
                            wrapInCard = false,
                            modifier = Modifier.tourAnchor(TourStep.ACCOUNTS_SCHEDULING, tourManager)
                        )
                    }
                } else null
            )

            // 3. 底部虚拟化滚动区域 (账号列表 + 响应式网格)
            BoxWithConstraints(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
            ) {
                val isDebugMode = config.isDebugMode
                val debugGeminiUrgencyComparator = remember(quotas, isDebugMode) {
                    if (isDebugMode) {
                        com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator(
                            quotas = quotas,
                            family = "gemini"
                        )
                    } else null
                }
                val debugClaudeUrgencyComparator = remember(quotas, isDebugMode) {
                    if (isDebugMode) {
                        com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator(
                            quotas = quotas,
                            family = "claude"
                        )
                    } else null
                }
                val availableWidth = maxWidth
                // 动态计算最佳列数 (正常桌面窗口默认一行显示 3 个卡片)
                val columns = if (viewMode == AccountsViewMode.GRID) {
                    when {
                        availableWidth >= 1480.dp -> 4 // 宽屏/4K: 4 列
                        else -> 3                      // 正常桌面及最小宽度下统一保持 3 列，杜绝 2 列拉伸
                    }
                } else {
                    1 // 列表模式始终单列全宽
                }

                val gridState = rememberLazyGridState()
                var previousSortOrScope by remember { mutableStateOf(Triple(sortMode, sortDirection, scope)) }
                LaunchedEffect(sortMode, sortDirection, scope) {
                    val current = Triple(sortMode, sortDirection, scope)
                    if (previousSortOrScope != current) {
                        previousSortOrScope = current
                        gridState.scrollToItem(0)
                    }
                }

                LazyVerticalGrid(
                    state = gridState,
                    columns = GridCells.Fixed(columns),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(top = 6.dp, bottom = if (isRelayEnabled) 64.dp else 0.dp),
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    if (accounts.isEmpty()) {
                        item(span = { GridItemSpan(maxLineSpan) }, key = "empty_accounts") {
                            EmptyAccountsCard(onAddClick = { showAddDialog = true })
                        }
                    } else if (displayAccounts.isEmpty()) {
                        item(span = { GridItemSpan(maxLineSpan) }, key = "empty_search") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f))
                                    .padding(36.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = if (scope != AccountsScope.ALL) s.accountsFilterNoMatch else s.accountsSearchNoMatch(searchQuery.trim()),
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }
                    } else {
                        items(
                            items = displayAccounts,
                            key = { it.id },
                            contentType = { "account_card" }
                        ) { acc ->
                            Box(
                                modifier = Modifier
                                    .animateItem(
                                        placementSpec = spring(
                                            dampingRatio = Spring.DampingRatioNoBouncy,
                                            stiffness = Spring.StiffnessMedium,
                                            visibilityThreshold = IntOffset.VisibilityThreshold
                                        )
                                    )
                                    .fillMaxWidth()
                            ) {
                                val matchesIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(
                                    ideActiveEmail,
                                    ignoreCase = true
                                )
                                val matchesAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(
                                    appCliActiveEmail,
                                    ignoreCase = true
                                )

                                val currentStrategy = if (isRelayEnabled) config.accountPoolRelayConfig.strategy else null
                                val isFailoverRelay = currentStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY
                                val isInPool = isRelayEnabled && acc.id !in excludedAccountIds

                                val isServingThis = isRelayEnabled && isFailoverRelay && (acc.id in hostServingAccounts.values || acc.id in allServingAccountIds)
                                val hasExplicitHost = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()
                                val isFallbackHost = !hasExplicitHost && ((effectiveHostAccount != null && acc.id == effectiveHostAccount.id) || acc.isActive)
                                val isHostAccount = matchesIde || matchesAppCli || isFallbackHost
                                val isHostSuspended = isRelayEnabled && isFailoverRelay && isHostAccount &&
                                        (hostServingAccounts[acc.id] != null && hostServingAccounts[acc.id] != acc.id)

                                val suspendedTooltip = if (isHostSuspended) {
                                    val isRateLimited = accountViewModel.accountPoolManager.isAccountRateLimited(acc.id, null)
                                    if (isRateLimited) s.accountsBadgeSuspendedRateLimited else s.accountsBadgeSuspendedQuotaLow
                                } else null


                                val accountBoundSessions = accountBoundSessionsMap[acc.id].orEmpty()
                                val boundSessionCount = if (isRelayEnabled && currentStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION) {
                                    if (accountBoundSessions.isNotEmpty()) accountBoundSessions.size else (boundCounts[acc.id] ?: 0)
                                } else 0

                                val cardActions = remember(acc, isAccountSwitching, isServingThis, isCurrentlyRelaying, isFailoverRelay, s) {
                                    AccountCardActions(
                                        onSetActive = {
                                            if (!isAccountSwitching) {
                                                accountToSwitch = acc
                                            }
                                        },
                                        onRefresh = {
                                            accountViewModel.refreshSingleAccountQuota(acc.id)
                                            accountViewModel.refreshAccountTokens(acc.email)
                                        },
                                        onCopyToken = {
                                            if (copyToClipboard(acc.tokens.refreshToken)) {
                                                UiEventBus.showNotice(s.accountsCopyToken, NoticeKind.SUCCESS)
                                            }
                                        },
                                        onDelete = {
                                            UiEventBus.showConfirmDialog(
                                                UiEventBus.ConfirmDialogState(
                                                    title = s.accountsDeleteConfirmTitle,
                                                    message = s.accountsDeleteConfirmMsg(acc.email),
                                                    confirmLabel = s.accountsDeleteConfirmBtn,
                                                    isDestructive = true,
                                                    onConfirm = {
                                                        accountViewModel.removeAccount(acc.id)
                                                    }
                                                )
                                            )
                                        },
                                        onCopyEmail = {
                                            UiEventBus.showNotice(s.accountsCopiedEmail, NoticeKind.SUCCESS)
                                        },
                                        onResetToHost = if (isServingThis && isCurrentlyRelaying && isFailoverRelay) {
                                            { accountViewModel.resetRelayToHostActive() }
                                        } else null,
                                        onConfigureProxy = {
                                            accountToConfigureProxy = acc
                                        },
                                        onNavigateToSession = { targetSid: String ->
                                            onNavigateToSession(targetSid)
                                        }
                                    )
                                }

                                StudioAccountCard(
                                    account = acc,
                                    quotaSnapshot = quotas[acc.id],
                                    state = AccountCardState(
                                        isRefreshing = refreshingAccountIds.contains(acc.id),
                                        isPrivacyMode = isPrivacyMode,
                                        isIdeActive = matchesIde,
                                        isAppCliActive = matchesAppCli,
                                        isAppActive = isFallbackHost,
                                        isRelayServing = isServingThis,
                                        isHostSuspended = isHostSuspended,
                                        suspendedTooltip = suspendedTooltip,
                                        strategy = currentStrategy,
                                        boundSessionCount = boundSessionCount,
                                        boundSessions = accountBoundSessions,
                                        isInPool = isInPool,
                                        isActivelyServing = acc.id in activeServingAccountIds,
                                        isSwitching = isAccountSwitching,
                                        isDebugMode = isDebugMode,
                                        urgencyDiagnosis = if (isDebugMode) debugGeminiUrgencyComparator?.diagnose(acc) else null,
                                        geminiUrgencyDiagnosis = if (isDebugMode) debugGeminiUrgencyComparator?.diagnose(acc) else null,
                                        claudeUrgencyDiagnosis = if (isDebugMode) debugClaudeUrgencyComparator?.diagnose(acc) else null
                                    ),
                                    actions = cardActions
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    if (showAddDialog) {
        AddAccountDialog(
            viewModel = accountViewModel,
            onDismiss = { showAddDialog = false }
        )
    }

    if (showQuotaRefreshConfigDialog) {
        QuotaRefreshConfigDialog(
            viewModel = accountViewModel,
            onDismiss = { showQuotaRefreshConfigDialog = false }
        )
    }

    if (showAccountPoolRelayConfigDialog) {
        AccountPoolRelayConfigDialog(
            config = config.accountPoolRelayConfig,
            accounts = accounts,
            hostAccounts = hostAccounts,
            servingAccountId = servingAccountId,
            hostServingAccounts = hostServingAccounts,
            topRelayAccounts = topRelayAccounts,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            quotas = quotas,
            isPrivacyMode = isPrivacyMode,
            onSave = { newConfig ->
                accountViewModel.saveAccountPoolRelayConfig(newConfig)
            },
            onDismiss = { showAccountPoolRelayConfigDialog = false }
        )
    }

    if (showClaudeScreeningDialog) {
        ClaudeScreeningDialog(
            accountViewModel = accountViewModel,
            accounts = accounts,
            isPrivacyMode = isPrivacyMode,
            onDismiss = { showClaudeScreeningDialog = false }
        )
    }

    accountToSwitch?.let { targetAcc ->
        val isTargetIdeActive = !ideActiveEmail.isNullOrBlank() &&
                targetAcc.email.equals(ideActiveEmail, ignoreCase = true)

        AccountSwitchDialog(
            targetAccount = targetAcc,
            config = config,
            isIdeInstalled = isIdeInstalled,
            isAppInstalled = isAppInstalled,
            isCliInstalled = isCliInstalled,
            isExtensionInstalled = isExtensionInstalled,
            isExtensionRunning = isExtensionRunning,
            isIdeRunning = isIdeRunning,
            isAppRunning = isAppRunning,
            isIdeActive = isTargetIdeActive,
            isPrivacyMode = isPrivacyMode,
            isSwitching = isAccountSwitching,
            onConfirm = { applyToIde, applyToAppCli, restartIde, restartApp, rememberChoice ->
                if (!isAccountSwitching) {
                    if (rememberChoice) {
                        accountViewModel.saveLastSwitchChoice(applyToIde, applyToAppCli)
                    }
                    accountViewModel.switchAccount(targetAcc, applyToIde, applyToAppCli, restartIde, restartApp)
                    accountToSwitch = null
                }
            },
            onDismiss = {
                if (!isAccountSwitching) {
                    accountToSwitch = null
                }
            }
        )
    }

    accountToConfigureProxy?.let { acc ->
        AccountProxyConfigDialog(
            account = acc,
            onDismiss = { accountToConfigureProxy = null },
            onSave = { newConfig ->
                accountViewModel.updateAccountProxyConfig(acc.id, newConfig)
                accountToConfigureProxy = null
            },
            onTestProxy = accountViewModel::testOutboundProxy
        )
    }
}

@Composable
private fun EmptyAccountsCard(onAddClick: () -> Unit) {
    val s = strings()
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f))
            .border(
                1.dp,
                MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                RoundedCornerShape(12.dp)
            )
            .padding(32.dp),
        contentAlignment = Alignment.Center
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Icon(
                imageVector = Icons.Outlined.PeopleOutline,
                contentDescription = null,
                modifier = Modifier.size(40.dp),
                tint = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Text(
                text = s.accountsEmptyState,
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold)
            )
            Text(
                text = s.accountsEmptyDesc,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Spacer(Modifier.height(4.dp))
            Button(
                onClick = onAddClick,
                shape = RoundedCornerShape(8.dp)
            ) {
                Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text(s.accountsAddAccount)
            }
        }
    }
}

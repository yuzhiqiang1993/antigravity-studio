package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.ui.theme.isDark

import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost

import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.shape.RoundedCornerShape
import com.yuzhiqiang.antigravity.ui.components.AccountCardActions
import com.yuzhiqiang.antigravity.ui.components.AccountOperation
import com.yuzhiqiang.antigravity.ui.components.AccountCardState
import com.yuzhiqiang.antigravity.ui.components.ActiveRelayAccountUiModel
import com.yuzhiqiang.antigravity.ui.presentation.AccountDisplaySorter
import com.yuzhiqiang.antigravity.ui.presentation.AccountPoolMembership
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.AccountPoolDashboard
import com.yuzhiqiang.antigravity.ui.components.PageHeader
import com.yuzhiqiang.antigravity.ui.components.StudioAccountCard
import com.yuzhiqiang.antigravity.ui.components.toUiModel
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.dialogs.AccountSwitchDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AccountProxyConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AddAccountDialog
import com.yuzhiqiang.antigravity.ui.dialogs.QuotaRefreshConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AccountPoolRelayConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AccountWakeDialog
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.HostViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.theme.AppTokens


@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun AccountsScreen(
    modifier: Modifier = Modifier,
    onNavigateToSession: (String) -> Unit = {},
    accountViewModel: AccountViewModel = org.koin.compose.viewmodel.koinViewModel(),
    hostViewModel: HostViewModel = org.koin.compose.viewmodel.koinViewModel(),
    activityViewModel: com.yuzhiqiang.antigravity.ui.presentation.ActivityViewModel = org.koin.compose.viewmodel.koinViewModel()
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val tourManager = LocalSpotlightTourManager.current
    val accounts by accountViewModel.accounts.collectAsStateWithLifecycle()
    val accountLoadError by accountViewModel.accountLoadError.collectAsStateWithLifecycle()
    val activeAccount by accountViewModel.activeAccount.collectAsStateWithLifecycle()
    val appCliActiveEmail by accountViewModel.appCliActiveEmail.collectAsStateWithLifecycle()
    val ideActiveEmail by accountViewModel.ideActiveEmail.collectAsStateWithLifecycle()
    val quotas by accountViewModel.accountQuotas.collectAsStateWithLifecycle()
    val isRefreshingQuotas by accountViewModel.isRefreshingQuotas.collectAsStateWithLifecycle()
    val isPrivacyMode by activityViewModel.isPrivacyMode.collectAsStateWithLifecycle()
    val motion = com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current
    val config by accountViewModel.config.collectAsStateWithLifecycle()
    val operationFeedback by accountViewModel.operationFeedback.collectAsStateWithLifecycle()
    val refreshingAccountIds by accountViewModel.refreshingAccountIds.collectAsStateWithLifecycle()
    val isIdeRunning by hostViewModel.isIdeRunning.collectAsStateWithLifecycle()
    val isAppRunning by hostViewModel.isAppRunning.collectAsStateWithLifecycle()
    val isIdeInstalled by hostViewModel.isIdeInstalled.collectAsStateWithLifecycle()
    val isAppInstalled by hostViewModel.isAppInstalled.collectAsStateWithLifecycle()
    val isCliInstalled by hostViewModel.isCliInstalled.collectAsStateWithLifecycle()
    val isExtensionInstalled by hostViewModel.isExtensionInstalled.collectAsStateWithLifecycle()
    val isExtensionRunning by hostViewModel.isExtensionRunning.collectAsStateWithLifecycle()
    val isAccountSwitching by accountViewModel.isAccountSwitching.collectAsStateWithLifecycle()
    val hostServingAccounts by accountViewModel.hostServingAccounts.collectAsStateWithLifecycle()
    val allServingAccountIds by accountViewModel.allServingAccountIds.collectAsStateWithLifecycle()
    val activeRelayAssignments by accountViewModel.activeRelayAssignments.collectAsStateWithLifecycle()
    val sessionServingAccounts by accountViewModel.sessionServingAccounts.collectAsStateWithLifecycle()
    val executionStates by activityViewModel.executionStates.collectAsStateWithLifecycle()
    val activeSessionExecutionStates = remember(executionStates) {
        executionStates.filterValues { it.status == SessionTurnStatus.WORKING && !it.accountId.isNullOrBlank() }
    }
    val activeServingAccounts = remember(activeSessionExecutionStates, sessionServingAccounts) {
        resolveActiveServingAccounts(activeSessionExecutionStates, sessionServingAccounts)
    }
    val activeServingAccountIds = activeServingAccounts.keys
    val activeAccountStartTimes by activityViewModel.activeAccountStartTimes.collectAsStateWithLifecycle()
    val sessions by accountViewModel.sessions.collectAsStateWithLifecycle(initialValue = emptyList())
    val lastSwitchApplyToIde = config.lastSwitchApplyToIde
    val lastSwitchApplyToAppCli = config.lastSwitchApplyToAppCli

    LaunchedEffect(Unit) {
        accountViewModel.syncHostAccounts()
    }

    val searchQuery by accountViewModel.searchQuery.collectAsStateWithLifecycle()
    var viewMode by remember { mutableStateOf(AccountsViewMode.GRID) }

    val sortMode by accountViewModel.sortMode.collectAsStateWithLifecycle()
    val sortDirection by accountViewModel.sortDirection.collectAsStateWithLifecycle()
    val pinActive by accountViewModel.pinActive.collectAsStateWithLifecycle()
    val selectedTag by accountViewModel.selectedTag.collectAsStateWithLifecycle()
    val allAvailableTags by accountViewModel.allAvailableTags.collectAsStateWithLifecycle()

    var showAddDialog by remember { mutableStateOf(false) }
    var showQuotaRefreshConfigDialog by remember { mutableStateOf(false) }
    var showAccountPoolRelayConfigDialog by remember { mutableStateOf(false) }
    var accountToSwitch by remember { mutableStateOf<AccountInfo?>(null) }
    var accountToConfigureProxy by remember { mutableStateOf<AccountInfo?>(null) }
    var accountToManageTags by remember { mutableStateOf<AccountInfo?>(null) }
    var showWakeDialog by remember { mutableStateOf(false) }
    var accountToWake by remember { mutableStateOf<AccountInfo?>(null) }

    var selectedModelTab by remember { mutableStateOf(AccountModelTab.GEMINI) }

    val claudeEligibleAccounts = remember(accounts, quotas) {
        accounts.filter { acc -> isClaudeEligibleAccount(acc, quotas[acc.id]) }
    }
    val hasClaudeAccounts = claudeEligibleAccounts.isNotEmpty()
    val claudeAccountsCount = claudeEligibleAccounts.size

    LaunchedEffect(hasClaudeAccounts) {
        if (!hasClaudeAccounts && selectedModelTab != AccountModelTab.GEMINI) {
            selectedModelTab = AccountModelTab.GEMINI
        }
    }

    val targetScopeAccounts = remember(accounts, selectedModelTab, claudeEligibleAccounts) {
        if (selectedModelTab == AccountModelTab.CLAUDE) {
            claudeEligibleAccounts
        } else {
            accounts
        }
    }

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
    val topRelayAccounts = remember(accounts, quotas, config.accountPoolRelayConfig, dashboardHostAccount, hostServingAccounts, selectedModelTab) {
        if (isRelayEnabled) {
            accountViewModel.getTopRelayBackupAccounts(dashboardHostAccount?.id, modelId = selectedModelTab.familyKey)
        } else {
            emptyList()
        }
    }
    val isFailoverRelayStrategy = isRelayEnabled && config.accountPoolRelayConfig.strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY
    val isExpiringRelayStrategy = isRelayEnabled && config.accountPoolRelayConfig.strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST
    val isRelayStrategyActive = isFailoverRelayStrategy || isExpiringRelayStrategy

    val activeRelayAccounts = remember(activeRelayAssignments, accounts, isRelayStrategyActive, servingAccountId, dashboardHostAccount) {
        if (!isRelayStrategyActive) {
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

    val isCurrentlyRelaying = isRelayStrategyActive && activeRelayAccounts.isNotEmpty()

    val currentRelayAccount: AccountInfo? = topRelayAccounts.firstOrNull()
    val nextRelayAccount: AccountInfo? = topRelayAccounts.getOrNull(1)

    val currentTabServingAccountIds = remember(isRelayStrategyActive, activeRelayAssignments, hostServingAccounts, selectedModelTab) {
        if (!isRelayStrategyActive) emptySet()
        else {
            val targetFamily = selectedModelTab.familyKey.lowercase()
            val assignedServingIds = activeRelayAssignments
                .filter { it.family.lowercase() == targetFamily }
                .map { it.servingAccountId }
                .toSet()
            if (assignedServingIds.isNotEmpty()) {
                assignedServingIds
            } else if (selectedModelTab == AccountModelTab.GEMINI) {
                hostServingAccounts.values.toSet()
            } else {
                emptySet()
            }
        }
    }
    val activeSessionIds by activityViewModel.activeSessionIds.collectAsStateWithLifecycle()
    val parentLookupSessionIds = remember(activeSessionIds, sessionServingAccounts) {
        (activeSessionIds + sessionServingAccounts.keys.map { it.substringBeforeLast(':') }).toSet()
    }
    var parentSessionIds by remember(accountViewModel, parentLookupSessionIds) {
        mutableStateOf<Map<String, String?>>(emptyMap())
    }
    LaunchedEffect(accountViewModel, parentLookupSessionIds, sessions) {
        parentSessionIds = withContext(Dispatchers.IO) {
            parentLookupSessionIds.associateWith(accountViewModel::resolveParentSessionId)
        }
    }
    val boundCounts = remember(sessionServingAccounts, activeSessionIds, parentSessionIds) {
        // 只统计有活跃请求的会话绑定（若主会话自身活跃，或其有子会话活跃，均计入）
        sessionServingAccounts.entries
            .filter { entry ->
                val sid = entry.key.substringBeforeLast(':')
                sid in activeSessionIds || activeSessionIds.any {
                    parentSessionIds[it] == sid
                }
            }
            .groupingBy { it.value }
            .eachCount()
    }
    val accountBoundSessionsMap = remember(sessionServingAccounts, activeSessionIds, sessions, parentSessionIds) {
        val sessionsMap = sessions.associateBy { it.id }
        val result = mutableMapOf<String, MutableList<Pair<String, String>>>()

        sessionServingAccounts.forEach { (key, accountId) ->
            val sid = key.substringBeforeLast(':')
            if (sid.isBlank() || sid.equals("Antigravity 2.0", true) || sid.equals("VS Code", true) || sid.equals("CLI", true)) {
                return@forEach
            }
            val isSessionActive = sid in activeSessionIds || activeSessionIds.any {
                parentSessionIds[it] == sid
            }
            if (!isSessionActive) return@forEach

            val summary = sessionsMap[sid]
            val isSubagent = (summary?.isSubagent == true) ||
                    parentSessionIds[sid] != null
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
    val poolAccountIds = remember(accounts, excludedAccountIds, quotas) {
        accounts.asSequence()
            .filter { AccountPoolMembership.isMember(it, quotas[it.id], excludedAccountIds) }
            .map { it.id }
            .toSet()
    }

    // 过滤与排序 (交由纯函数计算，解耦 UI 渲染层)
    val currentTabActiveServingAccountIds = remember(activeServingAccounts, selectedModelTab) {
        activeServingAccounts.filter { (_, state) ->
            when (selectedModelTab) {
                AccountModelTab.GEMINI -> state.isGeminiActive || (state.modelFamily.contains("gemini", ignoreCase = true) || state.modelFamily == "mixed")
                AccountModelTab.CLAUDE -> state.isClaudeActive || (state.modelFamily.contains("claude", ignoreCase = true) || state.modelFamily == "mixed")
            }
        }.keys
    }
    val activeKeyForSort = if (pinActive) currentTabActiveServingAccountIds else emptySet()
    val activeTimesKeyForSort = if (pinActive) activeAccountStartTimes else emptyMap()

    val isDark = MaterialTheme.isDark

    val displayAccounts = remember(
        targetScopeAccounts,
        searchQuery,
        sortMode,
        sortDirection,
        selectedModelTab,
        pinActive,
        quotas,
        effectiveHostAccount,
        appCliActiveEmail,
        ideActiveEmail,
        isRelayEnabled,
        currentTabServingAccountIds,
        topRelayAccounts,
        poolAccountIds,
        boundCounts,
        config.accountPoolRelayConfig.strategy,
        activeKeyForSort,
        activeTimesKeyForSort,
        selectedTag
    ) {
        val now = System.currentTimeMillis() / 1000L
        AccountDisplaySorter.calculateDisplayAccounts(
            accounts = targetScopeAccounts,
            searchQuery = searchQuery,
            sortMode = sortMode,
            direction = sortDirection,
            quotas = quotas,
            effectiveHostAccount = effectiveHostAccount,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            isRelayEnabled = isRelayEnabled,
            servingAccountIds = currentTabServingAccountIds,
            topRelayAccounts = topRelayAccounts,
            poolAccountIds = poolAccountIds,
            strategy = config.accountPoolRelayConfig.strategy,
            boundAccountIds = boundCounts.keys,
            boundAccountCounts = boundCounts,
            currentlyActiveAccountIds = activeKeyForSort,
            activeAccountStartTimes = activeAccountStartTimes,
            pinActive = pinActive,
            nowEpochSeconds = now,
            candidateMinPercent = config.accountPoolRelayConfig.effectiveCandidateMinPercent,
            selectedTag = selectedTag,
            targetFamily = selectedModelTab.familyKey
        )
    }

    val quotaEvaluator = remember { com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaEvaluator() }
    val gridState = rememberLazyGridState()
    val coroutineScope = rememberCoroutineScope()

    Box(modifier = modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // 1. 顶部主标题
            val badge = remember(targetScopeAccounts.size, displayAccounts.size, searchQuery, selectedTag) {
                calculateAccountsBadge(
                    totalCount = targetScopeAccounts.size,
                    displayCount = displayAccounts.size,
                    searchQuery = searchQuery,
                    selectedTag = selectedTag
                )
            }
            val expiredCount = remember(targetScopeAccounts, quotas) {
                calculateExpiredAccountsCount(targetScopeAccounts, quotas)
            }
            PageHeader(
                title = s.navAccounts,
                badge = badge,
                badgeContent = if (expiredCount > 0) {
                    {
                        val errorBadgeStyle = com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors.errorBadge(isDark)
                        com.yuzhiqiang.antigravity.ui.components.StudioTooltip(
                            text = s.accountsHeaderExpiredTooltip(expiredCount),
                            positioning = TooltipAnchorPosition.Below
                        ) {
                            Surface(
                                shape = RoundedCornerShape(AppTokens.Radius.pill),
                                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f),
                                border = BorderStroke(
                                    1.dp,
                                    MaterialTheme.colorScheme.primary.copy(alpha = 0.2f)
                                ),
                                modifier = Modifier
                                    .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                    .pointerHoverIcon(PointerIcon.Hand)
                                    .clickable {
                                        val firstExpiredIndex = displayAccounts.indexOfFirst {
                                            it.isCredentialExpired(quotas[it.id])
                                        }
                                        if (firstExpiredIndex >= 0) {
                                            coroutineScope.launch {
                                                gridState.animateScrollToItem(firstExpiredIndex)
                                            }
                                        }
                                    }
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Text(
                                        text = badge,
                                        style = MaterialTheme.typography.labelMedium.copy(
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 12.sp
                                        ),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                    Box(
                                        modifier = Modifier
                                            .width(1.dp)
                                            .height(10.dp)
                                            .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.25f))
                                    )
                                    Text(
                                        text = s.accountsHeaderExpiredBadge(expiredCount),
                                        style = MaterialTheme.typography.labelMedium.copy(
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 12.sp
                                        ),
                                        color = errorBadgeStyle.text
                                    )
                                }
                            }
                        }
                    }
                } else null,
                action = if (hasClaudeAccounts) {
                    {
                        AccountModelTabBar(
                            selectedTab = selectedModelTab,
                            onSelectTab = { tab ->
                                if (selectedModelTab != tab) {
                                    selectedModelTab = tab
                                    if (tab == AccountModelTab.CLAUDE && sortMode == AccountsSortMode.DEFAULT) {
                                        accountViewModel.updateSortMode(AccountsSortMode.CLAUDE_PRIORITY)
                                    } else if (tab == AccountModelTab.GEMINI && (sortMode == AccountsSortMode.CLAUDE_PRIORITY || sortMode == AccountsSortMode.CLAUDE_AVAILABILITY)) {
                                        accountViewModel.updateSortMode(AccountsSortMode.DEFAULT)
                                    }
                                }
                            },
                            geminiCount = accounts.size,
                            claudeCount = claudeAccountsCount,
                            s = s,
                            isDark = isDark
                        )
                    }
                } else null
            )

            accountLoadError?.let { error ->
                Text(text = "${s.accountsStorageWarning}\n$error", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
            }

            // 只有当前视图范围内账号数量不少于 2 个时才允许展示调度看板；单账号时调度策略自动关闭且不显示。
            // 导览处于账号相关步骤时必须渲染看板，以便让 Step 5 (ACCOUNTS_SCHEDULING) 能精准聚焦锚点
            val shouldShowRelayDashboard = targetScopeAccounts.size >= 2 || (tourManager.isActive && tourManager.currentStep.tab == NavTab.ACCOUNTS)

            val poolQuotaSummaries = remember(targetScopeAccounts, quotas, config.accountPoolRelayConfig.excludedAccountIds) {
                com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator.calculate(
                    accounts = targetScopeAccounts,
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
                modelTab = selectedModelTab,
                onAddAccountClick = { showAddDialog = true },
                isRefreshingQuotas = isRefreshingQuotas,
                onRefreshAllQuotas = { accountViewModel.refreshAllQuotas() },
                config = config,
                onOpenQuotaRefreshConfigDialog = { showQuotaRefreshConfigDialog = true },
                isPrivacyMode = isPrivacyMode,
                onTogglePrivacyMode = { activityViewModel.togglePrivacyMode() },
                viewModel = accountViewModel,
                s = s,
                onOpenWakeDialog = { accountToWake = null; showWakeDialog = true },
                tourManager = tourManager,
                poolRelayContent = if (shouldShowRelayDashboard) {
                    {
                        AccountPoolDashboard(
                            accounts = targetScopeAccounts,
                            quotas = quotas,
                            relayConfig = config.accountPoolRelayConfig,
                            onOpenSettings = { showAccountPoolRelayConfigDialog = true },
                            onToggleEnabled = { accountViewModel.toggleAccountPoolRelay(it) },
                            onSelectStrategy = { accountViewModel.updateRelayStrategy(it) },
                            onUpdateCandidateMinPercent = { accountViewModel.updateCandidateMinPercent(it) },
                            modelTab = selectedModelTab,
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
                val candidateMinPercent = config.accountPoolRelayConfig.effectiveCandidateMinPercent
                val debugGeminiUrgencyComparator = remember(quotas, candidateMinPercent) {
                    com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator(
                        quotas = quotas,
                        family = "gemini",
                        thresholdPercent = candidateMinPercent
                    )
                }
                val debugClaudeUrgencyComparator = remember(quotas, candidateMinPercent) {
                    com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator(
                        quotas = quotas,
                        family = "claude",
                        thresholdPercent = candidateMinPercent
                    )
                }
                val availableWidth = maxWidth
                // 动态计算最佳列数 (正常桌面窗口保持 3 列，小屏或分屏时平滑降级，超宽屏扩展至 4 列)
                val columns = if (viewMode == AccountsViewMode.GRID) {
                    when {
                        availableWidth >= 1480.dp -> 4
                        availableWidth >= 980.dp -> 3
                        availableWidth >= 640.dp -> 2
                        else -> 1
                    }
                } else {
                    1 // 列表模式始终单列全宽
                }

                var previousSort by remember { mutableStateOf(sortMode to sortDirection) }
                LaunchedEffect(sortMode, sortDirection) {
                    val current = sortMode to sortDirection
                    if (previousSort != current) {
                        previousSort = current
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
                        item(span = { GridItemSpan(maxLineSpan) }, key = "empty_accounts", contentType = "empty_accounts") {
                            EmptyAccountsCard(onAddClick = { showAddDialog = true })
                        }
                    } else if (displayAccounts.isEmpty()) {
                        item(span = { GridItemSpan(maxLineSpan) }, key = "empty_search", contentType = "empty_search") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f))
                                    .padding(36.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                val emptyMsg = if (selectedModelTab == AccountModelTab.CLAUDE && searchQuery.isBlank() && selectedTag == null) {
                                    s.accountsClaudeSearchNoMatch
                                } else {
                                    s.accountsSearchNoMatch(searchQuery.trim())
                                }
                                Text(
                                    text = emptyMsg,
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
                                        fadeInSpec = if (motion.animate) androidx.compose.animation.core.tween(AppTokens.Motion.interaction) else null,
                                        fadeOutSpec = if (motion.animate) androidx.compose.animation.core.tween(AppTokens.Motion.interaction) else null,
                                        placementSpec = if (motion.animate && searchQuery.isBlank()) motion.spatial() else null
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
                                val isExpiringRelay = currentStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST
                                val isInPool = isRelayEnabled && acc.id !in excludedAccountIds

                                val isServingThis = isRelayEnabled && (isFailoverRelay || isExpiringRelay) && (acc.id in hostServingAccounts.values || acc.id in allServingAccountIds)
                                val hasExplicitHost = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()
                                val isFallbackHost = !hasExplicitHost && ((effectiveHostAccount != null && acc.id == effectiveHostAccount.id) || acc.isActive)
                                val isHostAccount = matchesIde || matchesAppCli || isFallbackHost
                                val activeSuspendedServingAccountId = activeRelayAssignments.firstOrNull {
                                    it.hostAccountId == acc.id &&
                                            it.servingAccountId != acc.id &&
                                            it.servingAccountId in activeServingAccountIds
                                }?.servingAccountId
                                val isHostSuspended = isRelayEnabled && (isFailoverRelay || isExpiringRelay) && isHostAccount &&
                                        activeSuspendedServingAccountId != null

                                val (suspendedBadgeLabel, suspendedTooltip) = if (isHostSuspended) {
                                    val servingAccountId = activeSuspendedServingAccountId
                                    val servingAccount = accounts.firstOrNull { it.id == servingAccountId }
                                    val servingEmail = servingAccount?.email?.let {
                                        if (isPrivacyMode) com.yuzhiqiang.antigravity.logging.AppLog.maskEmail(it) else it
                                    }
                                    if (isExpiringRelay) {
                                        s.accountsBadgeSuspendedPreemptiveLabel to s.accountsBadgeSuspendedPreemptiveTooltip(servingEmail)
                                    } else {
                                        val threshold = config.accountPoolRelayConfig.effectiveCandidateMinPercent
                                        val isRateLimited = accountViewModel.accountPoolManager.isAccountRateLimited(acc.id, null)
                                        val isBelowThreshold = quotaEvaluator.isAccountBelowThreshold(
                                            quotas = quotas,
                                            accountId = acc.id,
                                            thresholdPercent = threshold,
                                            enablePreemptiveRelay = true,
                                            isRateLimited = isRateLimited
                                        )
                                        when {
                                            isRateLimited -> s.accountsBadgeSuspendedRateLimitedLabel to s.accountsBadgeSuspendedRateLimitedTooltip(servingEmail)
                                            isBelowThreshold -> s.accountsBadgeSuspendedQuotaLowLabel to s.accountsBadgeSuspendedQuotaLowTooltip(threshold, servingEmail)
                                            else -> s.accountsBadgeSuspendedQuotaLowLabel to s.accountsBadgeSuspendedQuotaLowTooltip(threshold, servingEmail)
                                        }
                                    }
                                } else (null to null)


                                val accountBoundSessions = accountBoundSessionsMap[acc.id].orEmpty()
                                val boundSessionCount = if (isRelayEnabled && currentStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION) {
                                    if (accountBoundSessions.isNotEmpty()) accountBoundSessions.size else (boundCounts[acc.id] ?: 0)
                                } else 0

                                val cardActions = remember(acc, isAccountSwitching, isServingThis, isCurrentlyRelaying, isFailoverRelay, isExpiringRelay, s) {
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
                                            if (platform.copyToClipboard(acc.tokens.refreshToken)) {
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
                                        onResetToHost = if (isServingThis && isCurrentlyRelaying && (isFailoverRelay || isExpiringRelay)) {
                                            { accountViewModel.resetRelayToHostActive() }
                                        } else null,
                                        onConfigureProxy = {
                                            accountToConfigureProxy = acc
                                        },
                                        onNavigateToSession = { targetSid: String ->
                                            onNavigateToSession(targetSid)
                                        },
                                        onManageTags = {
                                            accountToManageTags = acc
                                        },
                                        onSelectTag = { tag ->
                                            accountViewModel.selectTag(tag)
                                        },
                                        onWake = {
                                            accountToWake = acc
                                            showWakeDialog = true
                                        }
                                    )
                                }

                                val accountUiModel = remember(acc) { acc.toUiModel() }

                                StudioAccountCard(
                                    account = accountUiModel,
                                    quotaSnapshot = quotas[acc.id],
                                    state = AccountCardState(
                                        isRefreshing = refreshingAccountIds.contains(acc.id),
                                        refreshFeedback = operationFeedback[acc.id to AccountOperation.REFRESH],
                                        switchFeedback = operationFeedback[acc.id to AccountOperation.SWITCH],
                                        isPrivacyMode = isPrivacyMode,
                                        isIdeActive = matchesIde,
                                        isAppCliActive = matchesAppCli,
                                        isAppActive = isFallbackHost,
                                        isRelayServing = isServingThis,
                                        isHostSuspended = isHostSuspended,
                                        suspendedBadgeLabel = suspendedBadgeLabel,
                                        suspendedTooltip = suspendedTooltip,
                                        strategy = currentStrategy,
                                        boundSessionCount = boundSessionCount,
                                        boundSessions = accountBoundSessions,
                                        isInPool = isInPool,
                                        isActivelyServing = acc.id in activeServingAccountIds,
                                        servingModelFamily = activeServingAccounts[acc.id]?.modelFamily,
                                        isGeminiActive = activeServingAccounts[acc.id]?.isGeminiActive == true,
                                        isClaudeActive = activeServingAccounts[acc.id]?.isClaudeActive == true,
                                        isSwitching = isAccountSwitching,
                                        isDebugMode = isDebugMode,
                                        urgencyDiagnosis = debugGeminiUrgencyComparator?.diagnose(acc),
                                        geminiUrgencyDiagnosis = debugGeminiUrgencyComparator?.diagnose(acc),
                                        claudeUrgencyDiagnosis = debugClaudeUrgencyComparator?.diagnose(acc),
                                        modelTab = selectedModelTab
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

    StudioDialogHost(visible = showAddDialog) {
        AddAccountDialog(
            viewModel = accountViewModel,
            onDismiss = { showAddDialog = false }
        )
    }

    StudioDialogHost(visible = showQuotaRefreshConfigDialog) {
        QuotaRefreshConfigDialog(
            viewModel = accountViewModel,
            onDismiss = { showQuotaRefreshConfigDialog = false }
        )
    }

    StudioDialogHost(visible = showAccountPoolRelayConfigDialog) {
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

    StudioDialogHost(visible = showWakeDialog) {
        AccountWakeDialog(
            accountViewModel = accountViewModel,
            accounts = accounts,
            quotas = quotas,
            isPrivacyMode = isPrivacyMode,
            initialSelectedAccountId = accountToWake?.id,
            onDismiss = {
                showWakeDialog = false
                accountToWake = null
            }
        )
    }

    StudioDialogHost(value = accountToSwitch) { targetAcc ->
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

    StudioDialogHost(value = accountToConfigureProxy) { acc ->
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

    StudioDialogHost(value = accountToManageTags) { acc ->
        com.yuzhiqiang.antigravity.ui.dialogs.AccountTagsDialog(
            account = acc,
            allAvailableTags = allAvailableTags,
            onDismiss = { accountToManageTags = null },
            onSave = { tags, note ->
                accountViewModel.updateAccountTags(acc.id, tags, note)
            }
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

internal data class ActiveServingAccountState(
    val isGeminiActive: Boolean,
    val isClaudeActive: Boolean,
    val modelFamily: String
)

/**
 * 按账号汇总活跃执行中的模型族状态，并用 sticky 会话绑定补齐缺失的模型信息。
 */
internal fun resolveActiveServingAccounts(
    executionStates: Map<String, ActivityExecutionState>,
    sessionServingAccounts: Map<String, String>
): Map<String, ActiveServingAccountState> {
    val grouped = executionStates.values
        .filter { it.status == SessionTurnStatus.WORKING && !it.accountId.isNullOrBlank() }
        .groupBy { it.accountId.orEmpty() }

    return grouped.mapValues { (accountId, states) ->
        var gemini = false
        var claude = false
        for (state in states) {
            val fam = state.modelFamily?.lowercase()?.trim().orEmpty()
            if (fam.contains("gemini")) gemini = true
            if (fam.contains("claude")) claude = true
        }
        // 执行状态缺少任一模型族时，从会话绑定表补齐
        if (!gemini || !claude) {
            val boundFamilies = sessionServingAccounts.entries
                .filter { it.value == accountId }
                .map { it.key.substringAfterLast(':').lowercase() }
            for (boundFamily in boundFamilies) {
                if (boundFamily.contains("gemini")) gemini = true
                if (boundFamily.contains("claude")) claude = true
            }
        }
        if (!gemini && !claude) {
            gemini = true
        }

        val family = when {
            gemini && claude -> "mixed"
            claude && !gemini -> "claude"
            gemini && !claude -> "gemini"
            else -> states.mapNotNull { it.modelFamily?.lowercase()?.trim() }.firstOrNull { it.isNotEmpty() } ?: "gemini"
        }

        ActiveServingAccountState(gemini, claude, family)
    }
}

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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.logging.AppLog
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.strings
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
import com.yuzhiqiang.antigravity.ui.dialogs.AddAccountDialog
import com.yuzhiqiang.antigravity.ui.dialogs.QuotaRefreshConfigDialog
import com.yuzhiqiang.antigravity.ui.dialogs.AccountPoolRelayConfigDialog
import com.yuzhiqiang.antigravity.ui.presentation.AppViewModel
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.BadgeStyle
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.quotaColors
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard

import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import java.io.File

private enum class AccountsViewMode {
    GRID,
    LIST
}

enum class AccountsSortMode {
    DEFAULT,
    QUOTA_DESC,
    EMAIL_ASC
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun AccountsScreen(
    viewModel: AppViewModel,
    modifier: Modifier = Modifier
) {
    val s = com.yuzhiqiang.antigravity.i18n.currentStrings()
    val tourManager = LocalSpotlightTourManager.current
    val accounts by viewModel.accounts.collectAsState()
    val activeAccount by viewModel.activeAccount.collectAsState()
    val appCliActiveEmail by viewModel.appCliActiveEmail.collectAsState(initial = null)
    val ideActiveEmail by viewModel.ideActiveEmail.collectAsState(initial = null)
    val quotas by viewModel.accountQuotas.collectAsState()
    val isRefreshingQuotas by viewModel.isRefreshingQuotas.collectAsState()
    val isPrivacyMode by viewModel.isPrivacyMode.collectAsState()
    val config by viewModel.config.collectAsState()
    val refreshingAccountIds by viewModel.refreshingAccountIds.collectAsState(initial = emptySet())
    val isIdeRunning by viewModel.isIdeRunning.collectAsState()
    val isAppRunning by viewModel.isAppRunning.collectAsState()
    val isIdeInstalled by viewModel.isIdeInstalled.collectAsState()
    val isAppInstalled by viewModel.isAppInstalled.collectAsState()
    val isCliInstalled by viewModel.isCliInstalled.collectAsState()
    val isAccountSwitching by viewModel.isAccountSwitching.collectAsState()
    val servingAccountId by viewModel.servingAccountId.collectAsState()
    val lastSwitchApplyToIde = config.lastSwitchApplyToIde
    val lastSwitchApplyToAppCli = config.lastSwitchApplyToAppCli

    LaunchedEffect(Unit) {
        viewModel.syncHostAccounts()
    }

    var searchQuery by remember { mutableStateOf("") }
    var viewMode by remember { mutableStateOf(AccountsViewMode.GRID) }

    var sortMode by remember { mutableStateOf(AccountsSortMode.DEFAULT) }

    var showAddDialog by remember { mutableStateOf(false) }
    var showQuotaRefreshConfigDialog by remember { mutableStateOf(false) }
    var showAccountPoolRelayConfigDialog by remember { mutableStateOf(false) }
    var accountToSwitch by remember { mutableStateOf<AccountInfo?>(null) }

    val isDark = MaterialTheme.isDark

    // 自动换号运行态状态与候选排序
    val isRelayEnabled = config.accountPoolRelayConfig.enabled
    val effectiveHostAccount = activeAccount ?: accounts.firstOrNull()
    val topRelayAccounts = remember(accounts, quotas, config.accountPoolRelayConfig, effectiveHostAccount, servingAccountId) {
        if (isRelayEnabled) {
            viewModel.getTopRelayBackupAccounts(effectiveHostAccount?.id)
        } else {
            emptyList()
        }
    }
    val isCurrentlyRelaying = isRelayEnabled && servingAccountId != null && servingAccountId != effectiveHostAccount?.id

    val currentRelayAccount: AccountInfo? = topRelayAccounts.firstOrNull()
    val nextRelayAccount: AccountInfo? = topRelayAccounts.getOrNull(1)

    // 过滤与排序 (交由纯函数计算，解耦 UI 渲染层)
    val displayAccounts = remember(
        accounts,
        searchQuery,
        sortMode,
        quotas,
        effectiveHostAccount,
        appCliActiveEmail,
        ideActiveEmail,
        isRelayEnabled,
        topRelayAccounts
    ) {
        AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = searchQuery,
            sortMode = sortMode,
            quotas = quotas,
            effectiveHostAccount = effectiveHostAccount,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            isRelayEnabled = isRelayEnabled,
            topRelayAccounts = topRelayAccounts
        )
    }


    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        // 1. 顶部主标题
        val accountsBadge = if (searchQuery.isNotBlank() && displayAccounts.size != accounts.size) {
            "${displayAccounts.size}/${accounts.size}"
        } else {
            "${accounts.size}"
        }
        PageHeader(
            title = s.navAccounts,
            badge = accountsBadge
        )

        // 2. 现代毛玻璃浮岛顶栏操作栏
        StudioGlassSurface(
            modifier = Modifier
                .fillMaxWidth()
                .tourAnchor(TourStep.ACCOUNTS_MANAGE, tourManager),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                        vertical = StudioDesignTokens.Padding.topBarVertical
                    ),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧工具组: [搜索框] + [排序 Chip 胶囊]
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.sm)
                ) {
                    // 搜索输入框 (Studio 沉稳精致设计)
                    StudioSearchField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        placeholder = s.accountsSearchPlaceholder,
                        modifier = Modifier
                            .width(StudioDesignTokens.Sizes.searchFieldWidth)
                            .height(StudioDesignTokens.Sizes.searchFieldHeight)
                    )

                    // 智能排序 Chip
                    StudioTooltip(text = if (sortMode == AccountsSortMode.QUOTA_DESC) s.accountsSortByQuotaDescActive else s.accountsSortByQuotaDesc) {
                        FilterChip(
                            selected = sortMode == AccountsSortMode.QUOTA_DESC,
                            onClick = {
                                sortMode = if (sortMode == AccountsSortMode.QUOTA_DESC) {
                                    AccountsSortMode.DEFAULT
                                } else {
                                    AccountsSortMode.QUOTA_DESC
                                }
                            },
                            label = {
                                Text(
                                    text = s.accountsSortChipLabel,
                                    fontSize = StudioDesignTokens.TextSize.label,
                                    fontWeight = if (sortMode == AccountsSortMode.QUOTA_DESC) FontWeight.Bold else FontWeight.Medium
                                )
                            },
                            leadingIcon = {
                                @Suppress("DEPRECATION")
                                Icon(
                                    imageVector = Icons.Outlined.Sort,
                                    contentDescription = null,
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                )
                            },
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                            modifier = Modifier.height(StudioDesignTokens.Sizes.chipHeight),
                            border = FilterChipDefaults.filterChipBorder(
                                enabled = true,
                                selected = sortMode == AccountsSortMode.QUOTA_DESC,
                                borderColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f),
                                selectedBorderColor = MaterialTheme.colorScheme.primary
                            ),
                            colors = FilterChipDefaults.filterChipColors(
                                containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                                labelColor = MaterialTheme.colorScheme.onSurface,
                                iconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                                selectedContainerColor = MaterialTheme.colorScheme.primaryContainer,
                                selectedLabelColor = MaterialTheme.colorScheme.onPrimaryContainer,
                                selectedLeadingIconColor = MaterialTheme.colorScheme.onPrimaryContainer
                            )
                        )
                    }
                }

                // 右侧功能图标组: [MD3 添加按钮] + [辅助图标组]
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.sm - 2.dp)
                ) {
                    // MD3 主按钮: 添加账号 (Studio 统一 Primary 品牌色)
                    StudioTooltip(text = s.accountsAddAccountTooltip) {
                        Button(
                            onClick = { showAddDialog = true },
                            modifier = Modifier.height(StudioDesignTokens.Sizes.topButtonHeight),
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                            contentPadding = PaddingValues(horizontal = AppTokens.Spacing.content, vertical = 0.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Add,
                                contentDescription = null,
                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                            )
                            Spacer(modifier = Modifier.width(AppTokens.Spacing.xs))
                            Text(
                                text = s.accountsAddAccount,
                                fontSize = StudioDesignTokens.TextSize.body,
                                fontWeight = FontWeight.Bold
                            )
                        }
                    }

                    // 辅助功能胶囊工具条: [刷新] [脱敏] [导出] [智能切号]
                    Surface(
                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                        border = androidx.compose.foundation.BorderStroke(
                            1.dp,
                            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
                        ),
                        modifier = Modifier.height(StudioDesignTokens.Sizes.topButtonHeight)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                            modifier = Modifier.padding(horizontal = 4.dp)
                        ) {
                            // 刷新全量配额
                            StudioTooltip(text = s.accountsRefreshAllTooltip) {
                                IconButton(
                                    onClick = { viewModel.refreshAllQuotas() },
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                ) {
                                    if (isRefreshingQuotas) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                            strokeWidth = 2.dp,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    } else {
                                        Icon(
                                            imageVector = Icons.Outlined.Refresh,
                                            contentDescription = s.accountsRefreshAllTooltip,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                    }
                                }
                            }

                            // 配额自动刷新设置
                            StudioTooltip(
                                text = s.accountsAutoRefreshTooltip(
                                    config.quotaActiveIntervalSeconds,
                                    config.quotaBackgroundIntervalSeconds / 60
                                )
                            ) {
                                IconButton(
                                    onClick = { showQuotaRefreshConfigDialog = true },
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Timer,
                                        contentDescription = s.quotaRefreshTitle,
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                        tint = if (config.quotaAutoRefreshEnabled) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }

                            // 自动换号设置 (对齐 Cockpit 插件规范)
                            StudioTooltip(
                                text = if (config.accountPoolRelayConfig.enabled) s.accountsRelaySettingsTooltipEnabled else s.accountsRelaySettingsTooltipDisabled
                            ) {
                                IconButton(
                                    onClick = { showAccountPoolRelayConfigDialog = true },
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.SyncAlt,
                                        contentDescription = s.accountsRelaySettingsContentDesc,
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                        tint = if (config.accountPoolRelayConfig.enabled) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }

                            // 隐私脱敏开关
                            StudioTooltip(text = if (isPrivacyMode) s.accountsPrivacyShowTooltip else s.accountsPrivacyHideTooltip) {
                                IconButton(
                                    onClick = { viewModel.togglePrivacyMode() },
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                ) {
                                    Icon(
                                        imageVector = if (isPrivacyMode) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                        contentDescription = if (isPrivacyMode) s.accountsPrivacyShowTooltip else s.accountsPrivacyHideTooltip,
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                        tint = if (isPrivacyMode) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }

                            // 导出账号
                            var showExportMenu by remember { mutableStateOf(false) }

                            Box {
                                StudioTooltip(text = s.accountsExportTooltip) {
                                    IconButton(
                                        onClick = { showExportMenu = true },
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.FileDownload,
                                            contentDescription = s.accountsExportTooltip,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                    }
                                }

                                StudioDropdownMenu(
                                    expanded = showExportMenu,
                                    onDismissRequest = { showExportMenu = false }
                                ) {
                                    StudioDropdownMenuItem(
                                        text = s.accountsExportCopyToClipboard,
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Outlined.ContentCopy,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                            )
                                        },
                                        onClick = {
                                            showExportMenu = false
                                            val count =
                                                viewModel.accounts.value.count { it.tokens.refreshToken.isNotBlank() }
                                            val exportedJson = viewModel.exportAccountsJson()
                                            if (copyToClipboard(exportedJson)) {
                                                viewModel.showNotice(
                                                    s.accountsExportCopiedNotice(count),
                                                    NoticeKind.SUCCESS
                                                )
                                            }
                                        }
                                    )
                                    StudioDropdownMenuItem(
                                        text = s.accountsExportSaveJson,
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Outlined.FolderOpen,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                            )
                                        },
                                        onClick = {
                                            showExportMenu = false
                                            exportAccountsToFile(viewModel, s)
                                        }
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        // 智能接力看板 (Smart Relay Hub Banner)
        AnimatedVisibility(
            visible = isRelayEnabled,
            enter = fadeIn() + expandVertically(),
            exit = fadeOut() + shrinkVertically()
        ) {
            RelayHubBanner(
                isCurrentlyRelaying = isCurrentlyRelaying,
                currentRelayAccount = currentRelayAccount,
                nextRelayAccount = nextRelayAccount,
                quotas = quotas,
                threshold = config.accountPoolRelayConfig.preemptiveThresholdPercent,
                enablePreemptive = config.accountPoolRelayConfig.enablePreemptiveRelay,
                isPrivacyMode = isPrivacyMode,
                isDark = isDark,
                s = s,
                onResetToHost = { viewModel.resetRelayToHostActive() },
                onOpenSettings = { showAccountPoolRelayConfigDialog = true },
                onCopyEmail = { email ->
                    if (copyToClipboard(email)) {
                        viewModel.showNotice(s.accountsCopiedEmail, NoticeKind.SUCCESS)
                    }
                }
            )
        }

        // 3. 底部虚拟化滚动区域 (账号列表 + 响应式网格)
        BoxWithConstraints(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
        ) {
            val availableWidth = maxWidth
            // 动态计算最佳列数 (正常桌面窗口默认一行显示 3 个卡片)
            val columns = if (viewMode == AccountsViewMode.GRID) {
                when {
                    availableWidth >= 1480.dp -> 4 // 宽屏/4K: 4 列
                    availableWidth >= 880.dp -> 3 // 正常桌面窗口: 一行显示 3 个
                    availableWidth >= 580.dp -> 2 // 分屏窗口: 2 列
                    else -> 1                      // 紧凑窄窗口: 1 列
                }
            } else {
                1 // 列表模式始终单列全宽
            }

            val accountRows = remember(displayAccounts, columns) {
                displayAccounts.chunked(columns)
            }

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                if (accounts.isEmpty()) {
                    item(key = "empty_accounts") {
                        EmptyAccountsCard(onAddClick = { showAddDialog = true })
                    }
                } else if (displayAccounts.isEmpty()) {
                    item(key = "empty_search") {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f))
                                .padding(36.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = s.accountsSearchNoMatch(searchQuery),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                } else {
                    items(
                        items = accountRows,
                        key = { row -> row.joinToString("_") { it.id } }
                    ) { rowAccounts ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(14.dp)
                        ) {
                            for (i in 0 until columns) {
                                if (i < rowAccounts.size) {
                                    val acc = rowAccounts[i]
                                    key(acc.id) {
                                        val matchesIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(
                                            ideActiveEmail,
                                            ignoreCase = true
                                        )
                                        val matchesAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(
                                            appCliActiveEmail,
                                            ignoreCase = true
                                        )

                                        val isServingThis = isRelayEnabled && servingAccountId != null && acc.id == servingAccountId && !matchesIde && !matchesAppCli
                                        val hasExplicitHost = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()
                                        val isFallbackHost = !hasExplicitHost && ((effectiveHostAccount != null && acc.id == effectiveHostAccount.id) || acc.isActive)

                                        val standbyLabel = when {
                                            !isRelayEnabled || matchesIde || matchesAppCli || isFallbackHost || isServingThis -> null
                                            currentRelayAccount != null && acc.id == currentRelayAccount.id -> s.accountsBadgePrimaryStandby
                                            nextRelayAccount != null && acc.id == nextRelayAccount.id -> if (isCurrentlyRelaying) s.accountsBadgeNextStandby else s.accountsBadgeSecondaryStandby
                                            else -> null
                                        }

                                        Box(
                                            modifier = Modifier.weight(1f)
                                        ) {
                                            StudioAccountCard(
                                                account = acc,
                                                quotaSnapshot = quotas[acc.id],
                                                isRefreshing = refreshingAccountIds.contains(acc.id),
                                                isPrivacyMode = isPrivacyMode,
                                                isIdeActive = matchesIde,
                                                isAppCliActive = matchesAppCli,
                                                isAppActive = isFallbackHost,
                                                isRelayServing = isServingThis,
                                                relayStandbyLabel = standbyLabel,
                                                isSwitching = isAccountSwitching,
                                                onSetActive = {
                                                    if (!isAccountSwitching) {
                                                        accountToSwitch = acc
                                                    }
                                                },
                                                onRefresh = {
                                                    viewModel.refreshSingleAccountQuota(acc.id)
                                                    viewModel.refreshAccountTokens(acc.email)
                                                },
                                                onCopyEmail = {
                                                    viewModel.showNotice(s.accountsCopiedEmail, NoticeKind.SUCCESS)
                                                },
                                                onCopyToken = {
                                                    if (copyToClipboard(acc.tokens.refreshToken)) {
                                                        viewModel.showNotice(s.accountsCopyToken, NoticeKind.SUCCESS)
                                                    }
                                                },
                                                onDelete = {
                                                    viewModel.showConfirmDialog(
                                                        AppViewModel.ConfirmDialogState(
                                                            title = s.accountsDeleteConfirmTitle,
                                                            message = s.accountsDeleteConfirmMsg(acc.email),
                                                            confirmLabel = s.accountsDeleteConfirmBtn,
                                                            isDestructive = true,
                                                            onConfirm = {
                                                                viewModel.removeAccount(acc.id)
                                                            }
                                                        )
                                                    )
                                                }
                                            )
                                        }
                                    }
                                } else {
                                    Spacer(modifier = Modifier.weight(1f))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showAddDialog) {
        AddAccountDialog(
            viewModel = viewModel,
            onDismiss = { showAddDialog = false }
        )
    }

    if (showQuotaRefreshConfigDialog) {
        QuotaRefreshConfigDialog(
            viewModel = viewModel,
            onDismiss = { showQuotaRefreshConfigDialog = false }
        )
    }

    if (showAccountPoolRelayConfigDialog) {
        AccountPoolRelayConfigDialog(
            config = config.accountPoolRelayConfig,
            accounts = accounts,
            onImmediateAutoSwitch = { viewModel.autoSwitchToBestAccountImmediately() },
            onSave = { newConfig ->
                viewModel.saveAccountPoolRelayConfig(newConfig)
            },
            onDismiss = { showAccountPoolRelayConfigDialog = false }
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
            isIdeRunning = isIdeRunning,
            isAppRunning = isAppRunning,
            isIdeActive = isTargetIdeActive,
            isPrivacyMode = isPrivacyMode,
            isSwitching = isAccountSwitching,
            onRelayImmediately = { acc ->
                viewModel.switchRelayAccountImmediately(acc)
                accountToSwitch = null
            },
            onConfirm = { applyToIde, applyToAppCli, restartIde, restartApp, rememberChoice ->
                if (!isAccountSwitching) {
                    if (rememberChoice) {
                        viewModel.saveLastSwitchChoice(applyToIde, applyToAppCli)
                    }
                    viewModel.switchAccount(targetAcc, applyToIde, applyToAppCli, restartIde, restartApp)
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

private fun exportAccountsToFile(
    viewModel: AppViewModel,
    s: com.yuzhiqiang.antigravity.i18n.Strings = com.yuzhiqiang.antigravity.i18n.currentStrings()
) {
    try {
        val targetFile = DesktopPlatformService.pickSaveFile(s.accountsExportDialogTitle, "antigravity_accounts.json", "json")
            ?: return
        val finalFile = if (targetFile.name.endsWith(".json", ignoreCase = true)) targetFile else File(targetFile.parentFile, "${targetFile.name}.json")
        val count = viewModel.accounts.value.count { it.tokens.refreshToken.isNotBlank() }
        val exportedJson = viewModel.exportAccountsJson()
        viewModel.viewModelScope.launch(Dispatchers.IO) {
            try {
                AtomicFileWriter.writeText(
                    target = finalFile,
                    content = exportedJson,
                    permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
                    disallowSymlinks = true
                ).getOrThrow()
                viewModel.showNotice(s.accountsExportSuccessNotice(count, finalFile.name), NoticeKind.SUCCESS)
            } catch (e: Exception) {
                viewModel.showNotice(s.accountsExportFailedNotice(e.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    } catch (e: Exception) {
        viewModel.showNotice(s.accountsExportFailedNotice(e.message ?: s.commonUnknown), NoticeKind.ERROR)
    }
}

/**
 * 账号智能接力看板 (Smart Relay Hub Banner)
 * 采用现代紧凑仪表盘式设计，严格消费系统主题令牌 (Theme Tokens)，层次分明：
 * 1. 顶部状态与控制栏：动态状态微指示灯、状态标题、策略标签、快捷操作工具组
 * 2. 底部备用队伍卡片组 (Standby Relay Cards)：明确体现每个账号当前是【待命中】还是【接力承接中】，并展示配额健康度
 */
@Composable
private fun RelayHubBanner(
    isCurrentlyRelaying: Boolean,
    currentRelayAccount: AccountInfo?,
    nextRelayAccount: AccountInfo?,
    quotas: Map<String, AccountQuotaSnapshot>,
    threshold: Int,
    enablePreemptive: Boolean,
    isPrivacyMode: Boolean,
    isDark: Boolean,
    s: com.yuzhiqiang.antigravity.i18n.sections.CoreStrings,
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
    s: com.yuzhiqiang.antigravity.i18n.sections.CoreStrings,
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




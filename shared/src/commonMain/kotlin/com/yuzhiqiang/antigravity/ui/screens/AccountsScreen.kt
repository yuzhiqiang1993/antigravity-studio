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
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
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
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard

import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import java.io.File

private enum class AccountsViewMode {
    GRID,
    LIST
}

private enum class AccountsSortMode {
    DEFAULT,
    QUOTA_DESC,
    EMAIL_ASC
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AccountsScreen(
    viewModel: AppViewModel,
    modifier: Modifier = Modifier
) {
    val s = strings()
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
            viewModel.accountPoolManager.getTopRelayBackupAccounts(effectiveHostAccount?.id)
        } else {
            emptyList()
        }
    }
    val isCurrentlyRelaying = isRelayEnabled && servingAccountId != null && servingAccountId != effectiveHostAccount?.id

    val currentRelayAccount: AccountInfo? = topRelayAccounts.firstOrNull()
    val nextRelayAccount: AccountInfo? = topRelayAccounts.getOrNull(1)

    // 过滤与排序 (宿主登录/活跃主账号排在最前，紧随其后为最高替补与下一个替补账号)
    val displayAccounts = remember(
        accounts,
        searchQuery,
        sortMode,
        quotas,
        activeAccount,
        appCliActiveEmail,
        ideActiveEmail,
        servingAccountId,
        isRelayEnabled,
        currentRelayAccount,
        nextRelayAccount
    ) {
        val query = searchQuery.trim().lowercase()
        val list = if (query.isEmpty()) {
            accounts
        } else {
            accounts.filter { acc ->
                acc.email.lowercase().contains(query) ||
                        acc.displayName.lowercase().contains(query)
            }
        }

        val hasExplicitHostLogin = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()

        fun hostActiveRank(acc: AccountInfo): Int {
            val isIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(appCliActiveEmail, ignoreCase = true)

            // 1. 优先展示 App&CLI, IDE 正在登录的账号
            if (isIde && isAppCli) return 0 // 多宿主共同活跃排第 1 位
            if (isIde) return 1             // IDE 登录
            if (isAppCli) return 2          // App & CLI 登录

            // 若宿主未检测到任何明确的 IDE/CLI 登录，则以系统主账号作为兜底展示
            if (!hasExplicitHostLogin && ((effectiveHostAccount != null && acc.id == effectiveHostAccount.id) || acc.isActive)) {
                return 2
            }

            // 2. 然后显示最高的替补账号，然后展示下一个替补的账号
            if (isRelayEnabled) {
                if (currentRelayAccount != null && acc.id == currentRelayAccount.id) {
                    return 3 // 最高的替补账号（当前替补服务中或首选待命）
                }
                if (nextRelayAccount != null && acc.id == nextRelayAccount.id) {
                    return 4 // 下一个替补账号（下个待命或次选待命）
                }
            }

            // 3. 其他账号正常展示
            return 5
        }

        when (sortMode) {
            AccountsSortMode.DEFAULT -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenByDescending { it.isActive }
                        .thenBy { it.addedAt }
                )
            }

            AccountsSortMode.QUOTA_DESC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenByDescending { quotas[it.id]?.lowestQuotaPct() ?: 0 }
                )
            }

            AccountsSortMode.EMAIL_ASC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenBy { it.email.lowercase() }
                )
            }
        }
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

        // 自动换号运行态看板横条：只要开启了自动换号即常驻展示当前替补账号、下个替补账号以及当前激活状态
        fun formatEmail(email: String?): String {
            if (email.isNullOrBlank()) return s.accountsRelayNoAccount
            return if (isPrivacyMode) AppLog.maskEmail(email) else email
        }

        AnimatedVisibility(
            visible = isRelayEnabled,
            enter = fadeIn() + expandVertically(),
            exit = fadeOut() + shrinkVertically()
        ) {
            Surface(
                modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                color = if (isCurrentlyRelaying) {
                    MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.32f else 0.2f)
                } else {
                    MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.65f else 0.95f)
                },
                border = BorderStroke(
                    1.dp,
                    if (isCurrentlyRelaying) {
                        MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                    } else {
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.5f)
                    }
                )
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    // 左侧：Pipeline 状态与接力梯队流水线 (使用 indication = null 消除生硬难看的深灰 hover 遮罩)
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier
                            .weight(1f, fill = false)
                            .pointerHoverIcon(PointerIcon.Hand)
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null
                            ) { showAccountPoolRelayConfigDialog = true }
                    ) {
                        Icon(
                            imageVector = if (isCurrentlyRelaying) Icons.Outlined.Bolt else Icons.Outlined.SyncAlt,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            text = if (isCurrentlyRelaying) s.accountsRelayBannerRunning else s.accountsRelayBannerReady,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Bold,
                            color = if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface
                        )
                        Text(
                            text = "·",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.outlineVariant
                        )

                        // 1. 当前替补账号胶囊 (含激活状态指示)
                        Surface(
                            shape = RoundedCornerShape(AppTokens.Radius.pill),
                            color = if (isCurrentlyRelaying) {
                                MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f)
                            } else {
                                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.45f else 0.6f)
                            },
                            border = BorderStroke(
                                0.5.dp,
                                if (isCurrentlyRelaying) {
                                    MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                                } else {
                                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.6f)
                                }
                            )
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .clip(CircleShape)
                                        .background(
                                            if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary
                                            else MaterialTheme.colorScheme.outline.copy(alpha = 0.8f)
                                        )
                                )
                                Text(
                                    text = if (isCurrentlyRelaying) {
                                        s.accountsRelayCurrent(formatEmail(currentRelayAccount?.email))
                                    } else {
                                        s.accountsRelayPrimary(formatEmail(currentRelayAccount?.email))
                                    },
                                    fontSize = 11.5.sp,
                                    fontWeight = if (isCurrentlyRelaying) FontWeight.Bold else FontWeight.Medium,
                                    color = if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface
                                )
                                Text(
                                    text = if (isCurrentlyRelaying) s.accountsRelayServingStatus else s.accountsRelayStandbyStatus,
                                    fontSize = 10.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }

                        // 2. 流向箭头指示
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.ArrowForward,
                            contentDescription = null,
                            modifier = Modifier.size(12.dp),
                            tint = MaterialTheme.colorScheme.outlineVariant
                        )

                        // 3. 下一个接力生效账号胶囊
                        Surface(
                            shape = RoundedCornerShape(AppTokens.Radius.pill),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.35f),
                            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.45f))
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Text(
                                    text = if (nextRelayAccount != null) {
                                        s.accountsRelayNext(formatEmail(nextRelayAccount.email))
                                    } else {
                                        s.accountsRelayNextNone
                                    },
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Normal,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }

                        // 4. 阈值规则辅助提示
                        val threshold = config.accountPoolRelayConfig.preemptiveThresholdPercent
                        val enablePreemptive = config.accountPoolRelayConfig.enablePreemptiveRelay
                        val ruleText = if (enablePreemptive && threshold > 0) s.accountsRelayRuleThreshold(threshold) else s.accountsRelayRule429
                        Text(
                            text = "· $ruleText",
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }

                    // 右侧：快捷操作区
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        if (isCurrentlyRelaying) {
                            TextButton(
                                onClick = { viewModel.resetRelayToHostActive() },
                                modifier = Modifier.height(28.dp),
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)
                            ) {
                                Text(s.accountsRelaySwitchToHost, fontSize = 11.5.sp)
                            }
                        }
                        TextButton(
                            onClick = { showAccountPoolRelayConfigDialog = true },
                            modifier = Modifier.height(28.dp),
                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)
                        ) {
                            Text(s.accountsRelaySettingsBtn, fontSize = 11.5.sp)
                        }
                    }
                }
            }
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

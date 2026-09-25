package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Sort
import androidx.compose.material.icons.automirrored.outlined.TrendingDown
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.i18n.currentStrings
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.animation.studioRotating
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.components.tour.SpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import java.io.File


private fun exportAccountsToFile(
    viewModel: AccountViewModel,
    s: Strings
) {
    try {
        val targetFile = DesktopPlatformService.pickSaveFile(s.accountsExportDialogTitle, "antigravity_accounts.json", "json")
            ?: return
        val finalFile = if (targetFile.name.endsWith(".json", ignoreCase = true)) targetFile else File(targetFile.parentFile ?: File("."), "${targetFile.name}.json")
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
                UiEventBus.showNotice(s.accountsExportSuccessNotice(count, finalFile.name), NoticeKind.SUCCESS)
            } catch (e: Exception) {
                UiEventBus.showNotice(s.accountsExportFailedNotice(e.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    } catch (e: Exception) {
        UiEventBus.showNotice(s.accountsExportFailedNotice(e.message ?: s.commonUnknown), NoticeKind.ERROR)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun AccountsTopBar(
    searchQuery: String,
    onSearchQueryChange: (String) -> Unit,
    sortMode: AccountsSortMode,
    onSortModeChange: (AccountsSortMode) -> Unit,
    onAddAccountClick: () -> Unit,
    isRefreshingQuotas: Boolean,
    onRefreshAllQuotas: () -> Unit,
    config: AppConfig,
    onOpenQuotaRefreshConfigDialog: () -> Unit,
    isPrivacyMode: Boolean,
    onTogglePrivacyMode: () -> Unit,
    viewModel: AccountViewModel,
    s: Strings,
    onOpenClaudeScreeningDialog: () -> Unit = {},
    tourManager: SpotlightTourManager = LocalSpotlightTourManager.current,
    poolRelayContent: (@Composable () -> Unit)? = null,
    modifier: Modifier = Modifier
) {
        StudioGlassSurface(
            modifier = modifier
                .fillMaxWidth()
                .tourAnchor(TourStep.ACCOUNTS_MANAGE, tourManager),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                // 第一行：操作检索工具栏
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
                            onValueChange = onSearchQueryChange,
                            placeholder = s.accountsSearchPlaceholder,
                            modifier = Modifier
                                .width(StudioDesignTokens.Sizes.searchFieldWidth)
                                .height(StudioDesignTokens.Sizes.searchFieldHeight)
                        )

                        // 智能排序选择器 (支持默认、按配额、按 Claude 可用性)
                        var sortMenuExpanded by remember { mutableStateOf(false) }
                        val sortLabel = when (sortMode) {
                            AccountsSortMode.DEFAULT -> s.accountsSortByDefault
                            AccountsSortMode.QUOTA_DESC -> s.accountsSortChipLabel
                            AccountsSortMode.CLAUDE_AVAILABILITY -> s.accountsSortByClaudeAvailability
                            AccountsSortMode.EMAIL_ASC -> s.accountsSortByEmailAsc
                        }
                        val sortTooltip = when (sortMode) {
                            AccountsSortMode.DEFAULT -> s.accountsSortByDefault
                            AccountsSortMode.QUOTA_DESC -> s.accountsSortByQuotaDescActive
                            AccountsSortMode.CLAUDE_AVAILABILITY -> s.accountsSortByClaudeAvailabilityTooltip
                            AccountsSortMode.EMAIL_ASC -> s.accountsSortByEmailAscTooltip
                        }

                        Box {
                            StudioTooltip(text = sortTooltip) {
                                FilterChip(
                                    selected = sortMode != AccountsSortMode.DEFAULT,
                                    onClick = { sortMenuExpanded = true },
                                    label = {
                                        Text(
                                            text = sortLabel,
                                            fontSize = StudioDesignTokens.TextSize.label,
                                            fontWeight = if (sortMode != AccountsSortMode.DEFAULT) FontWeight.Bold else FontWeight.Medium
                                        )
                                    },
                                    leadingIcon = {
                                        if (sortMode == AccountsSortMode.CLAUDE_AVAILABILITY) {
                                            Icon(
                                                painter = painterResource(Res.drawable.ic_claude),
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                                tint = Color.Unspecified
                                            )
                                        } else if (sortMode == AccountsSortMode.EMAIL_ASC) {
                                            Icon(
                                                imageVector = Icons.Outlined.Email,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                            )
                                        } else {
                                            Icon(
                                                imageVector = Icons.AutoMirrored.Outlined.Sort,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                            )
                                        }
                                    },
                                    trailingIcon = {
                                        Icon(
                                            imageVector = Icons.Outlined.ArrowDropDown,
                                            contentDescription = null,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    },
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                                    modifier = Modifier.height(StudioDesignTokens.Sizes.chipHeight),
                                    border = FilterChipDefaults.filterChipBorder(
                                        enabled = true,
                                        selected = sortMode != AccountsSortMode.DEFAULT,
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

                            StudioDropdownMenu(
                                expanded = sortMenuExpanded,
                                onDismissRequest = { sortMenuExpanded = false }
                            ) {
                                StudioDropdownMenuItem(
                                    text = s.accountsSortByDefault,
                                    isSelected = sortMode == AccountsSortMode.DEFAULT,
                                    onClick = {
                                        onSortModeChange(AccountsSortMode.DEFAULT)
                                        sortMenuExpanded = false
                                    },
                                    leadingIcon = {
                                        Icon(Icons.AutoMirrored.Outlined.Sort, contentDescription = null, modifier = Modifier.size(15.dp))
                                    }
                                )
                                StudioDropdownMenuItem(
                                    text = s.accountsSortChipLabel,
                                    isSelected = sortMode == AccountsSortMode.QUOTA_DESC,
                                    onClick = {
                                        onSortModeChange(AccountsSortMode.QUOTA_DESC)
                                        sortMenuExpanded = false
                                    },
                                    leadingIcon = {
                                        Icon(Icons.AutoMirrored.Outlined.TrendingDown, contentDescription = null, modifier = Modifier.size(15.dp))
                                    }
                                )
                                StudioDropdownMenuItem(
                                    text = s.accountsSortByClaudeAvailability,
                                    isSelected = sortMode == AccountsSortMode.CLAUDE_AVAILABILITY,
                                    onClick = {
                                        onSortModeChange(AccountsSortMode.CLAUDE_AVAILABILITY)
                                        sortMenuExpanded = false
                                    },
                                    leadingIcon = {
                                        Icon(
                                            painter = painterResource(Res.drawable.ic_claude),
                                            contentDescription = null,
                                            modifier = Modifier.size(15.dp),
                                            tint = Color.Unspecified
                                        )
                                    }
                                )
                                StudioDropdownMenuItem(
                                    text = s.accountsSortByEmailAsc,
                                    isSelected = sortMode == AccountsSortMode.EMAIL_ASC,
                                    onClick = {
                                        onSortModeChange(AccountsSortMode.EMAIL_ASC)
                                        sortMenuExpanded = false
                                    },
                                    leadingIcon = {
                                        Icon(Icons.Outlined.Email, contentDescription = null, modifier = Modifier.size(15.dp))
                                    }
                                )
                            }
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
                                onClick = { onAddAccountClick() },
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

                    // 辅助功能胶囊工具条: [Claude 测试] [刷新] [定时刷新] [脱敏] [导出]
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
                            // Claude 可用性检测 (图标按钮，支持后台检测实时进度)
                            val screeningProgress by viewModel.claudeScreeningService.progress.collectAsState()
                            val isScreeningRunning = screeningProgress.isRunning
                            val screeningTooltip = if (isScreeningRunning) {
                                s.accountsClaudeScreeningRunningTooltip(
                                    screeningProgress.finishedCount,
                                    screeningProgress.totalCount
                                )
                            } else {
                                s.accountsClaudeScreeningTitle
                            }
                            StudioTooltip(text = screeningTooltip) {
                                IconButton(
                                    onClick = onOpenClaudeScreeningDialog,
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                ) {
                                    if (isScreeningRunning) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                            strokeWidth = 2.dp,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    } else {
                                        Icon(
                                            painter = painterResource(Res.drawable.ic_claude),
                                            contentDescription = s.accountsClaudeScreeningTitle,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                            tint = Color.Unspecified
                                        )
                                    }
                                }
                            }
                            // 刷新全量配额
                            StudioTooltip(text = s.accountsRefreshAllTooltip) {
                                IconButton(
                                    onClick = { onRefreshAllQuotas() },
                                    enabled = !isRefreshingQuotas,
                                    modifier = Modifier
                                        .size(StudioDesignTokens.Sizes.topIconButtonSize)
                                        .pointerHoverIcon(if (isRefreshingQuotas) PointerIcon.Default else PointerIcon.Hand)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Refresh,
                                        contentDescription = s.accountsRefreshAllTooltip,
                                        modifier = Modifier
                                            .size(StudioDesignTokens.Sizes.topIconInnerSize)
                                            .studioRotating(isRefreshingQuotas),
                                        tint = if (isRefreshingQuotas) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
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
                                    onClick = { onOpenQuotaRefreshConfigDialog() },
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

                            // 隐私脱敏开关
                            StudioTooltip(text = if (isPrivacyMode) s.accountsPrivacyShowTooltip else s.accountsPrivacyHideTooltip) {
                                IconButton(
                                    onClick = { onTogglePrivacyMode() },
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
                                                UiEventBus.showNotice(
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

            // 账号池调度栏 (通过极细分割线平滑过渡，零外部卡片间距)
            if (poolRelayContent != null) {
                HorizontalDivider(
                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                    thickness = 1.dp
                )
                poolRelayContent()
            }
        }
    }
}

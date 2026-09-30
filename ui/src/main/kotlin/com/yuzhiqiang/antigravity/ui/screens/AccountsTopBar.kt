package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import com.yuzhiqiang.antigravity.ui.dialogs.CreateOrRenameTagDialog
import androidx.compose.foundation.BorderStroke
import com.yuzhiqiang.antigravity.ui.theme.isDark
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
import androidx.compose.ui.text.style.TextOverflow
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
        viewModel.viewModelScope.launch(Dispatchers.IO) {
            try {
                val exportedJson = viewModel.exportAccountsJson()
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
    direction: AccountsSortDirection,
    onDirectionChange: (AccountsSortDirection) -> Unit,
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
                    // 左侧工具组: [搜索框] + [排序双热区胶囊]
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

                        // 排序与筛选复用一个入口，避免让展示偏好混入请求调度。
                        var sortMenuExpanded by remember { mutableStateOf(false) }
                        val sortLabel = sortMode.label(s, direction)
                        val isDesc = direction == AccountsSortDirection.DESC
                        val sortHint = when (sortMode) {
                            AccountsSortMode.DEFAULT -> s.accountsDefaultSortHint(isDesc)
                            AccountsSortMode.CLAUDE_PRIORITY -> s.accountsSortByClaudePriorityTooltip(isDesc)
                            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
                            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC -> s.accountsGeminiFieldSortHint(isDesc, isQuota = true)
                            AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC,
                            AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> s.accountsGeminiFieldSortHint(isDesc, isQuota = false)
                            AccountsSortMode.CLAUDE_AVAILABILITY -> s.accountsSortByClaudeAvailabilityTooltip(isDesc)
                            AccountsSortMode.EMAIL_ASC -> s.accountsSortByEmailAscTooltip
                        }
                        val sortTooltip = listOfNotNull(
                            sortLabel, sortHint, s.accountsDisplayOnlyHint
                        ).joinToString("\n")
                        val reverseDirectionTooltip =
                            "${s.accountsDirectionSection}: ${sortMode.directionLabel(direction, s)} → ${sortMode.directionLabel(direction.opposite, s)}"
                        val hasDisplayPreference = sortMode != AccountsSortMode.DEFAULT || direction != sortMode.defaultDirection

                        val chipShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm)
                        val chipContainerColor = if (hasDisplayPreference) {
                            MaterialTheme.colorScheme.primaryContainer
                        } else {
                            MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f)
                        }
                        val chipBorderColor = if (hasDisplayPreference) {
                            MaterialTheme.colorScheme.primary
                        } else {
                            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
                        }
                        val chipContentColor = if (hasDisplayPreference) {
                            MaterialTheme.colorScheme.onPrimaryContainer
                        } else {
                            MaterialTheme.colorScheme.onSurface
                        }
                        val chipIconColor = if (hasDisplayPreference) {
                            MaterialTheme.colorScheme.onPrimaryContainer
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        }

                        Box {
                            Row(
                                modifier = Modifier
                                    .widthIn(max = 310.dp)
                                    .height(StudioDesignTokens.Sizes.chipHeight)
                                    .clip(chipShape)
                                    .background(chipContainerColor)
                                    .border(1.dp, chipBorderColor, chipShape),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                // 左侧主热区：展开排序与筛选菜单
                                StudioTooltip(
                                    text = sortTooltip,
                                    modifier = Modifier.weight(1f, fill = false)
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxHeight()
                                            .pointerHoverIcon(PointerIcon.Hand)
                                            .clickable { sortMenuExpanded = true }
                                            .padding(start = 10.dp, end = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                                    ) {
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
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                                tint = chipIconColor
                                            )
                                        } else {
                                            Icon(
                                                imageVector = Icons.AutoMirrored.Outlined.Sort,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                                tint = chipIconColor
                                            )
                                        }
                                        Text(
                                            text = sortLabel,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            fontSize = StudioDesignTokens.TextSize.label,
                                            fontWeight = if (hasDisplayPreference) FontWeight.Bold else FontWeight.Medium,
                                            color = chipContentColor
                                        )
                                        Icon(
                                            imageVector = Icons.Outlined.ArrowDropDown,
                                            contentDescription = null,
                                            modifier = Modifier.size(15.dp),
                                            tint = chipIconColor
                                        )
                                    }
                                }

                                // 竖向细分割线
                                Box(
                                    modifier = Modifier
                                        .width(1.dp)
                                        .height(16.dp)
                                        .background(chipBorderColor.copy(alpha = 0.65f))
                                )

                                // 右侧快切热区：一键反转升/降序
                                StudioTooltip(text = reverseDirectionTooltip) {
                                    Box(
                                        modifier = Modifier
                                            .fillMaxHeight()
                                            .width(28.dp)
                                            .pointerHoverIcon(PointerIcon.Hand)
                                            .clickable { onDirectionChange(direction.opposite) },
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = if (direction == AccountsSortDirection.ASC) {
                                                Icons.Outlined.ArrowUpward
                                            } else {
                                                Icons.Outlined.ArrowDownward
                                            },
                                            contentDescription = reverseDirectionTooltip,
                                            modifier = Modifier.size(14.dp),
                                            tint = chipIconColor
                                        )
                                    }
                                }
                            }

                            StudioDropdownMenu(
                                expanded = sortMenuExpanded,
                                onDismissRequest = { sortMenuExpanded = false },
                                modifier = Modifier.widthIn(max = 360.dp).heightIn(max = 600.dp)
                            ) {
                                AccountsSortMenuContent(
                                    sortMode = sortMode,
                                    onSortModeChange = onSortModeChange,
                                    direction = direction,
                                    onDirectionChange = onDirectionChange,
                                    s = s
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
                            val isAutoRefreshActive = config.quotaAutoRefreshEnabled &&
                                    (config.quotaActiveIntervalSeconds > 0 || config.quotaBackgroundIntervalSeconds > 0)
                            StudioTooltip(
                                text = if (!config.quotaAutoRefreshEnabled) {
                                    s.accountsAutoRefreshTooltip(0, 0)
                                } else {
                                    s.accountsAutoRefreshTooltip(
                                        config.quotaActiveIntervalSeconds,
                                        config.quotaBackgroundIntervalSeconds / 60
                                    )
                                }
                            ) {
                                IconButton(
                                    onClick = { onOpenQuotaRefreshConfigDialog() },
                                    modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Timer,
                                        contentDescription = s.quotaRefreshTitle,
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                        tint = if (isAutoRefreshActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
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

            // 第二行：账号标签分组过滤栏
            val accountsList by viewModel.accounts.collectAsState()
            val selectedTag by viewModel.selectedTag.collectAsState()
            val allAvailableTags by viewModel.allAvailableTags.collectAsState()

            var tagToRename by remember { mutableStateOf<String?>(null) }
            var showCreateTagDialog by remember { mutableStateOf(false) }

            val tagCounts = remember(accountsList) {
                accountsList.flatMap { it.tags }.groupingBy { it }.eachCount()
            }
            val untaggedCount = remember(accountsList) {
                accountsList.count { it.tags.isEmpty() }
            }

            HorizontalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
                thickness = 1.dp
            )

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                        vertical = 5.dp
                    ),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 左侧可横向滑动的 Filter Chips
                val scrollState = rememberScrollState()
                Row(
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .horizontalScroll(scrollState),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    AccountTagFilterChip(
                        text = s.accountsTagAll,
                        count = accountsList.size,
                        isSelected = selectedTag == null,
                        onClick = { viewModel.selectTag(null) }
                    )

                    allAvailableTags.forEach { tag ->
                        val count = tagCounts[tag] ?: 0
                        var showTagMenu by remember { mutableStateOf(false) }
                        Box {
                            AccountTagFilterChip(
                                text = tag,
                                count = count,
                                isSelected = selectedTag == tag,
                                onClick = {
                                    viewModel.selectTag(if (selectedTag == tag) null else tag)
                                },
                                onLongClick = { showTagMenu = true }
                            )

                            StudioDropdownMenu(
                                expanded = showTagMenu,
                                onDismissRequest = { showTagMenu = false }
                            ) {
                                StudioDropdownMenuItem(
                                    text = s.accountsTagRename,
                                    leadingIcon = {
                                        Icon(
                                            Icons.Outlined.Edit,
                                            contentDescription = null,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                        )
                                    },
                                    onClick = {
                                        showTagMenu = false
                                        tagToRename = tag
                                    }
                                )
                                StudioDropdownMenuItem(
                                    text = s.accountsTagDelete,
                                    isDestructive = true,
                                    leadingIcon = {
                                        Icon(
                                            Icons.Outlined.Delete,
                                            contentDescription = null,
                                            modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                        )
                                    },
                                    onClick = {
                                        showTagMenu = false
                                        UiEventBus.showConfirmDialog(
                                            UiEventBus.ConfirmDialogState(
                                                title = s.accountsTagDelete,
                                                message = s.accountsTagDeleteConfirm(tag),
                                                confirmLabel = s.commonDelete,
                                                isDestructive = true,
                                                onConfirm = {
                                                    viewModel.deleteCustomTag(tag)
                                                    if (viewModel.selectedTag.value == tag) {
                                                        viewModel.selectTag(null)
                                                    }
                                                }
                                            )
                                        )
                                    }
                                )
                            }
                        }
                    }

                    if (untaggedCount > 0) {
                        AccountTagFilterChip(
                            text = s.accountsTagUntagged,
                            count = untaggedCount,
                            isSelected = selectedTag == "__UNTAGGED__",
                            onClick = {
                                viewModel.selectTag(if (selectedTag == "__UNTAGGED__") null else "__UNTAGGED__")
                            }
                        )
                    }
                }

                // 右侧：新建标签按钮
                StudioTooltip(text = s.accountsTagAdd) {
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.xs))
                            .pointerHoverIcon(PointerIcon.Hand)
                            .clickable { showCreateTagDialog = true }
                            .padding(horizontal = 6.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Add,
                            contentDescription = s.accountsTagAdd,
                            modifier = Modifier.size(13.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                        Text(
                            text = s.accountsTagAdd,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.primary
                        )
                    }
                }
            }

            if (showCreateTagDialog) {
                CreateOrRenameTagDialog(
                    onDismiss = { showCreateTagDialog = false },
                    onConfirm = { newTag ->
                        viewModel.createCustomTag(newTag)
                    }
                )
            }

            tagToRename?.let { oldTag ->
                CreateOrRenameTagDialog(
                    initialName = oldTag,
                    isRename = true,
                    onDismiss = { tagToRename = null },
                    onConfirm = { newName ->
                        viewModel.renameCustomTag(oldTag, newName)
                        tagToRename = null
                    }
                )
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

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun AccountTagFilterChip(
    text: String,
    count: Int,
    isSelected: Boolean,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)? = null
) {
    val isDark = MaterialTheme.isDark
    val shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs)

    val containerColor = if (isSelected) {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.6f else 0.85f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.45f)
    }

    val borderColor = if (isSelected) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
    }

    val textColor = if (isSelected) {
        MaterialTheme.colorScheme.onPrimaryContainer
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    Surface(
        shape = shape,
        color = containerColor,
        border = BorderStroke(1.dp, borderColor),
        modifier = Modifier
            .height(26.dp)
            .clip(shape)
            .pointerHoverIcon(PointerIcon.Hand)
            .let { mod ->
                if (onLongClick != null) {
                    mod.combinedClickable(onClick = onClick, onLongClick = onLongClick)
                } else {
                    mod.clickable(onClick = onClick)
                }
            }
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.5.dp)
        ) {
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 11.5.sp,
                    fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
                ),
                color = textColor
            )
            Text(
                text = count.toString(),
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 10.sp,
                    fontWeight = FontWeight.SemiBold
                ),
                color = if (isSelected) textColor else textColor.copy(alpha = 0.65f)
            )
        }
    }
}

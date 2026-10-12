package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import com.yuzhiqiang.antigravity.ui.dialogs.ManageAccountTagsDialog
import com.yuzhiqiang.antigravity.ui.dialogs.CreateOrRenameTagDialog
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Sort
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.animation.studioRotating
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.components.tour.SpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.withContext


private suspend fun exportAccountsToFile(
    platform: DesktopPlatform,
    viewModel: AccountViewModel,
    s: Strings
) {
    try {
        val targetPath = platform.pickSaveFile(s.accountsExportDialogTitle, "antigravity_accounts.json", "json")
            ?: return
        val finalPath = if (targetPath.endsWith(".json", ignoreCase = true)) targetPath else "$targetPath.json"
        val count = viewModel.accounts.value.count { it.tokens.refreshToken.isNotBlank() }
        val exportedJson = withContext(Dispatchers.IO) { viewModel.exportAccountsJson() }
        platform.writePrivateText(finalPath, exportedJson)
        UiEventBus.showNotice(s.accountsExportSuccessNotice(count, WorkspacePathUtils.fileName(finalPath)), NoticeKind.SUCCESS)
    } catch (e: CancellationException) {
        throw e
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
    onOpenWakeDialog: () -> Unit = {},
    tourManager: SpotlightTourManager = LocalSpotlightTourManager.current,
    poolRelayContent: (@Composable () -> Unit)? = null,
    modelTab: AccountModelTab = AccountModelTab.GEMINI,
    modifier: Modifier = Modifier
) {
    val platform = LocalDesktopPlatform.current
    val scope = rememberCoroutineScope()
    val accountsList by viewModel.accounts.collectAsStateWithLifecycle()
    val selectedTag by viewModel.selectedTag.collectAsStateWithLifecycle()
    val allAvailableTags by viewModel.allAvailableTags.collectAsStateWithLifecycle()
    var tagToRename by remember { mutableStateOf<String?>(null) }
    var showCreateTagDialog by remember { mutableStateOf(false) }
    var showManageTagsDialog by remember { mutableStateOf(false) }
    val tagCounts = remember(accountsList) {
        accountsList.flatMap { it.tags }.groupingBy { it }.eachCount()
    }
    val validAccountCount = remember(accountsList) {
        accountsList.count { it.tokens.refreshToken.isNotBlank() }
    }

        StudioGlassSurface(
            modifier = modifier
                .fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                // 第一行：操作检索工具栏
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .tourAnchor(TourStep.ACCOUNTS_MANAGE, tourManager)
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
                        AccountTagSearchField(
                            searchQuery = searchQuery,
                            onSearchQueryChange = onSearchQueryChange,
                            selectedTag = selectedTag,
                            onSelectTag = viewModel::selectTag,
                            allAvailableTags = allAvailableTags,
                            tagCounts = tagCounts,
                            totalCount = accountsList.size,
                            onManageTags = { showManageTagsDialog = true },
                            s = s,
                            modifier = Modifier
                                .width(StudioDesignTokens.Sizes.searchFieldWidth + 80.dp)
                                .height(StudioDesignTokens.Sizes.searchFieldHeight)
                        )

                        // 排序与筛选复用一个入口，避免让展示偏好混入请求调度。
                        var sortMenuExpanded by remember { mutableStateOf(false) }
                        val sortLabel = sortMode.tabAwareChipLabel(s, direction, modelTab)
                        val isDesc = direction == AccountsSortDirection.DESC
                        val sortHint = when (sortMode) {
                            AccountsSortMode.DEFAULT -> s.accountsDefaultSortHint(isDesc)
                            AccountsSortMode.CLAUDE_PRIORITY -> s.accountsSortByClaudePriorityTooltip(isDesc)
                            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
                            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC -> {
                                if (modelTab == AccountModelTab.CLAUDE) s.accountsClaudeFieldSortHint(isDesc, isQuota = true)
                                else s.accountsGeminiFieldSortHint(isDesc, isQuota = true)
                            }
                            AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC,
                            AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> {
                                if (modelTab == AccountModelTab.CLAUDE) s.accountsClaudeFieldSortHint(isDesc, isQuota = false)
                                else s.accountsGeminiFieldSortHint(isDesc, isQuota = false)
                            }
                            AccountsSortMode.CLAUDE_AVAILABILITY -> s.accountsSortByClaudeAvailabilityTooltip(isDesc)
                            AccountsSortMode.EMAIL_ASC -> s.accountsSortByEmailAscTooltip
                        }
                        val sortTooltip = listOfNotNull(
                            sortLabel, sortHint, s.accountsDisplayOnlyHint
                        ).joinToString("\n")
                        val reverseDirectionTooltip = if (sortMode == AccountsSortMode.DEFAULT || sortMode == AccountsSortMode.CLAUDE_PRIORITY) {
                            if (direction == AccountsSortDirection.DESC) "当前: 优先推荐 (点击反转)" else "当前: 逆序 (点击恢复优先推荐)"
                        } else {
                            "${s.accountsDirectionSection}: ${sortMode.directionLabel(direction, s)} → ${sortMode.directionLabel(direction.opposite, s)}"
                        }
                        val hasDisplayPreference = when (modelTab) {
                            AccountModelTab.CLAUDE -> sortMode != AccountsSortMode.CLAUDE_PRIORITY || direction != sortMode.defaultDirection
                            AccountModelTab.GEMINI -> sortMode != AccountsSortMode.DEFAULT || direction != sortMode.defaultDirection
                        }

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
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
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
                                            modifier = Modifier.size(16.dp),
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
                                    modelTab = modelTab,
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
                                    fontSize = StudioDesignTokens.TextSize.label,
                                    fontWeight = FontWeight.SemiBold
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
                            // 1. 刷新全量配额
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

                            // 2. 配额自动刷新设置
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

                            // 3. 隐私脱敏开关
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

                            // 4. 更多操作下拉菜单: [一键唤醒与体检] [导出与备份]
                            val wakeProgress by viewModel.wakeProgress.collectAsStateWithLifecycle()
                            val isWakeRunning = wakeProgress.isRunning

                            var showMoreMenu by remember { mutableStateOf(false) }

                            Box {
                                val moreTooltipText = if (isWakeRunning) {
                                    s.accountsWakeStatusRunning(wakeProgress.finishedCount, wakeProgress.totalCount)
                                } else {
                                    s.accountsMoreActionsTooltip
                                }

                                StudioTooltip(text = moreTooltipText) {
                                    IconButton(
                                        onClick = { showMoreMenu = true },
                                        modifier = Modifier.size(StudioDesignTokens.Sizes.topIconButtonSize)
                                    ) {
                                        if (isWakeRunning) {
                                            CircularProgressIndicator(
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                                strokeWidth = 2.dp,
                                                color = MaterialTheme.colorScheme.primary
                                            )
                                        } else {
                                            Icon(
                                                imageVector = Icons.Outlined.MoreVert,
                                                contentDescription = s.accountsMoreActionsTooltip,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.topIconInnerSize),
                                                tint = MaterialTheme.colorScheme.onSurfaceVariant
                                            )
                                        }
                                    }
                                }

                                StudioDropdownMenu(
                                    expanded = showMoreMenu,
                                    onDismissRequest = { showMoreMenu = false }
                                ) {
                                    // 一键唤醒与体检
                                    StudioDropdownMenuItem(
                                        text = s.accountsWakeTitle,
                                        leadingIcon = {
                                            if (isWakeRunning) {
                                                CircularProgressIndicator(
                                                    modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                                    strokeWidth = 2.dp,
                                                    color = MaterialTheme.colorScheme.primary
                                                )
                                            } else {
                                                Icon(
                                                    imageVector = Icons.Outlined.Bolt,
                                                    contentDescription = null,
                                                    modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize),
                                                    tint = MaterialTheme.colorScheme.primary
                                                )
                                            }
                                        },
                                        trailingText = if (isWakeRunning) "${wakeProgress.finishedCount}/${wakeProgress.totalCount}" else null,
                                        onClick = {
                                            showMoreMenu = false
                                            onOpenWakeDialog()
                                        }
                                    )

                                    HorizontalDivider(
                                        modifier = Modifier.padding(vertical = 4.dp),
                                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
                                    )

                                    StudioMenuSectionHeader(text = s.accountsExportSectionHeader)

                                    // 复制全部账号 (JSON)
                                    StudioDropdownMenuItem(
                                        text = s.accountsExportCopyToClipboard,
                                        enabled = validAccountCount > 0,
                                        trailingText = if (validAccountCount > 0) s.accountsExportCountBadge(validAccountCount) else null,
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Outlined.ContentCopy,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                            )
                                        },
                                        onClick = {
                                            showMoreMenu = false
                                            scope.launch {
                                                val exportedJson = withContext(Dispatchers.IO) {
                                                    viewModel.exportAccountsJson()
                                                }
                                                if (platform.copyToClipboard(exportedJson)) {
                                                    UiEventBus.showNotice(
                                                        s.accountsExportCopiedNotice(validAccountCount),
                                                        NoticeKind.SUCCESS
                                                    )
                                                }
                                            }
                                        }
                                    )

                                    // 导出账号为 JSON 文件...
                                    StudioDropdownMenuItem(
                                        text = s.accountsExportSaveJson,
                                        enabled = validAccountCount > 0,
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Outlined.FolderOpen,
                                                contentDescription = null,
                                                modifier = Modifier.size(StudioDesignTokens.Sizes.cardActionIconSize)
                                            )
                                        },
                                        onClick = {
                                            showMoreMenu = false
                                            scope.launch { exportAccountsToFile(platform, viewModel, s) }
                                        }
                                    )
                                }
                            }
                        }
                    }
                }
            }

            StudioDialogHost(visible = showManageTagsDialog) {
                ManageAccountTagsDialog(
                    tags = allAvailableTags,
                    tagCounts = tagCounts,
                    onDismiss = { showManageTagsDialog = false },
                    onCreate = { showCreateTagDialog = true },
                    onRename = { tagToRename = it },
                    onDelete = { tag ->
                        UiEventBus.showConfirmDialog(
                            UiEventBus.ConfirmDialogState(
                                title = s.accountsTagDelete,
                                message = s.accountsTagDeleteConfirm(tag),
                                confirmLabel = s.commonDelete,
                                isDestructive = true,
                                onConfirm = {
                                    viewModel.deleteCustomTag(tag)
                                    if (viewModel.selectedTag.value == tag) viewModel.selectTag(null)
                                }
                            )
                        )
                    },
                    s = s
                )
            }

            StudioDialogHost(visible = showCreateTagDialog) {
                CreateOrRenameTagDialog(
                    onDismiss = { showCreateTagDialog = false },
                    onConfirm = { newTag ->
                        viewModel.createCustomTag(newTag)
                    }
                )
            }

            StudioDialogHost(value = tagToRename) { oldTag ->
                CreateOrRenameTagDialog(
                    initialName = oldTag,
                    isRename = true,
                    onDismiss = { tagToRename = null },
                    onConfirm = { newName ->
                        viewModel.renameCustomTag(oldTag, newName)
                        if (viewModel.selectedTag.value == oldTag) viewModel.selectTag(newName)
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

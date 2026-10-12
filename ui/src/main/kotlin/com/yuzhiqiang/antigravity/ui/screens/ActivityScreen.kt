package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost

import androidx.compose.animation.*
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.i18n.sections.ActivityStrings
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.presentation.ActivityViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import org.koin.compose.viewmodel.koinViewModel

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ActivityScreen(
    modifier: Modifier = Modifier,
    onOpenNetworkSettings: () -> Unit = {},
    activityViewModel: ActivityViewModel = koinViewModel()
) {
    val s = strings()
    val tourManager = LocalSpotlightTourManager.current
    val config by activityViewModel.config.collectAsStateWithLifecycle()
    val logs by activityViewModel.activityLogs.collectAsStateWithLifecycle()
    val costs by activityViewModel.activityCosts.collectAsStateWithLifecycle()
    val executionStates by activityViewModel.executionStates.collectAsStateWithLifecycle()
    val officialModels by activityViewModel.officialModels.collectAsStateWithLifecycle()
    val isPrivacyMode by activityViewModel.isPrivacyMode.collectAsStateWithLifecycle()
    val currentPage by activityViewModel.currentPage.collectAsStateWithLifecycle()
    val pageSize by activityViewModel.pageSize.collectAsStateWithLifecycle()
    val dbTotalCount by activityViewModel.totalCount.collectAsStateWithLifecycle()
    val motion = com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current
    val autoScroll = config.activityAutoScroll
    val listState = rememberLazyListState()
    var searchQuery by remember { mutableStateOf("") }
    var debouncedQuery by remember { mutableStateOf("") }
    LaunchedEffect(searchQuery) {
        delay(200.milliseconds)
        debouncedQuery = searchQuery.trim()
    }
    var activityFilter by remember { mutableStateOf(ActivityLogFilter()) }
    var filterResetKey by remember { mutableIntStateOf(0) }
    var selectedLog by remember { mutableStateOf<ActivityLog?>(null) }
    var lastSelectedLog by remember { mutableStateOf<ActivityLog?>(null) }
    if (selectedLog != null) {
        lastSelectedLog = selectedLog
    }
    var showModelLatencyStats by remember { mutableStateOf(false) }
    var showFilterDialog by remember { mutableStateOf(false) }
    var showClearConfirmDialog by remember { mutableStateOf(false) }
    val normalizedQuery = debouncedQuery

    fun resetActivityFilters() {
        activityFilter = ActivityLogFilter()
        searchQuery = ""
        debouncedQuery = ""
        filterResetKey++
    }

    val filterCounts = rememberActivityFilterCounts(logs)
    val displayedLogs = rememberActivityDisplayedLogs(
        logs = logs,
        normalizedQuery = normalizedQuery,
        activityFilter = activityFilter,
        s = s
    )

    // 切换到日志模块时立即滚动到最顶部
    LaunchedEffect(Unit) {
        if (currentPage == 1 && displayedLogs.isNotEmpty()) {
            listState.scrollToItem(0)
        }
    }

    LaunchedEffect(tourManager.currentStep, tourManager.isActive) {
        if (tourManager.isActive && tourManager.currentStep == TourStep.ACTIVITY_LOGS) {
            if (currentPage != 1) activityViewModel.setPage(1)
            if (displayedLogs.isNotEmpty()) listState.scrollToItem(0)
        }
    }

    // 实时日志到达、自动滚动开关开启、或切回第一页时，及时瞬时滚动到最顶部
    LaunchedEffect(displayedLogs.firstOrNull()?.id, autoScroll, currentPage) {
        if (autoScroll && currentPage == 1 && displayedLogs.isNotEmpty()) {
            listState.scrollToItem(0)
        }
    }

    // 分页切换或每页条数变动时，滚动到当前页最顶部
    LaunchedEffect(currentPage, pageSize) {
        if (displayedLogs.isNotEmpty()) {
            listState.scrollToItem(0)
        }
    }
    val statistics = rememberActivityStatistics(displayedLogs)

    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.pageSection)
    ) {
        PageHeader(
            title = s.activityTitle,
            badge = if (logs.isNotEmpty()) "${logs.size}" else null
        )

        val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .tourAnchor(TourStep.ACTIVITY_LOGS, tourManager),
            shape = RoundedCornerShape(14.dp),
            color = StudioGlassTokens.cardBackgroundColor(isDark),
            border = BorderStroke(StudioGlassTokens.borderWidth, StudioGlassTokens.cleanBorderColor(isDark, false)),
            shadowElevation = StudioGlassTokens.cardElevation
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(16.dp)
            ) {
                // 顶部工具栏：全文搜索 + 筛选弹窗按钮 + 自动滚动 + 清空日志
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        StudioSearchField(
                            value = searchQuery,
                            onValueChange = { searchQuery = it },
                            placeholder = s.activitySearchPlaceholder,
                            height = StudioDesignTokens.Sizes.topButtonHeight,
                            fontSize = StudioDesignTokens.TextSize.label,
                            modifier = Modifier.width(280.dp)
                        )

                        if (config.collectNonChatLogs) {
                            ActivityOnlyAiChatToggleButton(
                                isOnlyAiChat = activityFilter.onlyAiChat,
                                onClick = {
                                    activityFilter = activityFilter.copy(onlyAiChat = !activityFilter.onlyAiChat)
                                },
                                s = s
                            )
                        }

                        ActivityFilterButton(
                            isFiltered = activityFilter.isActive,
                            filterCount = activityFilter.activeCount,
                            onClick = { showFilterDialog = true },
                            s = s
                        )
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        OutlinedButton(
                            onClick = { activityViewModel.setAutoScroll(!autoScroll) },
                            modifier = Modifier.height(com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens.Sizes.topButtonHeight),
                            shape = RoundedCornerShape(com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens.CornerRadius.sm),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
                            colors = ButtonDefaults.outlinedButtonColors(
                                containerColor = if (autoScroll) {
                                    MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                                } else {
                                    MaterialTheme.colorScheme.surface
                                },
                                contentColor = if (autoScroll) {
                                    MaterialTheme.colorScheme.primary
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                }
                            ),
                            border = BorderStroke(
                                1.dp,
                                if (autoScroll) {
                                    MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                                } else {
                                    StudioGlassTokens.cleanBorderColor(isDark, false)
                                }
                            )
                        ) {
                            if (autoScroll) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .background(
                                            com.yuzhiqiang.antigravity.ui.theme.AppStatusColors.success,
                                            androidx.compose.foundation.shape.CircleShape
                                        )
                                )
                                Spacer(Modifier.width(6.dp))
                            }
                            Icon(
                                imageVector = if (autoScroll) Icons.Outlined.PlayArrow else Icons.Outlined.Pause,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = s.activityAutoScroll,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontWeight = if (autoScroll) FontWeight.SemiBold else FontWeight.Medium,
                                    fontSize = 12.sp
                                )
                            )
                        }

                        OutlinedButton(
                            onClick = { showClearConfirmDialog = true },
                            modifier = Modifier.height(com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens.Sizes.topButtonHeight),
                            shape = RoundedCornerShape(com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens.CornerRadius.sm),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                            border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark, false))
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.DeleteSweep,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = s.activityClear,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontWeight = FontWeight.Medium,
                                    fontSize = 12.sp
                                )
                            )
                        }
                    }
                }

                if (activityFilter.isActive || normalizedQuery.isNotEmpty()) {
                    Spacer(Modifier.height(10.dp))
                    ActivityFilterSummaryRow(
                        filter = activityFilter,
                        shownCount = displayedLogs.size,
                        totalCount = logs.size,
                        onFilterChange = { activityFilter = it },
                        onResetAll = ::resetActivityFilters,
                        s = s
                    )
                }

                Spacer(Modifier.height(14.dp))

                // 指标卡片（动态展示当前筛选范围下的总数、异常、首字耗时、输出速率、会话耗时、缓存命中率）
                ActivityMetricsRow(
                    totalCount = displayedLogs.size,
                    failedCount = statistics.failedCount,
                    averageFirstTokenMs = statistics.averageFirstTokenMs,
                    averageTps = statistics.averageTps ?: statistics.averageE2eTps,
                    isE2eTps = statistics.averageTps == null && statistics.averageE2eTps != null,
                    averageDuration = statistics.averageDuration,
                    overallCacheHitRate = statistics.overallCacheHitRate,
                    filter = activityFilter,
                    onFilterChange = { activityFilter = it },
                    onShowModelLatencyStats = { showModelLatencyStats = true },
                    s = s
                )

                Spacer(Modifier.height(14.dp))

                BoxWithConstraints(Modifier.fillMaxWidth().weight(1f)) {
                    val showInspector = isActivityInspectorShown(maxWidth)
                    val inspectorWidth = calculateActivityInspectorWidth(maxWidth)
                    Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                        Column(Modifier.weight(1f).fillMaxHeight()) {
                            if (displayedLogs.isEmpty()) {
                                EmptyStateView(
                                    icon = if (logs.isEmpty()) Icons.Outlined.History else Icons.Outlined.SearchOff,
                                    title = if (logs.isEmpty()) s.activityEmpty else s.activityNoMatchingLogs,
                                    description = if (logs.isEmpty()) s.activityEmptyDesc else s.activityNoMatchingDesc,
                                    modifier = Modifier.weight(1f)
                                )
                            } else {
                                LazyColumn(
                                    state = listState,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .weight(1f),
                                    contentPadding = PaddingValues(top = 2.dp),
                                    verticalArrangement = Arrangement.spacedBy(12.dp)
                                ) {
                                    items(
                                        items = displayedLogs,
                                        key = { it.id },
                                        contentType = { "activity_log_row" }
                                    ) { log ->
                                        val rowCost = costs[log.id]
                                        val rowExecution = executionStates[log.id]
                                        val uiModel = remember(log, isPrivacyMode, rowExecution, rowCost, s) {
                                            log.toUiModel(
                                                s = s,
                                                isPrivacyMode = isPrivacyMode,
                                                execution = rowExecution,
                                                cost = rowCost
                                            )
                                        }
                                        ActivityLogRow(
                                            uiModel = uiModel,
                                            searchQuery = searchQuery,
                                            onClick = { selectedLog = log },
                                            isDebugMode = config.isDebugMode,
                                            isSelected = selectedLog?.id == log.id,
                                            s = s,
                                            onCopyNotice = { UiEventBus.showNotice(it) }
                                        )
                                    }
                                }
                            }

                        }
                        AnimatedVisibility(
                            visible = showInspector && selectedLog != null,
                            enter = expandHorizontally(tween(motion.duration(AppTokens.Motion.containerEnter))) + fadeIn(tween(motion.duration(AppTokens.Motion.navigationEnter))),
                            exit = shrinkHorizontally(tween(motion.duration(AppTokens.Motion.containerExit))) + fadeOut(tween(motion.duration(AppTokens.Motion.navigationExit)))
                        ) {
                            Box(Modifier.width(inspectorWidth).fillMaxHeight()) {
                                val displayedLog = selectedLog ?: lastSelectedLog
                                com.yuzhiqiang.antigravity.ui.animation.StudioPageTransition(
                                    targetState = displayedLog,
                                    contentKey = { it?.id },
                                    modifier = Modifier.fillMaxSize()
                                ) { selected ->
                                    if (selected != null) {
                                        val log = logs.firstOrNull { it.id == selected.id } ?: selected
                                        key(log.id) {
                                            com.yuzhiqiang.antigravity.ui.dialogs.ActivityDetailDialog(
                                                log = log,
                                                cost = costs[log.id],
                                                onDismiss = { selectedLog = null },
                                                readToolExecutions = activityViewModel.activityService::readToolExecutions,
                                                onCopyNotice = { UiEventBus.showNotice(it) },
                                                onOpenNetworkSettings = onOpenNetworkSettings,
                                                isDebugMode = config.isDebugMode,
                                                isPrivacyMode = isPrivacyMode,
                                                embedded = true
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                    if (!showInspector) {
                        StudioDialogHost(value = selectedLog) { selected ->
                            val log = logs.firstOrNull { it.id == selected.id } ?: selected
                            key(log.id) {
                                com.yuzhiqiang.antigravity.ui.dialogs.ActivityDetailDialog(
                                    log = log,
                                    cost = costs[log.id],
                                    onDismiss = { selectedLog = null },
                                    readToolExecutions = activityViewModel.activityService::readToolExecutions,
                                    onCopyNotice = { UiEventBus.showNotice(it) },
                                    onOpenNetworkSettings = onOpenNetworkSettings,
                                    isDebugMode = config.isDebugMode,
                                    isPrivacyMode = isPrivacyMode
                                )
                            }
                        }
                    }
                }
                Spacer(Modifier.height(6.dp))

                // 底部轻量桌面端分页控制栏
                val effectiveTotal = maxOf(dbTotalCount, logs.size)
                ActivityPaginationBar(
                    currentPage = currentPage,
                    pageSize = pageSize,
                    totalRecords = effectiveTotal,
                    s = s,
                    onPageChange = activityViewModel::setPage,
                    onPageSizeChange = activityViewModel::setPageSize,
                    onBackToLive = activityViewModel::jumpToLatestPage
                )
            }
        }
    }
    StudioDialogHost(visible = showModelLatencyStats) {
        com.yuzhiqiang.antigravity.ui.dialogs.ModelLatencyStatsDialog(
            logs = displayedLogs,
            config = config,
            officialModels = officialModels,
            onDismiss = { showModelLatencyStats = false }
        )
    }

    StudioDialogHost(visible = showClearConfirmDialog) {
        com.yuzhiqiang.antigravity.ui.dialogs.ConfirmDialog(
            title = s.activityClearConfirmTitle,
            message = s.activityClearConfirmMessage,
            confirmLabel = s.activityClear,
            isDestructive = true,
            onConfirm = {
                activityViewModel.clearLogs()
                selectedLog = null
                resetActivityFilters()
                showClearConfirmDialog = false
            },
            onDismiss = { showClearConfirmDialog = false }
        )
    }

    StudioDialogHost(visible = showFilterDialog) {
        ActivityFilterDialog(
            totalCount = logs.size,
            matchingCount = displayedLogs.size,
            clientCounts = filterCounts.clientCounts,
            endpointCounts = filterCounts.endpointCounts,
            routeCounts = filterCounts.routeCounts,
            statusCounts = filterCounts.statusCounts,
            filter = activityFilter,
            showEndpointsFilter = config.collectNonChatLogs,
            resetKey = filterResetKey,
            onFilterChange = { activityFilter = it },
            onResetAll = ::resetActivityFilters,
            onDismiss = { showFilterDialog = false },
            s = s
        )
    }
}

@Composable
private fun ActivityPaginationBar(
    currentPage: Int,
    pageSize: Int,
    totalRecords: Int,
    s: ActivityStrings,
    onPageChange: (Int) -> Unit,
    onPageSizeChange: (Int) -> Unit,
    onBackToLive: () -> Unit,
    modifier: Modifier = Modifier
) {
    val totalPages = maxOf(1, (totalRecords + pageSize - 1) / pageSize)

    Column(modifier = modifier.fillMaxWidth()) {
        HorizontalDivider(
            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
            thickness = 1.dp
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 8.dp, start = 2.dp, end = 2.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            // 左侧：条数与回到实时轻量微标签
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = s.activityTotalRecords(totalRecords),
                    style = MaterialTheme.typography.bodySmall.copy(
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                        fontSize = 12.sp
                    )
                )

                if (currentPage > 1) {
                    Surface(
                        onClick = onBackToLive,
                        shape = RoundedCornerShape(4.dp),
                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.1f)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
                        ) {
                            Text(
                                text = "⚡ " + s.activityBackToLive,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    color = MaterialTheme.colorScheme.primary,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium
                                )
                            )
                        }
                    }
                }
            }

            // 右侧：每页规格 + 紧凑翻页按键
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                // 每页条数选择器
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    listOf(20, 50, 100).forEach { size ->
                        val isSelected = pageSize == size
                        Surface(
                            onClick = { onPageSizeChange(size) },
                            shape = RoundedCornerShape(4.dp),
                            color = if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.12f) else androidx.compose.ui.graphics.Color.Transparent
                        ) {
                            Text(
                                text = "$size",
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 12.sp,
                                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                    color = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
                                ),
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
                            )
                        }
                    }
                    Text(
                        text = s.activityItemsPerPage,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                        ),
                        modifier = Modifier.padding(start = 4.dp)
                    )
                }

                // 细分隔线
                Box(
                    modifier = Modifier
                        .width(1.dp)
                        .height(12.dp)
                        .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f))
                )

                // 极简紧凑翻页
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    IconButton(
                        onClick = { onPageChange(currentPage - 1) },
                        enabled = currentPage > 1,
                        modifier = Modifier.size(24.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ChevronLeft,
                            contentDescription = s.activityPagePrev,
                            modifier = Modifier.size(16.dp),
                            tint = if (currentPage > 1) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.25f)
                        )
                    }

                    Text(
                        text = "$currentPage / $totalPages",
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontWeight = FontWeight.Medium,
                            fontSize = 13.sp,
                            color = MaterialTheme.colorScheme.onSurface
                        ),
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )

                    IconButton(
                        onClick = { onPageChange(currentPage + 1) },
                        enabled = currentPage < totalPages,
                        modifier = Modifier.size(24.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ChevronRight,
                            contentDescription = s.activityPageNext,
                            modifier = Modifier.size(16.dp),
                            tint = if (currentPage < totalPages) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.25f)
                        )
                    }
                }
            }
        }
    }
}

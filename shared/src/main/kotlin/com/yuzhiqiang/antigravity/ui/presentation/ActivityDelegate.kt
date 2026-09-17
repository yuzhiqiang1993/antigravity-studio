package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch

/**
 * 负责活动调用日志的数据流处理、多维指标统计、分页控制及清空管理。
 */
class ActivityDelegate(
    private val scope: CoroutineScope,
    private val configStore: ConfigStore
) {
    private val _currentPage = MutableStateFlow(1)
    val currentPage: StateFlow<Int> = _currentPage.asStateFlow()

    private val _pageSize = MutableStateFlow(50)
    val pageSize: StateFlow<Int> = _pageSize.asStateFlow()

    private val _historicalLogs = MutableStateFlow<List<ActivityLog>>(emptyList())

    val totalCount: StateFlow<Int> = ActivityDatabaseManager.observeTotalCount()
        .catch { emit(0) }
        .stateIn(scope, SharingStarted.WhileSubscribed(5000), 0)

    val activityLogs: StateFlow<List<ActivityLog>> = combine(
        ActivityRecorder.logs,
        _currentPage,
        _pageSize,
        _historicalLogs
    ) { liveLogs, page, pageSize, histLogs ->
        if (page == 1) {
            liveLogs.take(pageSize)
        } else {
            histLogs
        }
    }.stateIn(
        scope = scope,
        started = SharingStarted.WhileSubscribed(5000),
        initialValue = emptyList()
    )

    @OptIn(kotlinx.coroutines.FlowPreview::class)
    val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = ActivityRecorder.logs
        .debounce(300L)
        .map { logs ->
            if (logs.isEmpty()) {
                ProxySummaryMetrics()
            } else {
                val total = logs.size
                val failedCount = logs.count { it.statusCode >= 400 }
                val rate = ((total - failedCount) * 100f / total).toInt()
                val completed = logs.filter { !it.isPending && it.durationMs > 0 }
                val avgLatency = if (completed.isEmpty()) 0L else completed.map { it.durationMs }.average().toLong()
                ProxySummaryMetrics(
                    totalRequests = total,
                    successRateText = "$rate%",
                    avgLatencyText = com.yuzhiqiang.antigravity.ui.utils.formatDuration(avgLatency)
                )
            }
        }
        .stateIn(
            scope = scope,
            started = SharingStarted.WhileSubscribed(5000),
            initialValue = ProxySummaryMetrics()
        )

    private val _isPrivacyMode = MutableStateFlow(false)
    val isPrivacyMode: StateFlow<Boolean> = _isPrivacyMode.asStateFlow()

    fun togglePrivacyMode() {
        _isPrivacyMode.value = !_isPrivacyMode.value
    }

    fun setPage(page: Int) {
        val newPage = page.coerceAtLeast(1)
        _currentPage.value = newPage
        if (newPage > 1) {
            loadHistoricalLogs(newPage, _pageSize.value)
        }
    }

    fun setPageSize(size: Int) {
        val newSize = size.coerceIn(1, 200)
        _pageSize.value = newSize
        _currentPage.value = 1
    }

    fun jumpToLatestPage() {
        _currentPage.value = 1
    }

    private fun loadHistoricalLogs(page: Int, pageSize: Int) {
        scope.launch(Dispatchers.IO) {
            ActivityDatabaseManager.flush()
            val logs = ActivityDatabaseManager.getLogsPage(page, pageSize)
            _historicalLogs.value = logs
        }
    }

    fun clearLogs() {
        scope.launch(Dispatchers.IO) {
            ActivityRecorder.clear()
            ActivityDatabaseManager.flush()
            ActivityDatabaseManager.clearAll()
            _historicalLogs.value = emptyList()
            _currentPage.value = 1
        }
    }

    fun setAutoScroll(enabled: Boolean) {
        configStore.updateConfig { it.copy(activityAutoScroll = enabled) }
    }
}

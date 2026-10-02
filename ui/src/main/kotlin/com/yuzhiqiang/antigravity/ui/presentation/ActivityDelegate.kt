package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * 负责活动调用日志的数据流处理、多维指标统计、分页控制及清空管理。
 * 仅消费 [ActivityService]，不感知配置、代理缓存及持久化实现。
 */
class ActivityDelegate(
    private val scope: CoroutineScope,
    val service: ActivityService
) {
    private val configWriteMutex = Mutex()
    private val _currentPage = MutableStateFlow(1)
    val currentPage: StateFlow<Int> = _currentPage.asStateFlow()

    private val _pageSize = MutableStateFlow(50)
    val pageSize: StateFlow<Int> = _pageSize.asStateFlow()

    private data class PagedHistoricalLogs(
        val page: Int,
        val pageSize: Int,
        val logs: List<ActivityLog>
    )

    private val _historicalLogs = MutableStateFlow<PagedHistoricalLogs?>(null)
    private var loadJob: Job? = null

    val totalCount: StateFlow<Int> = service.totalCount
        .catch { emit(0) }
        .stateIn(scope, SharingStarted.WhileSubscribed(30000), 0)

    @OptIn(kotlinx.coroutines.FlowPreview::class)
    val activityLogs: StateFlow<List<ActivityLog>> = combine(
        service.liveLogs
            .onStart { emit(service.liveLogs.value) }
            .sample(100.milliseconds),
        _currentPage,
        _pageSize,
        _historicalLogs
    ) { liveLogs, page, pageSize, pagedHist ->
        if (page == 1) {
            if (pageSize > service.liveLogCapacity) {
                if (pagedHist != null && pagedHist.page == 1 && pagedHist.pageSize == pageSize) {
                    val liveIds = liveLogs.map { it.id }.toSet()
                    val merged = ArrayList<ActivityLog>(pageSize)
                    merged.addAll(liveLogs.take(pageSize))
                    for (log in pagedHist.logs) {
                        if (log.id !in liveIds) {
                            merged.add(log)
                            if (merged.size >= pageSize) break
                        }
                    }
                    merged
                } else {
                    liveLogs.take(pageSize)
                }
            } else {
                liveLogs.take(pageSize)
            }
        } else {
            if (pagedHist != null && pagedHist.page == page && pagedHist.pageSize == pageSize) {
                pagedHist.logs
            } else {
                emptyList()
            }
        }
    }.stateIn(
        scope = scope,
        started = SharingStarted.WhileSubscribed(30000),
        initialValue = service.liveLogs.value.take(_pageSize.value)
    )

    val activityCosts = combine(activityLogs, service.pricingRevisions, service.config, service.officialModels) { logs, _, _, _ ->
        service.estimateCosts(logs)
    }.stateIn(scope, SharingStarted.WhileSubscribed(30000), emptyMap())

    init {
        if (_pageSize.value > service.liveLogCapacity) {
            loadHistoricalLogs(1, _pageSize.value)
        }
        scope.launch {
            @OptIn(kotlinx.coroutines.FlowPreview::class)
            totalCount.drop(1).debounce(300.milliseconds).collect { count ->
                if (count == 0) {
                    _historicalLogs.value = null
                    _currentPage.value = 1
                } else if (_currentPage.value == 1 && _pageSize.value > service.liveLogCapacity) {
                    loadHistoricalLogs(1, _pageSize.value)
                }
            }
        }
    }

    val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = service.proxySummaryMetrics

    val isPrivacyMode: StateFlow<Boolean> = service.isPrivacyMode

    fun togglePrivacyMode() = service.togglePrivacyMode()

    fun setPage(page: Int) {
        val newPage = page.coerceAtLeast(1)
        _currentPage.value = newPage
        if (newPage > 1 || _pageSize.value > service.liveLogCapacity) {
            loadHistoricalLogs(newPage, _pageSize.value)
        }
    }

    fun setPageSize(size: Int) {
        val newSize = size.coerceIn(1, 200)
        _pageSize.value = newSize
        _currentPage.value = 1
        if (newSize > service.liveLogCapacity) {
            loadHistoricalLogs(1, newSize)
        }
    }

    fun jumpToLatestPage() {
        _currentPage.value = 1
        if (_pageSize.value > service.liveLogCapacity) {
            loadHistoricalLogs(1, _pageSize.value)
        }
    }

    private fun loadHistoricalLogs(page: Int, pageSize: Int) {
        loadJob?.cancel()
        loadJob = scope.launch(Dispatchers.IO) {
            service.flush()
            val logs = service.getLogsPage(page, pageSize)
            _historicalLogs.value = PagedHistoricalLogs(page, pageSize, logs)
        }
    }

    fun clearLogs() {
        scope.launch(Dispatchers.IO) {
            loadJob?.cancel()
            service.clearAll()
            _historicalLogs.value = null
            _currentPage.value = 1
        }
    }

    fun setAutoScroll(enabled: Boolean): Job = scope.launch {
        configWriteMutex.withLock {
            withContext(Dispatchers.IO) {
                try {
                    service.setAutoScroll(enabled)
                } catch (error: CancellationException) {
                    throw error
                } catch (error: Exception) {
                    UiEventBus.showNotice(
                        error.message ?: com.yuzhiqiang.antigravity.i18n.I18nManager.strings.commonError,
                        com.yuzhiqiang.antigravity.ui.components.NoticeKind.ERROR
                    )
                }
            }
        }
    }
}

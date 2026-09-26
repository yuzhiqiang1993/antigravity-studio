package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.activity.ActivityRepository
import com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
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
 * 全面接入 [ActivityRepository] 抽象，切断对底层持久化数据库的直接依赖。
 */
class ActivityDelegate(
    private val scope: CoroutineScope,
    private val configStore: ConfigStore,
    val repository: ActivityRepository = DefaultActivityRepository(scope)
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

    val totalCount: StateFlow<Int> = repository.totalCount
        .catch { emit(0) }
        .stateIn(scope, SharingStarted.WhileSubscribed(5000), 0)

    val activityLogs: StateFlow<List<ActivityLog>> = combine(
        repository.liveLogs,
        _currentPage,
        _pageSize,
        _historicalLogs
    ) { liveLogs, page, pageSize, pagedHist ->
        if (page == 1) {
            if (pageSize > ActivityRecorder.MAX_LOGS) {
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
        started = SharingStarted.WhileSubscribed(5000),
        initialValue = emptyList()
    )

    init {
        if (_pageSize.value > ActivityRecorder.MAX_LOGS) {
            loadHistoricalLogs(1, _pageSize.value)
        }
        scope.launch {
            @OptIn(kotlinx.coroutines.FlowPreview::class)
            totalCount.drop(1).debounce(300L).collect { count ->
                if (count == 0) {
                    _historicalLogs.value = null
                    _currentPage.value = 1
                } else if (_currentPage.value == 1 && _pageSize.value > ActivityRecorder.MAX_LOGS) {
                    loadHistoricalLogs(1, _pageSize.value)
                }
            }
        }
    }

    val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = repository.proxySummaryMetrics

    val isPrivacyMode: StateFlow<Boolean> = repository.isPrivacyMode

    fun togglePrivacyMode() = repository.togglePrivacyMode()

    fun setPage(page: Int) {
        val newPage = page.coerceAtLeast(1)
        _currentPage.value = newPage
        if (newPage > 1 || _pageSize.value > ActivityRecorder.MAX_LOGS) {
            loadHistoricalLogs(newPage, _pageSize.value)
        }
    }

    fun setPageSize(size: Int) {
        val newSize = size.coerceIn(1, 200)
        _pageSize.value = newSize
        _currentPage.value = 1
        if (newSize > ActivityRecorder.MAX_LOGS) {
            loadHistoricalLogs(1, newSize)
        }
    }

    fun jumpToLatestPage() {
        _currentPage.value = 1
        if (_pageSize.value > ActivityRecorder.MAX_LOGS) {
            loadHistoricalLogs(1, _pageSize.value)
        }
    }

    private fun loadHistoricalLogs(page: Int, pageSize: Int) {
        loadJob?.cancel()
        loadJob = scope.launch(Dispatchers.IO) {
            repository.flush()
            val logs = repository.getLogsPage(page, pageSize)
            _historicalLogs.value = PagedHistoricalLogs(page, pageSize, logs)
        }
    }

    fun clearLogs() {
        scope.launch(Dispatchers.IO) {
            loadJob?.cancel()
            repository.clearAll()
            _historicalLogs.value = null
            _currentPage.value = 1
        }
    }

    fun setAutoScroll(enabled: Boolean): Job = scope.launch {
        configWriteMutex.withLock {
            withContext(Dispatchers.IO) {
                try {
                    configStore.updateConfig { it.copy(activityAutoScroll = enabled) }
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

package com.yuzhiqiang.antigravity.data.activity

import com.yuzhiqiang.antigravity.contracts.port.LiveActivityBuffer
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.domain.model.calculateProxySummaryMetrics
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.data.activity.db.ActivityDatabaseManager
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.File

/**
 * ActivityRepository 默认领域实现：
 * 统一桥接 LiveActivityBuffer 内存缓冲与 ActivityDatabaseManager 持久化存储。
 */
class DefaultActivityRepository(
    scope: CoroutineScope? = null,
    private val liveActivityBuffer: LiveActivityBuffer,
    private val databaseManager: ActivityDatabaseManager = ActivityDatabaseManager,
    private val dataDir: File? = null,
    private val pruneIntervalMs: Long = 60 * 60 * 1000L
) : ManagedActivityRepository {

    private val repositoryJob = SupervisorJob(scope?.coroutineContext?.get(Job))
    private val repositoryScope = CoroutineScope((scope?.coroutineContext ?: Dispatchers.Default) + repositoryJob)
    private val persistenceMutex = Mutex()
    private val writeLock = Any()
    private var persistenceEnabled = false
    private var initialized = false
    @Volatile private var retentionDays = 7
    private val persistenceSink: (ActivityLog) -> Unit = ::recordLog

    private val _isPrivacyMode = MutableStateFlow(false)
    override val isPrivacyMode: StateFlow<Boolean> = _isPrivacyMode.asStateFlow()

    override val liveLogs: StateFlow<List<ActivityLog>> = liveActivityBuffer.logs
    override val requestLogs = liveActivityBuffer.requestLogs
    override val executionStates = liveActivityBuffer.executionStates
    override val activeServingAccountIds: StateFlow<Set<String>> = liveActivityBuffer.activeServingAccountIds
    override val activeSessionIds: StateFlow<Set<String>> = liveActivityBuffer.activeSessionIds
    override val uncertainSessionAccounts = liveActivityBuffer.uncertainSessionAccounts
    override val accountLastActiveTime: StateFlow<Map<String, Long>> = liveActivityBuffer.accountLastActiveTime
    override val activeAccountStartTimes: StateFlow<Map<String, Long>> = liveActivityBuffer.activeAccountStartTimes

    override val totalCount: Flow<Int> = databaseManager.observeTotalCount()

    private val _proxySummaryMetrics = MutableStateFlow(calculateProxySummaryMetrics(liveActivityBuffer.logs.value))
    override val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = _proxySummaryMetrics.asStateFlow()

    init {
        repositoryScope.launch {
            @OptIn(FlowPreview::class)
            liveActivityBuffer.logs
                .debounce(300.milliseconds)
                .collect { logs ->
                    _proxySummaryMetrics.value = calculateProxySummaryMetrics(logs)
                }
        }
    }

    override fun togglePrivacyMode() {
        _isPrivacyMode.value = !_isPrivacyMode.value
    }

    override fun setPrivacyMode(enabled: Boolean) {
        _isPrivacyMode.value = enabled
    }

    override suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog> {
        return databaseManager.getLogsPage(page, pageSize)
    }

    override suspend fun clearAll() {
        withContext(Dispatchers.IO) {
            databaseManager.flush()
            databaseManager.clearAll()
            liveActivityBuffer.clear()
            _proxySummaryMetrics.value = calculateProxySummaryMetrics(emptyList())
        }
    }

    override suspend fun flush() {
        databaseManager.flush()
        _proxySummaryMetrics.value = calculateProxySummaryMetrics(liveActivityBuffer.logs.value)
    }

    override suspend fun getDatabaseFileSizeFormatted(): String {
        return withContext(Dispatchers.IO) {
            databaseManager.getDatabaseFileSizeFormatted()
        }
    }

    override fun initialize(retentionDays: Int, dataDir: File?) {
        synchronized(writeLock) {
            ensureInitialized(retentionDays, dataDir ?: this.dataDir)
            persistenceEnabled = true
        }
    }

    private fun ensureInitialized(retentionDays: Int, directory: File?) {
        check(repositoryJob.isActive) { "活动日志仓储已关闭" }
        this.retentionDays = retentionDays.coerceIn(1, 30)
        if (initialized) return
        if (directory != null) databaseManager.initialize(directory, this.retentionDays)
        else databaseManager.initialize(retentionDays = this.retentionDays)
        initialized = true
        liveActivityBuffer.setPersistenceSink(persistenceSink)
        repositoryScope.launch(Dispatchers.IO) {
            while (isActive) {
                delay(pruneIntervalMs.milliseconds)
                persistenceMutex.withLock {
                    try {
                        databaseManager.pruneExpiredLogs(this@DefaultActivityRepository.retentionDays)
                    } catch (cancelled: CancellationException) {
                        throw cancelled
                    } catch (error: Exception) {
                        AppLog.w("Activity/Repository", error) { "定期清理日志失败" }
                    }
                }
            }
        }
    }

    override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) = withContext(Dispatchers.IO) {
        persistenceMutex.withLock {
            synchronized(writeLock) {
                ensureInitialized(retentionDays, dataDir)
                persistenceEnabled = enabled
            }
            databaseManager.flush()
            databaseManager.pruneExpiredLogs(this@DefaultActivityRepository.retentionDays)
            Unit
        }
    }

    override suspend fun preloadInitialLogs(pageSize: Int) {
        val preloaded = getLogsPage(1, pageSize)
        liveActivityBuffer.preload(preloaded)
    }

    override fun recordLog(log: ActivityLog) {
        synchronized(writeLock) {
            if (persistenceEnabled && repositoryJob.isActive) databaseManager.enqueue(log)
        }
    }

    override suspend fun close() {
        persistenceMutex.withLock {
            synchronized(writeLock) {
                persistenceEnabled = false
                liveActivityBuffer.clearPersistenceSink(persistenceSink)
            }
            repositoryJob.cancelAndJoin()
            if (initialized) {
                try {
                    databaseManager.close()
                } finally {
                    initialized = false
                }
            }
        }
    }
}

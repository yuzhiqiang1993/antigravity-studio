package com.yuzhiqiang.antigravity.data.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.domain.model.calculateProxySummaryMetrics
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import java.io.File

/**
 * 活动调用日志统一仓储接口：
 * 统一封装内存环形缓冲（ActivityRecorder）与磁盘持久化（ActivityDatabaseManager），
 * 向 UI 层及各 ViewModel 屏蔽底层存储实现细节。
 */
interface ActivityRepository {
    /** 响应式内存活跃日志流 */
    val liveLogs: StateFlow<List<ActivityLog>>

    /** 响应式数据库总记录数流 */
    val totalCount: Flow<Int>

    /** 统一经过 300ms 防抖的多维代理汇总指标流 */
    val proxySummaryMetrics: StateFlow<ProxySummaryMetrics>

    /** 全局响应式隐私脱敏开关状态 */
    val isPrivacyMode: StateFlow<Boolean>

    /** 切换隐私脱敏模式 */
    fun togglePrivacyMode()

    /** 设置隐私脱敏模式 */
    fun setPrivacyMode(enabled: Boolean)

    /** 按页查询历史调用日志 */
    suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog>

    /** 清空所有历史日志（内存与磁盘，先 flush 后全清） */
    suspend fun clearAll()

    /** 将飞行中的日志强制刷盘 */
    suspend fun flush()

    /** 获取格式化的持久化数据库文件大小（例如 "5.4 MB"） */
    suspend fun getDatabaseFileSizeFormatted(): String

    /** 初始化数据库管理器与自动修剪保留期 */
    fun initialize(retentionDays: Int = 7, dataDir: File? = null)

    /** 预热初始日志进内存缓冲 */
    suspend fun preloadInitialLogs(pageSize: Int = 100)

    /** 记录/投递一条日志入库（用于测试或外部入库） */
    fun recordLog(log: ActivityLog)

    /** 关闭数据库与后台工作协程 */
    suspend fun close()
}

/**
 * ActivityRepository 默认领域实现：
 * 统一桥接 ActivityRecorder 与 ActivityDatabaseManager。
 */
class DefaultActivityRepository(
    private val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
    private val activityRecorder: ActivityRecorder = ActivityRecorder,
    private val databaseManager: ActivityDatabaseManager = ActivityDatabaseManager
) : ActivityRepository {

    private val _isPrivacyMode = MutableStateFlow(false)
    override val isPrivacyMode: StateFlow<Boolean> = _isPrivacyMode.asStateFlow()

    override val liveLogs: StateFlow<List<ActivityLog>> = activityRecorder.logs

    override val totalCount: Flow<Int> = databaseManager.observeTotalCount()

    @OptIn(FlowPreview::class)
    override val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = activityRecorder.logs
        .debounce(300L)
        .map { logs -> calculateProxySummaryMetrics(logs) }
        .stateIn(
            scope = scope,
            started = SharingStarted.Eagerly,
            initialValue = calculateProxySummaryMetrics(activityRecorder.logs.value)
        )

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
            activityRecorder.clear()
        }
    }

    override suspend fun flush() {
        databaseManager.flush()
    }

    override suspend fun getDatabaseFileSizeFormatted(): String {
        return withContext(Dispatchers.IO) {
            databaseManager.getDatabaseFileSizeFormatted()
        }
    }

    override fun initialize(retentionDays: Int, dataDir: File?) {
        if (dataDir != null) {
            databaseManager.initialize(dataDir = dataDir, retentionDays = retentionDays)
        } else {
            databaseManager.initialize(retentionDays = retentionDays)
        }
    }

    override suspend fun preloadInitialLogs(pageSize: Int) {
        val preloaded = getLogsPage(1, pageSize)
        activityRecorder.preloadLogs(preloaded)
    }

    override fun recordLog(log: ActivityLog) {
        databaseManager.enqueue(log)
    }

    override suspend fun close() {
        databaseManager.close()
    }
}

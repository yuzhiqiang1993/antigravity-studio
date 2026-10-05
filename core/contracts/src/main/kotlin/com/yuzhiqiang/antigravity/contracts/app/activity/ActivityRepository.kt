package com.yuzhiqiang.antigravity.contracts.app.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow

/**
 * 活动调用日志统一仓储接口：
 * 统一封装内存环形缓冲（ActivityRecorder）与磁盘持久化（ActivityDatabaseManager），
 * 向 UI 层及各 ViewModel 屏蔽底层存储实现细节。
 */
interface ActivityRepository {
    /** 响应式内存活跃日志流 */
    val liveLogs: StateFlow<List<ActivityLog>>
    /** 全部网络请求快照与最近终态，不受展示缓冲淘汰影响。 */
    val requestLogs: StateFlow<List<ActivityLog>>
    /** 按日志请求 ID 关联的实时执行状态，日志与账号展示共用。 */
    val executionStates: StateFlow<Map<String, ActivityExecutionState>>

    /** 当前处于服务中的账号 ID 集合流 */
    val activeServingAccountIds: StateFlow<Set<String>>

    /** 请求、待解析响应及有效 Working 会话贡献的会话与已知父会话集合。 */
    val activeSessionIds: StateFlow<Set<String>>
    /** 无法确认执行状态的会话及其已知账号；不计入确认活跃集合。 */
    val uncertainSessionAccounts: StateFlow<Map<String, Set<String>>>

    /** 账号最后活跃时间戳映射流 */
    val accountLastActiveTime: StateFlow<Map<String, Long>>

    /** 账号进入活跃状态的时间戳映射流 */
    val activeAccountStartTimes: StateFlow<Map<String, Long>>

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

    /** 保存配置后同步写入开关与保留期；关闭时等待已接受的日志落盘。 */
    suspend fun configurePersistence(enabled: Boolean, retentionDays: Int)

    /** 预热初始日志进内存缓冲 */
    suspend fun preloadInitialLogs(pageSize: Int = 100)
}

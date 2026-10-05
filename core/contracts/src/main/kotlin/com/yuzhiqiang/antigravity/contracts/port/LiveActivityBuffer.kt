package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import kotlinx.coroutines.flow.StateFlow

/**
 * 代理层实时日志环形缓冲端口契约。
 * 数据层与应用层仅持有该端口，不直接依赖代理实现。
 */
interface LiveActivityBuffer {
    val logs: StateFlow<List<ActivityLog>>
    /** 全部网络请求快照与最近终态，不受展示缓冲淘汰影响。 */
    val requestLogs: StateFlow<List<ActivityLog>>
    /** 日志请求 ID 对应的执行证据；不受日志缓存淘汰影响。 */
    val executionStates: StateFlow<Map<String, ActivityExecutionState>>
    val capacity: Int
    val activeServingAccountIds: StateFlow<Set<String>>
    val activeSessionIds: StateFlow<Set<String>>
    val uncertainSessionAccounts: StateFlow<Map<String, Set<String>>>
    val accountLastActiveTime: StateFlow<Map<String, Long>>
    val activeAccountStartTimes: StateFlow<Map<String, Long>>

    fun preload(historicalLogs: List<ActivityLog>)
    fun clear()
    fun setPersistenceSink(sink: (ActivityLog) -> Unit)
    fun clearPersistenceSink(sink: (ActivityLog) -> Unit)
}

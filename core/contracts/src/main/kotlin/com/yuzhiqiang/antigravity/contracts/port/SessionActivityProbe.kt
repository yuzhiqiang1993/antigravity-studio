package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus

/**
 * 会话转录日志活跃度探测与监听端口契约。
 * 允许代理层感知智能体多步生命周期（Working 工具执行与最终回复完成）。
 */
interface SessionActivityProbe : AutoCloseable {
    /** 按调用 ID 读取宿主执行证据；null 表示观测不可用，不代表工具完成。 */
    suspend fun readToolExecutions(
        sessionId: String,
        callIds: Set<String>,
        startedAtMillis: Long
    ): List<HostToolExecution>? = null

    val isAvailable: Boolean get() = true
    /**
     * 探测指定会话当前转录日志状态
     */
    fun probeSessionStatus(sessionId: String): SessionTurnStatus

    /**
     * 注册当前请求开始之后的转录观测；未知状态不等于会话完成
     * 返回用于取消监听的 AutoCloseable 句柄
     */
    fun watchSession(
        sessionId: String,
        startedAtMillis: Long,
        onStatus: (SessionTurnStatus) -> Unit
    ): AutoCloseable

    override fun close() {}

    companion object {
        val NO_OP: SessionActivityProbe = object : SessionActivityProbe {
            override val isAvailable = false
            override fun probeSessionStatus(sessionId: String): SessionTurnStatus = SessionTurnStatus.UNKNOWN
            override fun watchSession(sessionId: String, startedAtMillis: Long, onStatus: (SessionTurnStatus) -> Unit): AutoCloseable {
                onStatus(SessionTurnStatus.UNKNOWN)
                return AutoCloseable {}
            }
        }
    }
}

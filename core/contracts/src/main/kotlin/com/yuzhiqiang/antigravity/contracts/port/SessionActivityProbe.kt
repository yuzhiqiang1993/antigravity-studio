package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus

/**
 * 会话转录日志活跃度探测与监听端口契约。
 * 允许代理层感知智能体多步生命周期（Working 工具执行与最终回复完成）。
 */
interface SessionActivityProbe {
    /**
     * 探测指定会话当前转录日志状态
     */
    fun probeSessionStatus(sessionId: String): SessionTurnStatus

    /**
     * 注册会话转录监听，当检测到该会话转录从 WORKING 变为 COMPLETED / ERROR 时回调 onTurnDone
     * 返回用于取消监听的 AutoCloseable 句柄
     */
    fun watchSession(sessionId: String, onTurnDone: () -> Unit): AutoCloseable

    companion object {
        val NO_OP: SessionActivityProbe = object : SessionActivityProbe {
            override fun probeSessionStatus(sessionId: String): SessionTurnStatus = SessionTurnStatus.UNKNOWN
            override fun watchSession(sessionId: String, onTurnDone: () -> Unit): AutoCloseable = AutoCloseable {}
        }
    }
}

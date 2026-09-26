package com.yuzhiqiang.antigravity.contracts.port

/**
 * 跨模块会话父子层级关系查询端口。
 * 供代理调度层查询会话上下文归属，解耦对具体会话实现库的直接依赖。
 */
fun interface ParentSessionQuery {
    fun resolveParentSessionId(sessionId: String?): String?
}

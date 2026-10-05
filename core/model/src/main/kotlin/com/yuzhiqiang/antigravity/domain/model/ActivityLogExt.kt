package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy

/**
 * 解析并呈现 ActivityLog 的有效客户端来源。
 * 忠实尊重采集到的客户端名称；仅当原始客户端来源为空或未能识别（Unknown）时，才尝试结合 sessionId 兜底推断。
 */
fun ActivityLog.resolveEffectiveClientSource(): String {
    return resolvedClientSource().displayName
}

/**
 * 解析此日志实际生效的路由调度策略。
 * 兼容旧数据：若 routingStrategy 为空，但 isRelayed 为 true，推断为 FAILOVER_RELAY。
 */
val ActivityLog.effectiveRoutingStrategy: AccountPoolRelayStrategy?
    get() = routingStrategy ?: if (isRelayed) AccountPoolRelayStrategy.FAILOVER_RELAY else null

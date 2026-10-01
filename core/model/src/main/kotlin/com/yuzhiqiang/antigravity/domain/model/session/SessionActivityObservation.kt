package com.yuzhiqiang.antigravity.domain.model.session

/** 转录尾部观测；读取不可用与暂时无法解析分开表达。 */
data class SessionActivityObservation(
    val status: SessionTurnStatus = SessionTurnStatus.UNKNOWN,
    val stepIndex: Long? = null,
    val createdAtMillis: Long? = null,
    val sourceAvailable: Boolean = true
)

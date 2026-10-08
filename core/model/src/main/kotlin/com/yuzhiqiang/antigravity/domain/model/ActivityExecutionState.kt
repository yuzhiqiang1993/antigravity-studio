package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus

/** 以日志请求 ID 关联的实时执行证据，不随历史日志持久化。 */
data class ActivityExecutionState(
    val accountId: String?,
    val status: SessionTurnStatus,
    val requestPending: Boolean = false,
    val modelFamily: String? = null,
    val sessionId: String? = null
)

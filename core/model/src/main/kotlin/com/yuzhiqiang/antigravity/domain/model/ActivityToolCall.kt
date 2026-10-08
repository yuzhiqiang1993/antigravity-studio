package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.Serializable

/** 只记录工具身份与交付证据，不保存参数或把交付当作执行。 */
@Serializable
data class ActivityToolCall(
    val choiceIndex: Int,
    val index: Int,
    val id: String? = null,
    val name: String = "",
    val deliveredAtMillis: Long? = null,
    val target: String? = null,
    val summary: String? = null
)

enum class ActivityRequestPhase {
    WAITING_UPSTREAM, WAITING_MODEL, RECEIVING_RESPONSE, PREPARING_TOOL, TOOL_DELIVERED, RETRYING
}

enum class HostToolStatus { QUEUED, RUNNING, COMPLETED, FAILED, UNKNOWN }

/** 时间来自宿主步骤，不能用模型请求起止时间替代。 */
data class HostToolExecution(
    val callId: String,
    val status: HostToolStatus,
    val startedAtMillis: Long? = null,
    val completedAtMillis: Long? = null
)

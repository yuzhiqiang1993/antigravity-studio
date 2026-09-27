package com.yuzhiqiang.antigravity.domain.model.proxy

/** 仅携带上游完整协议事件的读取时刻；本地合成事件没有上游观测时间。eventId 唯一标识所属上游协议事件。 */
data class ObservedChunk(
    val chunk: NeutralStreamChunk,
    val observedAtMs: Long? = null,
    val eventId: Long? = null,
    val isLastInEvent: Boolean = true
)

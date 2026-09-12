package com.yuzhiqiang.antigravity.proxy.model

/** 仅携带上游完整协议事件的读取时刻；本地合成事件没有上游观测时间。 */
data class ObservedChunk(
    val chunk: NeutralStreamChunk,
    val observedAtMs: Long? = null
)

package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import kotlinx.serialization.json.JsonObject

data class EncodedToolContent(
    val name: String,
    val arguments: JsonObject,
    val rawArgumentChars: Int,
    val id: String? = null,
    val choiceIndex: Int = 0,
    val index: Int = 0
)

/**
 * 下发响应编码器抽象接口：
 * 统一抽象中立流事件向各类客户端协议（Gemini, OpenAI Chat, Claude Messages, OpenAI Responses）的下发编码行为。
 */
interface DownstreamResponseEncoder {
    val failureError: NeutralStreamChunk.Error?
    val emittedToolCallCount: Int
    val encodedToolContent: List<EncodedToolContent>

    fun encode(chunk: NeutralStreamChunk): List<String>
    fun finish(): List<String>
}

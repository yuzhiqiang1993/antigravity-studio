package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * 流式与非流式响应编码器的共享辅助组件。
 *
 * 提供跨协议（Gemini、OpenAI、Claude）统一的校验算法、完成原因归一化与工具调用防御。
 */
internal object ResponseEncoderSupport {
    val json = Json { ignoreUnknownKeys = true }
    val EXPLICITLY_FAILED_REASONS = setOf("FAILED", "ERROR", "CANCELLED", "CANCELED")
    val NORMAL_FINISH_REASONS = setOf("STOP", "TOOL_CALL")

    /**
     * 判断分片是否包含实质可交付的正文或内联多媒体数据。
     */
    fun isDeliverableContent(chunk: NeutralStreamChunk): Boolean = when (chunk) {
        is NeutralStreamChunk.TextDelta -> chunk.text.isNotBlank()
        is NeutralStreamChunk.InlineDataDelta -> chunk.mimeType.isNotBlank() && chunk.base64Data.isNotBlank()
        else -> false
    }

    /**
     * 流式响应结束时的完整性校验规则。
     *
     * ## 异常裁决优先级
     * 1. **明确上游失败**：若任何候选包含 `FAILED/ERROR/CANCELLED`，裁定为上游明确失败；
     * 2. **有效内容已交付**：若已有实质正文/工具下发且未明确失败，判定为合法成功响应；
     * 3. **安全拦截 (SAFETY)**：若命中安全审核阻断，返回对应的 422 语义错误；
     * 4. **截断阻断 (MAX_TOKENS)**：输出达上限但未产出有效结果，返回截断错误；
     * 5. **空响应判定**：若无正文、无工具调用且无思维链内容，裁定为 502 空上游响应（`empty_upstream_response`）。
     */
    fun validationError(
        hasDeliverable: Boolean,
        finishReasons: Collection<String?>,
        hasReasoning: Boolean = false
    ): NeutralStreamChunk.Error? {
        val explicitlyFailed = finishReasons.any { it?.uppercase() in EXPLICITLY_FAILED_REASONS }
        if (hasDeliverable && !explicitlyFailed) return null
        val reasons = finishReasons.map(::finishReasonValue)
        val message = when {
            explicitlyFailed -> "failed_upstream_response: 上游明确报告响应失败。"
            "SAFETY" in reasons -> "blocked_upstream_response: 上游安全策略阻断了响应，未返回可用结果。"
            "MAX_TOKENS" in reasons -> "truncated_upstream_response: 上游响应被截断，未返回可用结果。"
            "OTHER" in reasons -> "failed_upstream_response: 上游响应异常结束，未返回可用结果。"
            hasReasoning -> return null
            else -> "empty_upstream_response: 上游响应已结束，但未返回可用的正文、工具调用或媒体结果，请重试。"
        }
        return NeutralStreamChunk.Error(
            message,
            if (message.startsWith("empty_upstream_response:")) 502 else 422,
            source = StreamErrorSource.UPSTREAM_RESPONSE
        )
    }

    /**
     * 判断是否属于正常终止原因（`STOP` 或 `TOOL_CALL`）。
     */
    fun isNormalFinishReason(reason: String?): Boolean = finishReasonValue(reason) in NORMAL_FINISH_REASONS

    fun mergeFinishReason(previous: String?, next: String?): String? =
        if (!isNormalFinishReason(previous)) previous else next ?: previous

    fun adapterError(message: String): NeutralStreamChunk.Error =
        NeutralStreamChunk.Error(message, 502, source = StreamErrorSource.STUDIO_ADAPTER)

    fun toolArguments(call: PendingToolCall, rawArguments: String = call.arguments.toString()): Result<JsonObject> =
        if (call.name.isNullOrBlank()) Result.failure(IllegalArgumentException("Tool call name must not be blank"))
        else parseArguments(rawArguments)

    fun toolDeltaConflicts(call: PendingToolCall, chunk: NeutralStreamChunk.ToolCallDelta): Boolean =
        chunk.argsText.isNotEmpty() || (!chunk.id.isNullOrBlank() && chunk.id != call.id) ||
                (!chunk.name.isNullOrBlank() && chunk.name != call.name)

    fun finishReasonValue(value: String?): String {
        return when (value?.uppercase()) {
            "STOP", "END_TURN", "STOP_SEQUENCE" -> "STOP"
            "MAX_TOKENS", "MAX_OUTPUT_TOKENS", "MAX_OUTPUT_TOKEN", "LENGTH", "INCOMPLETE" -> "MAX_TOKENS"
            "TOOL_CALL", "TOOL_CALLS", "TOOL_USE", "FUNCTION_CALL", "FUNCTION_CALLS" -> "TOOL_CALL"
            "SAFETY", "CONTENT_FILTER", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "RECITATION", "REFUSAL",
            "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT" -> "SAFETY"

            "OTHER" -> "OTHER"
            null -> "STOP"
            else -> "OTHER"
        }
    }

    fun usageMetadata(usage: NeutralUsage): JsonObject {
        return buildJsonObject {
            val prompt = (usage.inputTokens ?: 0L) +
                    (usage.cacheReadTokens ?: 0L) +
                    (usage.cacheWriteTokens ?: 0L)
            val output = usage.outputTokens ?: 0L
            val reasoning = usage.reasoningTokens ?: 0L
            put("promptTokenCount", prompt)
            put("candidatesTokenCount", output)
            usage.reasoningTokens?.let { put("thoughtsTokenCount", it) }
            put("totalTokenCount", usage.totalTokens ?: prompt + output + reasoning)
            usage.cacheReadTokens?.let { put("cachedContentTokenCount", it) }
        }
    }

    fun parseArguments(value: String): Result<JsonObject> {
        if (value.isBlank()) return Result.success(JsonObject(emptyMap()))
        return try {
            val parsed = json.parseToJsonElement(value)
            if (parsed is JsonObject) {
                Result.success(parsed)
            } else {
                Result.failure(IllegalArgumentException("Tool arguments must be a JSON object"))
            }
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("Failed to parse tool arguments JSON: ${error.message}", error))
        }
    }

    fun toolCallPayload(candidateIndex: Int, id: String?, name: String?, arguments: JsonObject): JsonObject {
        return buildJsonObject {
            put("candidates", buildJsonArray {
                add(buildJsonObject {
                    put("index", candidateIndex)
                    put("content", buildJsonObject {
                        put("role", "model")
                        put("parts", buildJsonArray {
                            add(buildJsonObject {
                                put("functionCall", buildJsonObject {
                                    id?.let { put("id", it) }
                                    put("name", name ?: "")
                                    put("args", arguments)
                                })
                            })
                        })
                    })
                })
            })
        }
    }

    fun errorCategory(statusCode: Int, message: String): String {
        return when {
            message.contains("stream", ignoreCase = true) || message.contains("SSE", ignoreCase = true) ||
                    message.contains(
                        "tool arguments",
                        ignoreCase = true
                    ) || message.contains("流") -> "stream_interrupted"

            message.contains("unsupported", ignoreCase = true) || message.contains("不支持") -> "unsupported_feature"
            statusCode == 400 -> "invalid_request"
            statusCode == 401 || statusCode == 403 -> "authentication"
            statusCode == 404 -> "model_not_found"
            statusCode == 408 || statusCode == 504 -> "timeout"
            statusCode == 413 -> "payload_too_large"
            statusCode == 422 -> "unsupported_feature"
            statusCode == 429 -> "rate_limit"
            statusCode in 500..599 -> "upstream_server_error"
            else -> "internal"
        }
    }

    fun sse(payload: JsonObject): String = "data: ${payload}\n\n"

    fun wrapEnvelope(payload: JsonObject): JsonObject {
        return buildJsonObject {
            put("response", payload)
            put("traceId", "")
            put("metadata", buildJsonObject {})
        }
    }
}

internal data class PendingToolCall(
    var id: String? = null,
    var name: String? = null,
    val arguments: StringBuilder = StringBuilder(),
    var isComplete: Boolean = false
)

internal data class CandidateBuffer(
    val parts: MutableList<JsonElement> = mutableListOf(),
    val toolCalls: MutableMap<Int, PendingToolCall> = linkedMapOf(),
    var finishReason: String? = null
)

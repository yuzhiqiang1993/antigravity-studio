package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** 将中立流事件编码为 Gemini/Cloud Code 响应。 */
object ResponseEncoder {
    private val json = ResponseEncoderSupport.json

    class ResponseValidationException(val error: NeutralStreamChunk.Error) : IllegalArgumentException(error.message)

    /** 根据目标协议工厂化创建下发编码器。 */
    fun newStreamEncoder(
        protocol: com.yuzhiqiang.antigravity.domain.model.ProviderProtocol,
        cloudCodeEnvelope: Boolean = false,
        modelVersion: String? = null
    ): DownstreamResponseEncoder {
        return when (protocol) {
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS ->
                OpenAiChatStreamEncoder(modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.ANTHROPIC_MESSAGES ->
                ClaudeMessagesStreamEncoder(modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES ->
                OpenAiResponsesStreamEncoder(modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.GEMINI_GENERATE_CONTENT ->
                GeminiStreamEncoder(cloudCodeEnvelope, modelVersion)
        }
    }

    /** 默认创建 GeminiStreamEncoder 保证原有调用兼容。 */
    fun newStreamEncoder(
        cloudCodeEnvelope: Boolean = false,
        modelVersion: String? = null
    ): GeminiStreamEncoder {
        return GeminiStreamEncoder(cloudCodeEnvelope, modelVersion)
    }

    /** 将非流式中立事件聚合为目标协议的 JSON 响应。 */
    fun encodeChunksToJsonResult(
        protocol: com.yuzhiqiang.antigravity.domain.model.ProviderProtocol,
        chunks: List<NeutralStreamChunk>,
        modelVersion: String? = null,
        cloudCodeEnvelope: Boolean = false
    ): Result<String> {
        return when (protocol) {
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.GEMINI_GENERATE_CONTENT ->
                encodeChunksToGeminiJsonResult(chunks, modelVersion, cloudCodeEnvelope)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS ->
                encodeChunksToOpenAiJsonResult(chunks, modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.ANTHROPIC_MESSAGES ->
                encodeChunksToClaudeJsonResult(chunks, modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES ->
                encodeChunksToResponsesJsonResult(chunks, modelVersion)
        }
    }

    fun encodeErrorToJson(
        protocol: com.yuzhiqiang.antigravity.domain.model.ProviderProtocol,
        message: String,
        statusCode: Int,
        cloudCodeEnvelope: Boolean = false
    ): String {
        return when (protocol) {
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.GEMINI_GENERATE_CONTENT ->
                encodeErrorToGeminiJson(message, statusCode, cloudCodeEnvelope)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS ->
                buildJsonObject {
                    put("error", buildJsonObject {
                        put("message", message)
                        put("type", "api_error")
                        put("code", statusCode)
                    })
                }.toString()
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.ANTHROPIC_MESSAGES ->
                buildJsonObject {
                    put("type", "error")
                    put("error", buildJsonObject {
                        put("type", "api_error")
                        put("message", message)
                    })
                }.toString()
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES ->
                buildJsonObject {
                    put("error", buildJsonObject {
                        put("message", message)
                        put("code", statusCode)
                    })
                }.toString()
        }
    }

    /** 将非流式中立事件聚合为一个 Gemini JSON 响应。 */
    fun encodeChunksToGeminiJson(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String? = null,
        cloudCodeEnvelope: Boolean = false
    ): String {
        return encodeChunksToGeminiJsonResult(chunks, modelVersion, cloudCodeEnvelope).getOrElse { error ->
            encodeErrorToGeminiJson(
                error.message ?: "Invalid tool arguments",
                (error as? ResponseValidationException)?.error?.statusCode ?: 502,
                cloudCodeEnvelope
            )
        }
    }

    /** 非流式编码结果，保留服务器可识别的结果校验与工具解析错误。 */
    fun encodeChunksToGeminiJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String? = null,
        cloudCodeEnvelope: Boolean = false
    ): Result<String> {
        val candidates = linkedMapOf<Int, CandidateBuffer>()
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        var hasDeliverable = false
        var hasReasoningContent = false
        fun candidate(index: Int): CandidateBuffer = candidates.getOrPut(index) { CandidateBuffer() }
        chunks.forEach { chunk ->
            hasDeliverable = hasDeliverable || ResponseEncoderSupport.isDeliverableContent(chunk)
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> candidate(chunk.choiceIndex).parts.add(
                    buildJsonObject { put("text", chunk.text) }
                )

                is NeutralStreamChunk.ReasoningDelta -> {
                    if (chunk.thinkingText.isNotBlank()) hasReasoningContent = true
                    candidate(chunk.choiceIndex).parts.add(
                        buildJsonObject {
                            put("thought", true)
                            put("text", chunk.thinkingText)
                            chunk.signature?.let { put("thoughtSignature", it) }
                        }
                    )
                }

                is NeutralStreamChunk.InlineDataDelta -> candidate(chunk.choiceIndex).parts.add(
                    buildJsonObject {
                        put("inlineData", buildJsonObject {
                            put("mimeType", chunk.mimeType)
                            put("data", chunk.base64Data)
                        })
                    }
                )

                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = candidate(chunk.choiceIndex).toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (pending.isComplete && ResponseEncoderSupport.toolDeltaConflicts(pending, chunk)) {
                        return Result.failure(ResponseValidationException(ResponseEncoderSupport.adapterError("工具调用完成后收到参数追加或元数据冲突")))
                    }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete ||
                            (chunk.isComplete && ResponseEncoderSupport.isNormalFinishReason(candidate(chunk.choiceIndex).finishReason))
                }

                is NeutralStreamChunk.Completed -> {
                    usage = usage.mergeNonZero(chunk.usage)
                    if (chunk.finishReason != null || chunk.usage == null || candidates.isEmpty() || chunk.choiceIndex in candidates) {
                        val buffer = candidate(chunk.choiceIndex)
                        buffer.finishReason = ResponseEncoderSupport.mergeFinishReason(buffer.finishReason, chunk.finishReason)
                        if (chunk.finishReason != null && ResponseEncoderSupport.isNormalFinishReason(buffer.finishReason)) {
                            buffer.toolCalls.values.forEach { it.isComplete = true }
                        }
                    }
                }

                // 错误不是模型正文，不能被后续内容反转为成功。
                is NeutralStreamChunk.Error -> return Result.failure(ResponseValidationException(chunk))
            }
        }
        return try {
            candidates.values.forEach { buffer ->
                // 截断或安全阻断不能把未完成工具变成一次可执行调用；已完成工具仍须保留。
                buffer.toolCalls.toSortedMap().values
                    .filter { it.isComplete || ResponseEncoderSupport.isNormalFinishReason(buffer.finishReason) }
                    .forEach { call ->
                        val arguments = ResponseEncoderSupport.toolArguments(call).getOrElse {
                            throw ResponseValidationException(ResponseEncoderSupport.adapterError(it.message ?: "Invalid tool arguments"))
                        }
                        buffer.parts.add(functionCallPart(call, arguments))
                        hasDeliverable = true
                    }
            }
            ResponseEncoderSupport.validationError(hasDeliverable, candidates.values.map { it.finishReason }, hasReasoningContent)?.let {
                throw ResponseValidationException(it)
            }
            val response = buildJsonObject {
                put("candidates", buildJsonArray {
                    candidates.toSortedMap().forEach { (choiceIndex, buffer) ->
                        val effectiveFinishReason = if (buffer.toolCalls.isNotEmpty() && ResponseEncoderSupport.isNormalFinishReason(buffer.finishReason)) {
                            "TOOL_CALL"
                        } else {
                            ResponseEncoderSupport.finishReasonValue(buffer.finishReason)
                        }
                        add(buildJsonObject {
                            put("index", choiceIndex)
                            put("content", buildJsonObject {
                                put("role", "model")
                                put("parts", JsonArrayBuilderCompat.from(buffer.parts))
                            })
                            put("finishReason", effectiveFinishReason)
                        })
                    }
                })
                (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                usage?.let { put("usageMetadata", ResponseEncoderSupport.usageMetadata(it)) }
            }
            Result.success(if (cloudCodeEnvelope) ResponseEncoderSupport.wrapEnvelope(response).toString() else response.toString())
        } catch (error: Exception) {
            Result.failure(error)
        }
    }

    fun encodeErrorToGeminiJson(message: String, statusCode: Int, cloudCodeEnvelope: Boolean = false): String {
        return errorPayload(statusCode, message, false).toString()
    }

    private fun functionCallPart(call: PendingToolCall, arguments: JsonObject): JsonElement {
        return buildJsonObject {
            put("functionCall", buildJsonObject {
                call.id?.let { put("id", it) }
                put("name", call.name ?: "")
                put("args", arguments)
            })
        }
    }

    private fun errorPayload(statusCode: Int, message: String, cloudCodeEnvelope: Boolean): JsonObject {
        val payload = buildJsonObject {
            put("error", buildJsonObject {
                put("code", statusCode)
                put("category", ResponseEncoderSupport.errorCategory(statusCode, message))
                put("message", message)
            })
        }
        return if (cloudCodeEnvelope) ResponseEncoderSupport.wrapEnvelope(payload) else payload
    }



    private object JsonArrayBuilderCompat {
        fun from(elements: List<JsonElement>): kotlinx.serialization.json.JsonArray {
            return kotlinx.serialization.json.JsonArray(elements)
        }
    }

    private fun encodeChunksToOpenAiJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String?
    ): Result<String> {
        val errorChunk = chunks.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
        if (errorChunk != null) return Result.failure(ResponseValidationException(errorChunk))

        val textBuilder = StringBuilder()
        var reasoningText: String? = null
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        val toolCalls = linkedMapOf<Int, PendingToolCall>()
        var finishReason = "stop"

        chunks.forEach { chunk ->
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> textBuilder.append(chunk.text)
                is NeutralStreamChunk.ReasoningDelta -> reasoningText = (reasoningText ?: "") + chunk.thinkingText
                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete || chunk.isComplete
                }
                is NeutralStreamChunk.Completed -> {
                    usage = usage.mergeNonZero(chunk.usage)
                    chunk.finishReason?.let { finishReason = it.lowercase() }
                }
                else -> Unit
            }
        }

        val effectiveFinishReason = if (toolCalls.isNotEmpty()) "tool_calls" else finishReason
        val response = buildJsonObject {
            put("id", "chatcmpl-${java.util.UUID.randomUUID().toString().replace("-", "").take(24)}")
            put("object", "chat.completion")
            put("created", System.currentTimeMillis() / 1000L)
            (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("choices", buildJsonArray {
                add(buildJsonObject {
                    put("index", 0)
                    put("message", buildJsonObject {
                        put("role", "assistant")
                        val content = textBuilder.toString()
                        if (content.isNotEmpty()) put("content", content) else put("content", kotlinx.serialization.json.JsonNull)
                        reasoningText?.let { put("reasoning_content", it) }
                        if (toolCalls.isNotEmpty()) {
                            put("tool_calls", buildJsonArray {
                                toolCalls.toSortedMap().forEach { (idx, call) ->
                                    add(buildJsonObject {
                                        put("id", call.id ?: "call_$idx")
                                        put("type", "function")
                                        put("function", buildJsonObject {
                                            put("name", call.name.orEmpty())
                                            put("arguments", call.arguments.toString())
                                        })
                                    })
                                }
                            })
                        }
                    })
                    put("finish_reason", effectiveFinishReason)
                })
            })
            usage?.let {
                put("usage", buildJsonObject {
                    put("prompt_tokens", (it.inputTokens ?: 0L) + (it.cacheReadTokens ?: 0L))
                    put("completion_tokens", it.outputTokens ?: 0L)
                    put("total_tokens", it.totalTokens ?: ((it.inputTokens ?: 0L) + (it.outputTokens ?: 0L)))
                })
            }
        }
        return Result.success(response.toString())
    }

    private fun encodeChunksToClaudeJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String?
    ): Result<String> {
        val errorChunk = chunks.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
        if (errorChunk != null) return Result.failure(ResponseValidationException(errorChunk))

        val textBuilder = StringBuilder()
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        val toolCalls = linkedMapOf<Int, PendingToolCall>()
        var stopReason = "end_turn"

        chunks.forEach { chunk ->
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> textBuilder.append(chunk.text)
                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete || chunk.isComplete
                }
                is NeutralStreamChunk.Completed -> {
                    usage = usage.mergeNonZero(chunk.usage)
                    chunk.finishReason?.let { stopReason = it.lowercase() }
                }
                else -> Unit
            }
        }

        val effectiveStopReason = if (toolCalls.isNotEmpty()) "tool_use" else stopReason
        val response = buildJsonObject {
            put("id", "msg_${java.util.UUID.randomUUID().toString().replace("-", "").take(24)}")
            put("type", "message")
            put("role", "assistant")
            (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("content", buildJsonArray {
                val text = textBuilder.toString()
                if (text.isNotEmpty()) {
                    add(buildJsonObject {
                        put("type", "text")
                        put("text", text)
                    })
                }
                toolCalls.toSortedMap().forEach { (idx, call) ->
                    val rawArgs = call.arguments.toString()
                    val parsed = runCatching { json.parseToJsonElement(rawArgs) as? JsonObject }.getOrNull()
                        ?: JsonObject(emptyMap())
                    add(buildJsonObject {
                        put("type", "tool_use")
                        put("id", call.id ?: "toolu_$idx")
                        put("name", call.name.orEmpty())
                        put("input", parsed)
                    })
                }
            })
            put("stop_reason", effectiveStopReason)
            put("stop_sequence", kotlinx.serialization.json.JsonNull)
            put("usage", buildJsonObject {
                put("input_tokens", usage?.inputTokens ?: 0L)
                put("output_tokens", usage?.outputTokens ?: 0L)
            })
        }
        return Result.success(response.toString())
    }

    private fun encodeChunksToResponsesJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String?
    ): Result<String> {
        val errorChunk = chunks.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
        if (errorChunk != null) return Result.failure(ResponseValidationException(errorChunk))

        val textBuilder = StringBuilder()
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        val toolCalls = linkedMapOf<Int, PendingToolCall>()

        chunks.forEach { chunk ->
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> textBuilder.append(chunk.text)
                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete || chunk.isComplete
                }
                is NeutralStreamChunk.Completed -> usage = usage.mergeNonZero(chunk.usage)
                else -> Unit
            }
        }

        val response = buildJsonObject {
            put("id", "resp_${java.util.UUID.randomUUID().toString().replace("-", "").take(24)}")
            put("status", "completed")
            (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("output", buildJsonArray {
                val text = textBuilder.toString()
                if (text.isNotEmpty()) {
                    add(buildJsonObject {
                        put("id", "msg_${java.util.UUID.randomUUID().toString().replace("-", "").take(16)}")
                        put("type", "message")
                        put("role", "assistant")
                        put("content", buildJsonArray {
                            add(buildJsonObject {
                                put("type", "output_text")
                                put("text", text)
                            })
                        })
                    })
                }
                toolCalls.toSortedMap().forEach { (idx, call) ->
                    val rawName = call.name.orEmpty()
                    val (actualName, namespace) = if (rawName.contains("__")) {
                        val parts = rawName.split("__", limit = 2)
                        parts[1] to parts[0]
                    } else {
                        rawName to null
                    }
                    add(buildJsonObject {
                        put("id", call.id ?: "call_$idx")
                        put("type", "function_call")
                        put("name", actualName)
                        namespace?.let { put("namespace", it) }
                        put("arguments", call.arguments.toString())
                        put("status", "completed")
                    })
                }
            })
            usage?.let {
                put("usage", buildJsonObject {
                    put("input_tokens", (it.inputTokens ?: 0L) + (it.cacheReadTokens ?: 0L))
                    put("output_tokens", it.outputTokens ?: 0L)
                    put("total_tokens", it.totalTokens ?: ((it.inputTokens ?: 0L) + (it.outputTokens ?: 0L)))
                })
            }
        }
        return Result.success(response.toString())
    }
}

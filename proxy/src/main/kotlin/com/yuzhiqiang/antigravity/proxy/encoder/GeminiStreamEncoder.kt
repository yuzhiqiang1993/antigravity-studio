package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * 标准 Gemini / Cloud Code 流式 SSE 协议下发编码器。
 *
 * ## 状态转移与协议生命周期规范
 * 1. **状态转移流**：
 *    - 初始化：处于活跃流式状态，`streamFinished = false`；
 *    - 元数据接收：[NeutralStreamChunk.ResponseMetadata] 动态注入当前响应的模型版本；
 *    - 增量正文/思维链：[NeutralStreamChunk.TextDelta] 与 [NeutralStreamChunk.ReasoningDelta] 经由极速序列化通道立即生成 SSE 帧下发；
 *    - 工具调用增量：[NeutralStreamChunk.ToolCallDelta] 参数在请求内聚合，进行大小上限与格式防御；
 *    - 候选结束：[NeutralStreamChunk.Completed] 聚合 Usage 与候选完成原因，延迟触发工具调用帧刷新；
 *    - 流式终止：[finish] 统一发射最终候选结构（Finish Payload）与 `data: [DONE]\n\n`，流转为终止态。
 *
 * 2. **延迟完成与 Usage 保持策略**：
 *    - BYOK 流事件将候选完成（Completed）与整个流终止（ResponseEnd）解耦；多个候选可能分批完成，最终 usage 亦在末帧到达；
 *    - Studio 严禁在首个 Completed 到达时关闭 SSE 连接，必须等待全量完成或调用 [finish]，避免截断后续候选与统计指标。
 *
 * 3. **工具调用防御边界**：
 *    - 单请求工具调用总数限制为 [MAX_PENDING_TOOL_CALLS] (1000)；
 *    - 单个工具累积参数字符串长度限制为 [MAX_SINGLE_TOOL_ARGUMENT_CHARS] (16MB)，防止恶意超大报文引发 OOM。
 */
class GeminiStreamEncoder internal constructor(
    private val cloudCodeEnvelope: Boolean,
    private var modelVersion: String?
) : DownstreamResponseEncoder {
    private val pendingToolCalls = linkedMapOf<Pair<Int, Int>, PendingToolCall>()
    private val emittedToolCalls = mutableSetOf<Pair<Int, Int>>()
    override var emittedToolCallCount: Int = 0
        private set
    // 与本次工具帧对应，复用解析后的参数；统计序列化留给后台。
    override var encodedToolContent: List<EncodedToolContent> = emptyList()
        private set
    private val finishReasons = linkedMapOf<Int, String?>()
    private var streamFinished = false
    private var lastUsage: NeutralUsage? = null
    private var hasDeliverableContent = false
    private var hasReasoningContent = false
    override var failureError: NeutralStreamChunk.Error? = null
        private set
    val failureStatusCode: Int? get() = failureError?.statusCode
    val failureMessage: String? get() = failureError?.message

    /**
     * 将中立流式分片 [NeutralStreamChunk] 编码为标准 Gemini SSE 协议文本帧。
     *
     * 状态机转移处理：流一旦因错误或调用 finish 终止，后续分片自动静默丢弃。
     */
    override fun encode(chunk: NeutralStreamChunk): List<String> {
        encodedToolContent = emptyList()
        if (streamFinished) return emptyList()
        hasDeliverableContent = hasDeliverableContent || ResponseEncoderSupport.isDeliverableContent(chunk)
        return when (chunk) {
            is NeutralStreamChunk.ResponseMetadata -> {
                modelVersion = chunk.responseModelId
                emptyList()
            }

            is NeutralStreamChunk.TextDelta -> listOf(encodeTextDeltaFast(chunk.choiceIndex, chunk.text))
            is NeutralStreamChunk.ReasoningDelta -> {
                if (chunk.thinkingText.isNotBlank()) hasReasoningContent = true
                listOf(
                    ResponseEncoderSupport.sse(wrapIfNeeded(thinkingPayload(chunk.choiceIndex, chunk.thinkingText, chunk.signature)))
                )
            }

            is NeutralStreamChunk.InlineDataDelta -> listOf(
                ResponseEncoderSupport.sse(
                    wrapIfNeeded(
                        inlinePayload(
                            chunk.choiceIndex,
                            chunk.mimeType,
                            chunk.base64Data
                        )
                    )
                )
            )

            is NeutralStreamChunk.ToolCallDelta -> encodeToolCallDelta(chunk)
            is NeutralStreamChunk.Error -> {
                failureError = chunk
                streamFinished = true
                val frames = mutableListOf<String>()
                val sourceLabel = when (chunk.source) {
                    StreamErrorSource.UPSTREAM_RESPONSE -> "上游返回错误"
                    StreamErrorSource.UPSTREAM_TRANSPORT -> "上游连接异常"
                    StreamErrorSource.UPSTREAM_PROTOCOL -> "上游响应格式异常"
                    StreamErrorSource.STUDIO_ADAPTER -> "Studio 协议适配异常"
                    StreamErrorSource.STUDIO_PROXY -> "Studio 代理内部异常"
                    StreamErrorSource.REQUEST_CANCELLED -> "请求取消"
                    StreamErrorSource.DOWNSTREAM_TRANSPORT -> "下游连接异常"
                }
                val errorText = "\n\n[$sourceLabel (${chunk.statusCode})]: ${chunk.message}"
                val errorPayload = buildJsonObject {
                    put("candidates", buildJsonArray {
                        add(buildJsonObject {
                            put("index", 0)
                            put("content", buildJsonObject {
                                put("role", "model")
                                put("parts", buildJsonArray {
                                    add(buildJsonObject { put("text", errorText) })
                                })
                            })
                        })
                    })
                    put("error", buildJsonObject {
                        put("code", chunk.statusCode)
                        put("source", chunk.source.name)
                        put("category", ResponseEncoderSupport.errorCategory(chunk.statusCode, chunk.message))
                        put("message", chunk.message)
                    })
                    modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                }
                frames.add(ResponseEncoderSupport.sse(wrapIfNeeded(errorPayload)))
                val candidateIndexes = linkedSetOf<Int>().apply {
                    addAll(finishReasons.keys)
                    addAll(pendingToolCalls.keys.map { it.first })
                    if (isEmpty()) add(0)
                }
                val finishPayload = buildJsonObject {
                    put("candidates", buildJsonArray {
                        candidateIndexes.toSortedSet().forEach { choiceIndex ->
                            add(buildJsonObject {
                                put("index", choiceIndex)
                                put("content", buildJsonObject {
                                    put("role", "model")
                                    put("parts", buildJsonArray {
                                        add(buildJsonObject { put("text", "") })
                                    })
                                })
                                put("finishReason", ResponseEncoderSupport.finishReasonValue(finishReasons[choiceIndex])
                                    .takeUnless { ResponseEncoderSupport.isNormalFinishReason(it) } ?: "OTHER")
                            })
                        }
                    })
                    modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                    lastUsage?.let { put("usageMetadata", ResponseEncoderSupport.usageMetadata(it)) }
                }
                frames.add(ResponseEncoderSupport.sse(wrapIfNeeded(finishPayload)))
                if (!cloudCodeEnvelope) {
                    frames.add("data: [DONE]\n\n")
                }
                frames
            }

            is NeutralStreamChunk.Completed -> {
                lastUsage = lastUsage.mergeNonZero(chunk.usage)
                // Gemini/OpenAI 可能在所有候选已经结束后单独发送 usage-only
                // 帧；它只更新最终 usage，不应凭空创建 index=0 候选。
                if (!(chunk.finishReason == null && chunk.usage != null &&
                            finishReasons.isNotEmpty() && chunk.choiceIndex !in finishReasons)
                ) {
                    finishReasons[chunk.choiceIndex] = ResponseEncoderSupport.mergeFinishReason(
                        finishReasons[chunk.choiceIndex], chunk.finishReason
                    )
                }
                if (chunk.finishReason != null && ResponseEncoderSupport.isNormalFinishReason(finishReasons[chunk.choiceIndex])) {
                    flushToolCalls(chunk.choiceIndex)
                } else emptyList()
            }
        }
    }

    companion object {
        const val MAX_SINGLE_TOOL_ARGUMENT_CHARS = 16 * 1024 * 1024
        const val MAX_PENDING_TOOL_CALLS = 1000
    }

    private fun encodeToolCallDelta(chunk: NeutralStreamChunk.ToolCallDelta): List<String> {
        val key = chunk.choiceIndex to chunk.index
        if (!pendingToolCalls.containsKey(key) && pendingToolCalls.size >= MAX_PENDING_TOOL_CALLS) {
            return encode(ResponseEncoderSupport.adapterError("单请求工具调用总数超出系统限制 ($MAX_PENDING_TOOL_CALLS)"))
        }
        val pending = pendingToolCalls.getOrPut(key) { PendingToolCall() }
        if (key in emittedToolCalls) {
            if (ResponseEncoderSupport.toolDeltaConflicts(pending, chunk)) {
                return encode(ResponseEncoderSupport.adapterError("工具调用完成后收到参数追加或元数据冲突"))
            }
            return emptyList()
        }
        if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
        if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
        if (pending.arguments.length + chunk.argsText.length > MAX_SINGLE_TOOL_ARGUMENT_CHARS) {
            return encode(ResponseEncoderSupport.adapterError("单工具参数累计字符数超出系统限制 ($MAX_SINGLE_TOOL_ARGUMENT_CHARS)"))
        }
        pending.arguments.append(chunk.argsText)
        return if (chunk.isComplete) flushToolCalls(chunk.choiceIndex, chunk.index) else emptyList()
    }

    private fun flushToolCalls(choiceIndex: Int? = null, toolIndex: Int? = null): List<String> {
        val calls = pendingToolCalls.filter { (key, _) ->
            key !in emittedToolCalls && ResponseEncoderSupport.isNormalFinishReason(finishReasons[key.first]) &&
                    (choiceIndex == null || key.first == choiceIndex) &&
                    (toolIndex == null || key.second == toolIndex)
        }.toSortedMap(compareBy<Pair<Int, Int>> { it.first }.thenBy { it.second })
        val frames = mutableListOf<String>()
        val toolContent = mutableListOf<EncodedToolContent>()
        // 同批参数全部合法才释放，避免编码失败时把未写出的工具误记为已发送。
        for ((key, pending) in calls) {
            val rawArguments = pending.arguments.toString()
            val arguments = ResponseEncoderSupport.toolArguments(pending, rawArguments)
            if (arguments.isFailure) {
                return encode(ResponseEncoderSupport.adapterError(arguments.exceptionOrNull()?.message ?: "Invalid tool arguments"))
            }
            frames.add(ResponseEncoderSupport.sse(wrapIfNeeded(ResponseEncoderSupport.toolCallPayload(
                key.first, pending.id, pending.name, arguments.getOrThrow()
            ))))
            toolContent.add(EncodedToolContent(pending.name.orEmpty(), arguments.getOrThrow(), rawArguments.length,
                pending.id, key.first, key.second))
        }
        emittedToolCalls.addAll(calls.keys)
        emittedToolCallCount += calls.size
        encodedToolContent = toolContent
        return frames
    }

    /** 结束上游流，刷新所有工具调用、候选 Finish、最终 usage 与 DONE。 */
    override fun finish(): List<String> {
        encodedToolContent = emptyList()
        if (streamFinished || failureStatusCode != null) return emptyList()
        val frames = mutableListOf<String>()
        val candidateIndexes = linkedSetOf<Int>().apply {
            addAll(finishReasons.keys)
            addAll(pendingToolCalls.keys.map { key -> key.first })
            if (isEmpty()) add(0)
        }
        frames.addAll(flushToolCalls())
        if (failureStatusCode != null) return frames
        ResponseEncoderSupport.validationError(
            hasDeliverableContent || emittedToolCallCount > 0,
            finishReasons.values,
            hasReasoningContent
        )?.let {
            return encode(it)
        }
        val toolCandidateIndexes = emittedToolCalls.map { key -> key.first }.toSet()
        val finishPayload = buildJsonObject {
            put("candidates", buildJsonArray {
                candidateIndexes.toSortedSet().forEach { choiceIndex ->
                    val finishReason = if (choiceIndex in toolCandidateIndexes && ResponseEncoderSupport.isNormalFinishReason(finishReasons[choiceIndex])) {
                        "TOOL_CALL"
                    } else {
                        ResponseEncoderSupport.finishReasonValue(finishReasons[choiceIndex])
                    }
                    add(buildJsonObject {
                        put("index", choiceIndex)
                        put("content", buildJsonObject {
                            put("role", "model")
                            put("parts", buildJsonArray {
                                add(buildJsonObject { put("text", "") })
                            })
                        })
                        put("finishReason", finishReason)
                    })
                }
            })
            modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
            lastUsage?.let { put("usageMetadata", ResponseEncoderSupport.usageMetadata(it)) }
        }
        frames.add(ResponseEncoderSupport.sse(wrapIfNeeded(finishPayload)))
        if (!cloudCodeEnvelope) frames.add("data: [DONE]\n\n")
        streamFinished = true
        return frames
    }

    private fun wrapIfNeeded(payload: JsonObject): JsonObject {
        return if (cloudCodeEnvelope) ResponseEncoderSupport.wrapEnvelope(payload) else payload
    }

    private fun encodeTextDeltaFast(choiceIndex: Int, text: String): String {
        val escapedText = kotlinx.serialization.json.JsonPrimitive(text).toString()
        val escapedModel = modelVersion?.takeIf { it.isNotBlank() }?.let { kotlinx.serialization.json.JsonPrimitive(it).toString() }
        val inner = if (escapedModel != null) {
            "{\"candidates\":[{\"index\":$choiceIndex,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":$escapedText}]}}],\"modelVersion\":$escapedModel}"
        } else {
            "{\"candidates\":[{\"index\":$choiceIndex,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":$escapedText}]}}]}"
        }
        val formatted = if (cloudCodeEnvelope) {
            "{\"response\":$inner}"
        } else {
            inner
        }
        return "data: $formatted\n\n"
    }

    private fun thinkingPayload(index: Int, text: String, signature: String?): JsonObject = buildJsonObject {
        put("candidates", buildJsonArray {
            add(buildJsonObject {
                put("index", index)
                put("content", buildJsonObject {
                    put("role", "model")
                    put("parts", buildJsonArray {
                        add(buildJsonObject {
                            put("thought", true)
                            put("text", text)
                            signature?.let { put("thoughtSignature", it) }
                        })
                    })
                })
            })
        })
        modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
    }

    private fun inlinePayload(index: Int, mimeType: String, data: String): JsonObject = buildJsonObject {
        put("candidates", buildJsonArray {
            add(buildJsonObject {
                put("index", index)
                put("content", buildJsonObject {
                    put("role", "model")
                    put("parts", buildJsonArray {
                        add(buildJsonObject {
                            put("inlineData", buildJsonObject {
                                put("mimeType", mimeType)
                                put("data", data)
                            })
                        })
                    })
                })
            })
        })
        modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
    }
}

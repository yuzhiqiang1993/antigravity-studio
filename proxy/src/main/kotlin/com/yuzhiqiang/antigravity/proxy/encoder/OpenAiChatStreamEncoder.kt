package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.util.UUID

/**
 * 标准 OpenAI Chat Completions SSE 协议下发编码器。
 *
 * ## 严格遵循 OpenAI Chat Completions SSE 规范
 * 1. **增量帧格式与字段对齐**：
 *    - 每一帧封装为 `chat.completion.chunk` 对象，携带固定的 `responseId`（`chatcmpl-...` 24 位唯一标识）与秒级时间戳；
 *    - 文本内容增量经由 `choices[0].delta.content` 下发，思考内容增量经由 `choices[0].delta.reasoning_content` 下发；
 *    - 工具调用增量经由 `choices[0].delta.tool_calls` 下发，支持首帧发射 `id` 与 `function.name`，后续帧按工具索引下发 `function.arguments` JSON 增量片段。
 *
 * 2. **协议生命周期与结束规范**：
 *    - 首帧（`messageStarted` 之前）可选初始化元数据；
 *    - 结束帧下发 `finish_reason`（`stop`、`tool_calls`、`length` 等），并附带累计的 `usage` 统计；
 *    - 协议流末下发标准终止指示符 `data: [DONE]\n\n`，标志全流安全闭合。
 *
 * 3. **线程安全性与单次调用生命周期**：
 *    - 实例设计为非线程安全单请求专用，由调用方协程在单一写出管道中顺序调用 [encode]，并在结束时调用 [finishStream]。
 */
class OpenAiChatStreamEncoder(
    private var modelVersion: String? = null
) : DownstreamResponseEncoder {
    private val responseId = "chatcmpl-${UUID.randomUUID().toString().replace("-", "").take(24)}"
    private val createdTimestamp = System.currentTimeMillis() / 1000L
    private val pendingToolCalls = linkedMapOf<Pair<Int, Int>, PendingToolCall>()
    private val emittedToolCalls = mutableSetOf<Pair<Int, Int>>()
    override var emittedToolCallCount: Int = 0
        private set
    override var encodedToolContent: List<EncodedToolContent> = emptyList()
        private set
    override var failureError: NeutralStreamChunk.Error? = null
        private set
    private var streamFinished = false
    private var lastUsage: NeutralUsage? = null

    private data class PendingToolCall(
        var id: String? = null,
        var name: String? = null,
        val arguments: StringBuilder = StringBuilder(),
        var isComplete: Boolean = false
    )

    override fun encode(chunk: NeutralStreamChunk): List<String> {
        encodedToolContent = emptyList()
        if (streamFinished) return emptyList()
        return when (chunk) {
            is NeutralStreamChunk.ResponseMetadata -> {
                modelVersion = chunk.responseModelId
                emptyList()
            }
            is NeutralStreamChunk.TextDelta -> {
                listOf(sse(buildJsonObject {
                    put("id", responseId)
                    put("object", "chat.completion.chunk")
                    put("created", createdTimestamp)
                    modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
                    put("choices", buildJsonArray {
                        add(buildJsonObject {
                            put("index", chunk.choiceIndex)
                            put("delta", buildJsonObject {
                                put("content", chunk.text)
                            })
                            put("finish_reason", JsonNull)
                        })
                    })
                }))
            }
            is NeutralStreamChunk.ReasoningDelta -> {
                listOf(sse(buildJsonObject {
                    put("id", responseId)
                    put("object", "chat.completion.chunk")
                    put("created", createdTimestamp)
                    modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
                    put("choices", buildJsonArray {
                        add(buildJsonObject {
                            put("index", chunk.choiceIndex)
                            put("delta", buildJsonObject {
                                put("reasoning_content", chunk.thinkingText)
                            })
                            put("finish_reason", JsonNull)
                        })
                    })
                }))
            }
            is NeutralStreamChunk.ToolCallDelta -> {
                encodeToolCallDelta(chunk)
            }
            is NeutralStreamChunk.Completed -> {
                lastUsage = lastUsage.mergeNonZero(chunk.usage)
                val frames = mutableListOf<String>()
                frames.addAll(flushToolCalls(chunk.choiceIndex))
                val reason = when (chunk.finishReason?.uppercase()) {
                    "TOOL_CALL", "TOOL_CALLS", "TOOL_USE" -> "tool_calls"
                    "MAX_TOKENS", "LENGTH" -> "length"
                    "CONTENT_FILTER", "SAFETY" -> "content_filter"
                    else -> "stop"
                }
                frames.add(sse(buildJsonObject {
                    put("id", responseId)
                    put("object", "chat.completion.chunk")
                    put("created", createdTimestamp)
                    modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
                    put("choices", buildJsonArray {
                        add(buildJsonObject {
                            put("index", chunk.choiceIndex)
                            put("delta", buildJsonObject {})
                            put("finish_reason", reason)
                        })
                    })
                    lastUsage?.let { put("usage", openAiUsage(it)) }
                }))
                frames
            }
            is NeutralStreamChunk.Error -> {
                failureError = chunk
                streamFinished = true
                listOf(
                    sse(buildJsonObject {
                        put("error", buildJsonObject {
                            put("message", chunk.message)
                            put("type", "upstream_error")
                            put("code", chunk.statusCode)
                        })
                    }),
                    "data: [DONE]\n\n"
                )
            }
            else -> emptyList()
        }
    }

    private fun encodeToolCallDelta(chunk: NeutralStreamChunk.ToolCallDelta): List<String> {
        val key = chunk.choiceIndex to chunk.index
        val pending = pendingToolCalls.getOrPut(key) { PendingToolCall() }
        if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
        if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
        pending.arguments.append(chunk.argsText)
        pending.isComplete = pending.isComplete || chunk.isComplete

        return listOf(sse(buildJsonObject {
            put("id", responseId)
            put("object", "chat.completion.chunk")
            put("created", createdTimestamp)
            modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("choices", buildJsonArray {
                add(buildJsonObject {
                    put("index", chunk.choiceIndex)
                    put("delta", buildJsonObject {
                        put("tool_calls", buildJsonArray {
                            add(buildJsonObject {
                                put("index", chunk.index)
                                chunk.id?.takeIf { it.isNotBlank() }?.let { put("id", it) }
                                put("type", "function")
                                put("function", buildJsonObject {
                                    chunk.name?.takeIf { it.isNotBlank() }?.let { put("name", it) }
                                    if (chunk.argsText.isNotEmpty()) put("arguments", chunk.argsText)
                                })
                            })
                        })
                    })
                    put("finish_reason", JsonNull)
                })
            })
        }))
    }

    private fun flushToolCalls(choiceIndex: Int? = null): List<String> {
        val unEmitted = pendingToolCalls.filter { (key, _) ->
            key !in emittedToolCalls && (choiceIndex == null || key.first == choiceIndex)
        }
        val tools = mutableListOf<EncodedToolContent>()
        for ((key, call) in unEmitted) {
            val rawArgs = call.arguments.toString()
            val parsedArgs = runCatching {
                Json.parseToJsonElement(rawArgs) as? JsonObject
            }.getOrNull() ?: JsonObject(emptyMap())
            tools.add(EncodedToolContent(call.name.orEmpty(), parsedArgs, rawArgs.length, call.id, key.first, key.second))
            emittedToolCalls.add(key)
        }
        emittedToolCallCount += tools.size
        encodedToolContent = tools
        return emptyList()
    }

    override fun finish(): List<String> {
        encodedToolContent = emptyList()
        if (streamFinished || failureError != null) return emptyList()
        flushToolCalls()
        val frames = mutableListOf<String>()
        if (lastUsage != null) {
            frames.add(sse(buildJsonObject {
                put("id", responseId)
                put("object", "chat.completion.chunk")
                put("created", createdTimestamp)
                modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
                put("choices", buildJsonArray {})
                put("usage", openAiUsage(lastUsage!!))
            }))
        }
        frames.add("data: [DONE]\n\n")
        streamFinished = true
        return frames
    }

    private fun sse(payload: JsonObject): String = "data: $payload\n\n"

    private fun openAiUsage(usage: NeutralUsage): JsonObject = buildJsonObject {
        put("prompt_tokens", (usage.inputTokens ?: 0L) + (usage.cacheReadTokens ?: 0L))
        put("completion_tokens", usage.outputTokens ?: 0L)
        put("total_tokens", usage.totalTokens ?: ((usage.inputTokens ?: 0L) + (usage.outputTokens ?: 0L)))
    }
}

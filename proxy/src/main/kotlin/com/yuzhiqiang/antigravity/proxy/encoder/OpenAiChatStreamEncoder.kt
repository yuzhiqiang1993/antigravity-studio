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
 * 遵循 choices[0].delta、tool_calls 增量和最终 [DONE] 规范。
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

package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.util.UUID

/**
 * 标准 Anthropic Messages SSE 协议下发编码器。
 * 遵循 message_start, content_block_start, content_block_delta, content_block_stop, message_delta, message_stop 规范。
 */
class ClaudeMessagesStreamEncoder(
    private var modelVersion: String? = null
) : DownstreamResponseEncoder {
    private val messageId = "msg_${UUID.randomUUID().toString().replace("-", "").take(24)}"
    private var currentBlockIndex = 0
    private var openBlockType: String? = null
    private val pendingToolCalls = linkedMapOf<Int, PendingToolCall>()
    private val emittedToolCalls = mutableSetOf<Int>()
    override var emittedToolCallCount: Int = 0
        private set
    override var encodedToolContent: List<EncodedToolContent> = emptyList()
        private set
    override var failureError: NeutralStreamChunk.Error? = null
        private set
    private var streamFinished = false
    private var messageStarted = false
    private var lastUsage: NeutralUsage? = null

    private data class PendingToolCall(
        val blockIndex: Int,
        var id: String? = null,
        var name: String? = null,
        val arguments: StringBuilder = StringBuilder(),
        var isComplete: Boolean = false
    )

    private fun ensureMessageStart(): List<String> {
        if (messageStarted) return emptyList()
        messageStarted = true
        val payload = buildJsonObject {
            put("type", "message_start")
            put("message", buildJsonObject {
                put("id", messageId)
                put("type", "message")
                put("role", "assistant")
                put("content", buildJsonArray {})
                put("model", modelVersion ?: "claude-3-5-sonnet")
                put("stop_reason", JsonNull)
                put("stop_sequence", JsonNull)
                put("usage", buildJsonObject {
                    put("input_tokens", lastUsage?.inputTokens ?: 0L)
                    put("output_tokens", 0L)
                })
            })
        }
        return listOf(sseEvent("message_start", payload))
    }

    private fun closeCurrentBlock(): List<String> {
        val type = openBlockType ?: return emptyList()
        openBlockType = null
        val payload = buildJsonObject {
            put("type", "content_block_stop")
            put("index", currentBlockIndex++)
        }
        return listOf(sseEvent("content_block_stop", payload))
    }

    override fun encode(chunk: NeutralStreamChunk): List<String> {
        encodedToolContent = emptyList()
        if (streamFinished) return emptyList()
        return when (chunk) {
            is NeutralStreamChunk.ResponseMetadata -> {
                modelVersion = chunk.responseModelId
                emptyList()
            }
            is NeutralStreamChunk.TextDelta -> {
                val frames = mutableListOf<String>()
                frames.addAll(ensureMessageStart())
                if (openBlockType != "text") {
                    frames.addAll(closeCurrentBlock())
                    openBlockType = "text"
                    val startPayload = buildJsonObject {
                        put("type", "content_block_start")
                        put("index", currentBlockIndex)
                        put("content_block", buildJsonObject {
                            put("type", "text")
                            put("text", "")
                        })
                    }
                    frames.add(sseEvent("content_block_start", startPayload))
                }
                val deltaPayload = buildJsonObject {
                    put("type", "content_block_delta")
                    put("index", currentBlockIndex)
                    put("delta", buildJsonObject {
                        put("type", "text_delta")
                        put("text", chunk.text)
                    })
                }
                frames.add(sseEvent("content_block_delta", deltaPayload))
                frames
            }
            is NeutralStreamChunk.ReasoningDelta -> {
                val frames = mutableListOf<String>()
                frames.addAll(ensureMessageStart())
                if (openBlockType != "thinking") {
                    frames.addAll(closeCurrentBlock())
                    openBlockType = "thinking"
                    val startPayload = buildJsonObject {
                        put("type", "content_block_start")
                        put("index", currentBlockIndex)
                        put("content_block", buildJsonObject {
                            put("type", "thinking")
                            put("thinking", "")
                        })
                    }
                    frames.add(sseEvent("content_block_start", startPayload))
                }
                val deltaPayload = buildJsonObject {
                    put("type", "content_block_delta")
                    put("index", currentBlockIndex)
                    put("delta", buildJsonObject {
                        put("type", "thinking_delta")
                        put("thinking", chunk.thinkingText)
                    })
                }
                frames.add(sseEvent("content_block_delta", deltaPayload))
                frames
            }
            is NeutralStreamChunk.ToolCallDelta -> {
                val frames = mutableListOf<String>()
                frames.addAll(ensureMessageStart())
                val existing = pendingToolCalls[chunk.index]
                if (existing == null) {
                    frames.addAll(closeCurrentBlock())
                    val call = PendingToolCall(
                        blockIndex = currentBlockIndex,
                        id = chunk.id ?: "toolu_${UUID.randomUUID().toString().replace("-", "").take(16)}",
                        name = chunk.name.orEmpty()
                    )
                    pendingToolCalls[chunk.index] = call
                    openBlockType = "tool_use"
                    val startPayload = buildJsonObject {
                        put("type", "content_block_start")
                        put("index", currentBlockIndex)
                        put("content_block", buildJsonObject {
                            put("type", "tool_use")
                            put("id", call.id!!)
                            put("name", call.name!!)
                            put("input", buildJsonObject {})
                        })
                    }
                    frames.add(sseEvent("content_block_start", startPayload))
                }
                val call = pendingToolCalls[chunk.index]!!
                if (!chunk.id.isNullOrBlank()) call.id = chunk.id
                if (!chunk.name.isNullOrBlank()) call.name = chunk.name
                call.arguments.append(chunk.argsText)
                if (chunk.argsText.isNotEmpty()) {
                    val deltaPayload = buildJsonObject {
                        put("type", "content_block_delta")
                        put("index", call.blockIndex)
                        put("delta", buildJsonObject {
                            put("type", "input_json_delta")
                            put("partial_json", chunk.argsText)
                        })
                    }
                    frames.add(sseEvent("content_block_delta", deltaPayload))
                }
                if (chunk.isComplete) {
                    call.isComplete = true
                    frames.addAll(closeCurrentBlock())
                    flushToolCalls()
                }
                frames
            }
            is NeutralStreamChunk.Completed -> {
                lastUsage = lastUsage.mergeNonZero(chunk.usage)
                val frames = mutableListOf<String>()
                frames.addAll(closeCurrentBlock())
                flushToolCalls()
                val stopReason = when (chunk.finishReason?.uppercase()) {
                    "TOOL_CALL", "TOOL_CALLS", "TOOL_USE" -> "tool_use"
                    "MAX_TOKENS", "LENGTH" -> "max_tokens"
                    else -> "end_turn"
                }
                frames.add(sseEvent("message_delta", buildJsonObject {
                    put("type", "message_delta")
                    put("delta", buildJsonObject {
                        put("stop_reason", stopReason)
                        put("stop_sequence", JsonNull)
                    })
                    put("usage", buildJsonObject {
                        put("output_tokens", lastUsage?.outputTokens ?: 0L)
                    })
                }))
                frames.add(sseEvent("message_stop", buildJsonObject {
                    put("type", "message_stop")
                }))
                streamFinished = true
                frames
            }
            is NeutralStreamChunk.Error -> {
                failureError = chunk
                streamFinished = true
                val frames = mutableListOf<String>()
                frames.addAll(closeCurrentBlock())
                frames.add(sseEvent("error", buildJsonObject {
                    put("type", "error")
                    put("error", buildJsonObject {
                        put("type", "api_error")
                        put("message", chunk.message)
                    })
                }))
                frames
            }
            else -> emptyList()
        }
    }

    private fun flushToolCalls() {
        val unEmitted = pendingToolCalls.filter { (idx, _) -> idx !in emittedToolCalls }
        val tools = mutableListOf<EncodedToolContent>()
        for ((idx, call) in unEmitted) {
            val rawArgs = call.arguments.toString()
            val parsedArgs = runCatching {
                Json.parseToJsonElement(rawArgs) as? JsonObject
            }.getOrNull() ?: JsonObject(emptyMap())
            tools.add(EncodedToolContent(call.name.orEmpty(), parsedArgs, rawArgs.length, call.id, 0, idx))
            emittedToolCalls.add(idx)
        }
        emittedToolCallCount += tools.size
        encodedToolContent = tools
    }

    override fun finish(): List<String> {
        encodedToolContent = emptyList()
        if (streamFinished || failureError != null) return emptyList()
        val frames = mutableListOf<String>()
        frames.addAll(closeCurrentBlock())
        flushToolCalls()
        frames.add(sseEvent("message_delta", buildJsonObject {
            put("type", "message_delta")
            put("delta", buildJsonObject {
                put("stop_reason", "end_turn")
                put("stop_sequence", JsonNull)
            })
            put("usage", buildJsonObject {
                put("output_tokens", lastUsage?.outputTokens ?: 0L)
            })
        }))
        frames.add(sseEvent("message_stop", buildJsonObject {
            put("type", "message_stop")
        }))
        streamFinished = true
        return frames
    }

    private fun sseEvent(event: String, data: JsonObject): String = "event: $event\ndata: $data\n\n"
}

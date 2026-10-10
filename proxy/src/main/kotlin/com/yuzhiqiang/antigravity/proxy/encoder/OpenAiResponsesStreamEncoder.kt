package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.util.UUID

/**
 * 标准 OpenAI Responses SSE 协议下发编码器。
 *
 * ## 严格遵循 OpenAI Responses API SSE 事件规范
 * 1. **分级 Output Item 事件机**：
 *    - `response.created`：首包下发响应创建帧与元数据；
 *    - `response.output_item.added`：声明新的输出项（`message` 文本项或 `function_call` 工具项）；
 *    - `response.text.delta` / `response.function_call_arguments.delta`：按 output item 索引持续下发正文或参数增量；
 *    - `response.output_item.done`：单项输出完毕后显式标记完成；
 *    - `response.completed`：下发最终完成帧，同步累计 usage 统计与状态。
 *
 * 2. **命名空间平铺与还原 (Namespace Handling)**：
 *    - 当检测到形如 `namespace__tool` 的双下划线复合工具名时，自动还原命名空间调用结构，对齐多代理工具协同标准。
 *
 * 3. **线程安全性与单次调用生命周期**：
 *    - 维护当前活跃项索引（[currentOutputIndex]）与文本增量缓存（[textBuffers]），设计为非线程安全单请求专用。
 */
class OpenAiResponsesStreamEncoder(
    private var modelVersion: String? = null
) : DownstreamResponseEncoder {
    private val responseId = "resp_${UUID.randomUUID().toString().replace("-", "").take(24)}"
    private var currentOutputIndex = 0
    private var openTextIndex: Int? = null
    private val textBuffers = mutableMapOf<Int, StringBuilder>()
    private val pendingToolCalls = linkedMapOf<Int, PendingToolCall>()
    private val emittedToolCalls = mutableSetOf<Int>()
    override var emittedToolCallCount: Int = 0
        private set
    override var encodedToolContent: List<EncodedToolContent> = emptyList()
        private set
    override var failureError: NeutralStreamChunk.Error? = null
        private set
    private var streamFinished = false
    private var lastUsage: NeutralUsage? = null

    private data class PendingToolCall(
        val outputIndex: Int,
        var id: String? = null,
        var name: String? = null,
        val arguments: StringBuilder = StringBuilder(),
        var isComplete: Boolean = false,
        var addedEmitted: Boolean = false
    )

    private fun closeCurrentTextItem(): List<String> {
        val outIdx = openTextIndex ?: return emptyList()
        openTextIndex = null
        val text = textBuffers[outIdx]?.toString().orEmpty()
        val frames = mutableListOf<String>()
        frames.add(sseEvent("response.output_text.done", buildJsonObject {
            put("type", "response.output_text.done")
            put("output_index", outIdx)
            put("content_index", 0)
            put("text", text)
        }))
        frames.add(sseEvent("response.output_item.done", buildJsonObject {
            put("type", "response.output_item.done")
            put("output_index", outIdx)
            put("item", buildJsonObject {
                put("id", "msg_${UUID.randomUUID().toString().replace("-", "").take(16)}")
                put("type", "message")
                put("role", "assistant")
                put("content", buildJsonArray {
                    add(buildJsonObject {
                        put("type", "output_text")
                        put("text", text)
                    })
                })
            })
        }))
        return frames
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
                if (openTextIndex == null) {
                    val outIdx = currentOutputIndex++
                    openTextIndex = outIdx
                    textBuffers[outIdx] = StringBuilder()
                    frames.add(sseEvent("response.output_item.added", buildJsonObject {
                        put("type", "response.output_item.added")
                        put("output_index", outIdx)
                        put("item", buildJsonObject {
                            put("id", "msg_${UUID.randomUUID().toString().replace("-", "").take(16)}")
                            put("type", "message")
                            put("role", "assistant")
                            put("content", buildJsonArray {
                                add(buildJsonObject {
                                    put("type", "output_text")
                                    put("text", "")
                                })
                            })
                        })
                    }))
                }
                val outIdx = openTextIndex!!
                textBuffers[outIdx]?.append(chunk.text)
                frames.add(sseEvent("response.output_text.delta", buildJsonObject {
                    put("type", "response.output_text.delta")
                    put("output_index", outIdx)
                    put("content_index", 0)
                    put("delta", chunk.text)
                }))
                frames
            }
            is NeutralStreamChunk.ReasoningDelta -> {
                listOf(sseEvent("response.reasoning_text.delta", buildJsonObject {
                    put("type", "response.reasoning_text.delta")
                    put("output_index", currentOutputIndex)
                    put("delta", chunk.thinkingText)
                }))
            }
            is NeutralStreamChunk.ToolCallDelta -> {
                val frames = mutableListOf<String>()
                frames.addAll(closeCurrentTextItem())
                val existing = pendingToolCalls[chunk.index]
                if (existing == null) {
                    val outIdx = currentOutputIndex++
                    val call = PendingToolCall(
                        outputIndex = outIdx,
                        id = chunk.id ?: "call_${UUID.randomUUID().toString().replace("-", "").take(16)}",
                        name = chunk.name.orEmpty()
                    )
                    pendingToolCalls[chunk.index] = call
                }
                val call = pendingToolCalls[chunk.index]!!
                if (!chunk.id.isNullOrBlank()) call.id = chunk.id
                if (!chunk.name.isNullOrBlank()) call.name = chunk.name
                call.arguments.append(chunk.argsText)

                if (!call.addedEmitted && (!call.name.isNullOrBlank() || !call.id.isNullOrBlank())) {
                    call.addedEmitted = true
                    val rawName = call.name.orEmpty()
                    val (actualName, namespace) = if (rawName.contains("__")) {
                        val parts = rawName.split("__", limit = 2)
                        parts[1] to parts[0]
                    } else {
                        rawName to null
                    }
                    frames.add(sseEvent("response.output_item.added", buildJsonObject {
                        put("type", "response.output_item.added")
                        put("output_index", call.outputIndex)
                        put("item", buildJsonObject {
                            put("id", call.id.orEmpty())
                            put("type", "function_call")
                            put("name", actualName)
                            namespace?.let { put("namespace", it) }
                            put("arguments", "")
                        })
                    }))
                }

                if (chunk.argsText.isNotEmpty()) {
                    frames.add(sseEvent("response.function_call_arguments.delta", buildJsonObject {
                        put("type", "response.function_call_arguments.delta")
                        put("output_index", call.outputIndex)
                        put("delta", chunk.argsText)
                    }))
                }

                if (chunk.isComplete) {
                    call.isComplete = true
                    frames.addAll(closeToolCallItem(call))
                    flushToolCalls()
                }
                frames
            }
            is NeutralStreamChunk.Completed -> {
                lastUsage = lastUsage.mergeNonZero(chunk.usage)
                val frames = mutableListOf<String>()
                frames.addAll(closeCurrentTextItem())
                pendingToolCalls.values.filter { !it.isComplete }.forEach { call ->
                    call.isComplete = true
                    frames.addAll(closeToolCallItem(call))
                }
                flushToolCalls()
                frames.add(sseEvent("response.completed", buildJsonObject {
                    put("type", "response.completed")
                    put("response", buildJsonObject {
                        put("id", responseId)
                        put("status", "completed")
                        modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
                        put("output", buildJsonArray {})
                        lastUsage?.let { put("usage", responsesUsage(it)) }
                    })
                }))
                streamFinished = true
                frames
            }
            is NeutralStreamChunk.Error -> {
                failureError = chunk
                streamFinished = true
                val frames = mutableListOf<String>()
                frames.addAll(closeCurrentTextItem())
                frames.add(sseEvent("response.failed", buildJsonObject {
                    put("type", "response.failed")
                    put("response", buildJsonObject {
                        put("id", responseId)
                        put("status", "failed")
                        put("error", buildJsonObject {
                            put("code", chunk.statusCode)
                            put("message", chunk.message)
                        })
                    })
                }))
                frames
            }
            else -> emptyList()
        }
    }

    private fun closeToolCallItem(call: PendingToolCall): List<String> {
        val frames = mutableListOf<String>()
        val rawName = call.name.orEmpty()
        val (actualName, namespace) = if (rawName.contains("__")) {
            val parts = rawName.split("__", limit = 2)
            parts[1] to parts[0]
        } else {
            rawName to null
        }
        if (!call.addedEmitted) {
            call.addedEmitted = true
            frames.add(sseEvent("response.output_item.added", buildJsonObject {
                put("type", "response.output_item.added")
                put("output_index", call.outputIndex)
                put("item", buildJsonObject {
                    put("id", call.id.orEmpty())
                    put("type", "function_call")
                    put("name", actualName)
                    namespace?.let { put("namespace", it) }
                    put("arguments", "")
                })
            }))
        }
        val rawArgs = call.arguments.toString()
        frames.add(sseEvent("response.function_call_arguments.done", buildJsonObject {
            put("type", "response.function_call_arguments.done")
            put("output_index", call.outputIndex)
            put("arguments", rawArgs)
        }))
        frames.add(sseEvent("response.output_item.done", buildJsonObject {
            put("type", "response.output_item.done")
            put("output_index", call.outputIndex)
            put("item", buildJsonObject {
                put("id", call.id.orEmpty())
                put("type", "function_call")
                put("name", actualName)
                namespace?.let { put("namespace", it) }
                put("arguments", rawArgs)
                put("status", "completed")
            })
        }))
        return frames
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
        frames.addAll(closeCurrentTextItem())
        pendingToolCalls.values.filter { !it.isComplete }.forEach { call ->
            call.isComplete = true
            frames.addAll(closeToolCallItem(call))
        }
        flushToolCalls()
        frames.add(sseEvent("response.completed", buildJsonObject {
            put("type", "response.completed")
            put("response", buildJsonObject {
                put("id", responseId)
                put("status", "completed")
                modelVersion?.takeIf { it.isNotBlank() }?.let { put("model", it) }
                put("output", buildJsonArray {})
                lastUsage?.let { put("usage", responsesUsage(it)) }
            })
        }))
        streamFinished = true
        return frames
    }

    private fun sseEvent(event: String, data: JsonObject): String = "event: $event\ndata: $data\n\n"

    private fun responsesUsage(usage: NeutralUsage): JsonObject = buildJsonObject {
        put("input_tokens", (usage.inputTokens ?: 0L) + (usage.cacheReadTokens ?: 0L))
        put("output_tokens", usage.outputTokens ?: 0L)
        put("total_tokens", usage.totalTokens ?: ((usage.inputTokens ?: 0L) + (usage.outputTokens ?: 0L)))
    }
}

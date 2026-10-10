package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ModelModality
import com.yuzhiqiang.antigravity.domain.model.ReasoningMapping
import com.yuzhiqiang.antigravity.domain.model.ReasoningMappingSupport
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import com.yuzhiqiang.antigravity.domain.model.proxy.normalizedNeutralUsage
import io.ktor.client.call.body
import io.ktor.client.request.prepareGet
import io.ktor.client.request.preparePost
import io.ktor.client.request.setBody
import io.ktor.http.ContentType
import io.ktor.http.contentType
import io.ktor.http.isSuccess
import io.ktor.utils.io.ByteReadChannel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put

internal data class AnthropicStreamEventResult(
    val chunks: List<NeutralStreamChunk>,
    val usage: NeutralUsage?,
    val isStreamTerminal: Boolean = false
)

class AnthropicAdapter : ProviderAdapter {
    private val json = Json { ignoreUnknownKeys = true }

    override fun preconvertOrValidate(
        provider: Provider,
        request: NeutralChatRequest,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector?
    ) {
        buildRequestBody(request, diagnostics)
    }

    override suspend fun sendStream(
        provider: Provider,
        request: NeutralChatRequest,
        clockMs: () -> Long,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector?
    ): Flow<ObservedChunk> = flow {
        if (request.outputModalities.contains(ModelModality.IMAGE)) {
            emit(ObservedChunk(
                NeutralStreamChunk.Error(
                    "Anthropic 不支持图像生成，请改用 Gemini 或 OpenAI 兼容的图像模型",
                    400
                )
            ))
            return@flow
        }
        val model = request.targetUpstreamModelId.removePrefix("models/")
        val url = provider.generateEndpoint
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
            ?.replace("{model}", model)
            ?: normalizeUrl(provider.effectiveBaseUrl, "/messages")
        val requestBodyResult = buildRequestBody(request, diagnostics)
        if (requestBodyResult.isFailure) {
            emit(ObservedChunk(
                NeutralStreamChunk.Error(
                    "Invalid Anthropic request: ${requestBodyResult.exceptionOrNull()?.message ?: "invalid JSON"}",
                    502
                )
            ))
            return@flow
        }
        val requestBody = requestBodyResult.getOrThrow()
        var responseStarted = false
        try {
            ProviderAdapter.executeStreamingWithTimeout(provider) {
                ProviderAdapter.sharedHttpClient.preparePost(url) {
                    contentType(ContentType.Application.Json)
                    ProviderAdapter.applyHeaders(
                        this,
                        provider,
                        buildMap {
                            provider.apiKey?.takeIf { it.isNotBlank() }?.let { put("x-api-key", it) }
                            put("anthropic-version", "2023-06-01")
                        }
                    )
                    ProviderAdapter.applyTimeouts(this, provider, request.stream)
                    setBody(requestBody.toString())
                }.execute { response ->
                    if (!response.status.isSuccess()) {
                        val bodyResult = ProviderAdapter.readLimitedResponseText(response)
                        val body = bodyResult.getOrElse { "<${it.message ?: "response body unavailable"}>" }
                        val status = bodyResult.exceptionOrNull()
                            ?.let(ProviderAdapter::upstreamFailureStatus)
                            ?: response.status.value
                        val retryAfterMs = com.yuzhiqiang.antigravity.proxy.network.RetryAfterParser.parseRetryAfterMs(response.headers)
                        emit(ObservedChunk(
                            NeutralStreamChunk.Error(
                                "Anthropic API error (${response.status.value}): $body",
                                status,
                                retryAfterMs = retryAfterMs
                            )
                        ))
                        return@execute
                    }
                    responseStarted = true

                    if (!request.stream) {
                        val responseBody = ProviderAdapter.readResponseBodyText(response)
                        if (responseBody.isFailure) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    responseBody.exceptionOrNull()?.message ?: "Failed to read Anthropic response body",
                                    502
                                )
                            ))
                            return@execute
                        }
                        val observedAtMs = clockMs()
                        val parsed = parseNonStreamingResponse(responseBody.getOrThrow())
                        if (parsed.isFailure) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    parsed.exceptionOrNull()?.message ?: "Invalid Anthropic response",
                                    502
                                )
                            ))
                            return@execute
                        }
                        parsed.getOrThrow().forEach { chunk ->
                            emit(ObservedChunk(chunk, observedAtMs))
                        }
                        if (parsed.getOrThrow().none { it is NeutralStreamChunk.Completed }) {
                            emit(ObservedChunk(NeutralStreamChunk.Completed()))
                        }
                        return@execute
                    }

                    val channel: ByteReadChannel = response.body()
                    var streamEnded = false
                    var sawCompletion = false
                    var latestUsage: NeutralUsage? = null
                    val tools = mutableMapOf<Int, NeutralStreamChunk.ToolCallDelta>()
                    while (!channel.isClosedForRead && !streamEnded) {
                        val event = ProviderAdapter.readObservedSseDataEvent(channel, clockMs)
                        if (event.isFailure) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    event.exceptionOrNull()?.message ?: "Invalid Anthropic SSE frame",
                                    502,
                                    responseStarted = true
                                )
                            ))
                            return@execute
                        }
                        val observedEvent = event.getOrNull() ?: break
                        val data = observedEvent.data
                        val parsed = parseEvent(data, latestUsage, tools)
                        if (parsed.isFailure) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    parsed.exceptionOrNull()?.message ?: "Invalid Anthropic stream event",
                                    502,
                                    responseStarted = true
                                )
                            ))
                            return@execute
                        }
                        val eventResult = parsed.getOrThrow()
                        latestUsage = eventResult.usage
                        if (eventResult.isStreamTerminal) streamEnded = true
                        val chunks = eventResult.chunks
                        for ((chunkIndex, chunk) in chunks.withIndex()) {
                            val effectiveChunk = if (chunk is NeutralStreamChunk.Error) {
                                chunk.copy(responseStarted = true)
                            } else {
                                chunk
                            }
                            if (effectiveChunk is NeutralStreamChunk.Completed) {
                                sawCompletion = true
                            }
                            if (effectiveChunk is NeutralStreamChunk.Error) streamEnded = true
                            emit(ObservedChunk(
                                effectiveChunk,
                                observedEvent.observedAtMs,
                                observedEvent.eventId,
                                isLastInEvent = chunkIndex == chunks.lastIndex || streamEnded
                            ))
                            if (streamEnded) break
                        }
                    }
                    if (!sawCompletion && !streamEnded) {
                        emit(ObservedChunk(
                            NeutralStreamChunk.Error(
                                "Anthropic stream ended before completion",
                                502,
                                responseStarted = true
                            )
                        ))
                    }
                }
            }
        } catch (error: Exception) {
            if (error is kotlinx.coroutines.CancellationException) throw error
            val status = ProviderAdapter.upstreamFailureStatus(error)
            emit(ObservedChunk(
                NeutralStreamChunk.Error(
                    "Anthropic request failed: ${error.message ?: "unknown error"}",
                    status,
                    responseStarted = responseStarted
                )
            ))
        }
    }

    override suspend fun fetchModels(provider: Provider): List<String> {
        return fetchDiscoveredModels(provider).map { it.id }
    }

    override suspend fun fetchDiscoveredModels(provider: Provider): List<com.yuzhiqiang.antigravity.domain.model.DiscoveredModelInfo> {
        return fetchModelCatalog(provider).models
    }

    override suspend fun fetchModelCatalog(provider: Provider): ProviderAdapter.ModelCatalogResult {
        val rawEndpoint = provider.modelsEndpoint
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
            ?: normalizeUrl(provider.effectiveBaseUrl, "/models")
        val url = ProviderAdapter.appendCpaCatalogVersion(rawEndpoint, provider)
        return try {
            ProviderAdapter.sharedHttpClient.prepareGet(url) {
                ProviderAdapter.applyHeaders(
                    this,
                    provider,
                    buildMap {
                        provider.apiKey?.takeIf { it.isNotBlank() }?.let { put("x-api-key", it) }
                        put("anthropic-version", "2023-06-01")
                    }
                )
                ProviderAdapter.applyTimeouts(this, provider, streaming = false)
            }.execute { response ->
                val bodyResult = ProviderAdapter.readLimitedResponseText(response)
                val body = bodyResult.getOrNull()
                if (!response.status.isSuccess()) {
                    return@execute ProviderAdapter.ModelCatalogResult(
                        rawBody = body,
                        errorMessage = "HTTP ${response.status.value}"
                    )
                }
                if (body == null) {
                    return@execute ProviderAdapter.ModelCatalogResult(
                        errorMessage = bodyResult.exceptionOrNull()?.message ?: "读取响应失败"
                    )
                }
                ProviderAdapter.ModelCatalogResult(
                    models = com.yuzhiqiang.antigravity.proxy.catalog.UniversalModelCatalogParser.parse(
                        body,
                        protocol = provider.protocol,
                        isCpaCatalog = ProviderAdapter.isCpaCatalogUrl(url, provider)
                    ),
                    rawBody = body
                )
            }
        } catch (error: kotlinx.coroutines.CancellationException) {
            throw error
        } catch (error: Exception) {
            ProviderAdapter.ModelCatalogResult(errorMessage = error.message ?: "请求失败")
        }
    }

    private val schemaCache = java.util.concurrent.ConcurrentHashMap<JsonElement, JsonObject>()

    internal fun buildRequestBody(
        request: NeutralChatRequest,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): Result<JsonObject> {
        val tools = mutableListOf<Pair<com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolDefinition, JsonObject>>()
        val hasHostedSearch = request.tools.any { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.HOSTED_WEB_SEARCH }
        val functionTools = request.tools.filter { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.FUNCTION }
        request.tools.filter { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.CUSTOM }.forEach { tool ->
            diagnostics?.record(
                code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.UNSUPPORTED_TOOL_TYPE,
                message = "Anthropic 协议不支持自定义格式工具 (工具: ${tool.name})",
                severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.ERROR,
                targetProtocol = ProviderProtocol.ANTHROPIC_MESSAGES
            )
        }
        for (tool in functionTools) {
            val cached = schemaCache[tool.parametersJson]
            val schema = if (cached != null) {
                cached
            } else {
                val parsed = parseJsonObject(tool.parametersJson, "Anthropic tool ${tool.name} input_schema")
                if (parsed.isFailure) {
                    return Result.failure(parsed.exceptionOrNull() ?: IllegalArgumentException("Invalid tool schema"))
                }
                val rawSchema = parsed.getOrThrow()
                val result = OpenAiAdapterUtils.normalizeJsonSchema(rawSchema) as JsonObject
                if (result != rawSchema) {
                    diagnostics?.record(
                        code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.TOOL_SCHEMA_SANITIZED,
                        message = "工具 '${tool.name}' 参数 Schema 被规范化清理",
                        severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                        targetProtocol = ProviderProtocol.ANTHROPIC_MESSAGES
                    )
                }
                if (schemaCache.size < 512) {
                    schemaCache[tool.parametersJson] = result
                }
                result
            }
            tools.add(tool to schema)
        }

        val messages = mutableListOf<JsonObject>()
        for (message in request.messages) {
            if (message.role == NeutralRole.SYSTEM) continue
            val parsedMessage = messageJson(message)
            if (parsedMessage.isFailure) {
                return Result.failure(parsedMessage.exceptionOrNull() ?: IllegalArgumentException("Invalid message"))
            }
            messages.add(parsedMessage.getOrThrow())
        }

        val baseMapping = request.reasoningMapping
            ?: request.reasoningBudgetTokens?.let {
                ReasoningMapping("budget_tokens", JsonPrimitive(it))
            }
        val budget = baseMapping
            ?.takeIf { item -> item.kind.equals("budget_tokens", ignoreCase = true) }
            ?.let(ReasoningMappingSupport::mappingValueAsInt)
            ?: request.reasoningBudgetTokens
        if (baseMapping?.kind.equals("budget_tokens", ignoreCase = true) && budget == null) {
            return Result.failure(IllegalArgumentException("Anthropic 思考预算不是有效整数"))
        }
        val effectiveBudget = if (budget != null && budget != -1) {
            if (budget < 1024) {
                diagnostics?.record(
                    code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.CLAUDE_BUDGET_CLAMPED,
                    message = "Claude 思考预算低于 1024 被钳位至 1024 (原值 $budget)",
                    severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                    targetProtocol = ProviderProtocol.ANTHROPIC_MESSAGES
                )
            }
            maxOf(budget, 1024)
        } else {
            budget
        }
        val effectiveMapping = if (baseMapping?.kind.equals("budget_tokens", ignoreCase = true) && effectiveBudget != null) {
            ReasoningMapping("budget_tokens", JsonPrimitive(effectiveBudget))
        } else {
            baseMapping
        }
        if (effectiveMapping != null && !ReasoningMappingSupport.isSupported(ProviderProtocol.ANTHROPIC_MESSAGES, effectiveMapping)) {
            return Result.failure(IllegalArgumentException("Anthropic 不支持推理映射 ${effectiveMapping.kind}"))
        }
        val hasThinking = effectiveMapping != null && !effectiveMapping.kind.equals("disabled", ignoreCase = true)
        val requestedMaxTokens = request.maxTokens ?: 4096
        val maxTokens = if (effectiveBudget != null && effectiveBudget > 0 && requestedMaxTokens <= effectiveBudget) {
            effectiveBudget + 4096
        } else {
            maxOf(requestedMaxTokens, (effectiveBudget?.takeIf { it > 0 } ?: 0) + 1)
        }

        val sanitizedMessages = sanitizeAnthropicMessages(messages, diagnostics)
        val baseBody = buildJsonObject {
            put("model", request.targetUpstreamModelId)
            put("messages", buildJsonArray { sanitizedMessages.forEach { add(it) } })
            put("max_tokens", maxTokens)
            put("stream", request.stream)
            request.systemPrompt?.let { put("system", it) }
            if (!hasThinking) {
                request.temperature?.let { put("temperature", it) }
                request.topP?.let { put("top_p", it) }
            } else if (request.temperature != null || request.topP != null) {
                diagnostics?.record(
                    code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.ANTHROPIC_SAMPLING_STRIPPED,
                    message = "Anthropic 开启 thinking 时清洗了 temperature/top_p 采样参数",
                    severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                    targetProtocol = ProviderProtocol.ANTHROPIC_MESSAGES
                )
            }
            if (effectiveMapping != null) {
                when (effectiveMapping.kind.lowercase()) {
                    "disabled" -> put("thinking", buildJsonObject {
                        put("type", "disabled")
                    })

                    "budget_tokens" -> put("thinking", buildJsonObject {
                        if (effectiveBudget == -1) {
                            put("type", "adaptive")
                        } else {
                            put("type", "enabled")
                            put("budget_tokens", effectiveBudget ?: 1024)
                        }
                    })

                    "adaptive" -> put("thinking", buildJsonObject {
                        put("type", "adaptive")
                    })

                    "effort" -> ReasoningMappingSupport.mappingValueAsString(effectiveMapping)?.let { effort ->
                        put("thinking", buildJsonObject {
                            put("type", "adaptive")
                        })
                        put("output_config", buildJsonObject { put("effort", effort) })
                    }
                }
            }
            if (tools.isNotEmpty() || hasHostedSearch) {
                put("tools", buildJsonArray {
                    if (hasHostedSearch) {
                        val searchTool = request.tools.firstOrNull { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.HOSTED_WEB_SEARCH }
                        add(buildJsonObject {
                            put("type", "web_search_20250305")
                            put("name", searchTool?.name?.ifBlank { "web_search" } ?: "web_search")
                        })
                    }
                    tools.forEach { (tool, schema) ->
                        add(buildJsonObject {
                            put("name", tool.name)
                            put("description", tool.description)
                            put("input_schema", schema)
                        })
                    }
                })
            }
        }
        return Result.success(ProviderAdapter.mergeSafeExtraBody(baseBody, request))
    }

    private fun messageJson(message: NeutralMessage): Result<JsonObject> {
        val role = if (message.role == NeutralRole.ASSISTANT) "assistant" else "user"
        val toolResult = message.contents.filterIsInstance<NeutralContent.ToolResult>().firstOrNull()
        if (toolResult != null) {
            return Result.success(
                buildJsonObject {
                    put("role", "user")
                    put("content", buildJsonArray {
                        add(buildJsonObject {
                            put("type", "tool_result")
                            put("tool_use_id", toolResult.toolCallId)
                            put("content", toolResult.content)
                        })
                    })
                }
            )
        }

        val content = anthropicContent(message.contents)
        if (content.isFailure) {
            return Result.failure(content.exceptionOrNull() ?: IllegalArgumentException("Invalid content"))
        }
        return Result.success(buildJsonObject {
            put("role", role)
            put("content", content.getOrThrow())
        })
    }

    private fun anthropicContent(contents: List<NeutralContent>): Result<JsonElement> {
        val textOnly = contents.all { it is NeutralContent.Text }
        if (textOnly) {
            return Result.success(
                JsonArray(
                    listOf(
                        buildJsonObject {
                            put("type", "text")
                            put("text", contents.joinToString("\n") {
                                when (it) {
                                    is NeutralContent.Text -> it.text
                                    is NeutralContent.Thinking -> it.text
                                    else -> ""
                                }
                            })
                        }
                    )))
        }
        val toolInputs = mutableMapOf<String, JsonObject>()
        for (content in contents.filterIsInstance<NeutralContent.ToolCall>()) {
            val input = parseJsonObject(content.argumentsJson, "Anthropic tool ${content.functionName} input")
            if (input.isFailure) {
                return Result.failure(input.exceptionOrNull() ?: IllegalArgumentException("Invalid tool input"))
            }
            toolInputs[content.id] = input.getOrThrow()
        }
        return Result.success(buildJsonArray {
            contents.forEach { content ->
                when (content) {
                    is NeutralContent.Text -> add(buildJsonObject {
                        put("type", "text")
                        put("text", content.text)
                    })

                    is NeutralContent.Thinking -> add(buildJsonObject {
                        put("type", "thinking")
                        put("thinking", content.text)
                        content.signature?.let { put("signature", it) }
                    })

                    is NeutralContent.Image -> {
                        val isImage = content.mimeType.startsWith("image/", ignoreCase = true)
                        add(buildJsonObject {
                            put("type", if (isImage) "image" else "document")
                            put("source", buildJsonObject {
                                put("type", "base64")
                                put("media_type", content.mimeType)
                                put("data", content.base64Data)
                            })
                        })
                    }

                    is NeutralContent.ToolCall -> add(buildJsonObject {
                        put("type", "tool_use")
                        put("id", content.id)
                        put("name", content.functionName)
                        put("input", toolInputs.getValue(content.id))
                    })

                    else -> Unit
                }
            }
        })
    }

    internal fun parseEvent(
        data: String,
        previousUsage: NeutralUsage? = null,
        tools: MutableMap<Int, NeutralStreamChunk.ToolCallDelta> = mutableMapOf()
    ): Result<AnthropicStreamEventResult> {
        return try {
            val root = json.parseToJsonElement(data) as? JsonObject
                ?: return Result.failure(IllegalArgumentException("Failed to parse Anthropic stream event: response is not a JSON object"))
            if (root["type"]?.jsonPrimitive?.contentOrNull == "error") {
                val errorObj = root["error"] as? JsonObject
                val statusCode = errorObj?.get("status")?.jsonPrimitive?.intOrNull
                    ?: errorObj?.get("status_code")?.jsonPrimitive?.intOrNull
                    ?: errorObj?.get("code")?.jsonPrimitive?.intOrNull
                    ?: 502
                val errorMsg = errorObj?.get("message")?.jsonPrimitive?.contentOrNull
                    ?: "Anthropic stream error"
                return Result.success(
                    AnthropicStreamEventResult(
                        chunks = listOf(NeutralStreamChunk.Error(
                            errorMsg, statusCode, responseStarted = true,
                            source = StreamErrorSource.UPSTREAM_RESPONSE
                        )),
                        usage = previousUsage
                    )
                )
            }
            val type = root["type"]?.jsonPrimitive?.contentOrNull
            val chunks = mutableListOf<NeutralStreamChunk>()
            when (type) {
                "message_start" -> (root["message"] as? JsonObject)
                    ?.get("model")?.jsonPrimitive?.contentOrNull
                    ?.takeIf(String::isNotBlank)
                    ?.let { chunks += NeutralStreamChunk.ResponseMetadata(it) }

                "content_block_start" -> {
                    val index = root["index"]?.jsonPrimitive?.intOrNull ?: 0
                    val block = root["content_block"] as? JsonObject
                    if (block?.get("type")?.jsonPrimitive?.contentOrNull == "tool_use") {
                        chunks.add(
                            NeutralStreamChunk.ToolCallDelta(
                                index = index,
                                id = block["id"]?.jsonPrimitive?.contentOrNull ?: "call_0_$index",
                                name = block["name"]?.jsonPrimitive?.contentOrNull,
                                argsText = ""
                            ).also { tools[index] = it }
                        )
                    } else if (block?.get("type")?.jsonPrimitive?.contentOrNull == "thinking") {
                        block["signature"]?.jsonPrimitive?.contentOrNull?.let { signature ->
                            chunks.add(NeutralStreamChunk.ReasoningDelta("", signature))
                        }
                    }
                }

                "content_block_delta" -> {
                    val index = root["index"]?.jsonPrimitive?.intOrNull ?: 0
                    val delta = root["delta"] as? JsonObject ?: JsonObject(emptyMap())
                    when (delta["type"]?.jsonPrimitive?.contentOrNull) {
                        "text_delta" -> delta["text"]?.jsonPrimitive?.contentOrNull?.let {
                            chunks.add(NeutralStreamChunk.TextDelta(it))
                        }

                        "thinking_delta" -> delta["thinking"]?.jsonPrimitive?.contentOrNull?.let {
                            chunks.add(NeutralStreamChunk.ReasoningDelta(it))
                        }

                        "signature_delta" -> delta["signature"]?.jsonPrimitive?.contentOrNull?.let {
                            // 签名可能分段到达；保留每个片段，避免把可继续会话所需的
                            // thought signature 静默丢弃。
                            chunks.add(NeutralStreamChunk.ReasoningDelta("", it))
                        }

                        "input_json_delta" -> chunks.add(
                            NeutralStreamChunk.ToolCallDelta(
                                index = index,
                                id = null,
                                name = null,
                                argsText = delta["partial_json"]?.jsonPrimitive?.contentOrNull ?: ""
                            )
                        )
                    }
                }

                "content_block_stop" -> {
                    val index = root["index"]?.jsonPrimitive?.intOrNull ?: 0
                    tools.remove(index)?.let { chunks += it.copy(isComplete = true) }
                }

                "message_delta" -> {
                    val reason = (root["delta"] as? JsonObject)?.get("stop_reason")?.jsonPrimitive?.contentOrNull
                    if (reason != null) chunks.add(NeutralStreamChunk.Completed(reason))
                }

                "message_stop" -> chunks.add(NeutralStreamChunk.Completed())
                "error" -> {
                    val error = root["error"] as? JsonObject
                    chunks.add(
                        NeutralStreamChunk.Error(
                            error?.get("message")?.jsonPrimitive?.contentOrNull ?: "Anthropic stream error",
                            502,
                            source = StreamErrorSource.UPSTREAM_RESPONSE
                        )
                    )
                }
            }
            val latestUsage = mergeUsage(previousUsage, parseStreamUsage(root))
            val effectiveChunks = chunks.map { chunk ->
                if (chunk is NeutralStreamChunk.Completed) {
                    chunk.copy(usage = mergeUsage(latestUsage, chunk.usage))
                } else {
                    chunk
                }
            }
            Result.success(AnthropicStreamEventResult(effectiveChunks, latestUsage, isStreamTerminal = (type == "message_stop")))
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("Failed to parse Anthropic stream event: ${error.message}", error))
        }
    }

    internal fun parseNonStreamingResponse(data: String): Result<List<NeutralStreamChunk>> {
        return try {
            val root = json.parseToJsonElement(data) as? JsonObject
                ?: return Result.failure(IllegalArgumentException("Failed to parse Anthropic response: response is not a JSON object"))
            val chunks = mutableListOf<NeutralStreamChunk>()
            root["model"]?.jsonPrimitive?.contentOrNull
                ?.takeIf(String::isNotBlank)
                ?.let { chunks += NeutralStreamChunk.ResponseMetadata(it) }
            val usage = parseUsage(root)
            (root["content"] as? JsonArray)?.forEachIndexed { index, blockElement ->
                val block = blockElement as? JsonObject ?: return@forEachIndexed
                when (block["type"]?.jsonPrimitive?.contentOrNull) {
                    "text" -> block["text"]?.jsonPrimitive?.contentOrNull?.let {
                        chunks.add(NeutralStreamChunk.TextDelta(it))
                    }

                    "thinking" -> block["thinking"]?.jsonPrimitive?.contentOrNull?.let {
                        chunks.add(
                            NeutralStreamChunk.ReasoningDelta(
                                it,
                                block["signature"]?.jsonPrimitive?.contentOrNull
                            )
                        )
                    }

                    "tool_use" -> chunks.add(
                        NeutralStreamChunk.ToolCallDelta(
                            index = index,
                            id = block["id"]?.jsonPrimitive?.contentOrNull ?: "call_0_$index",
                            name = block["name"]?.jsonPrimitive?.contentOrNull,
                            argsText = block["input"]?.toString() ?: "{}"
                        )
                    )
                }
            }
            root["stop_reason"]?.jsonPrimitive?.contentOrNull?.let {
                chunks.add(NeutralStreamChunk.Completed(it, usage))
            }
            if (usage != null && chunks.none { it is NeutralStreamChunk.Completed }) {
                chunks.add(NeutralStreamChunk.Completed(null, usage))
            }
            Result.success(chunks)
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("Failed to parse Anthropic response: ${error.message}", error))
        }
    }

    private fun parseUsage(root: JsonObject): NeutralUsage? {
        return parseUsageObject(root["usage"] as? JsonObject)
    }

    private fun parseStreamUsage(root: JsonObject): NeutralUsage? {
        val usage = (root["usage"] as? JsonObject)
            ?: (root["message"] as? JsonObject)?.get("usage")?.let { it as? JsonObject }
        return parseUsageObject(usage)
    }

    private fun parseUsageObject(usage: JsonObject?): NeutralUsage? {
        usage ?: return null
        fun long(key: String): Long? = usage[key]?.jsonPrimitive?.longOrNull
        val input = long("input_tokens")
        val cacheRead = long("cache_read_input_tokens")
        val cacheWrite = long("cache_creation_input_tokens")
        val output = long("output_tokens")
        // Anthropic 的 input/cache-read/cache-creation 是并列计费维度，不是包含关系。
        return normalizedNeutralUsage(
            inputTokens = input,
            outputTokens = output,
            cacheReadTokens = cacheRead,
            cacheWriteTokens = cacheWrite,
            reportedTotalTokens = usage["total_tokens"]?.jsonPrimitive?.longOrNull
        )
    }

    private fun mergeUsage(base: NeutralUsage?, update: NeutralUsage?): NeutralUsage? =
        base.mergeNonZero(update)

    private fun parseJsonObject(value: JsonElement, label: String): Result<JsonObject> {
        val parsed = if (value is JsonPrimitive && value.isString) {
            try {
                json.parseToJsonElement(value.content)
            } catch (error: Exception) {
                return Result.failure(IllegalArgumentException("$label is invalid JSON: ${error.message}", error))
            }
        } else {
            value
        }
        return if (parsed is JsonObject) {
            Result.success(parsed)
        } else {
            Result.failure(IllegalArgumentException("$label must be a JSON object"))
        }
    }

    private fun parseJsonObject(value: String, label: String): Result<JsonObject> {
        return try {
            val parsed = json.parseToJsonElement(value)
            if (parsed is JsonObject) {
                Result.success(parsed)
            } else {
                Result.failure(IllegalArgumentException("$label must be a JSON object"))
            }
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("$label is invalid JSON: ${error.message}", error))
        }
    }

    private fun normalizeUrl(baseUrl: String, path: String): String {
        val base = baseUrl.trimEnd('/')
        val queryIndex = base.indexOf('?')
        if (queryIndex < 0) return if (base.endsWith(path)) base else "$base$path"
        val pathPart = base.substring(0, queryIndex)
        val queryPart = base.substring(queryIndex)
        return if (pathPart.endsWith(path)) base else "${pathPart.trimEnd('/')}$path$queryPart"
    }

    private fun sanitizeAnthropicMessages(
        messages: List<JsonObject>,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): List<JsonObject> {
        val validToolUseIds = mutableSetOf<String>()
        messages.forEach { msg ->
            if (msg.stringValue("role") == "assistant") {
                val contents = msg["content"] as? JsonArray
                contents?.forEach { partElement ->
                    val part = partElement as? JsonObject ?: return@forEach
                    if (part.stringValue("type") == "tool_use") {
                        part.stringValue("id")?.takeIf { it.isNotBlank() }?.let(validToolUseIds::add)
                    }
                }
            }
        }

        return messages.map { msg ->
            val contents = msg["content"] as? JsonArray ?: return@map msg
            var modified = false
            val newContents = contents.map { partElement ->
                val part = partElement as? JsonObject ?: return@map partElement
                if (part.stringValue("type") == "tool_result") {
                    val toolUseId = part.stringValue("tool_use_id")
                    if (toolUseId.isNullOrBlank() || toolUseId !in validToolUseIds) {
                        modified = true
                        diagnostics?.record(
                            code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.ORPHAN_TOOL_RESULT_SYNTHESIZED,
                            message = "Anthropic 孤立工具输出 (tool_use_id: $toolUseId) 被合成为用户消息",
                            severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                            targetProtocol = ProviderProtocol.ANTHROPIC_MESSAGES
                        )
                        val outputText = part["content"]?.let {
                            if (it is JsonPrimitive) it.content else it.toString()
                        } ?: "{}"
                        buildJsonObject {
                            put("type", "text")
                            put("text", "[Tool Output]:\n$outputText")
                        }
                    } else {
                        part
                    }
                } else {
                    part
                }
            }
            if (modified) {
                buildJsonObject {
                    msg.forEach { (k, v) ->
                        if (k == "content") put("content", JsonArray(newContents)) else put(k, v)
                    }
                }
            } else {
                msg
            }
        }
    }
}

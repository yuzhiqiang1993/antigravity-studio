package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.ModelThinkingCapabilityRegistry
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ReasoningMappingSupport
import com.yuzhiqiang.antigravity.domain.model.ThinkingStyle
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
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
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

class GeminiAdapter : ProviderAdapter {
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
        val model = request.targetUpstreamModelId.removePrefix("models/")
        val stream = request.stream
        val url = buildGenerateUrl(provider, model, stream)
        val requestBodyResult = buildRequestBody(request, diagnostics)
        if (requestBodyResult.isFailure) {
            emit(ObservedChunk(
                NeutralStreamChunk.Error(
                    "Invalid Gemini request: ${requestBodyResult.exceptionOrNull()?.message ?: "invalid JSON"}",
                    502
                )
            ))
            return@flow
        }
        val requestBody = requestBodyResult.getOrThrow()
        val minimumRequestTimeoutMs =
            if (request.outputModalities.contains(com.yuzhiqiang.antigravity.domain.model.ModelModality.IMAGE)) {
                120_000L
            } else {
                0L
            }
        var responseStarted = false
        try {
            ProviderAdapter.executeStreamingWithTimeout(provider, minimumRequestTimeoutMs = minimumRequestTimeoutMs) {
                ProviderAdapter.sharedHttpClient.preparePost(url) {
                    contentType(ContentType.Application.Json)
                    ProviderAdapter.applyHeaders(this, provider, authHeaders(provider))
                    ProviderAdapter.applyTimeouts(
                        this,
                        provider,
                        stream,
                        minimumRequestTimeoutMs = minimumRequestTimeoutMs
                    )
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
                                "Gemini API error (${response.status.value}): $body",
                                status,
                                retryAfterMs = retryAfterMs
                            )
                        ))
                        return@execute
                    }
                    responseStarted = true

                    if (stream) {
                        val channel: ByteReadChannel = response.body()
                        var streamEnded = false
                        var sawCompletion = false
                        val toolIndices = mutableMapOf<Int, Int>()
                        while (!channel.isClosedForRead && !streamEnded) {
                            val event = ProviderAdapter.readObservedSseDataEvent(channel, clockMs)
                            if (event.isFailure) {
                                emit(ObservedChunk(
                                    NeutralStreamChunk.Error(
                                        event.exceptionOrNull()?.message ?: "Invalid Gemini SSE frame",
                                        502,
                                        responseStarted = true
                                    )
                                ))
                                return@execute
                            }
                            val observedEvent = event.getOrNull() ?: break
                            val data = observedEvent.data
                            val isDone = data.trim() == "[DONE]"
                            val parsed = parseResponse(data, toolIndices)
                            if (parsed.isFailure) {
                                emit(ObservedChunk(
                                    NeutralStreamChunk.Error(
                                        parsed.exceptionOrNull()?.message ?: "Invalid Gemini stream chunk",
                                        502,
                                        responseStarted = true
                                    )
                                ))
                                return@execute
                            }
                            val chunks = parsed.getOrThrow()
                            chunks.forEachIndexed { chunkIndex, chunk ->
                                val effectiveChunk = if (chunk is NeutralStreamChunk.Error) {
                                    chunk.copy(responseStarted = true)
                                } else {
                                    chunk
                                }
                                if (effectiveChunk is NeutralStreamChunk.Completed) sawCompletion = true
                                if (effectiveChunk is NeutralStreamChunk.Error || isDone) streamEnded = true
                                emit(ObservedChunk(
                                    effectiveChunk,
                                    observedEvent.observedAtMs,
                                    observedEvent.eventId,
                                    isLastInEvent = chunkIndex == chunks.lastIndex || streamEnded
                                ))
                                if (streamEnded) return@forEachIndexed
                            }
                        }
                        if (!sawCompletion && !streamEnded) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    "Gemini stream ended before completion",
                                    502,
                                    responseStarted = true
                                )
                            ))
                        }
                    } else {
                        val responseBody = ProviderAdapter.readResponseBodyText(response)
                        if (responseBody.isFailure) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    responseBody.exceptionOrNull()?.message ?: "Failed to read Gemini response body",
                                    502
                                )
                            ))
                            return@execute
                        }
                        val observedAtMs = clockMs()
                        val parsed = parseResponse(responseBody.getOrThrow())
                        if (parsed.isFailure) {
                            emit(ObservedChunk(
                                NeutralStreamChunk.Error(
                                    parsed.exceptionOrNull()?.message ?: "Invalid Gemini response", 502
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
                    }
                }
            }
        } catch (error: Exception) {
            if (error is kotlinx.coroutines.CancellationException) throw error
            val status = ProviderAdapter.upstreamFailureStatus(error)
            emit(ObservedChunk(
                NeutralStreamChunk.Error(
                    "Gemini request failed: ${error.message ?: "unknown error"}",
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
            ?: appendPathBeforeQuery(provider.effectiveBaseUrl.trimEnd('/'), "/models")
        val url = ProviderAdapter.appendCpaCatalogVersion(rawEndpoint, provider)
        return try {
            ProviderAdapter.sharedHttpClient.prepareGet(url) {
                ProviderAdapter.applyHeaders(this, provider, authHeaders(provider))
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

    private fun buildGenerateUrl(provider: Provider, model: String, stream: Boolean): String {
        val method = if (stream) "streamGenerateContent" else "generateContent"
        val rawEndpoint = provider.generateEndpoint
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
            ?.replace("{model}", model)
            ?: appendPathBeforeQuery(
                provider.effectiveBaseUrl.trimEnd('/'),
                "/models/$model:$method"
            )
        return normalizeGenerateEndpoint(rawEndpoint, method, stream)
    }

    /** 对齐 byok：切换 stream/non-stream 时只调整 action 与 alt=sse，不破坏自定义 query。 */
    private fun normalizeGenerateEndpoint(rawEndpoint: String, method: String, stream: Boolean): String {
        return runCatching {
            val uri = java.net.URI(rawEndpoint)
            val currentPath = uri.path.trimEnd('/')
            val resolvedPath = when {
                currentPath.endsWith(":generateContent") ->
                    currentPath.removeSuffix(":generateContent") + ":$method"

                currentPath.endsWith(":streamGenerateContent") ->
                    currentPath.removeSuffix(":streamGenerateContent") + ":$method"

                else -> currentPath
            }
            val queryParts = uri.rawQuery
                ?.split('&')
                ?.filter { it.isNotBlank() && !it.substringBefore('=').equals("alt", ignoreCase = true) }
                ?.toMutableList()
                ?: mutableListOf()
            if (stream) queryParts += "alt=sse"
            val authority = uri.rawAuthority ?: return@runCatching rawEndpoint
            buildString {
                append(uri.scheme).append("://").append(authority)
                append(if (resolvedPath.isBlank()) "/" else resolvedPath)
                if (queryParts.isNotEmpty()) append('?').append(queryParts.joinToString("&"))
                uri.rawFragment?.let { append('#').append(it) }
            }
        }.getOrElse {
            rawEndpoint
                .replace(":streamGenerateContent", ":$method")
                .replace(":generateContent", ":$method")
        }
    }

    private fun appendPathBeforeQuery(base: String, path: String): String {
        val queryIndex = base.indexOf('?')
        return if (queryIndex < 0) {
            base.trimEnd('/') + path
        } else {
            base.substring(0, queryIndex).trimEnd('/') + path + base.substring(queryIndex)
        }
    }

    private val schemaCache = java.util.concurrent.ConcurrentHashMap<JsonElement, JsonObject>()

    internal fun buildRequestBody(
        request: NeutralChatRequest,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): Result<JsonObject> {
        val hasWebSearch = request.tools.any { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.HOSTED_WEB_SEARCH }
        val functionTools = request.tools.filter { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.FUNCTION }
        request.tools.filter { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.CUSTOM }.forEach { tool ->
            diagnostics?.record(
                code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.UNSUPPORTED_TOOL_TYPE,
                message = "Gemini 协议不支持自定义格式工具 (工具: ${tool.name})",
                severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.ERROR,
                targetProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
            )
        }
        val tools = mutableListOf<Pair<com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolDefinition, JsonObject>>()
        for (tool in functionTools) {
            val cached = schemaCache[tool.parametersJson]
            val schema = if (cached != null) {
                cached
            } else {
                val parsed = parseJsonObject(tool.parametersJson, "Gemini tool ${tool.name} parameters")
                if (parsed.isFailure) {
                    return Result.failure(parsed.exceptionOrNull() ?: IllegalArgumentException("Invalid tool schema"))
                }
                val result = parsed.getOrThrow()
                if (schemaCache.size < 512) {
                    schemaCache[tool.parametersJson] = result
                }
                result
            }
            tools.add(tool to schema)
        }

        val validCallNames = mutableSetOf<String>()
        val validCallIds = mutableSetOf<String>()
        request.messages.forEach { msg ->
            if (msg.role == NeutralRole.ASSISTANT) {
                msg.contents.filterIsInstance<NeutralContent.ToolCall>().forEach { call ->
                    validCallNames.add(call.functionName)
                    validCallIds.add(call.id)
                }
            }
        }

        val contents = mutableListOf<JsonObject>()
        for (message in request.messages) {
            if (message.role == NeutralRole.SYSTEM) continue
            val parts = mutableListOf<JsonElement>()
            for (content in message.contents) {
                when (content) {
                    is NeutralContent.Text -> parts.add(buildJsonObject { put("text", content.text) })
                    is NeutralContent.Thinking -> {
                        if (!content.signature.isNullOrBlank()) {
                            parts.add(buildJsonObject {
                                put("thought", true)
                                put("text", content.text)
                                put("thoughtSignature", content.signature)
                            })
                        }
                    }

                    is NeutralContent.Image -> parts.add(buildJsonObject {
                        put("inlineData", buildJsonObject {
                            put("mimeType", content.mimeType)
                            put("data", content.base64Data)
                        })
                    })

                    is NeutralContent.ToolCall -> {
                        val args =
                            parseJsonObject(content.argumentsJson, "Gemini tool ${content.functionName} arguments")
                        if (args.isFailure) {
                            return Result.failure(
                                args.exceptionOrNull() ?: IllegalArgumentException("Invalid tool arguments")
                            )
                        }
                        parts.add(buildJsonObject {
                            put("functionCall", buildJsonObject {
                                put("id", content.id)
                                put("name", content.functionName)
                                put("args", args.getOrThrow())
                            })
                        })
                    }

                    is NeutralContent.ToolResult -> {
                        val isOrphaned = (content.functionName == null || content.functionName !in validCallNames) &&
                                (content.toolCallId !in validCallIds)
                        if (isOrphaned) {
                            diagnostics?.record(
                                code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.ORPHAN_TOOL_RESULT_SYNTHESIZED,
                                message = "Gemini 孤立工具输出 (tool_call_id: ${content.toolCallId}) 被合成为文本消息",
                                severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                                targetProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
                            )
                            parts.add(buildJsonObject {
                                put("text", "[Tool Output]:\n${content.content}")
                            })
                        } else {
                            val response = parseJsonElement(
                                content.content,
                                "Gemini tool ${content.functionName ?: "function"} response"
                            ).getOrElse {
                                // byok 对纯文本工具结果包装成对象，避免一次工具调用
                                // 因为上游返回的非 JSON 文本而整条会话失败。
                                buildJsonObject { put("result", content.content) }
                            }
                            parts.add(buildJsonObject {
                                put("functionResponse", buildJsonObject {
                                    put("name", content.functionName ?: content.toolCallId)
                                    put("id", content.toolCallId)
                                    put("response", response)
                                })
                            })
                        }
                    }
                }
            }
            val safeParts = if (parts.isEmpty()) {
                listOf(buildJsonObject { put("text", "") })
            } else {
                parts
            }
            contents.add(buildJsonObject {
                put("role", if (message.role == NeutralRole.ASSISTANT) "model" else "user")
                put("parts", JsonArray(safeParts))
            })
        }

        val targetModel = request.targetUpstreamModelId.removePrefix("models/").ifBlank {
            request.originalModelId.removePrefix("models/")
        }
        val thinkingConfig = buildThinkingConfig(request, targetModel, diagnostics)

        val baseBody = buildJsonObject {
            put("contents", JsonArray(contents))
            request.systemPrompt?.let { system ->
                put("systemInstruction", buildJsonObject {
                    put("parts", buildJsonArray { add(buildJsonObject { put("text", system) }) })
                })
            }
            if (tools.isNotEmpty() || hasWebSearch) {
                put("tools", buildJsonArray {
                    if (hasWebSearch) {
                        add(buildJsonObject { put("googleSearch", buildJsonObject {}) })
                    }
                    if (tools.isNotEmpty()) {
                        add(buildJsonObject {
                            put("functionDeclarations", buildJsonArray {
                                tools.forEach { (tool, schema) ->
                                    add(buildJsonObject {
                                        put("name", tool.name)
                                        put("description", tool.description)
                                        put("parameters", schema)
                                    })
                                }
                            })
                        })
                    }
                })
            }
            put("generationConfig", buildJsonObject {
                request.temperature?.let { put("temperature", it) }
                request.maxTokens?.let { put("maxOutputTokens", it) }
                request.topP?.let { put("topP", it) }
                request.topK?.let { put("topK", it) }
                thinkingConfig?.let { put("thinkingConfig", it) }
                if (request.outputModalities.isNotEmpty()) {
                    put("responseModalities", buildJsonArray {
                        request.outputModalities.forEach { modality ->
                            add(JsonPrimitive(modality.name.uppercase()))
                        }
                    })
                }
                request.imageGenerationConfig?.let { config ->
                    put("imageConfig", config)
                }
            })
        }
        return Result.success(ProviderAdapter.mergeSafeExtraBody(baseBody, request))
    }

    internal fun buildThinkingConfig(
        request: NeutralChatRequest,
        targetModel: String = request.targetUpstreamModelId.removePrefix("models/").ifBlank {
            request.originalModelId.removePrefix("models/")
        },
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): JsonObject? {
        val capability = ModelThinkingCapabilityRegistry.getCapability(targetModel)
        val style = capability.style

        val mapping = request.reasoningMapping
        if (mapping != null) {
            when (mapping.kind.lowercase()) {
                "disabled" -> {
                    return buildJsonObject {
                        when (style) {
                            ThinkingStyle.LEVEL -> {
                                put("thinkingLevel", "OFF")
                                request.includeThoughts?.let { put("includeThoughts", it) }
                            }
                            ThinkingStyle.BUDGET, ThinkingStyle.NONE -> {
                                put("thinkingBudget", 0)
                                request.includeThoughts?.let { put("includeThoughts", it) }
                            }
                        }
                    }
                }

                "budget_tokens" -> {
                    val rawBudget = ReasoningMappingSupport.mappingValueAsInt(mapping)
                        ?: request.reasoningBudgetTokens
                        ?: 0
                    return buildJsonObject {
                        when (style) {
                            ThinkingStyle.LEVEL -> {
                                val level = ModelThinkingCapabilityRegistry.budgetToThinkingLevel(rawBudget)
                                put("thinkingLevel", level)
                                put("includeThoughts", request.includeThoughts ?: true)
                            }
                            ThinkingStyle.BUDGET -> {
                                val clamped = ModelThinkingCapabilityRegistry.clampBudget(targetModel, rawBudget)
                                if (clamped != rawBudget) {
                                    diagnostics?.record(
                                        code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.GEMINI_BUDGET_CLAMPED,
                                        message = "Gemini 模型 $targetModel 思考预算由 $rawBudget 钳位至 $clamped",
                                        severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                                        targetProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
                                    )
                                }
                                put("thinkingBudget", clamped)
                                request.includeThoughts?.let { put("includeThoughts", it) }
                            }
                            ThinkingStyle.NONE -> {
                                put("thinkingBudget", rawBudget)
                                request.includeThoughts?.let { put("includeThoughts", it) }
                            }
                        }
                    }
                }

                "native_level" -> {
                    val rawLevel = ReasoningMappingSupport.mappingValueAsString(mapping) ?: "medium"
                    return buildJsonObject {
                        when (style) {
                            ThinkingStyle.LEVEL -> {
                                val level = ModelThinkingCapabilityRegistry.normalizeThinkingLevelString(rawLevel)
                                put("thinkingLevel", level)
                                put("includeThoughts", request.includeThoughts ?: true)
                            }
                            ThinkingStyle.BUDGET -> {
                                val budget = ModelThinkingCapabilityRegistry.levelStringToBudget(rawLevel)
                                put("thinkingBudget", budget)
                                request.includeThoughts?.let { put("includeThoughts", it) }
                            }
                            ThinkingStyle.NONE -> {
                                put("thinkingLevel", rawLevel)
                                request.includeThoughts?.let { put("includeThoughts", it) }
                            }
                        }
                    }
                }
            }
        }

        val directBudget = request.reasoningBudgetTokens
        if (directBudget != null) {
            return buildJsonObject {
                when (style) {
                    ThinkingStyle.LEVEL -> {
                        val level = ModelThinkingCapabilityRegistry.budgetToThinkingLevel(directBudget)
                        put("thinkingLevel", level)
                        put("includeThoughts", request.includeThoughts ?: true)
                    }
                    ThinkingStyle.BUDGET -> {
                        val clamped = ModelThinkingCapabilityRegistry.clampBudget(targetModel, directBudget)
                        if (clamped != directBudget) {
                            diagnostics?.record(
                                code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.GEMINI_BUDGET_CLAMPED,
                                message = "Gemini 模型 $targetModel 思考预算由 $directBudget 钳位至 $clamped",
                                severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                                targetProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
                            )
                        }
                        put("thinkingBudget", clamped)
                        request.includeThoughts?.let { put("includeThoughts", it) }
                    }
                    ThinkingStyle.NONE -> {
                        put("thinkingBudget", directBudget)
                        request.includeThoughts?.let { put("includeThoughts", it) }
                    }
                }
            }
        }

        val directLevel = request.reasoningLevel
        if (directLevel != null) {
            return buildJsonObject {
                when (style) {
                    ThinkingStyle.LEVEL -> {
                        val level = ModelThinkingCapabilityRegistry.normalizeThinkingLevel(directLevel)
                        put("thinkingLevel", level)
                        put("includeThoughts", request.includeThoughts ?: (level != "OFF"))
                    }
                    ThinkingStyle.BUDGET -> {
                        val budget = ModelThinkingCapabilityRegistry.levelToBudget(directLevel)
                        put("thinkingBudget", budget)
                        request.includeThoughts?.let { put("includeThoughts", it) }
                    }
                    ThinkingStyle.NONE -> {
                        put("thinkingLevel", directLevel.name.lowercase())
                        request.includeThoughts?.let { put("includeThoughts", it) }
                    }
                }
            }
        }

        if (request.includeThoughts != null) {
            return buildJsonObject {
                when (style) {
                    ThinkingStyle.LEVEL -> {
                        put("thinkingLevel", if (request.includeThoughts == true) "HIGH" else "OFF")
                        put("includeThoughts", request.includeThoughts == true)
                    }
                    ThinkingStyle.BUDGET, ThinkingStyle.NONE -> {
                        put("includeThoughts", request.includeThoughts == true)
                    }
                }
            }
        }

        return null
    }

    internal fun parseResponse(
        data: String,
        toolIndices: MutableMap<Int, Int>? = null
    ): Result<List<NeutralStreamChunk>> {
        if (data == "[DONE]") return Result.success(listOf(NeutralStreamChunk.Completed()))
        return try {
            val root = json.parseToJsonElement(data) as? JsonObject
                ?: return Result.failure(IllegalArgumentException("Failed to parse Gemini response: response is not a JSON object"))
            (root["error"] as? JsonObject)?.let { error ->
                val statusCode = error["code"]?.jsonPrimitive?.intOrNull
                    ?: error["status"]?.jsonPrimitive?.intOrNull
                    ?: error["status_code"]?.jsonPrimitive?.intOrNull
                    ?: 502
                return Result.success(
                    listOf(
                        NeutralStreamChunk.Error(
                            error["message"]?.jsonPrimitive?.contentOrNull ?: "Gemini response error",
                            statusCode,
                            source = StreamErrorSource.UPSTREAM_RESPONSE
                        )
                    )
                )
            }
            val chunks = mutableListOf<NeutralStreamChunk>()
            root["modelVersion"]?.jsonPrimitive?.contentOrNull
                ?.takeIf(String::isNotBlank)
                ?.let { chunks += NeutralStreamChunk.ResponseMetadata(it) }
            val usage = parseUsage(root)
            val candidates = root["candidates"] as? JsonArray ?: JsonArray(emptyList())
            candidates.forEach { candidateElement ->
                val candidate = candidateElement as? JsonObject ?: return@forEach
                val index = candidate["index"]?.jsonPrimitive?.intOrNull ?: 0
                val parts = (candidate["content"] as? JsonObject)?.get("parts") as? JsonArray ?: JsonArray(emptyList())
                parts.forEachIndexed { partIndex, partElement ->
                    val part = partElement as? JsonObject ?: return@forEachIndexed
                    part["text"]?.jsonPrimitive?.contentOrNull?.let { text ->
                        if (part["thought"]?.jsonPrimitive?.contentOrNull == "true") {
                            chunks.add(
                                NeutralStreamChunk.ReasoningDelta(
                                    text,
                                    part["thoughtSignature"]?.jsonPrimitive?.contentOrNull,
                                    index
                                )
                            )
                        } else {
                            chunks.add(NeutralStreamChunk.TextDelta(text, index))
                        }
                    }
                    if (part["text"] == null) {
                        part["thoughtSignature"]?.jsonPrimitive?.contentOrNull?.let { signature ->
                            chunks.add(NeutralStreamChunk.ReasoningDelta("", signature, index))
                        }
                    }
                    (part["inlineData"] as? JsonObject)?.let { inline ->
                        chunks.add(
                            NeutralStreamChunk.InlineDataDelta(
                                inline["mimeType"]?.jsonPrimitive?.contentOrNull ?: "application/octet-stream",
                                inline["data"]?.jsonPrimitive?.contentOrNull ?: "",
                                index
                            )
                        )
                    }
                    (part["functionCall"] as? JsonObject)?.let { call ->
                        val toolIndex = toolIndices?.getOrElse(index) { 0 } ?: partIndex
                        toolIndices?.set(index, toolIndex + 1)
                        chunks.add(
                            NeutralStreamChunk.ToolCallDelta(
                                index = toolIndex,
                                id = call["id"]?.jsonPrimitive?.contentOrNull
                                    ?: "call_${index}_$toolIndex",
                                name = call["name"]?.jsonPrimitive?.contentOrNull,
                                argsText = (call["args"] as? JsonPrimitive)?.contentOrNull
                                    ?: call["args"]?.toString()
                                    ?: "{}",
                                choiceIndex = index,
                                isComplete = true
                            )
                        )
                    }
                }
                candidate["finishReason"]?.jsonPrimitive?.contentOrNull?.let {
                    chunks.add(NeutralStreamChunk.Completed(it, usage, index))
                }
            }
            val blockReason = if (candidates.isEmpty()) {
                (root["promptFeedback"] as? JsonObject)
                    ?.get("blockReason")
                    ?.jsonPrimitive
                    ?.contentOrNull
            } else {
                null
            }
            if (blockReason != null) {
                chunks.add(NeutralStreamChunk.Completed(blockReason, usage))
            } else if (usage != null && chunks.none { it is NeutralStreamChunk.Completed }) {
                chunks.add(NeutralStreamChunk.Completed(null, usage))
            }
            Result.success(chunks)
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("Failed to parse Gemini response: ${error.message}", error))
        }
    }

    private fun parseUsage(root: JsonObject): NeutralUsage? {
        val usage = root["usageMetadata"] as? JsonObject ?: return null
        fun long(key: String): Long? = usage[key]?.jsonPrimitive?.longOrNull
        val prompt = long("promptTokenCount")
        val cached = long("cachedContentTokenCount")
        val reasoning = long("thoughtsTokenCount")
        val output = long("candidatesTokenCount")
        val validCacheBreakdown = prompt != null && prompt >= 0L &&
                (cached == null || cached in 0L..prompt)
        return normalizedNeutralUsage(
            inputTokens = prompt?.let { total -> if (validCacheBreakdown) total - (cached ?: 0L) else total },
            outputTokens = output,
            cacheReadTokens = cached.takeIf { validCacheBreakdown },
            reasoningTokens = reasoning,
            reportedTotalTokens = long("totalTokenCount")
        )
    }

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

    private fun parseJsonElement(value: String, label: String): Result<JsonElement> {
        return try {
            Result.success(json.parseToJsonElement(value))
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("$label is invalid JSON: ${error.message}", error))
        }
    }

    private fun authHeaders(provider: Provider): Map<String, String> {
        return provider.apiKey
            ?.takeIf { it.isNotBlank() }
            ?.let { mapOf("x-goog-api-key" to it) }
            ?: emptyMap()
    }
}

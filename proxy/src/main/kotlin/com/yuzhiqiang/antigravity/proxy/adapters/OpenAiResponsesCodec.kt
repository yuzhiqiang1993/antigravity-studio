package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.ReasoningMappingSupport
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.normalizedNeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlinx.serialization.json.Json
import kotlinx.serialization.SerializationException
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

/** OpenAI Responses 上游协议的请求编码与响应解码。 */
object OpenAiResponsesCodec {
    private val json = Json { ignoreUnknownKeys = true }
    private val SNAPSHOT_EVENT_TYPES = setOf("response.completed", "response.incomplete")
    private val SUPPORTED_OUTPUT_TYPES = setOf("message", "reasoning", "function_call")
    private val INCOMPLETE_STATUSES = setOf("incomplete", "in_progress", "failed")
    private val REASONING_KINDS = setOf("reasoning_summary_text", "reasoning_text")
    private val MESSAGE_KINDS = setOf("output_text", "refusal")

    /** 每个流独立记录已发前缀；增量仍立即下发，不缓存整条响应。 */
    class StreamState {
        private val itemsByIndex = mutableMapOf<Int, ItemState>()
        private val itemsById = mutableMapOf<String, ItemState>()
        private val anonymousItems = mutableMapOf<String, ItemState>()
        internal var completed = false
        internal val eventCounts = mutableMapOf<String, Int>()
        internal var hasSnapshot = false

        internal fun item(root: JsonObject, item: JsonObject?, type: String, fallbackIndex: Int? = null): ItemState {
            val index = root.intValue("output_index", "index")
                ?: item?.intValue("output_index", "index") ?: fallbackIndex
            val id = root.stringValue("item_id") ?: item?.stringValue("id")
            require(root.intValue("output_index", "index") == null || item?.intValue("output_index", "index") == null ||
                root.intValue("output_index", "index") == item.intValue("output_index", "index")) { "Responses 事件与输出项索引冲突" }
            require(root.stringValue("item_id") == null || item?.stringValue("id") == null ||
                root.stringValue("item_id") == item.stringValue("id")) { "Responses 事件与输出项身份冲突" }
            require(index == null || index >= 0) { "Responses 输出项索引不能为负数" }
            if (index == null && id.isNullOrBlank()) {
                // 部分兼容上游省略身份：允许实时显示，但不能猜它对应哪个最终输出项。
                return anonymousItems.getOrPut(type) { ItemState(type = type) }
            }
            require(anonymousItems[type]?.texts?.values?.none { it.value.isNotEmpty() } != false) {
                "Responses 缺少身份的已发增量无法可靠关联最终 $type 输出项"
            }
            val byIndex = index?.let(itemsByIndex::get)
            val byId = id?.let(itemsById::get)
            require(byIndex == null || byId == null || byIndex === byId) { "Responses item_id 与 output_index 指向不同输出项" }
            if (byIndex == null && byId == null) {
                require(itemsByIndex.values.none { it.type == type && it.id == null && index == null && it.texts.isNotEmpty() } &&
                    itemsById.values.none { it.type == type && it.index == null && id == null && it.texts.isNotEmpty() }) {
                    "Responses 缺少 item_id 与 output_index 的关联，不能猜测最终输出项"
                }
            }
            val resolved = byIndex ?: byId ?: ItemState()
            require(resolved.index == null || index == null || resolved.index == index) { "Responses 输出项索引冲突" }
            require(resolved.id == null || id == null || resolved.id == id) { "Responses 输出项身份冲突" }
            require(resolved.type == null || resolved.type == type) { "Responses 输出项类型冲突" }
            resolved.index = index ?: resolved.index
            resolved.id = id ?: resolved.id
            resolved.type = type
            resolved.index?.let { itemsByIndex[it] = resolved }
            resolved.id?.let { itemsById[it] = resolved }
            return resolved
        }

        internal fun hasToolCalls(): Boolean = itemsByIndex.values.any { it.tool.closed }

        internal fun pendingTools(): List<ItemState> = itemsByIndex.values.filter { it.type == "function_call" && !it.tool.closed }
    }

    internal data class ItemState(
        var index: Int? = null,
        var id: String? = null,
        var type: String? = null,
        val texts: MutableMap<Pair<String, Int?>, TextState> = mutableMapOf(),
        val tool: ToolState = ToolState()
    )

    internal data class TextState(
        val value: StringBuilder = StringBuilder(),
        var closed: Boolean = false
    )

    internal data class ToolState(
        var id: String? = null,
        var name: String? = null,
        // 仅用于 done 校验与补齐，增量仍原样立即向下游发送。
        val arguments: StringBuilder = StringBuilder(),
        var metadataEmitted: Boolean = false,
        var emittedId: String? = null,
        var emittedName: String? = null,
        var incomplete: Boolean = false,
        var closed: Boolean = false
    )

    private val schemaCache = java.util.concurrent.ConcurrentHashMap<JsonElement, JsonObject>()

    fun buildRequestBody(
        request: NeutralChatRequest,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): Result<JsonObject> {
        val hasWebSearch = request.tools.any { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.HOSTED_WEB_SEARCH }
        val functionTools = request.tools.filter { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.FUNCTION }
        val customTools = request.tools.filter { it.type == com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.CUSTOM }
        val tools = mutableListOf<Pair<com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolDefinition, JsonObject>>()
        for (tool in functionTools) {
            val cached = schemaCache[tool.parametersJson]
            val normalized = if (cached != null) {
                cached
            } else {
                val schema = parseJsonObject(tool.parametersJson, "Responses tool ${tool.name} parameters")
                if (schema.isFailure) {
                    return Result.failure(
                        schema.exceptionOrNull() ?: IllegalArgumentException("工具参数不是有效 JSON 对象")
                    )
                }
                val rawSchema = schema.getOrThrow()
                val result = OpenAiAdapterUtils.normalizeJsonSchema(rawSchema) as JsonObject
                if (result != rawSchema) {
                    diagnostics?.record(
                        code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.TOOL_SCHEMA_SANITIZED,
                        message = "工具 '${tool.name}' 参数 Schema 被规范化清理",
                        severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                        targetProtocol = com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES
                    )
                }
                if (schemaCache.size < 512) {
                    schemaCache[tool.parametersJson] = result
                }
                result
            }
            tools.add(tool to normalized)
        }
        val rawInput = request.messages.flatMap(::messageItems)
        val input = sanitizeResponsesInput(rawInput, diagnostics)
        val body = buildJsonObject {
            put("model", request.targetUpstreamModelId)
            put("input", buildJsonArray { input.forEach(::add) })
            put("stream", request.stream)
            request.systemPrompt?.takeIf { it.isNotBlank() }?.let { put("instructions", it) }
            request.temperature?.let { put("temperature", it) }
            request.maxTokens?.let { put("max_output_tokens", it) }
            request.topP?.let { put("top_p", it) }
            if (tools.isNotEmpty() || hasWebSearch || customTools.isNotEmpty()) {
                put("tools", buildJsonArray {
                    if (hasWebSearch) {
                        add(buildJsonObject { put("type", "web_search") })
                    }
                    tools.forEach { (tool, schema) ->
                        add(buildJsonObject {
                            put("type", "function")
                            put("name", tool.name)
                            put("description", tool.description)
                            put("parameters", schema)
                        })
                    }
                    customTools.forEach { tool ->
                        add(buildJsonObject {
                            put("type", "custom")
                            put("name", tool.name)
                            if (tool.description.isNotBlank()) put("description", tool.description)
                            tool.customFormat?.let { put("format", it) }
                        })
                    }
                })
            }
            request.reasoningMapping?.let { mapping ->
                when (mapping.kind.lowercase()) {
                    "effort" -> ReasoningMappingSupport.mappingValueAsString(mapping)?.let { effort ->
                        put("reasoning", buildJsonObject { put("effort", effort) })
                    } ?: return@buildJsonObject

                    "disabled" -> Unit
                    else -> Unit
                }
            }
        }
        val mapping = request.reasoningMapping
        if (mapping != null && mapping.kind.lowercase() != "disabled" &&
            (mapping.kind.lowercase() != "effort" || ReasoningMappingSupport.mappingValueAsString(mapping) == null)
        ) {
            return Result.failure(IllegalArgumentException("OpenAI Responses 只支持 effort reasoning mapping"))
        }
        return Result.success(ProviderAdapter.mergeSafeExtraBody(body, request))
    }

    fun parseNonStreamingResponse(data: String): Result<List<NeutralStreamChunk>> {
        return try {
            val root = responseObject(data)
            val error = responseError(root)
            if (error != null) return Result.success(listOf(error))
            val status = root.stringValue("status")?.lowercase() ?: "completed"
            if (status == "failed") {
                return Result.success(
                    listOf(
                        NeutralStreamChunk.Error(
                            responseErrorMessage(root),
                            502,
                            source = StreamErrorSource.UPSTREAM_RESPONSE
                        )
                    )
                )
            }
            val chunks = mutableListOf<NeutralStreamChunk>()
            root.stringValue("model")
                ?.takeIf(String::isNotBlank)
                ?.let { chunks += NeutralStreamChunk.ResponseMetadata(it) }
            val state = StreamState()
            chunks += parseFinalOutput(root, state, allowTools = status == "completed")
            if (chunks.none { it is NeutralStreamChunk.Error }) {
                chunks += NeutralStreamChunk.Completed(normalizeFinishReason(root, status, state.hasToolCalls()), parseUsage(root))
            }
            Result.success(chunks)
        } catch (error: Exception) {
            Result.failure(if (error is UpstreamProtocolException) error
                else IllegalArgumentException("解析 OpenAI Responses 响应失败：${error.message}", error))
        }
    }

    fun parseStreamEvent(data: String, state: StreamState): Result<List<NeutralStreamChunk>> {
        return try {
            val root = responseObject(data)
            val type = root.stringValue("type")?.lowercase().orEmpty()
            val category = when (type.removePrefix("response.").substringBeforeLast('.')) {
                "output_text", "refusal", "reasoning_summary_text", "reasoning_text", "function_call_arguments", "output_item" -> type
                else -> when (type) {
                    "response.completed", "response.incomplete", "response.failed", "response.created", "response.in_progress", "response.queued", "keepalive", "response.keepalive", "ping", "response.ping" -> type
                    else -> "other"
                }
            }
            state.eventCounts[category] = (state.eventCounts[category] ?: 0) + 1
            val snapshot = type.endsWith(".done") || type in SNAPSHOT_EVENT_TYPES
            state.hasSnapshot = state.hasSnapshot || snapshot
            val error = responseError(root)
            if (error != null) {
                logSnapshot(state, listOf(error), snapshot)
                return Result.success(listOf(error))
            }
            val chunks = when (type) {
                "response.output_text.delta", "response.output_text.done",
                "response.refusal.delta", "response.refusal.done",
                "response.reasoning_summary_text.delta", "response.reasoning_summary_text.done",
                "response.reasoning_text.delta", "response.reasoning_text.done" -> parseTextEvent(root, state, type)
                "response.output_item.added", "response.output_item.done" -> {
                    root.objectValue("item")?.let {
                        parseOutputItem(root, it, state, done = type.endsWith(".done"))
                    } ?: emptyList()
                }
                "response.function_call_arguments.delta" -> parseToolArgumentsDelta(root, state)
                "response.function_call_arguments.done" -> parseToolArgumentsDone(root, state)
                "response.completed", "response.incomplete" -> {
                    val response = root.objectValue("response") ?: root
                    val status = if (type == "response.incomplete") "incomplete"
                        else response.stringValue("status")?.lowercase() ?: "completed"
                    if (status == "failed") {
                        listOf(NeutralStreamChunk.Error(responseErrorMessage(root), 502, source = StreamErrorSource.UPSTREAM_RESPONSE))
                    } else {
                        val finalChunks = parseFinalOutput(response, state, allowTools = status == "completed")
                        if (finalChunks.any { it is NeutralStreamChunk.Error } || state.completed) finalChunks
                        else finalChunks + NeutralStreamChunk.Completed(
                            normalizeFinishReason(response, status, state.hasToolCalls()), parseUsage(response)
                        ).also { state.completed = true }
                    }
                }
                "response.failed" -> listOf(
                    NeutralStreamChunk.Error(responseErrorMessage(root), 502, source = StreamErrorSource.UPSTREAM_RESPONSE)
                )
                "response.created", "response.queued", "response.in_progress",
                "response.content_part.added", "response.content_part.done",
                "response.reasoning_summary_part.added", "response.reasoning_summary_part.done",
                "response.output_text.annotation.added",
                "keepalive", "response.keepalive", "ping", "response.ping", "" -> emptyList()
                else -> listOf(unsupportedOutput(type))
            }
            logSnapshot(state, chunks, snapshot)
            val responseModelId = (root.objectValue("response") ?: root).stringValue("model")
                ?.takeIf(String::isNotBlank)
            Result.success(if (responseModelId == null) chunks
                else listOf(NeutralStreamChunk.ResponseMetadata(responseModelId)) + chunks)
        } catch (error: Exception) {
            AppLog.w("Proxy/Responses") { "流解析失败 events=${state.eventCounts} snapshot=${state.hasSnapshot}" }
            Result.failure(if (error is UpstreamProtocolException) error
                else IllegalArgumentException("解析 OpenAI Responses 流事件失败：${error.message}", error))
        }
    }

    internal open class UpstreamProtocolException(message: String, cause: Throwable? = null) : IllegalArgumentException(message, cause)

    internal class UpstreamFormatException : UpstreamProtocolException(
        "上游返回的 OpenAI Responses 数据不完整或不符合 JSON 协议，Studio 已停止处理本次响应。请检查当前配置的上游服务或网关。"
    )

    internal class UpstreamToolArgumentsFormatException(
        val toolName: String?,
        val rawArguments: String?,
        cause: Throwable? = null
    ) : UpstreamProtocolException(
        "上游模型输出的工具${toolName?.takeIf(String::isNotBlank)?.let { " '$it'" } ?: ""}参数不是完整 JSON 对象（可能是上游输出被截断或生成中途中断）",
        cause
    )

    /** 仅在原始数据边界确认格式错误，不能把适配器内部异常都归给上游。 */
    private fun responseObject(data: String): JsonObject {
        val value = try { json.parseToJsonElement(data) } catch (_: SerializationException) {
            throw UpstreamFormatException()
        }
        return value as? JsonObject ?: throw UpstreamFormatException()
    }

    internal fun parsingError(error: Throwable, responseStarted: Boolean = false) = NeutralStreamChunk.Error(
        message = error.message ?: "Studio 无法处理 OpenAI Responses 响应",
        statusCode = 502,
        responseStarted = responseStarted,
        source = if (error is UpstreamProtocolException || error.cause is UpstreamProtocolException) {
            StreamErrorSource.UPSTREAM_PROTOCOL
        } else {
            StreamErrorSource.STUDIO_ADAPTER
        }
    )

    private fun messageItems(message: NeutralMessage): List<JsonElement> {
        val reasonings = mutableListOf<JsonElement>()
        val content = mutableListOf<JsonElement>()
        val functionCalls = mutableListOf<JsonElement>()
        val functionOutputs = mutableListOf<JsonElement>()
        message.contents.forEach { item ->
            when (item) {
                is NeutralContent.Text -> content += buildJsonObject {
                    put("type", if (message.role == NeutralRole.ASSISTANT) "output_text" else "input_text")
                    put("text", item.text)
                }

                is NeutralContent.Image -> {
                    if (item.mimeType.startsWith("image/", ignoreCase = true)) {
                        content += buildJsonObject {
                            put("type", "input_image")
                            put("image_url", "data:${item.mimeType};base64,${item.base64Data}")
                        }
                    } else {
                        content += buildJsonObject {
                            put("type", "input_file")
                            put("filename", inlineDataFilename(item.mimeType))
                            put("file_data", item.base64Data)
                        }
                    }
                }

                is NeutralContent.ToolCall -> functionCalls += buildJsonObject {
                    put("type", "function_call")
                    put("call_id", item.id)
                    put("name", item.functionName)
                    put("arguments", item.argumentsJson)
                }

                is NeutralContent.ToolResult -> functionOutputs += buildJsonObject {
                    put("type", "function_call_output")
                    put("call_id", item.toolCallId)
                    put("output", item.content)
                }

                is NeutralContent.Thinking -> {
                    if (item.text.isNotBlank()) {
                        reasonings += buildJsonObject {
                            put("type", "reasoning")
                            put("summary", buildJsonArray {
                                add(buildJsonObject {
                                    put("type", "summary_text")
                                    put("text", item.text)
                                })
                            })
                            put("content", buildJsonArray { })
                        }
                    }
                }
            }
        }
        val items = mutableListOf<JsonElement>()
        items += reasonings
        if (content.isNotEmpty()) {
            items += buildJsonObject {
                put("role", responsesRole(message.role))
                put("content", JsonArray(content))
            }
        }
        items += functionCalls
        items += functionOutputs
        return items
    }

    private fun sanitizeResponsesInput(
        input: List<JsonElement>,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): List<JsonElement> {
        val validCallIds = mutableSetOf<String>()
        input.forEach { element ->
            val obj = element as? JsonObject ?: return@forEach
            if (obj.stringValue("type") == "function_call") {
                obj.stringValue("call_id")?.takeIf { it.isNotBlank() }?.let(validCallIds::add)
            }
        }

        return input.map { element ->
            val obj = element as? JsonObject ?: return@map element
            if (obj.stringValue("type") == "function_call_output") {
                val callId = obj.stringValue("call_id")
                if (callId.isNullOrBlank() || callId !in validCallIds) {
                    val outputText = obj.stringValue("output") ?: "{}"
                    diagnostics?.record(
                        code = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes.ORPHAN_TOOL_RESULT_SYNTHESIZED,
                        message = "OpenAI Responses 孤立工具输出 (call_id: $callId) 被合成为用户消息",
                        severity = com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity.WARNING,
                        targetProtocol = com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES
                    )
                    buildJsonObject {
                        put("role", "user")
                        put("content", buildJsonArray {
                            add(buildJsonObject {
                                put("type", "input_text")
                                put("text", "[Tool Output]:\n$outputText")
                            })
                        })
                    }
                } else {
                    element
                }
            } else {
                element
            }
        }
    }

    private fun responsesRole(role: NeutralRole): String {
        return when (role) {
            NeutralRole.SYSTEM -> "system"
            NeutralRole.USER -> "user"
            NeutralRole.ASSISTANT -> "assistant"
            NeutralRole.TOOL -> "tool"
        }
    }

    private fun parseTextEvent(root: JsonObject, state: StreamState, eventType: String): List<NeutralStreamChunk> {
        val kind = eventType.removePrefix("response.").substringBeforeLast('.')
        val itemType = if (kind.startsWith("reasoning")) "reasoning" else "message"
        val value = if (eventType.endsWith(".delta")) root.stringValue("delta", "text")
            else root.stringValue(if (kind == "refusal") "refusal" else "text")
        if (value == null) return emptyList()
        val item = state.item(root, null, itemType)
        val index = root.intValue(if (kind == "reasoning_summary_text") "summary_index" else "content_index")
        return appendText(item, kind, index, value, done = eventType.endsWith(".done"))
    }

    private fun appendText(item: ItemState, kind: String, index: Int?, value: String, done: Boolean): List<NeutralStreamChunk> {
        require(index == null || index >= 0) { "Responses 内容索引不能为负数" }
        require(item.texts.keys.none { it.first == kind && (it.second == null) != (index == null) }) {
            "Responses 内容索引缺失，无法可靠关联已发增量"
        }
        if (item.type == "message") {
            require(item.texts.keys.none { it.second == index && it.first != kind }) { "Responses 内容项类型冲突" }
        }
        val text = item.texts.getOrPut(kind to index) { TextState() }
        val delta = if (done) remainingText(value, text.value.toString(), text.closed) else {
            require(!text.closed) { "Responses 内容结束后收到增量" }
            value
        }
        text.value.append(delta)
        text.closed = text.closed || done
        return if (delta.isEmpty()) emptyList() else listOf(
            if (kind.startsWith("reasoning")) NeutralStreamChunk.ReasoningDelta(delta)
            else NeutralStreamChunk.TextDelta(delta)
        )
    }

    private fun remainingText(snapshot: String, emitted: String, closed: Boolean): String {
        require(if (closed) snapshot == emitted else snapshot.startsWith(emitted)) {
            "Responses 最终快照与已发增量冲突"
        }
        return snapshot.removePrefix(emitted)
    }

    private fun parseFinalOutput(response: JsonObject, state: StreamState, allowTools: Boolean): List<NeutralStreamChunk> {
        val chunks = mutableListOf<NeutralStreamChunk>()
        (response["output"] as? JsonArray)?.forEachIndexed { index, element ->
            val item = element as? JsonObject ?: return@forEachIndexed
            chunks += parseOutputItem(JsonObject(emptyMap()), item, state, done = true, fallbackIndex = index, allowTools = allowTools)
            if (chunks.any { it is NeutralStreamChunk.Error }) return chunks
        }
        if (allowTools) {
            state.pendingTools().forEach { output ->
                if (output.tool.incomplete) {
                    throw UpstreamProtocolException("上游响应声明正常完成，但包含未完成的工具调用（可能是流被异常提前收尾）")
                }
                val item = buildJsonObject {
                    put("type", "function_call")
                    output.index?.let { put("output_index", it) }
                    output.id?.let { put("id", it) }
                }
                chunks += parseOutputItem(JsonObject(emptyMap()), item, state, done = true)
            }
        }
        return chunks
    }

    private fun parseOutputItem(
        root: JsonObject,
        item: JsonObject,
        state: StreamState,
        done: Boolean,
        fallbackIndex: Int? = null,
        allowTools: Boolean = true
    ): List<NeutralStreamChunk> {
        val type = item.stringValue("type")?.lowercase().orEmpty()
        if (type !in SUPPORTED_OUTPUT_TYPES) return listOf(unsupportedOutput(type))
        // 整体截断不代表每个工具都未完成；仅放行明确完成的单项，再校验身份与参数。
        if (type == "function_call" && done) {
            if (!allowTools && item.stringValue("status") != "completed") return emptyList()
            if (item.stringValue("status") in INCOMPLETE_STATUSES) {
                state.item(root, item, type, fallbackIndex).tool.incomplete = true
                return emptyList()
            }
        }
        if (done && type != "function_call" && item["content"] == null && item["summary"] == null) return emptyList()
        val output = state.item(root, item, type, fallbackIndex)
        if (type == "function_call") {
            val index = requireNotNull(output.index) { "Responses 工具缺少可关联的 output_index" }
            val tool = output.tool
            val id = item.stringValue("call_id") ?: tool.id
            val name = item.stringValue("name") ?: tool.name
            require(tool.id == null || id == tool.id) { "Responses 工具 call_id 冲突" }
            require(tool.id.isNullOrBlank() || tool.name.isNullOrBlank() || name == tool.name) {
                "Responses 已绑定 call_id 的工具名称冲突"
            }
            if (!done) {
                require(!tool.closed || (id == tool.id && name == tool.name)) { "Responses 工具完成后身份冲突" }
                tool.id = id
                tool.name = name
                return if (tool.closed) emptyList() else emitToolMetadata(index, tool)
            }
            val arguments = item.stringValue("arguments") ?: tool.arguments.toString()
            val remaining = remainingText(arguments, tool.arguments.toString(), tool.closed)
            require(!tool.closed || (id == tool.id && name == tool.name)) { "Responses 工具完成后身份冲突" }
            require(!tool.incomplete) { "Responses 未完成工具不能被后续快照升级为可执行调用" }
            require(!id.isNullOrBlank() && !name.isNullOrBlank()) { "Responses 工具缺少 call_id 或名称" }
            val parsed = try {
                json.parseToJsonElement(arguments)
            } catch (cause: Exception) {
                throw UpstreamToolArgumentsFormatException(name, arguments, cause)
            }
            if (parsed !is JsonObject) {
                throw UpstreamToolArgumentsFormatException(name, arguments)
            }
            if (tool.closed) return emptyList()
            tool.id = id
            tool.name = name
            tool.arguments.append(remaining)
            tool.closed = true
            return listOf(NeutralStreamChunk.ToolCallDelta(index, id, name, remaining, isComplete = true))
        }
        if (!done) return emptyList()
        val chunks = mutableListOf<NeutralStreamChunk>()
        for (field in if (type == "reasoning") listOf("summary", "content") else listOf("content")) {
            val parts = item[field] as? JsonArray ?: continue
            parts.forEachIndexed { index, element ->
                val part = element as? JsonObject ?: return@forEachIndexed
                val kind = if (field == "summary") "reasoning_summary_text" else part.stringValue("type").orEmpty()
                if (type == "reasoning" && kind !in REASONING_KINDS) return@forEachIndexed
                if (type == "message" && kind !in MESSAGE_KINDS) return listOf(unsupportedOutput(kind))
                val text = part.stringValue(if (kind == "refusal") "refusal" else "text") ?: return@forEachIndexed
                // 省略 content_index 的兼容流，只在快照确实只有一个内容项时关联。
                val unindexed = output.texts[kind to null]
                if (unindexed != null) {
                    require(parts.size == 1 && kind to index !in output.texts) { "Responses 无索引内容无法可靠关联最终快照" }
                    output.texts[kind to index] = unindexed
                    output.texts.remove(kind to null)
                }
                chunks += appendText(output, kind, index, text, done = true)
            }
        }
        // encrypted_content 不读取、不解密，也不转换成正文。
        return chunks
    }

    private fun parseToolArgumentsDelta(root: JsonObject, state: StreamState): List<NeutralStreamChunk> {
        val item = state.item(root, null, "function_call")
        val index = requireNotNull(item.index) { "Responses 工具缺少可关联的 output_index" }
        val tool = item.tool
        require(!tool.closed) { "Responses 工具结束后收到参数增量" }
        val delta = root.stringValue("delta") ?: ""
        tool.arguments.append(delta)
        return listOf(NeutralStreamChunk.ToolCallDelta(index, tool.id, tool.name, delta))
    }

    private fun parseToolArgumentsDone(root: JsonObject, state: StreamState): List<NeutralStreamChunk> {
        val item = state.item(root, null, "function_call")
        val index = requireNotNull(item.index) { "Responses 工具缺少可关联的 output_index" }
        val tool = item.tool
        val arguments = root.stringValue("arguments") ?: tool.arguments.toString()
        val remaining = remainingText(arguments, tool.arguments.toString(), tool.closed)
        tool.arguments.append(remaining)
        // 参数结束不代表最终身份已到齐；完成信号交给 output_item.done 或最终 output。
        return if (remaining.isEmpty()) emptyList() else listOf(
            NeutralStreamChunk.ToolCallDelta(index, tool.id, tool.name, remaining)
        )
    }

    private fun emitToolMetadata(index: Int, tool: ToolState): List<NeutralStreamChunk> {
        if (tool.metadataEmitted && tool.emittedId == tool.id && tool.emittedName == tool.name) return emptyList()
        tool.metadataEmitted = true
        tool.emittedId = tool.id
        tool.emittedName = tool.name
        return listOf(NeutralStreamChunk.ToolCallDelta(index, tool.id, tool.name, ""))
    }

    private fun logSnapshot(state: StreamState, chunks: List<NeutralStreamChunk>, snapshot: Boolean) {
        if (!AppLog.isEnabled) return
        val failed = chunks.any { it is NeutralStreamChunk.Error }
        val chars = if (!snapshot) 0 else chunks.sumOf {
            when (it) {
                is NeutralStreamChunk.TextDelta -> it.text.length
                is NeutralStreamChunk.ReasoningDelta -> it.thinkingText.length
                is NeutralStreamChunk.ToolCallDelta -> it.argsText.length
                else -> 0
            }
        }
        val tools = if (!snapshot) 0 else chunks.count { it is NeutralStreamChunk.ToolCallDelta && it.isComplete }
        if (failed) AppLog.w("Proxy/Responses") { "输出失败 events=${state.eventCounts} snapshot=${state.hasSnapshot} filledChars=$chars tools=$tools" }
        else if (chars > 0 || tools > 0) AppLog.d("Proxy/Responses") { "快照补齐 events=${state.eventCounts} snapshot=${state.hasSnapshot} filledChars=$chars tools=$tools" }
    }

    private fun unsupportedOutput(type: String) = NeutralStreamChunk.Error(
        "Studio 暂不支持 OpenAI Responses 输出类型：$type；为避免重复上游副作用，不自动重试。",
        502,
        source = StreamErrorSource.STUDIO_ADAPTER
    )

    private fun normalizeFinishReason(root: JsonObject, status: String, hasToolCall: Boolean): String {
        if (status == "incomplete") {
            return root.objectValue("incomplete_details")?.stringValue("reason") ?: root.stringValue("reason") ?: "incomplete"
        }
        if (hasToolCall) return "tool_call"
        return when (status.lowercase()) {
            "completed", "complete", "stop" -> "stop"
            else -> status
        }
    }

    private fun responseError(root: JsonObject): NeutralStreamChunk.Error? {
        val error = root.objectValue("error") ?: root.objectValue("response")?.objectValue("error")
            ?: root.takeIf { it.stringValue("type")?.equals("error", ignoreCase = true) == true }
        return error?.let {
            val statusCode = it.intValue("code", "status", "status_code", "statusCode") ?: 502
            NeutralStreamChunk.Error(
                message = it.stringValue("message") ?: "OpenAI Responses upstream error",
                statusCode = statusCode,
                source = StreamErrorSource.UPSTREAM_RESPONSE
            )
        }
    }

    private fun responseErrorMessage(root: JsonObject): String {
        return root.objectValue("error")?.stringValue("message")
            ?: root.objectValue("response")?.objectValue("error")?.stringValue("message")
            ?: "OpenAI Responses upstream request failed"
    }

    private fun parseUsage(root: JsonObject): NeutralUsage? {
        val usage = root["usage"] as? JsonObject ?: return null
        fun long(key: String): Long? = usage[key]?.jsonPrimitive?.longOrNull
        val input = long("input_tokens")
        val output = long("output_tokens")
        val cached = (usage["input_tokens_details"] as? JsonObject)
            ?.get("cached_tokens")?.jsonPrimitive?.longOrNull
        val reasoning = (usage["output_tokens_details"] as? JsonObject)
            ?.get("reasoning_tokens")?.jsonPrimitive?.longOrNull
        val validCacheBreakdown = input != null && input >= 0L &&
                (cached == null || cached in 0L..input)
        val validReasoningBreakdown = output != null && output >= 0L &&
                (reasoning == null || reasoning in 0L..output)
        return normalizedNeutralUsage(
            inputTokens = input?.let { total -> if (validCacheBreakdown) total - (cached ?: 0L) else total },
            outputTokens = output?.let { total -> if (validReasoningBreakdown) total - (reasoning ?: 0L) else total },
            cacheReadTokens = cached.takeIf { validCacheBreakdown },
            reasoningTokens = reasoning.takeIf { validReasoningBreakdown },
            reportedTotalTokens = long("total_tokens")
        )
    }

    private fun parseJsonObject(value: JsonElement, label: String): Result<JsonObject> {
        val parsed = if (value is JsonPrimitive && value.isString) {
            try {
                json.parseToJsonElement(value.content)
            } catch (error: Exception) {
                return Result.failure(IllegalArgumentException("$label 不是有效 JSON：${error.message}", error))
            }
        } else {
            value
        }
        return if (parsed is JsonObject) {
            Result.success(parsed)
        } else {
            Result.failure(IllegalArgumentException("$label 必须是 JSON 对象"))
        }
    }

    private fun inlineDataFilename(mimeType: String): String {
        return when (mimeType.lowercase()) {
            "application/pdf" -> "input.pdf"
            "application/json" -> "input.json"
            "application/rtf", "text/rtf" -> "input.rtf"
            "application/x-ipynb+json" -> "input.ipynb"
            "application/x-javascript", "text/javascript" -> "input.js"
            "application/x-python-code", "text/x-python", "text/x-python-script" -> "input.py"
            "application/x-typescript", "text/x-typescript" -> "input.ts"
            "text/css" -> "input.css"
            "text/csv" -> "input.csv"
            "text/html" -> "input.html"
            "text/markdown" -> "input.md"
            "text/plain" -> "input.txt"
            "text/xml" -> "input.xml"
            "audio/wav", "audio/x-wav" -> "input.wav"
            "audio/mpeg", "audio/mp3" -> "input.mp3"
            "audio/webm", "audio/webm;codecs=opus" -> "input.webm"
            "audio/flac" -> "input.flac"
            "video/audio/s16le" -> "input.pcm"
            "video/audio/wav" -> "input.wav"
            "video/jpeg2000", "video/videoframe/jpeg2000" -> "input.j2k"
            "video/mp4" -> "input.mp4"
            "video/text/timestamp" -> "input.txt"
            "video/webm" -> "input.webm"
            else -> "input.bin"
        }
    }
}

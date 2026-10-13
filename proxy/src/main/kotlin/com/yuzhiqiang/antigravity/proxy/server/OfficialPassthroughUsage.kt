package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import com.yuzhiqiang.antigravity.domain.model.proxy.normalizedNeutralUsage
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull

internal object OfficialPassthroughJson {
    val catalog = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }
}

internal data class OfficialSseObservation(
    val usage: NeutralUsage? = null,
    val responseModelId: String? = null,
    val hasMeaningfulContent: Boolean = false,
    val hasTextContent: Boolean = false,
    val textParts: List<String> = emptyList(),
    val hasUnsupportedContent: Boolean = false,
    val toolCallName: String? = null,
    val toolTarget: String? = null,
    val toolSummary: String? = null,
    val toolCallId: String? = null
)

internal object OfficialPassthroughUsage {
    fun parseResponseModelId(jsonElement: JsonElement): String? {
        val root = when (jsonElement) {
            is JsonObject -> jsonElement
            is JsonArray -> jsonElement.lastOrNull() as? JsonObject
            else -> null
        } ?: return null
        val response = root["response"] as? JsonObject
        // Gemini: modelVersion; OpenAI: model; Anthropic SSE: message.model
        val message = root["message"] as? JsonObject
        return ((response?.get("modelVersion") ?: root["modelVersion"]
            ?: response?.get("model") ?: root["model"]
            ?: message?.get("model")) as? JsonPrimitive)
            ?.contentOrNull
            ?.takeIf(String::isNotBlank)
    }

    fun parseGeminiUsage(jsonElement: JsonElement): NeutralUsage? {
        val root = when (jsonElement) {
            is JsonObject -> jsonElement
            is JsonArray -> jsonElement.lastOrNull() as? JsonObject
            else -> null
        } ?: return null
        val effectiveRoot = (root["response"] as? JsonObject) ?: root
        val usage = (effectiveRoot["usageMetadata"] as? JsonObject)
            ?: (root["usageMetadata"] as? JsonObject)
            ?: return null

        fun long(vararg keys: String): Long? {
            for (key in keys) {
                val value = usage[key]?.jsonPrimitive?.longOrNull
                if (value != null) return value
            }
            return null
        }

        val prompt = long("promptTokenCount", "prompt_token_count")
        val cached = long("cachedContentTokenCount", "cached_content_token_count")
        val reasoning = long("thoughtsTokenCount", "thoughts_token_count")
        val output = long("candidatesTokenCount", "candidates_token_count")
        val validCacheBreakdown = prompt != null && prompt >= 0L &&
                (cached == null || cached in 0L..prompt)
        return normalizedNeutralUsage(
            inputTokens = prompt?.let { total -> if (validCacheBreakdown) total - (cached ?: 0L) else total },
            outputTokens = output,
            cacheReadTokens = cached.takeIf { validCacheBreakdown },
            reasoningTokens = reasoning,
            reportedTotalTokens = long("totalTokenCount", "total_token_count")
        )
    }

    fun extractObservationFromSseBuffer(
        buffer: StringBuilder,
        isFinal: Boolean = false,
        onEvent: (OfficialSseObservation) -> Unit = {}
    ): OfficialSseObservation {
        var foundUsage: NeutralUsage? = null
        var responseModelId: String? = null
        var hasMeaningfulContent = false
        var hasTextContent = false
        var hasUnsupportedContent = false
        var capturedToolCallName: String? = null
        var capturedToolTarget: String? = null
        var capturedToolSummary: String? = null
        var capturedToolId: String? = null
        while (true) {
            val boundary = findEventBoundary(buffer)
            if (boundary != null) {
                val (eventEndIndex, delimiterLength) = boundary
                val rawEvent = buffer.substring(0, eventEndIndex)
                buffer.delete(0, eventEndIndex + delimiterLength)
                val observation = processSingleSseEvent(rawEvent)
                onEvent(observation)
                observation.usage?.let { foundUsage = foundUsage.mergeNonZero(it) }
                observation.responseModelId?.let { responseModelId = it }
                observation.toolCallName?.let { if (capturedToolCallName == null) capturedToolCallName = it }
                observation.toolTarget?.let { if (capturedToolTarget == null) capturedToolTarget = it }
                observation.toolSummary?.let { if (capturedToolSummary == null) capturedToolSummary = it }
                observation.toolCallId?.let { if (capturedToolId == null) capturedToolId = it }
                hasMeaningfulContent = hasMeaningfulContent || observation.hasMeaningfulContent
                hasTextContent = hasTextContent || observation.hasTextContent
                hasUnsupportedContent = hasUnsupportedContent || observation.hasUnsupportedContent
            } else if (isFinal && buffer.isNotEmpty()) {
                val rawEvent = buffer.toString()
                buffer.clear()
                val observation = processSingleSseEvent(rawEvent)
                onEvent(observation)
                observation.usage?.let { foundUsage = foundUsage.mergeNonZero(it) }
                observation.responseModelId?.let { responseModelId = it }
                observation.toolCallName?.let { if (capturedToolCallName == null) capturedToolCallName = it }
                observation.toolTarget?.let { if (capturedToolTarget == null) capturedToolTarget = it }
                observation.toolSummary?.let { if (capturedToolSummary == null) capturedToolSummary = it }
                observation.toolCallId?.let { if (capturedToolId == null) capturedToolId = it }
                hasMeaningfulContent = hasMeaningfulContent || observation.hasMeaningfulContent
                hasTextContent = hasTextContent || observation.hasTextContent
                hasUnsupportedContent = hasUnsupportedContent || observation.hasUnsupportedContent
                break
            } else {
                break
            }
        }
        return OfficialSseObservation(
            usage = foundUsage,
            responseModelId = responseModelId,
            hasMeaningfulContent = hasMeaningfulContent,
            hasTextContent = hasTextContent,
            hasUnsupportedContent = hasUnsupportedContent,
            toolCallName = capturedToolCallName,
            toolTarget = capturedToolTarget,
            toolSummary = capturedToolSummary,
            toolCallId = capturedToolId
        )
    }

    private fun findEventBoundary(buffer: StringBuilder): Pair<Int, Int>? {
        val lfIndex = buffer.indexOf("\n\n")
        val crlfIndex = buffer.indexOf("\r\n\r\n")
        return when {
            lfIndex < 0 && crlfIndex < 0 -> null
            crlfIndex >= 0 && (lfIndex < 0 || crlfIndex < lfIndex) -> crlfIndex to 4
            else -> lfIndex to 2
        }
    }

    internal fun processSingleSseEvent(rawEvent: String): OfficialSseObservation {
        val trimmed = rawEvent.trim()
        if (trimmed.isEmpty() || trimmed == "data: [DONE]" || trimmed == "[DONE]") return OfficialSseObservation()

        // 绝大多数 SSE 事件为单行 data: ...，快速提取 payload 字符串，避免构建 Sequence、多次闭包与 List
        val data = if (trimmed.startsWith("data:")) {
            val firstLf = trimmed.indexOf('\n')
            if (firstLf < 0) {
                trimmed.removePrefix("data:").trim()
            } else {
                val lines = trimmed.split('\n')
                val sb = java.lang.StringBuilder()
                for (line in lines) {
                    val lineTrimmed = line.trim()
                    if (lineTrimmed.startsWith("data:")) {
                        if (sb.isNotEmpty()) sb.append('\n')
                        sb.append(lineTrimmed.removePrefix("data:").trim())
                    }
                }
                sb.toString()
            }
        } else if (trimmed.startsWith("{") || trimmed.startsWith("[")) {
            trimmed
        } else {
            // 标准 SSE 允许 event/id/comment 出现在 data 之前，不能静默跳过正文。
            trimmed.lineSequence().map { it.trimEnd('\r') }
                .filter { it.startsWith("data:") }
                .joinToString("\n") { it.removePrefix("data:").trimStart() }
        }
        if (data.isEmpty() || data == "[DONE]") return OfficialSseObservation()

        // 非法业务帧意味着正文观测有缺口，调用方必须使速率失效。
        val jsonElement = OfficialPassthroughJson.catalog.parseToJsonElement(data)
        val inspection = inspectCandidatesSinglePass(jsonElement)
        return OfficialSseObservation(
            usage = if (data.contains("usageMetadata", ignoreCase = true)) parseGeminiUsage(jsonElement) else null,
            responseModelId = if (data.contains("modelVersion", ignoreCase = true) ||
                data.contains("\"model\"", ignoreCase = true) ||
                data.contains("message_start", ignoreCase = true)) parseResponseModelId(jsonElement) else null,
            hasMeaningfulContent = inspection.hasMeaningfulContent,
            hasTextContent = inspection.hasTextContent,
            textParts = inspection.textParts,
            hasUnsupportedContent = inspection.hasUnsupportedContent,
            toolCallName = inspection.toolCallName,
            toolTarget = inspection.toolTarget,
            toolSummary = inspection.toolSummary,
            toolCallId = inspection.toolCallId
        )
    }

    private data class CandidateInspection(
        val textParts: List<String>,
        val toolCallName: String?,
        val toolTarget: String? = null,
        val toolSummary: String? = null,
        val toolCallId: String? = null,
        val hasMeaningfulContent: Boolean,
        val hasTextContent: Boolean,
        val hasUnsupportedContent: Boolean
    )

    private fun inspectCandidatesSinglePass(jsonElement: JsonElement): CandidateInspection {
        var textParts: MutableList<String>? = null
        var capturedToolCallName: String? = null
        var capturedToolTarget: String? = null
        var capturedToolSummary: String? = null
        var capturedToolId: String? = null
        var hasMeaningful = false
        var hasText = false
        var hasUnsupported = false

        fun inspectRoot(root: JsonObject) {
            val payload = (root["response"] as? JsonObject) ?: root

            // 1. Gemini / Cloud Code 结构: candidates[].content.parts[]
            val candidates = payload["candidates"] as? JsonArray
            if (candidates != null) {
                for (i in 0 until candidates.size) {
                    val candidate = candidates[i] as? JsonObject ?: continue
                    val content = candidate["content"] as? JsonObject ?: continue
                    val parts = content["parts"] as? JsonArray ?: continue
                    for (j in 0 until parts.size) {
                        val part = parts[j] as? JsonObject ?: continue
                        val text = (part["text"] as? JsonPrimitive)?.contentOrNull
                        if (!text.isNullOrEmpty()) {
                            (textParts ?: mutableListOf<String>().also { textParts = it }).add(text)
                            hasMeaningful = true
                            if ((part["thought"] as? JsonPrimitive)?.contentOrNull != "true") hasText = true
                        }

                        val fnCall = (part["functionCall"] as? JsonObject) ?: (part["function_call"] as? JsonObject)
                        if (fnCall != null) {
                            val name = (fnCall["name"] as? JsonPrimitive)?.contentOrNull
                            val trimmedName = name?.trim()
                            if (!trimmedName.isNullOrEmpty()) {
                                hasMeaningful = true
                                if (capturedToolCallName == null) {
                                    capturedToolCallName = trimmedName
                                }
                                val callId = (fnCall["id"] as? JsonPrimitive)?.contentOrNull
                                if (capturedToolId == null && !callId.isNullOrBlank()) {
                                    capturedToolId = callId
                                }
                                val argsObj = (fnCall["args"] as? JsonObject) ?: (fnCall["arguments"] as? JsonObject)
                                if (argsObj != null && capturedToolTarget == null) {
                                    val digest = com.yuzhiqiang.antigravity.domain.model.ActivityToolDigestExtractor.extract(trimmedName, argsObj)
                                    capturedToolTarget = digest.target
                                    capturedToolSummary = digest.summary
                                }
                            }
                            val args = fnCall["args"]?.toString()
                            val formatted = com.yuzhiqiang.antigravity.proxy.tokenizer.StandardPerformanceTokenizer.formatToolCallText(name, args)
                            if (formatted.isNotEmpty()) {
                                (textParts ?: mutableListOf<String>().also { textParts = it }).add(formatted)
                                hasMeaningful = true
                            }
                        }

                        val codeExec = part["codeExecutionResult"] as? JsonObject
                        if (codeExec != null) {
                            val output = (codeExec["output"] as? JsonPrimitive)?.contentOrNull
                            if (!output.isNullOrEmpty()) {
                                (textParts ?: mutableListOf<String>().also { textParts = it }).add(output)
                                hasMeaningful = true
                            }
                        }

                        val inline = (part["inlineData"] ?: part["inline_data"]) as? JsonObject
                        if (inline != null && (inline["data"] as? JsonPrimitive)?.contentOrNull?.isNotBlank() == true) {
                            hasMeaningful = true
                            hasUnsupported = true
                        }

                        val execCode = part["executableCode"] as? JsonObject
                        if (execCode != null && (execCode["code"] as? JsonPrimitive)?.contentOrNull?.isNotBlank() == true) {
                            hasMeaningful = true
                            hasUnsupported = true
                        }
                    }
                }
            }

            // 2. Claude / Anthropic 结构: content 数组、content_block 或 delta
            val directContent = payload["content"] as? JsonArray
            if (directContent != null) {
                for (j in 0 until directContent.size) {
                    val block = directContent[j] as? JsonObject ?: continue
                    val blockType = (block["type"] as? JsonPrimitive)?.contentOrNull
                    if (blockType == "text") {
                        val text = (block["text"] as? JsonPrimitive)?.contentOrNull
                        if (!text.isNullOrEmpty()) {
                            (textParts ?: mutableListOf<String>().also { textParts = it }).add(text)
                            hasMeaningful = true
                            hasText = true
                        }
                    } else if (blockType == "tool_use") {
                        val name = (block["name"] as? JsonPrimitive)?.contentOrNull?.trim()
                        if (!name.isNullOrEmpty()) {
                            hasMeaningful = true
                            if (capturedToolCallName == null) capturedToolCallName = name
                            val callId = (block["id"] as? JsonPrimitive)?.contentOrNull
                            if (capturedToolId == null && !callId.isNullOrBlank()) capturedToolId = callId
                            val inputObj = block["input"] as? JsonObject
                            if (inputObj != null && capturedToolTarget == null) {
                                val digest = com.yuzhiqiang.antigravity.domain.model.ActivityToolDigestExtractor.extract(name, inputObj)
                                capturedToolTarget = digest.target
                                capturedToolSummary = digest.summary
                            }
                        }
                    }
                }
            }
            val contentBlock = payload["content_block"] as? JsonObject
            if (contentBlock != null) {
                val blockType = (contentBlock["type"] as? JsonPrimitive)?.contentOrNull
                if (blockType == "tool_use") {
                    val name = (contentBlock["name"] as? JsonPrimitive)?.contentOrNull?.trim()
                    if (!name.isNullOrEmpty()) {
                        hasMeaningful = true
                        if (capturedToolCallName == null) capturedToolCallName = name
                        val callId = (contentBlock["id"] as? JsonPrimitive)?.contentOrNull
                        if (capturedToolId == null && !callId.isNullOrBlank()) capturedToolId = callId
                        val inputObj = contentBlock["input"] as? JsonObject
                        if (inputObj != null && capturedToolTarget == null) {
                            val digest = com.yuzhiqiang.antigravity.domain.model.ActivityToolDigestExtractor.extract(name, inputObj)
                            capturedToolTarget = digest.target
                            capturedToolSummary = digest.summary
                        }
                    }
                }
            }

            // 3. OpenAI 兼容结构: choices[].delta / message.tool_calls
            val choices = payload["choices"] as? JsonArray
            if (choices != null) {
                for (c in 0 until choices.size) {
                    val choice = choices[c] as? JsonObject ?: continue
                    val message = (choice["message"] as? JsonObject) ?: (choice["delta"] as? JsonObject) ?: continue
                    val tCalls = message["tool_calls"] as? JsonArray
                    if (tCalls != null) {
                        for (tc in 0 until tCalls.size) {
                            val toolObj = tCalls[tc] as? JsonObject ?: continue
                            val fn = toolObj["function"] as? JsonObject
                            val name = (fn?.get("name") as? JsonPrimitive)?.contentOrNull?.trim()
                            if (!name.isNullOrEmpty()) {
                                hasMeaningful = true
                                if (capturedToolCallName == null) capturedToolCallName = name
                                val callId = (toolObj["id"] as? JsonPrimitive)?.contentOrNull
                                if (capturedToolId == null && !callId.isNullOrBlank()) capturedToolId = callId
                                val argsElement = fn?.get("arguments")
                                if (argsElement is JsonObject && capturedToolTarget == null) {
                                    val digest = com.yuzhiqiang.antigravity.domain.model.ActivityToolDigestExtractor.extract(name, argsElement)
                                    capturedToolTarget = digest.target
                                    capturedToolSummary = digest.summary
                                } else if (argsElement is JsonPrimitive && capturedToolTarget == null) {
                                    val digest = com.yuzhiqiang.antigravity.domain.model.ActivityToolDigestExtractor.extractFromJsonString(name, argsElement.content)
                                    capturedToolTarget = digest.target
                                    capturedToolSummary = digest.summary
                                }
                            }
                        }
                    }
                }
            }
        }

        when (jsonElement) {
            is JsonObject -> inspectRoot(jsonElement)
            is JsonArray -> {
                for (k in 0 until jsonElement.size) {
                    val obj = jsonElement[k] as? JsonObject ?: continue
                    inspectRoot(obj)
                }
            }
            else -> {}
        }

        return CandidateInspection(
            textParts = textParts ?: emptyList(),
            toolCallName = capturedToolCallName,
            toolTarget = capturedToolTarget,
            toolSummary = capturedToolSummary,
            toolCallId = capturedToolId,
            hasMeaningfulContent = hasMeaningful,
            hasTextContent = hasText,
            hasUnsupportedContent = hasUnsupported
        )
    }

    internal fun extractToolCallName(jsonElement: JsonElement): String? {
        val roots = when (jsonElement) {
            is JsonObject -> listOf(jsonElement)
            is JsonArray -> jsonElement.filterIsInstance<JsonObject>()
            else -> emptyList()
        }
        for (root in roots) {
            val payload = (root["response"] as? JsonObject) ?: root
            val candidates = payload["candidates"] as? JsonArray
            if (candidates != null) {
                for (candidate in candidates.filterIsInstance<JsonObject>()) {
                    val content = candidate["content"] as? JsonObject ?: continue
                    val parts = content["parts"] as? JsonArray ?: continue
                    for (part in parts.filterIsInstance<JsonObject>()) {
                        val fnCall = (part["functionCall"] as? JsonObject) ?: (part["function_call"] as? JsonObject)
                        if (fnCall != null) {
                            val name = (fnCall["name"] as? JsonPrimitive)?.contentOrNull?.trim()
                            if (!name.isNullOrBlank()) {
                                return name
                            }
                        }
                    }
                }
            }

            val directContent = payload["content"] as? JsonArray
            if (directContent != null) {
                for (block in directContent.filterIsInstance<JsonObject>()) {
                    if ((block["type"] as? JsonPrimitive)?.contentOrNull == "tool_use") {
                        val name = (block["name"] as? JsonPrimitive)?.contentOrNull?.trim()
                        if (!name.isNullOrBlank()) return name
                    }
                }
            }

            val contentBlock = payload["content_block"] as? JsonObject
            if (contentBlock != null && (contentBlock["type"] as? JsonPrimitive)?.contentOrNull == "tool_use") {
                val name = (contentBlock["name"] as? JsonPrimitive)?.contentOrNull?.trim()
                if (!name.isNullOrBlank()) return name
            }

            val choices = payload["choices"] as? JsonArray
            if (choices != null) {
                for (choice in choices.filterIsInstance<JsonObject>()) {
                    val message = (choice["message"] as? JsonObject) ?: (choice["delta"] as? JsonObject) ?: continue
                    val tCalls = message["tool_calls"] as? JsonArray
                    if (tCalls != null) {
                        for (toolObj in tCalls.filterIsInstance<JsonObject>()) {
                            val fn = toolObj["function"] as? JsonObject
                            val name = (fn?.get("name") as? JsonPrimitive)?.contentOrNull?.trim()
                            if (!name.isNullOrBlank()) return name
                        }
                    }
                }
            }
        }
        return null
    }

    internal fun containsMeaningfulContent(jsonElement: JsonElement): Boolean {
        val roots = when (jsonElement) {
            is JsonObject -> listOf(jsonElement)
            is JsonArray -> jsonElement.filterIsInstance<JsonObject>()
            else -> emptyList()
        }
        return roots.any { root ->
            val payload = (root["response"] as? JsonObject) ?: root
            containsMeaningfulCandidate(payload)
        }
    }

    private fun containsMeaningfulCandidate(payload: JsonObject): Boolean {
        val candidates = payload["candidates"] as? JsonArray ?: return false
        return candidates.filterIsInstance<JsonObject>().any { candidate ->
            val content = candidate["content"] as? JsonObject ?: return@any false
            val parts = content["parts"] as? JsonArray ?: return@any false
            parts.filterIsInstance<JsonObject>().any(::isMeaningfulPart)
        }
    }

    private fun isMeaningfulPart(part: JsonObject): Boolean {
        val text = (part["text"] as? JsonPrimitive)?.contentOrNull
        fun hasFieldContent(vararg keys: String, field: String): Boolean = keys.any { key ->
            val value = (part[key] as? JsonObject)?.get(field) as? JsonPrimitive
            value?.contentOrNull?.isNotBlank() == true
        }
        return !text.isNullOrEmpty() ||
                hasFieldContent("functionCall", "function_call", field = "name") ||
                hasFieldContent("inlineData", "inline_data", field = "data") ||
                hasFieldContent("executableCode", field = "code") ||
                hasFieldContent("codeExecutionResult", field = "output")
    }
}

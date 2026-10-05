package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.logging.AppLog
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.client.request.setBody
import io.ktor.http.ContentType
import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.contentType
import io.ktor.server.application.ApplicationCall
import io.ktor.server.request.httpMethod
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

internal object OfficialPassthroughRequestSupport {
    const val MAX_DEBUG_BODY_BYTES = 64 * 1024 // 64 KiB 字节解码上限，避免开启 Debug 模式时对 10MB+ 大报文全量 UTF-8 解码
    private const val MAX_DEBUG_BODY_CHARS = 16_000

    fun debugBody(rawBody: ByteArray, isDebug: Boolean): String? {
        if (!isDebug || rawBody.isEmpty()) return null
        if (rawBody.size <= MAX_DEBUG_BODY_BYTES) return rawBody.decodeToString()
        val prefix = rawBody.decodeToString(0, MAX_DEBUG_BODY_BYTES)
        return "$prefix\n\n... [Truncated: ${rawBody.size - MAX_DEBUG_BODY_BYTES} bytes omitted for performance]"
    }

    fun debugBody(rawBody: String?, isDebug: Boolean): String? {
        if (!isDebug || rawBody.isNullOrEmpty()) return null
        if (rawBody.length <= MAX_DEBUG_BODY_CHARS) return rawBody
        return rawBody.substring(0, MAX_DEBUG_BODY_CHARS) +
                "\n\n... [Truncated: ${rawBody.length - MAX_DEBUG_BODY_CHARS} chars omitted for performance]"
    }

    fun debugBody(body: com.yuzhiqiang.antigravity.proxy.server.buffer.ReplayableRequestBody, isDebug: Boolean): String? {
        if (!isDebug || body.size == 0L) return null
        val maxBytes = MAX_DEBUG_BODY_BYTES
        return if (body.size <= maxBytes) {
            body.sniffPrefix(body.size.toInt()).decodeToString()
        } else {
            val prefix = body.sniffPrefix(maxBytes).decodeToString()
            "$prefix\n\n... [Truncated: ${body.size - maxBytes} bytes omitted for performance]"
        }
    }

    fun applyRequest(
        builder: HttpRequestBuilder,
        call: ApplicationCall,
        rawBody: ByteArray,
        overrideAccessToken: String? = null,
        forceSanitize: Boolean = false
    ) {
        val replayable = com.yuzhiqiang.antigravity.proxy.server.buffer.HeapReplayableRequestBody(rawBody)
        applyRequest(builder, call, replayable, overrideAccessToken, forceSanitize)
    }

    fun applyRequest(
        builder: HttpRequestBuilder,
        call: ApplicationCall,
        body: com.yuzhiqiang.antigravity.proxy.server.buffer.ReplayableRequestBody,
        overrideAccessToken: String? = null,
        forceSanitize: Boolean = false
    ) {
        // 性能极致优化：首发请求对齐直连官方，跳过昂贵的全量 JSON AST 解析与序列化；
        // 仅在遭遇 400 触发自愈重试（forceSanitize = true）或包含 Studio 等待占位符时执行清洗。
        builder.method = call.request.httpMethod
        builder.header(HttpHeaders.AcceptEncoding, "identity")

        val targetContentType = call.request.headers[HttpHeaders.ContentType]
            ?.let { runCatching { ContentType.parse(it) }.getOrNull() }
            ?: ContentType.Application.Json

        if (body.size > 0L && builder.method != HttpMethod.Head) {
            builder.contentType(targetContentType)

            val needsSanitize = forceSanitize || (body.size <= 2 * 1024 * 1024L && containsAnySanitizeTriggerBytes(body.sniffPrefix(minOf(body.size, 64 * 1024L).toInt())))
            if (needsSanitize) {
                val sanitizedBytes = sanitizeOfficialRequestBody(body.toByteArray(), forceSanitize = forceSanitize)
                builder.setBody(sanitizedBytes)
            } else if (body.storageType == com.yuzhiqiang.antigravity.proxy.server.buffer.BufferStorageType.HEAP) {
                builder.setBody(body.toByteArray())
            } else {
                builder.header(HttpHeaders.ContentLength, body.size.toString())
                builder.setBody(object : io.ktor.http.content.OutgoingContent.ReadChannelContent() {
                    override val contentType: ContentType = targetContentType
                    override val contentLength: Long = body.size
                    override fun readFrom(): io.ktor.utils.io.ByteReadChannel = body.openChannel()
                })
            }
        } else if (builder.method == HttpMethod.Post ||
            builder.method == HttpMethod.Put ||
            builder.method == HttpMethod.Patch
        ) {
            builder.contentType(ContentType.Application.Json)
            builder.setBody(ByteArray(0))
        }
        copyRequestHeaders(call, builder)
        if (!overrideAccessToken.isNullOrBlank()) {
            builder.headers.remove(HttpHeaders.Authorization)
            builder.header(HttpHeaders.Authorization, "Bearer $overrideAccessToken")
        }
    }

    fun applyCatalogRequest(
        builder: HttpRequestBuilder,
        call: ApplicationCall,
        rawBody: String
    ) {
        builder.contentType(ContentType.Application.Json)
        builder.header(HttpHeaders.AcceptEncoding, "identity")
        builder.setBody(rawBody)
        copyRequestHeaders(call, builder)
    }

    private val THOUGHT_BYTES = "\"thought\"".toByteArray(Charsets.US_ASCII)
    private val STUDIO_WAIT_BYTES = "[Studio]".toByteArray(Charsets.US_ASCII)
    private val UPSTREAM_ERROR_BYTES = "[上游".toByteArray(Charsets.UTF_8)
    private val FUNCTION_CALL_BYTES = "\"functionCall\"".toByteArray(Charsets.US_ASCII)
    private val FUNCTION_CALL_UNDERSCORE_BYTES = "\"function_call\"".toByteArray(Charsets.US_ASCII)
    private val FUNCTION_RESPONSE_BYTES = "\"functionResponse\"".toByteArray(Charsets.US_ASCII)
    private val FUNCTION_RESPONSE_UNDERSCORE_BYTES = "\"function_response\"".toByteArray(Charsets.US_ASCII)

    internal fun containsAsciiBytes(source: ByteArray, target: ByteArray): Boolean {
        if (target.isEmpty()) return true
        if (source.size < target.size) return false
        val maxIndex = source.size - target.size
        val first = target[0]
        val lastOffset = target.size - 1
        val last = target[lastOffset]
        for (i in 0..maxIndex) {
            if (source[i] == first && source[i + lastOffset] == last) {
                var match = true
                for (j in 1 until lastOffset) {
                    if (source[i + j] != target[j]) {
                        match = false
                        break
                    }
                }
                if (match) return true
            }
        }
        return false
    }

    private val MIN_TRIGGER_LEN = minOf(STUDIO_WAIT_BYTES.size, UPSTREAM_ERROR_BYTES.size)

    internal fun containsAnySanitizeTriggerBytes(source: ByteArray): Boolean {
        val len = source.size
        if (len < MIN_TRIGGER_LEN) return false
        val quoteByte = '"'.code.toByte()
        val bracketByte = '['.code.toByte()
        val tByte = 't'.code.toByte()
        val fByte = 'f'.code.toByte()
        val limit = len - MIN_TRIGGER_LEN
        var i = 0
        while (i <= limit) {
            val b = source[i]
            if (b == quoteByte) {
                val next = source[i + 1]
                if (next == tByte) {
                    if (matchesAt(source, i, THOUGHT_BYTES)) return true
                } else if (next == fByte) {
                    if (matchesAt(source, i, FUNCTION_CALL_BYTES) ||
                        matchesAt(source, i, FUNCTION_CALL_UNDERSCORE_BYTES) ||
                        matchesAt(source, i, FUNCTION_RESPONSE_BYTES) ||
                        matchesAt(source, i, FUNCTION_RESPONSE_UNDERSCORE_BYTES)
                    ) {
                        return true
                    }
                }
            } else if (b == bracketByte) {
                if (matchesAt(source, i, STUDIO_WAIT_BYTES) || matchesAt(source, i, UPSTREAM_ERROR_BYTES)) return true
            }
            i++
        }
        return false
    }

    private fun matchesAt(source: ByteArray, offset: Int, target: ByteArray): Boolean {
        if (offset + target.size > source.size) return false
        val lastIdx = target.size - 1
        if (source[offset + lastIdx] != target[lastIdx]) return false
        for (j in 1 until lastIdx) {
            if (source[offset + j] != target[j]) return false
        }
        return true
    }

    private fun isSyntheticErrorText(text: String): Boolean =
        text.contains("[Studio] 正在等待模型响应") ||
            text.contains("[上游返回错误") ||
            text.contains("[上游连接异常") ||
            text.contains("[上游响应格式异常") ||
            text.contains("[Studio 协议适配异常") ||
            text.contains("[Studio 代理内部异常")

    internal fun forceSanitizeOfficialRequestBody(rawBody: ByteArray): ByteArray =
        sanitizeOfficialRequestBody(rawBody, forceSanitize = true)

    internal fun sanitizeOfficialRequestBody(rawBody: ByteArray, forceSanitize: Boolean = false): ByteArray {
        if (rawBody.isEmpty()) return rawBody
        if (!forceSanitize && !containsAnySanitizeTriggerBytes(rawBody)) {
            return rawBody
        }
        val text = rawBody.decodeToString()
        return try {
            val root = OfficialPassthroughJson.catalog.parseToJsonElement(text) as? JsonObject ?: return rawBody
            val requestObj = root["request"] as? JsonObject
            val targetContainer = requestObj ?: root
            val contents = targetContainer["contents"] as? JsonArray ?: return rawBody
            var modified = false

            data class ProcessedMessage(val role: String, val parts: List<JsonObject>)
            val processedMessages = mutableListOf<ProcessedMessage>()

            for (msgElement in contents) {
                val msg = msgElement as? JsonObject ?: continue
                val rawRole = msg["role"]?.jsonPrimitive?.contentOrNull?.lowercase() ?: "user"
                val parts = msg["parts"] as? JsonArray ?: continue
                var effectiveRole = rawRole

                val cleanedParts = mutableListOf<JsonObject>()
                for (partElement in parts) {
                    val part = partElement as? JsonObject ?: continue
                    val isThought = part["thought"]?.jsonPrimitive?.booleanOrNull == true
                    val hasSignature = !part["thoughtSignature"]?.jsonPrimitive?.contentOrNull.isNullOrBlank() ||
                            !part["thought_signature"]?.jsonPrimitive?.contentOrNull.isNullOrBlank()
                    val textContent = part["text"]?.jsonPrimitive?.contentOrNull

                    if (rawRole != "user" && textContent != null && isSyntheticErrorText(textContent)) {
                        modified = true
                        continue
                    }
                    if (isThought && !hasSignature) {
                        modified = true
                        continue
                    }
                    if (!isThought && hasSignature && part.containsKey("text")) {
                        modified = true
                        cleanedParts.add(JsonObject(part.filterKeys { it != "thoughtSignature" && it != "thought_signature" }))
                        continue
                    }

                    // 检查 functionCall / function_call
                    val fnCall = (part["functionCall"] ?: part["function_call"]) as? JsonObject
                    if (fnCall != null) {
                        if (!hasSignature || forceSanitize) {
                            modified = true
                            val name = fnCall["name"]?.jsonPrimitive?.contentOrNull ?: "tool"
                            val args = fnCall["args"] ?: fnCall["arguments"]
                            val argsStr = args?.toString() ?: "{}"
                            cleanedParts.add(buildJsonObject {
                                put("text", "\n\n[工具调用: $name]\n参数: $argsStr\n\n")
                            })
                            continue
                        }
                    }

                    // 检查 functionResponse / function_response
                    val fnResp = (part["functionResponse"] ?: part["function_response"]) as? JsonObject
                    if (fnResp != null) {
                        modified = true
                        val name = fnResp["name"]?.jsonPrimitive?.contentOrNull ?: "tool"
                        val resp = fnResp["response"] ?: fnResp["content"]
                        val respObj = resp as? JsonObject
                        val respContent = respObj?.get("output")?.jsonPrimitive?.contentOrNull
                            ?: respObj?.get("content")?.jsonPrimitive?.contentOrNull
                            ?: resp?.toString()
                            ?: "{}"
                        cleanedParts.add(buildJsonObject {
                            put("text", "\n\n[工具执行结果: $name]\n$respContent\n\n")
                        })
                        effectiveRole = "user"
                        continue
                    }

                    // 纯空白或空文本块过滤
                    if (textContent != null && textContent.isBlank() && parts.size > 1) {
                        modified = true
                        continue
                    }

                    cleanedParts.add(part)
                }

                if (effectiveRole == "function" || effectiveRole == "tool") {
                    effectiveRole = "user"
                    modified = true
                }

                val finalParts = if (cleanedParts.isEmpty()) {
                    modified = true
                    listOf(buildJsonObject { put("text", "") })
                } else {
                    cleanedParts
                }
                processedMessages.add(ProcessedMessage(effectiveRole, finalParts))
            }

            // 第二阶段：严格角色交替与同角色合并 (Turn Normalization)
            val normalizedContents = mutableListOf<JsonObject>()
            for (msg in processedMessages) {
                if (normalizedContents.isEmpty()) {
                    normalizedContents.add(buildJsonObject {
                        put("role", msg.role)
                        put("parts", JsonArray(msg.parts))
                    })
                } else {
                    val prev = normalizedContents.last()
                    val prevRole = prev["role"]?.jsonPrimitive?.contentOrNull ?: "user"
                    if (prevRole == msg.role) {
                        modified = true
                        val prevParts = (prev["parts"] as? JsonArray).orEmpty()
                        val mergedParts = prevParts + msg.parts
                        normalizedContents[normalizedContents.lastIndex] = buildJsonObject {
                            put("role", prevRole)
                            put("parts", JsonArray(mergedParts))
                        }
                    } else {
                        normalizedContents.add(buildJsonObject {
                            put("role", msg.role)
                            put("parts", JsonArray(msg.parts))
                        })
                    }
                }
            }

            if (modified || normalizedContents.size != contents.size) {
                val newTargetContainer = JsonObject(targetContainer.toMutableMap().apply {
                    put("contents", JsonArray(normalizedContents))
                })
                val newRoot = if (requestObj != null) {
                    JsonObject(root.toMutableMap().apply {
                        put("request", newTargetContainer)
                    })
                } else {
                    newTargetContainer
                }
                OfficialPassthroughJson.catalog.encodeToString(JsonObject.serializer(), newRoot).encodeToByteArray()
            } else {
                rawBody
            }
        } catch (t: Throwable) {
            AppLog.d("Proxy/Sanitizer") { "官方请求体清洗跳过（解析异常）: ${t.message}" }
            rawBody
        }
    }

    private fun copyRequestHeaders(call: ApplicationCall, builder: HttpRequestBuilder) {
        call.request.headers.forEach { name, values ->
            if (!OfficialPassthroughHttpSupport.isInternalHeader(name)) {
                values.forEach { value -> builder.header(name, value) }
            }
        }
    }
}

private const val REDACTED_HEADER_VALUE = "<redacted>"

private val SENSITIVE_DEBUG_HEADERS = setOf(
    "authorization",
    "proxy-authorization",
    "cookie",
    "set-cookie",
    "x-api-key",
    "api-key",
    "x-goog-api-key",
    "anthropic-api-key"
)

internal fun sanitizeDebugHeaders(headers: Headers): Map<String, String> {
    val map = LinkedHashMap<String, String>()
    headers.forEach { key, values ->
        map[key] = if (key.lowercase() in SENSITIVE_DEBUG_HEADERS) {
            REDACTED_HEADER_VALUE
        } else {
            values.joinToString(", ")
        }
    }
    return map
}

internal fun extractRequestHeaders(call: ApplicationCall): Map<String, String> =
    sanitizeDebugHeaders(call.request.headers)

internal fun extractResponseHeaders(headers: Headers): Map<String, String> =
    sanitizeDebugHeaders(headers)

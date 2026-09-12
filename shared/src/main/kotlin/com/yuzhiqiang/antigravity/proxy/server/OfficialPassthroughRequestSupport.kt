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
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

internal object OfficialPassthroughRequestSupport {
    fun debugBody(rawBody: ByteArray, isDebug: Boolean): String? {
        return if (isDebug && rawBody.isNotEmpty()) rawBody.decodeToString() else null
    }

    fun applyRequest(
        builder: HttpRequestBuilder,
        call: ApplicationCall,
        rawBody: ByteArray,
        overrideAccessToken: String? = null
    ) {
        val sanitizedBody = sanitizeOfficialRequestBody(rawBody)
        builder.method = call.request.httpMethod
        builder.header(HttpHeaders.AcceptEncoding, "identity")
        if (sanitizedBody.isNotEmpty() && builder.method != HttpMethod.Head) {
            builder.contentType(
                call.request.headers[HttpHeaders.ContentType]
                    ?.let { runCatching { ContentType.parse(it) }.getOrNull() }
                    ?: ContentType.Application.Json
            )
            builder.setBody(sanitizedBody)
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

    internal fun containsAsciiBytes(source: ByteArray, target: ByteArray): Boolean {
        if (source.size < target.size) return false
        val maxIndex = source.size - target.size
        val first = target[0]
        for (i in 0..maxIndex) {
            if (source[i] == first) {
                var match = true
                for (j in 1 until target.size) {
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

    internal fun sanitizeOfficialRequestBody(rawBody: ByteArray): ByteArray {
        if (rawBody.isEmpty()) return rawBody
        if (!containsAsciiBytes(rawBody, THOUGHT_BYTES) && !containsAsciiBytes(rawBody, STUDIO_WAIT_BYTES)) {
            return rawBody
        }
        val text = rawBody.decodeToString()
        return try {
            val root = OfficialPassthroughJson.catalog.parseToJsonElement(text) as? JsonObject ?: return rawBody
            val contents = root["contents"] as? JsonArray ?: return rawBody
            var modified = false
            val newContents = contents.map { msgElement ->
                val msg = msgElement as? JsonObject ?: return@map msgElement
                val role = msg["role"]?.jsonPrimitive?.contentOrNull
                val parts = msg["parts"] as? JsonArray ?: return@map msgElement
                if (role != "model") return@map msgElement

                val cleanedParts = mutableListOf<JsonObject>()
                for (partElement in parts) {
                    val part = partElement as? JsonObject ?: continue
                    val isThought = part["thought"]?.jsonPrimitive?.booleanOrNull == true
                    val hasSignature = !part["thoughtSignature"]?.jsonPrimitive?.contentOrNull.isNullOrBlank() ||
                            !part["thought_signature"]?.jsonPrimitive?.contentOrNull.isNullOrBlank()
                    val textContent = part["text"]?.jsonPrimitive?.contentOrNull.orEmpty()

                    if (textContent.contains("[Studio] 正在等待模型响应")) {
                        modified = true
                        continue
                    }
                    if (isThought && !hasSignature) {
                        modified = true
                        continue
                    }
                    if (!isThought && hasSignature) {
                        modified = true
                        cleanedParts.add(JsonObject(part.filterKeys { it != "thoughtSignature" && it != "thought_signature" }))
                    } else {
                        cleanedParts.add(part)
                    }
                }

                if (cleanedParts.size != parts.size || modified) {
                    val finalParts = if (cleanedParts.isEmpty()) {
                        buildJsonArray { add(buildJsonObject { put("text", "") }) }
                    } else {
                        JsonArray(cleanedParts)
                    }
                    JsonObject(msg.toMutableMap().apply { put("parts", finalParts) })
                } else {
                    msg
                }
            }
            if (modified) {
                val newRoot = JsonObject(root.toMutableMap().apply {
                    put("contents", JsonArray(newContents))
                })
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

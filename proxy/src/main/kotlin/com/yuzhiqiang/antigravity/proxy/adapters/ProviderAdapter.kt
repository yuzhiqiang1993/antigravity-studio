package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.core.buffer.ByteArrayPool
import com.yuzhiqiang.antigravity.domain.model.ParameterOverrides
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.domain.model.DiscoveredModelInfo
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.proxy.server.ProxySecurityInterceptor
import com.yuzhiqiang.antigravity.proxy.server.monotonicTimeMs
import io.ktor.client.*
import io.ktor.client.call.body
import io.ktor.client.plugins.HttpRequestTimeoutException
import io.ktor.client.plugins.timeout
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.client.statement.HttpResponse
import io.ktor.http.HttpHeaders
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readAvailable
import io.ktor.utils.io.readLine
import kotlinx.coroutines.flow.Flow
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import java.io.ByteArrayOutputStream
import java.net.SocketTimeoutException

interface ProviderAdapter {
    /** 模型目录解析结果；rawBody 只用于调试查看，不参与业务配置持久化。 */
    data class ModelCatalogResult(
        val models: List<DiscoveredModelInfo> = emptyList(),
        val rawBody: String? = null,
        val errorMessage: String? = null
    )

    suspend fun sendStream(
        provider: Provider,
        request: NeutralChatRequest,
        clockMs: () -> Long = ::monotonicTimeMs,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ): Flow<ObservedChunk>

    fun preconvertOrValidate(
        provider: Provider,
        request: NeutralChatRequest,
        diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector? = null
    ) {
    }

    suspend fun fetchModels(provider: Provider): List<String>
    suspend fun fetchDiscoveredModels(provider: Provider): List<DiscoveredModelInfo> {
        return fetchModels(provider).map { DiscoveredModelInfo(id = it) }
    }

    /** 获取模型目录及原始响应；具体适配器应覆写此方法以避免重复请求。 */
    suspend fun fetchModelCatalog(provider: Provider): ModelCatalogResult {
        return ModelCatalogResult(models = fetchDiscoveredModels(provider))
    }

    companion object {
        /** 针对长思考推理模型与大 Prompt Prefill，默认最小请求超时保底为 600 秒（10 分钟）。 */
        const val DEFAULT_MINIMUM_REQUEST_TIMEOUT_MS: Long = 600_000L

        /** Provider 与官方请求统一复用全局 StudioHttpClientFactory 网关连接池。 */
        val sharedHttpClient: HttpClient
            get() = StudioHttpClientFactory.gatewayClient


        fun officialClientFor(url: String): HttpClient {
            return StudioHttpClientFactory.gatewayClient
        }

        /**
         * 按 agy precedence 依次应用协议鉴权、Provider headers、headerOverrides。
         * 每层先移除同名 header，保证后层自定义值覆盖前层且不会重复发送。
         */
        fun applyHeaders(
            builder: HttpRequestBuilder,
            provider: Provider,
            authHeaders: Map<String, String> = emptyMap()
        ) {
            fun putSingleHeader(name: String, value: String) {
                builder.headers.remove(name)
                builder.header(name, value)
            }
            authHeaders.forEach { (name, value) -> putSingleHeader(name, value) }
            provider.headers?.forEach { (name, value) -> putSingleHeader(name, value) }
            provider.headerOverrides?.forEach { (name, value) -> putSingleHeader(name, value) }
            putSingleHeader(ProxySecurityInterceptor.PROXY_HOP_HEADER, "1")
        }

        /** 为每个请求应用 Provider 的连接、整体请求和流式空闲超时。 */
        fun applyTimeouts(
            builder: HttpRequestBuilder,
            provider: Provider,
            streaming: Boolean,
            minimumRequestTimeoutMs: Long = DEFAULT_MINIMUM_REQUEST_TIMEOUT_MS
        ) {
            val requestTimeoutMs = maxOf(provider.requestTimeoutMs, minimumRequestTimeoutMs)
            val connectTimeoutMs = maxOf(provider.connectTimeoutMs, 30_000L)
            builder.timeout {
                connectTimeoutMillis = connectTimeoutMs.takeIf { it > 0L }
                requestTimeoutMillis = if (streaming) {
                    io.ktor.client.plugins.HttpTimeoutConfig.INFINITE_TIMEOUT_MS
                } else {
                    requestTimeoutMs.takeIf { it > 0L }
                }
                socketTimeoutMillis = if (streaming) {
                    maxOf(provider.streamIdleTimeoutMs, minimumRequestTimeoutMs).takeIf { it > 0L }
                } else {
                    null
                }
            }
        }

        /**
         * 流式请求整体传输不限总时长，由连接超时与 socketTimeoutMillis（帧间空闲超时）分层保障；
         * 避免长文本与大模型深度思考被全局计时器误杀。
         */
        suspend fun <T> executeStreamingWithTimeout(
            provider: Provider,
            minimumRequestTimeoutMs: Long = DEFAULT_MINIMUM_REQUEST_TIMEOUT_MS,
            block: suspend () -> T
        ): T {
            return block()
        }

        /** 将已由路由层清理的 extra_body 合并到协议请求顶层，禁止覆盖受控字段。 */
        fun mergeSafeExtraBody(
            base: JsonObject,
            request: NeutralChatRequest
        ): JsonObject {
            if (request.extraBody.isEmpty()) return base
            val merged = base.toMutableMap()
            request.extraBody.forEach { (key, value) ->
                if (key.lowercase() !in ParameterOverrides.CONTROLLED_EXTRA_BODY_KEYS) {
                    merged[key] = mergeJsonElement(merged[key], value)
                }
            }
            return JsonObject(merged)
        }

        fun upstreamFailureStatus(error: Throwable): Int {
            return when (error) {
                is HttpRequestTimeoutException,
                is SocketTimeoutException,
                is kotlinx.coroutines.TimeoutCancellationException -> 504

                else -> {
                    if (error.message?.contains("timed out", ignoreCase = true) == true ||
                        error.message?.contains("timeout", ignoreCase = true) == true
                    ) {
                        504
                    } else {
                        502
                    }
                }
            }
        }

        /** CPA/独立代理要求显式 client_version=1。支持回环 8317 端口、cpa 预设与 URL 特征自动识别。 */
        fun appendCpaCatalogVersion(url: String, provider: Provider? = null): String =
            UrlUtils.appendCpaCatalogVersion(url, provider)

        fun isCpaCatalogUrl(url: String, provider: Provider? = null): Boolean =
            UrlUtils.isCpaCatalogUrl(url, provider)

        private val eventSequence = java.util.concurrent.atomic.AtomicLong(0L)

        data class ObservedSseEvent(val data: String, val observedAtMs: Long, val eventId: Long = 0L)

        /** 字符串入口保留给不需要计时的协议读取方。 */
        suspend fun readSseDataEvent(channel: ByteReadChannel): Result<String?> =
            readObservedSseDataEvent(channel).map { it?.data }

        /** 完整帧读取后、JSON 解析前采一次时间，多行 data 与同帧多个 chunk 共用该时刻和事件标识。 */
        suspend fun readObservedSseDataEvent(
            channel: ByteReadChannel,
            clockMs: () -> Long = ::monotonicTimeMs
        ): Result<ObservedSseEvent?> {
            var singleLineData: String? = null
            var multiLines: java.lang.StringBuilder? = null
            var firstLine = true

            while (!channel.isClosedForRead) {
                val rawLine = channel.readLine() ?: break
                val line = if (firstLine) rawLine.removePrefix("\uFEFF") else rawLine
                firstLine = false

                if (line.trim().isEmpty()) {
                    if (singleLineData == null && multiLines == null) continue
                    val data = if (multiLines != null) multiLines.toString() else singleLineData.orEmpty()
                    singleLineData = null
                    multiLines = null
                    if (data.isBlank()) continue
                    return Result.success(ObservedSseEvent(data, clockMs(), eventSequence.incrementAndGet()))
                }

                val trimmed = line.trimEnd()
                if (trimmed.startsWith(":")) continue
                if (trimmed.startsWith("data:")) {
                    val content = trimmed.removePrefix("data:").removePrefix(" ")
                    val currentLength = (multiLines?.length ?: 0) + (singleLineData?.length ?: 0)
                    if (currentLength + content.length > MAX_SSE_EVENT_CHARS) {
                        return Result.failure(IllegalStateException("SSE 数据帧超出单事件最大字符限制 ($MAX_SSE_EVENT_CHARS)"))
                    }
                    if (singleLineData == null && multiLines == null) {
                        singleLineData = content
                    } else {
                        if (multiLines == null) {
                            multiLines = java.lang.StringBuilder((singleLineData?.length ?: 0) + content.length + 2)
                            if (singleLineData != null) multiLines.append(singleLineData)
                            singleLineData = null
                        }
                        if (multiLines.isNotEmpty()) multiLines.append('\n')
                        multiLines.append(content)
                    }
                    continue
                }
                if (trimmed.startsWith("event:") || trimmed.startsWith("id:") || trimmed.startsWith("retry:")) {
                    continue
                }
                // 未知行/非标准字段容错跳过，避免中断长流
                continue
            }

            val data = if (multiLines != null) multiLines.toString() else singleLineData
            return Result.success(data?.takeIf { it.isNotBlank() }?.let { ObservedSseEvent(it, clockMs(), eventSequence.incrementAndGet()) })
        }

        const val MAX_SSE_EVENT_CHARS = 16 * 1024 * 1024 // 16 MiB
        const val MAX_RESPONSE_BODY_BYTES = 64 * 1024 * 1024L // 64 MiB

        /** 读取上游响应文本内容。 */
        suspend fun readResponseBodyText(
            response: HttpResponse,
            maxBytes: Long = MAX_RESPONSE_BODY_BYTES
        ): Result<String> {
            return readResponseBodyBytes(response, maxBytes).map { bytes ->
                bytes.toString(Charsets.UTF_8)
            }
        }

        suspend fun readLimitedResponseText(
            response: HttpResponse,
            maxBytes: Long = MAX_RESPONSE_BODY_BYTES
        ): Result<String> = readResponseBodyText(response, maxBytes)

        /** 读取上游二进制响应，供透传或解析使用。 */
        suspend fun readResponseBodyBytes(
            response: HttpResponse,
            maxBytes: Long = MAX_RESPONSE_BODY_BYTES
        ): Result<ByteArray> {
            return try {
                val contentLength = response.headers[HttpHeaders.ContentLength]?.toLongOrNull()
                if (contentLength != null && contentLength > maxBytes) {
                    return Result.failure(
                        IllegalStateException("Response body exceeds 64 MiB limit: $contentLength bytes")
                    )
                }
                val channel: ByteReadChannel = response.body()
                val output = if (contentLength != null && contentLength > 0L) {
                    ByteArrayOutputStream(minOf(contentLength, maxBytes).toInt())
                } else {
                    ByteArrayOutputStream()
                }
                ByteArrayPool.useBuffer(16 * 1024) { buffer ->
                    var totalBytes = 0L
                    while (true) {
                        val read = channel.readAvailable(buffer)
                        if (read < 0) break
                        if (read == 0) continue
                        totalBytes += read
                        if (totalBytes > maxBytes) {
                            return Result.failure(
                                IllegalStateException("Response body exceeded 64 MiB limit")
                            )
                        }
                        output.write(buffer, 0, read)
                    }
                }
                channel.closedCause?.let { cause ->
                    if (cause is kotlinx.coroutines.CancellationException) throw cause
                    return Result.failure(cause)
                }
                Result.success(output.toByteArray())
            } catch (error: kotlinx.coroutines.CancellationException) {
                throw error
            } catch (error: Exception) {
                Result.failure(error)
            }
        }


        private fun mergeJsonElement(parent: JsonElement?, child: JsonElement): JsonElement {
            if (parent !is JsonObject || child !is JsonObject) return child
            val merged = parent.toMutableMap()
            child.forEach { (key, value) ->
                merged[key] = mergeJsonElement(merged[key], value)
            }
            return JsonObject(merged)
        }
    }
}

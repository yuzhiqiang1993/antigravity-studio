package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.service.resolveActivityIdentity
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.proxy.parser.AntigravityRequestParser
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.routing.RouteResolutionException
import com.yuzhiqiang.antigravity.proxy.routing.RouteResolver
import io.ktor.http.*
import io.ktor.server.application.*
import io.ktor.server.request.*
import io.ktor.server.response.*
import io.ktor.server.routing.*
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readAvailable
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.io.ByteArrayOutputStream

/**
 * 代理路由注册表：
 * 专职负责 Ktor 路由树声明、OPTIONS 处理、POST 路径规范化分发与并发限流 Semaphore 调度。
 */
class ProxyRouteRegistry(
    private val configRepository: ConfigRepository,
    private val actualPortProvider: () -> Int,
    accountPoolManager: AccountPoolManager? = null,
    messageFormatter: com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter = com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter.Default,
    externalFallbackEmailProvider: () -> String? = { null },
    private val modelRegistryPort: ModelRegistryPort,
    private val gatewayClientProvider: (com.yuzhiqiang.antigravity.domain.model.account.AccountInfo?) -> io.ktor.client.HttpClient = { com.yuzhiqiang.antigravity.network.StudioHttpClientFactory.gatewayClient }
) {
    private val generationSemaphore = Semaphore(64)
    private val controlPlaneSemaphore = Semaphore(32)

    private val officialForwarder = OfficialPassthroughForwarder(
        configRepository = configRepository,
        actualPortProvider = actualPortProvider,
        accountPoolManager = accountPoolManager,
        messageFormatter = messageFormatter,
        externalFallbackEmailProvider = externalFallbackEmailProvider,
        modelRegistryPort = modelRegistryPort,
        gatewayClientProvider = gatewayClientProvider
    )
    private val officialCatalogHandler = OfficialPassthroughCatalogHandler(
        configRepository = configRepository,
        actualPortProvider = actualPortProvider,
        modelRegistryPort = modelRegistryPort
    )
    private val byokHandler = ByokForwardHandler(configRepository)

    fun registerRoutes(routing: Routing, port: Int) {
        with(routing) {
            options("/{...}") {
                ProxySecurityInterceptor.applyCorsHeaders(call)
                call.respond(HttpStatusCode.OK)
            }

            post("/{...}") {
                val normalizedPath = normalizeProxyPath(call.request.path())
                val timing = RequestTiming()
                when {
                    isFixedGetPath(normalizedPath) -> respondMethodNotAllowed(call)
                    isOfficialCatalogFetchPath(normalizedPath) -> {
                        controlPlaneSemaphore.withPermit {
                            handleChatRequest(
                                call = call,
                                timing = timing
                            )
                        }
                    }

                    isGenerationPath(normalizedPath) -> {
                        val acquired = withTimeoutOrNull(120_000L) {
                            generationSemaphore.acquire()
                            true
                        } ?: false
                        if (!acquired) {
                            respondFailure(
                                call = call,
                                path = normalizedPath,
                                modelId = null,
                                timing = timing,
                                status = 504,
                                message = "生成请求并发通道繁忙，排队等待超时 (120s)，请稍后重试"
                            )
                        } else {
                            try {
                                handleChatRequest(
                                    call = call,
                                    timing = timing
                                )
                            } finally {
                                generationSemaphore.release()
                            }
                        }
                    }

                    else -> controlPlaneSemaphore.withPermit {
                        handlePassthroughRequest(
                            call = call,
                            timing = timing
                        )
                    }
                }
            }

            get("/{...}") {
                val timing = RequestTiming()
                val requestPath = call.request.path()
                if (requestPath == "/" || requestPath == "/health" || requestPath == "/healthz") {
                    if (requestPath == "/health" || requestPath == "/") {
                        call.respondText(
                            """{"status":"ok","product":"antigravity-studio","port":$port,"capabilities":{"models":true,"generate":true,"stream":true}}""",
                            ContentType.Application.Json
                        )
                    } else {
                        call.respondText(
                            """{"status":"ok","product":"antigravity-studio","port":$port}""",
                            ContentType.Application.Json
                        )
                    }
                    return@get
                }
                val normalizedPath = normalizeProxyPath(call.request.path())
                when (normalizedPath) {
                    "/v1/models", "/v1beta/models" -> {
                        controlPlaneSemaphore.withPermit {
                            respondModelCatalog(call, timing)
                        }
                    }

                    "/antigravity/official-catalog" -> {
                        controlPlaneSemaphore.withPermit { respondPureOfficialCatalog(call) }
                    }

                    else -> if (isGenerationPath(normalizedPath)) {
                        respondMethodNotAllowed(call)
                    } else {
                        controlPlaneSemaphore.withPermit {
                            handlePassthroughRequest(call, timing)
                        }
                    }
                }
            }

            delete("/{...}") {
                val timing = RequestTiming()
                controlPlaneSemaphore.withPermit {
                    handlePassthroughRequest(call, timing)
                }
            }

            put("/{...}") {
                val timing = RequestTiming()
                controlPlaneSemaphore.withPermit {
                    handlePassthroughRequest(call, timing)
                }
            }

            patch("/{...}") {
                val timing = RequestTiming()
                controlPlaneSemaphore.withPermit {
                    handlePassthroughRequest(call, timing)
                }
            }

            head("/{...}") {
                val timing = RequestTiming()
                val requestPath = call.request.path()
                if (requestPath == "/" || requestPath == "/health" || requestPath == "/healthz") {
                    call.respond(HttpStatusCode.OK)
                    return@head
                }
                controlPlaneSemaphore.withPermit {
                    handlePassthroughRequest(call, timing)
                }
            }
        }
    }

    private suspend fun handleChatRequest(
        call: ApplicationCall,
        timing: RequestTiming
    ) {
        val path = normalizeProxyPath(call.request.path())
        val config = configRepository.currentConfig
        val isDebug = config.isDebugMode
        val reqHeaders = if (isDebug) extractRequestHeaders(call) else null

        val rawBytes = readRequestBodyBytes(call).getOrElse { error ->
            val isPayloadTooLarge = error is PayloadTooLargeException || error.cause is PayloadTooLargeException
            val status = if (isPayloadTooLarge) HttpStatusCode.PayloadTooLarge else HttpStatusCode.BadRequest
            val message = error.message ?: "Failed to read request body"
            respondFailure(
                call,
                path = path,
                modelId = null,
                timing = timing,
                status = status.value,
                message = message,
                requestHeaders = reqHeaders,
                responseBody = if (isDebug) message else null
            )
            return
        }
        val pathModelId = extractPathModelId(path)
        val sniffedModelId = fastSniffModelId(rawBytes)
        val initialModelId = sniffedModelId ?: pathModelId

        // Fast-path 1: 双向快速嗅探命中官方模型，直接秒级透传，彻底跳过全量字符串解码与 JSON 解析
        if (!isOfficialCatalogFetchPath(path) && !initialModelId.isNullOrBlank() && !RouteResolver.isPotentialCustomModelId(config, initialModelId)) {
            officialForwarder.forwardOfficial(
                call = call,
                path = path,
                rawBody = rawBytes,
                modelId = initialModelId,
                timing = timing
            )
            return
        }

        val rawBody = rawBytes.toString(Charsets.UTF_8)

        if (isOfficialCatalogFetchPath(path)) {
            officialCatalogHandler.forwardOfficialCatalog(call, path, rawBody, timing)
            return
        }

        val requestRoot = AntigravityRequestParser.parseObject(rawBody).getOrElse { error ->
            val message = error.message ?: "Invalid request body"
            respondFailure(
                call,
                path,
                pathModelId,
                timing,
                400,
                message,
                requestHeaders = reqHeaders,
                requestBody = OfficialPassthroughRequestSupport.debugBody(rawBody, isDebug),
                responseBody = if (isDebug) message else null
            )
            return
        }
        val bodyModelResult = AntigravityRequestParser.extractModelId(requestRoot)
        val requestedModelId = bodyModelResult.getOrNull() ?: pathModelId

        if (requestedModelId.isNullOrBlank()) {
            respondFailure(
                call,
                path,
                null,
                timing,
                400,
                "Missing model ID in request",
                requestHeaders = reqHeaders,
                requestBody = OfficialPassthroughRequestSupport.debugBody(rawBody, isDebug),
                responseBody = if (isDebug) "Missing model ID in request" else null
            )
            return
        }

        if (RouteResolver.isPotentialCustomModelId(config, requestedModelId)) {
            val parsedRequest = AntigravityRequestParser.parse(
                root = requestRoot,
                fallbackOriginalModelId = requestedModelId
            )
            if (parsedRequest.isFailure) {
                val message = parsedRequest.exceptionOrNull()?.message ?: "Invalid request"
                respondFailure(
                    call,
                    path,
                    requestedModelId,
                    timing,
                    400,
                    message,
                    requestHeaders = reqHeaders,
                    requestBody = OfficialPassthroughRequestSupport.debugBody(rawBody, isDebug),
                    responseBody = if (isDebug) message else null
                )
                return
            }
            val request = parsedRequest.getOrThrow().copy(
                stream = isStreamRoute(path, rawBody, parsedRequest.getOrThrow().stream)
            )
            val routeResult = RouteResolver.resolve(config, request)
            if (routeResult.isFailure) {
                val error = routeResult.exceptionOrNull()
                val status = (error as? RouteResolutionException)?.statusCode ?: 404
                val message = error?.message ?: "Unable to resolve configured model"
                respondFailure(
                    call,
                    path,
                    requestedModelId,
                    timing,
                    status,
                    message,
                    requestHeaders = reqHeaders,
                    requestBody = OfficialPassthroughRequestSupport.debugBody(rawBody, isDebug),
                    responseBody = if (isDebug) message else null
                )
                return
            }
            byokHandler.forwardToByok(
                call,
                path,
                timing,
                routeResult.getOrThrow(),
                rawBody
            )
            return
        }

        officialForwarder.forwardOfficial(
            call,
            path,
            rawBytes,
            requestedModelId,
            timing
        )
    }

    private suspend fun handlePassthroughRequest(
        call: ApplicationCall,
        timing: RequestTiming
    ) {
        val path = normalizeProxyPath(call.request.path())
        val isDebug = configRepository.currentConfig.isDebugMode
        val reqHeaders = if (isDebug) extractRequestHeaders(call) else null

        val rawBody = if (call.request.httpMethod == HttpMethod.Head) {
            ByteArray(0)
        } else {
            val body = readRequestBodyBytes(call).getOrElse { error ->
                val isPayloadTooLarge = error is PayloadTooLargeException || error.cause is PayloadTooLargeException
                val status = if (isPayloadTooLarge) HttpStatusCode.PayloadTooLarge else HttpStatusCode.BadRequest
                val message = error.message ?: "Failed to read request body"
                respondFailure(
                    call,
                    path = path,
                    modelId = null,
                    timing = timing,
                    status = status.value,
                    message = message,
                    method = call.request.httpMethod.value,
                    requestHeaders = reqHeaders,
                    responseBody = if (isDebug) message else null
                )
                return
            }
            body
        }

        officialForwarder.forwardOfficial(
            call = call,
            path = path,
            rawBody = rawBody,
            modelId = null,
            timing = timing
        )
    }

    suspend fun respondMethodNotAllowed(call: ApplicationCall) {
        respondError(call, HttpStatusCode.MethodNotAllowed, "Method not allowed for this route", "method_not_allowed")
    }

    suspend fun respondError(
        call: ApplicationCall,
        status: HttpStatusCode,
        message: String,
        category: String = errorCategory(status.value, message)
    ) {
        call.respondText(
            buildJsonObject {
                put("error", buildJsonObject {
                    put("code", status.value)
                    put("category", category)
                    put("message", message)
                })
            }.toString(),
            ContentType.Application.Json,
            status
        )
    }

    private fun errorCategory(statusCode: Int, message: String): String {
        return when {
            message.contains("stream", ignoreCase = true) || message.contains("SSE", ignoreCase = true) ||
                    message.contains(
                        "tool arguments",
                        ignoreCase = true
                    ) || message.contains("流") -> "stream_interrupted"

            message.contains("unsupported", ignoreCase = true) || message.contains("不支持") -> "unsupported_feature"
            statusCode == 400 -> "invalid_request"
            statusCode == 401 || statusCode == 403 -> "authentication"
            statusCode == 404 -> "model_not_found"
            statusCode == 408 || statusCode == 504 -> "timeout"
            statusCode == 413 -> "payload_too_large"
            statusCode == 422 -> "unsupported_feature"
            statusCode == 429 -> "rate_limit"
            statusCode in 500..599 -> "upstream_server_error"
            else -> "internal"
        }
    }

    private suspend fun respondModelCatalog(
        call: ApplicationCall,
        timing: RequestTiming
    ) {
        val path = call.request.path().ifBlank { "/v1beta/models" }
        val config = configRepository.currentConfig
        val localCatalog = buildJsonObject { put("models", JsonArray(emptyList())) }
        val responseJson = CatalogInjector.injectCustomModels(
            CatalogInjector.applyOfficialCompressionPolicies(localCatalog, config.compressionPolicyAssignments),
            config,
            includeTiered = false
        )
        var responseError: Throwable? = null
        try {
            call.respondText(responseJson.toString(), ContentType.Application.Json, HttpStatusCode.OK)
        } catch (error: Throwable) {
            responseError = error
            throw error
        } finally {
            if (config.collectNonChatLogs) {
                val isDebug = config.isDebugMode
                ActivityRecorder.record(
                    method = "GET",
                    path = path,
                    modelIdentity = null,
                    clientSource = ClientSourceDetector.detect(call),
                    providerName = "Studio Local Catalog",
                    statusCode = if (responseError == null) 200 else 500,
                    durationMs = timing.elapsedMs(),
                    isOfficialPassthrough = false,
                    timestamp = timing.wallTimeMs,
                    errorMessage = responseError?.let { "响应交付失败：${it.message ?: it::class.simpleName}" },
                    requestHeaders = if (isDebug) extractRequestHeaders(call) else null,
                    responseBody = if (isDebug) responseJson.toString() else null
                )
            }
        }
    }

    private suspend fun respondPureOfficialCatalog(call: ApplicationCall) {
        val cached = OfficialCatalogProbe.rawOfficialCatalogBody
        if (!cached.isNullOrBlank()) {
            call.respondText(cached, ContentType.Application.Json, HttpStatusCode.OK)
            return
        }
        respondError(
            call,
            HttpStatusCode.BadGateway,
            "未获取到官方原始模型目录（请先启动 Antigravity IDE 或 App）",
            "native_forwarding_failed"
        )
    }

    private suspend fun readRequestBodyBytes(call: ApplicationCall): Result<ByteArray> {
        return runCatchingCancellable {
            val contentLengthHeader = call.request.headers[HttpHeaders.ContentLength]
            val contentLength = if (contentLengthHeader != null) {
                contentLengthHeader.trim().toLongOrNull()
                    ?: throw IllegalArgumentException("Invalid Content-Length header: $contentLengthHeader")
            } else null
            readChannelToBytes(call.receiveChannel(), contentLength)
        }
    }

    fun isOfficialCatalogFetchPath(path: String): Boolean {
        val lower = path.lowercase()
        return lower.contains("fetchavailablemodels") ||
                lower.contains("getavailablemodels") ||
                lower.contains("listavailablemodels")
    }

    fun isGenerationPath(path: String): Boolean {
        val lower = path.lowercase()
        return lower.contains("generatecontent") ||
                lower.contains("streamgeneratecontent") ||
                lower.contains("/chat/completions") ||
                lower.contains("/messages") ||
                lower.contains("/responses") ||
                lower.contains("/completions")
    }

    fun isFixedGetPath(path: String): Boolean {
        return when (path) {
            "/", "/health", "/healthz", "/v1/models", "/v1beta/models", "/antigravity/official-catalog" -> true
            else -> false
        }
    }

    fun extractPathModelId(path: String): String? {
        return path.substringAfter("/models/", "")
            .substringBefore(":")
            .takeIf { it.isNotBlank() }
            ?.removePrefix("models/")
    }

    fun normalizeProxyPath(path: String): String {
        var normalized = path
        val paddingIndex = normalized.indexOf("/dummy_path_padding")
        if (paddingIndex >= 0) {
            val afterPadding = normalized.substring(paddingIndex + "/dummy_path_padding".length)
            normalized = afterPadding.ifBlank { "/" }
        }
        if (normalized.startsWith("/v1internal/")) {
            val rest = normalized.removePrefix("/v1internal/")
            val slashIndex = rest.indexOf('/')
            if (slashIndex > 0) {
                val segment = rest.substring(0, slashIndex)
                if (segment.all { it == 'x' || it.isLetterOrDigit() || it == '_' || it == '-' }) {
                    normalized = rest.substring(slashIndex)
                }
            } else {
                normalized = "/"
            }
        }
        return normalized.ifBlank { "/" }
    }

    private fun isStreamRoute(path: String, rawBody: String, bodyStream: Boolean): Boolean {
        return when {
            path.contains("streamGenerateContent") -> true
            path.contains("generateContent") -> false
            (path.contains("/chat/completions") || path.contains("/messages") || path.contains("/responses")) &&
                    !rawBody.contains("\"stream\"") -> false

            else -> bodyStream
        }
    }

    suspend fun respondFailure(
        call: ApplicationCall,
        path: String,
        modelId: String?,
        timing: RequestTiming,
        status: Int,
        message: String,
        method: String = "POST",
        clientSource: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null
    ) {
        var responseError: Throwable? = null
        try {
            respondError(call, HttpStatusCode.fromValue(status), message)
        } catch (error: Throwable) {
            responseError = error
            throw error
        } finally {
            ActivityRecorder.record(
                method = method,
                path = path,
                modelIdentity = modelId?.let {
                    ModelObservation(requestedModelId = it, catalogModelId = it).resolveActivityIdentity(modelRegistryPort.snapshot())
                },
                clientSource = clientSource ?: ClientSourceDetector.detect(call),
                providerName = null,
                statusCode = status,
                durationMs = timing.elapsedMs(),
                isOfficialPassthrough = false,
                timestamp = timing.wallTimeMs,
                errorMessage = responseError?.let { "$message；响应交付失败：${it.message ?: it::class.simpleName}" } ?: message,
                requestHeaders = requestHeaders,
                requestBody = requestBody,
                responseHeaders = responseHeaders,
                responseBody = responseBody
            )
        }
    }

    companion object {
        const val MAX_REQUEST_BODY_BYTES = 32 * 1024 * 1024L // 32 MiB
        const val MAX_PREALLOCATE_BYTES = MAX_REQUEST_BODY_BYTES // 32 MiB 精确预分配上限，消除 1MB~32MB 倍增扩容
        const val FAST_SNIFF_WINDOW_BYTES = 64 * 1024 // 64 KiB 首尾快速嗅探窗口
        private val FAST_MODEL_REGEX = Regex("""["'](?:model|requestedModel|requested_model|planModel|plan_model|modelId|model_id)["']\s*:\s*["']([^"']+)["']""")

        internal suspend fun readChannelToBytes(
            channel: ByteReadChannel,
            contentLength: Long?
        ): ByteArray {
            if (contentLength != null) {
                if (contentLength < 0L) {
                    throw IllegalArgumentException("Invalid negative Content-Length: $contentLength")
                }
                if (contentLength > MAX_REQUEST_BODY_BYTES) {
                    throw PayloadTooLargeException("Request body exceeds 32 MiB limit (Content-Length: $contentLength)")
                }
                if (contentLength <= MAX_PREALLOCATE_BYTES) {
                    val total = contentLength.toInt()
                    if (total == 0) {
                        return ByteArray(0)
                    }
                    val target = ByteArray(total)
                    var offset = 0
                    while (offset < total && !channel.isClosedForRead) {
                        val read = channel.readAvailable(target, offset, total - offset)
                        if (read <= 0) break
                        offset += read
                    }
                    if (!channel.isClosedForRead) {
                        val extraProbe = ByteArray(1)
                        val extra = channel.readAvailable(extraProbe, 0, 1)
                        if (extra > 0) {
                            var totalBytes = offset.toLong() + extra
                            if (totalBytes > MAX_REQUEST_BODY_BYTES) {
                                throw PayloadTooLargeException("Request body exceeds 32 MiB limit")
                            }
                            val output = ByteArrayOutputStream(total + 8192)
                            output.write(target, 0, offset)
                            output.write(extraProbe, 0, extra)
                            val buffer = ByteArray(65536)
                            while (!channel.isClosedForRead) {
                                val read = channel.readAvailable(buffer, 0, buffer.size)
                                if (read <= 0) break
                                totalBytes += read
                                if (totalBytes > MAX_REQUEST_BODY_BYTES) {
                                    throw PayloadTooLargeException("Request body exceeds 32 MiB limit")
                                }
                                output.write(buffer, 0, read)
                            }
                            return output.toByteArray()
                        }
                    }
                    return if (offset == total) target else target.copyOf(offset)
                }
            }

            val buffer = ByteArray(65536)
            var firstChunk: ByteArray? = null
            var firstChunkLen = 0
            var output: ByteArrayOutputStream? = null
            var totalBytes = 0L
            while (!channel.isClosedForRead) {
                val read = channel.readAvailable(buffer, 0, buffer.size)
                if (read <= 0) break
                totalBytes += read
                if (totalBytes > MAX_REQUEST_BODY_BYTES) {
                    throw PayloadTooLargeException("Request body exceeds 32 MiB limit")
                }
                if (output != null) {
                    output.write(buffer, 0, read)
                } else if (firstChunk == null) {
                    firstChunk = buffer.copyOf(read)
                    firstChunkLen = read
                } else {
                    val initialCap = maxOf(65536, (totalBytes * 2).toInt().coerceAtMost(MAX_REQUEST_BODY_BYTES.toInt()))
                    output = ByteArrayOutputStream(initialCap)
                    output.write(firstChunk, 0, firstChunkLen)
                    output.write(buffer, 0, read)
                }
            }
            return output?.toByteArray() ?: firstChunk ?: ByteArray(0)
        }

        fun fastSniffModelId(rawBytes: ByteArray): String? {
            if (rawBytes.isEmpty()) return null
            if (rawBytes.size <= FAST_SNIFF_WINDOW_BYTES) {
                return scanModelIdFromBytes(rawBytes, 0, rawBytes.size)
            }
            // 1. 优先扫描前 64 KiB 窗口（覆盖绝大多数标准请求与中长 System Prompt）
            scanModelIdFromBytes(rawBytes, 0, FAST_SNIFF_WINDOW_BYTES)?.let { return it }

            // 2. 快速嗅探尾部 64 KiB 窗口（覆盖超长 contents 在前、model 在最末的大报文）
            val tailStart = rawBytes.size - FAST_SNIFF_WINDOW_BYTES
            val tailScope = rawBytes.decodeToString(tailStart, rawBytes.size)
            for (match in FAST_MODEL_REGEX.findAll(tailScope)) {
                if (isTailRootLevel(tailScope, match.range.last + 1)) {
                    val candidate = match.groupValues[1].trim().removePrefix("models/")
                    if (candidate.isNotEmpty()) return candidate
                }
            }

            // 3. 兜底：零分配全报文单遍字节状态机扫描（覆盖 model 落入 64KB 之后、大报文中间深水区的场景）
            return scanModelIdFromBytes(rawBytes, 0, rawBytes.size)
        }

        fun fastSniffModelId(rawBody: String): String? {
            if (rawBody.isEmpty()) return null
            if (rawBody.length <= FAST_SNIFF_WINDOW_BYTES) {
                return scanModelIdFromChars(rawBody, 0, rawBody.length)
            }
            scanModelIdFromChars(rawBody, 0, FAST_SNIFF_WINDOW_BYTES)?.let { return it }

            val tailScope = rawBody.subSequence(rawBody.length - FAST_SNIFF_WINDOW_BYTES, rawBody.length)
            for (match in FAST_MODEL_REGEX.findAll(tailScope)) {
                if (isTailRootLevel(tailScope, match.range.last + 1)) {
                    val candidate = match.groupValues[1].trim().removePrefix("models/")
                    if (candidate.isNotEmpty()) return candidate
                }
            }
            return scanModelIdFromChars(rawBody, 0, rawBody.length)
        }

        private fun scanModelIdFromBytes(bytes: ByteArray, startIndex: Int, limitIndex: Int): String? {
            var braceDepth = 0
            var bracketDepth = 0
            var requestEnvelopeDepth = -1
            var i = startIndex
            val end = minOf(bytes.size, limitIndex)

            while (i < end) {
                val b = bytes[i].toInt()
                if (b == '"'.code || b == '\''.code) {
                    val quote = b
                    val strStart = i + 1
                    i++
                    while (i < end) {
                        val ch = bytes[i].toInt()
                        if (ch == '\\'.code) {
                            i += 2
                            continue
                        }
                        if (ch == quote) break
                        i++
                    }
                    if (i >= end) return null
                    val strEnd = i
                    i++ // skip closing quote

                    val isTargetDepth = bracketDepth == 0 &&
                            (braceDepth == 1 || (braceDepth == 2 && requestEnvelopeDepth == 2))
                    if (isTargetDepth) {
                        while (i < end && isJsonWhitespace(bytes[i].toInt())) {
                            i++
                        }
                        if (i < end && bytes[i].toInt() == ':'.code) {
                            i++ // skip ':'
                            val keyLen = strEnd - strStart
                            if (braceDepth == 1 && isRequestKeyBytes(bytes, strStart, keyLen)) {
                                while (i < end && isJsonWhitespace(bytes[i].toInt())) {
                                    i++
                                }
                                if (i < end && bytes[i].toInt() == '{'.code) {
                                    braceDepth++
                                    requestEnvelopeDepth = 2
                                    i++
                                }
                                continue
                            }
                            if (isModelKeyBytes(bytes, strStart, keyLen)) {
                                while (i < end && isJsonWhitespace(bytes[i].toInt())) {
                                    i++
                                }
                                if (i < end) {
                                    val valQuote = bytes[i].toInt()
                                    if (valQuote == '"'.code || valQuote == '\''.code) {
                                        val valStart = i + 1
                                        i++
                                        while (i < end) {
                                            val vc = bytes[i].toInt()
                                            if (vc == '\\'.code) {
                                                i += 2
                                                continue
                                            }
                                            if (vc == valQuote) break
                                            i++
                                        }
                                        if (i < end) {
                                            val rawModel = bytes.decodeToString(valStart, i).trim().removePrefix("models/")
                                            if (rawModel.isNotEmpty()) {
                                                return rawModel
                                            }
                                            i++
                                        }
                                    }
                                }
                            }
                        }
                    }
                    continue
                }

                when (b) {
                    '{'.code -> braceDepth++
                    '}'.code -> {
                        if (braceDepth > 0) braceDepth--
                        if (braceDepth < requestEnvelopeDepth) {
                            requestEnvelopeDepth = -1
                        }
                    }
                    '['.code -> bracketDepth++
                    ']'.code -> if (bracketDepth > 0) bracketDepth--
                }
                i++
            }
            return null
        }

        private fun scanModelIdFromChars(chars: CharSequence, startIndex: Int, limitIndex: Int): String? {
            var braceDepth = 0
            var bracketDepth = 0
            var requestEnvelopeDepth = -1
            var i = startIndex
            val end = minOf(chars.length, limitIndex)

            while (i < end) {
                val c = chars[i]
                if (c == '"' || c == '\'') {
                    val quote = c
                    val strStart = i + 1
                    i++
                    while (i < end) {
                        val ch = chars[i]
                        if (ch == '\\') {
                            i += 2
                            continue
                        }
                        if (ch == quote) break
                        i++
                    }
                    if (i >= end) return null
                    val strEnd = i
                    i++

                    val isTargetDepth = bracketDepth == 0 &&
                            (braceDepth == 1 || (braceDepth == 2 && requestEnvelopeDepth == 2))
                    if (isTargetDepth) {
                        while (i < end && isJsonWhitespace(chars[i].code)) {
                            i++
                        }
                        if (i < end && chars[i] == ':') {
                            i++
                            val keyLen = strEnd - strStart
                            if (braceDepth == 1 && isRequestKeyChars(chars, strStart, keyLen)) {
                                while (i < end && isJsonWhitespace(chars[i].code)) {
                                    i++
                                }
                                if (i < end && chars[i] == '{') {
                                    braceDepth++
                                    requestEnvelopeDepth = 2
                                    i++
                                }
                                continue
                            }
                            if (isModelKeyChars(chars, strStart, keyLen)) {
                                while (i < end && isJsonWhitespace(chars[i].code)) {
                                    i++
                                }
                                if (i < end) {
                                    val valQuote = chars[i]
                                    if (valQuote == '"' || valQuote == '\'') {
                                        val valStart = i + 1
                                        i++
                                        while (i < end) {
                                            val vc = chars[i]
                                            if (vc == '\\') {
                                                i += 2
                                                continue
                                            }
                                            if (vc == valQuote) break
                                            i++
                                        }
                                        if (i < end) {
                                            val rawModel = chars.subSequence(valStart, i).toString().trim().removePrefix("models/")
                                            if (rawModel.isNotEmpty()) {
                                                return rawModel
                                            }
                                            i++
                                        }
                                    }
                                }
                            }
                        }
                    }
                    continue
                }

                when (c) {
                    '{' -> braceDepth++
                    '}' -> {
                        if (braceDepth > 0) braceDepth--
                        if (braceDepth < requestEnvelopeDepth) {
                            requestEnvelopeDepth = -1
                        }
                    }
                    '[' -> bracketDepth++
                    ']' -> if (bracketDepth > 0) bracketDepth--
                }
                i++
            }
            return null
        }

        private fun isJsonWhitespace(b: Int): Boolean =
            b == ' '.code || b == '\n'.code || b == '\r'.code || b == '\t'.code

        private fun isRequestKeyBytes(bytes: ByteArray, offset: Int, length: Int): Boolean =
            length == 7 && matchAscii(bytes, offset, "request")

        private fun isRequestKeyChars(chars: CharSequence, offset: Int, length: Int): Boolean =
            length == 7 && matchChars(chars, offset, "request")

        private fun isModelKeyBytes(bytes: ByteArray, offset: Int, length: Int): Boolean {
            return when (length) {
                5 -> matchAscii(bytes, offset, "model")
                7 -> matchAscii(bytes, offset, "modelId")
                8 -> matchAscii(bytes, offset, "model_id")
                9 -> matchAscii(bytes, offset, "planModel")
                10 -> matchAscii(bytes, offset, "plan_model")
                14 -> matchAscii(bytes, offset, "requestedModel")
                15 -> matchAscii(bytes, offset, "requested_model")
                else -> false
            }
        }

        private fun isModelKeyChars(chars: CharSequence, offset: Int, length: Int): Boolean {
            return when (length) {
                5 -> matchChars(chars, offset, "model")
                7 -> matchChars(chars, offset, "modelId")
                8 -> matchChars(chars, offset, "model_id")
                9 -> matchChars(chars, offset, "planModel")
                10 -> matchChars(chars, offset, "plan_model")
                14 -> matchChars(chars, offset, "requestedModel")
                15 -> matchChars(chars, offset, "requested_model")
                else -> false
            }
        }

        private fun matchAscii(bytes: ByteArray, offset: Int, target: String): Boolean {
            for (idx in 0 until target.length) {
                if (bytes[offset + idx].toInt() != target[idx].code) return false
            }
            return true
        }

        private fun matchChars(chars: CharSequence, offset: Int, target: String): Boolean {
            for (idx in 0 until target.length) {
                if (chars[offset + idx] != target[idx]) return false
            }
            return true
        }

        private fun isTailRootLevel(scope: CharSequence, afterIndex: Int): Boolean {
            var braceDepth = 0
            var bracketDepth = 0
            var inString = false
            var escape = false
            var quoteChar = '"'
            var rootClosed = false
            for (i in afterIndex until scope.length) {
                val c = scope[i]
                if (rootClosed) {
                    if (!isJsonWhitespace(c.code)) return false
                    continue
                }
                if (escape) {
                    escape = false
                    continue
                }
                if (c == '\\') {
                    escape = true
                    continue
                }
                if (inString) {
                    if (c == quoteChar) inString = false
                    continue
                }
                if (c == '"' || c == '\'') {
                    inString = true
                    quoteChar = c
                    continue
                }
                when (c) {
                    '{' -> braceDepth++
                    '}' -> {
                        braceDepth--
                        if (braceDepth == -1) {
                            if (bracketDepth != 0) return false
                            rootClosed = true
                        }
                    }
                    '[' -> bracketDepth++
                    ']' -> {
                        bracketDepth--
                        if (bracketDepth < 0) return false
                    }
                }
            }
            return rootClosed && braceDepth == -1 && bracketDepth == 0
        }
    }
}

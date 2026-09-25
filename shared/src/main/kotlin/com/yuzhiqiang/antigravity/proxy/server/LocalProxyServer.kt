package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.service.resolveActivityIdentity
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.proxy.parser.AntigravityRequestParser
import com.yuzhiqiang.antigravity.proxy.routing.RouteResolutionException
import com.yuzhiqiang.antigravity.proxy.routing.RouteResolver
import io.ktor.http.*
import io.ktor.server.application.*
import io.ktor.server.cio.*
import io.ktor.server.engine.*
import io.ktor.server.request.*
import io.ktor.server.response.*
import io.ktor.server.routing.*
import io.ktor.utils.io.readAvailable
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.io.ByteArrayOutputStream

class LocalProxyServer(
    private val configStore: ConfigStore,
    private val accountPoolManager: AccountPoolManager? = null
) {

    private var serverEngine: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>? = null
    private val lifecycleMutex = Mutex()

    private val _isRunning = MutableStateFlow(false)
    val isRunning: StateFlow<Boolean> = _isRunning.asStateFlow()

    private val _actualPort = MutableStateFlow(8321)
    val actualPort: StateFlow<Int> = _actualPort.asStateFlow()


    private val generationSemaphore = Semaphore(64)
    private val controlPlaneSemaphore = Semaphore(32)

    private val officialForwarder = OfficialPassthroughForwarder(
        configStore = configStore,
        actualPortProvider = { _actualPort.value },
        accountPoolManager = accountPoolManager
    )
    private val officialCatalogHandler = OfficialPassthroughCatalogHandler(
        configStore = configStore,
        actualPortProvider = { _actualPort.value }
    )
    private val byokHandler = ByokForwardHandler(configStore)

    suspend fun start(desiredPort: Int = configStore.currentConfig.proxyPort): Result<Int> = lifecycleMutex.withLock {
        if (_isRunning.value) return Result.success(_actualPort.value)

        if (desiredPort !in 1024..65535) {
            return Result.failure(IllegalArgumentException("代理端口必须位于 1024 - 65535 之间"))
        }

        // 在开始监听前完成有界预热，避免首个生成请求等待或错过 macOS 系统代理。
        withContext(Dispatchers.IO) {
            PlatformNetworkConfig.awaitSystemProxyPrewarm()
        }

        val maxPort = (desiredPort + 20).coerceAtMost(65535)
        var lastError: Exception? = null

        for (candidatePort in desiredPort..maxPort) {
            try {
                val server = buildServer(candidatePort)
                server.start(wait = false)
                persistActualPort(server, candidatePort)
                serverEngine = server
                _isRunning.value = true
                _actualPort.value = candidatePort
                com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.currentProxyPort = candidatePort
                // 启动成功后异步预热底层官方网关 HTTP/2 连接池，消除首包冷启动 TLS 延迟
                com.yuzhiqiang.antigravity.network.StudioHttpClientFactory.prewarmGatewayConnection()
                return Result.success(candidatePort)
            } catch (error: Exception) {
                lastError = error
                val isBindError = error is java.net.BindException ||
                        error.cause is java.net.BindException ||
                        error.message?.contains("Address already in use", ignoreCase = true) == true
                if (!isBindError) {
                    return Result.failure(error)
                }
            }
        }
        return Result.failure(lastError ?: IllegalStateException("No available port found near $desiredPort"))
    }

    private fun buildServer(port: Int): EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration> {
        return embeddedServer(CIO, host = "127.0.0.1", port = port) {
            intercept(ApplicationCallPipeline.Plugins) {
                val hostHeader = call.request.headers[HttpHeaders.Host]
                if (!isAllowedHost(hostHeader)) {
                    call.respond(HttpStatusCode.Forbidden, "Forbidden: Invalid Host header")
                    finish()
                    return@intercept
                }
                val originHeader = call.request.headers[HttpHeaders.Origin]
                if (originHeader != null && !isTrustedOrigin(originHeader)) {
                    call.respond(HttpStatusCode.Forbidden, "Forbidden: Untrusted Origin")
                    finish()
                    return@intercept
                }
                applyCorsHeaders(call)
            }
            routing {
                options("/{...}") {
                    applyCorsHeaders(call)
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
                            val acquired = kotlinx.coroutines.withTimeoutOrNull(120_000L) {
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
    }

    private fun persistActualPort(
        server: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>,
        actualPort: Int
    ) {
        if (configStore.currentConfig.proxyPort == actualPort) {
            return
        }
        try {
            configStore.saveConfig(configStore.currentConfig.copy(proxyPort = actualPort))
        } catch (error: Exception) {
            server.stop(1000, 2000)
            throw IllegalStateException("代理实际端口回写配置失败：${error.message ?: "未知错误"}", error)
        }
    }


    suspend fun stop() = lifecycleMutex.withLock {
        try {
            serverEngine?.stop(1000, 2000)
            serverEngine = null
            _isRunning.value = false
        } catch (_: Exception) {
            _isRunning.value = false
        }
    }

    private suspend fun handleChatRequest(
        call: ApplicationCall,
        timing: RequestTiming
    ) {
        val path = normalizeProxyPath(call.request.path())
        val clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call)
        val config = configStore.currentConfig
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
                clientSource = clientSource,
                requestHeaders = reqHeaders,
                responseBody = if (isDebug) message else null
            )
            return
        }
        val pathModelId = extractPathModelId(path)
        val sniffedModelId = if (rawBytes.size > 4096) {
            val head = rawBytes.decodeToString(0, 4096)
            val headId = fastSniffModelId(head)
            if (headId != null) {
                headId
            } else {
                val tail = rawBytes.decodeToString(rawBytes.size - 4096, rawBytes.size)
                fastSniffModelId(tail)
            }
        } else {
            fastSniffModelId(rawBytes.decodeToString())
        }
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

        // Fast-path 2: 即使双向截断未命中，在整包字符串上使用轻量正则检索模型 ID
        // 若判定为官方模型，直接转发，彻底避免 AntigravityRequestParser.parseObject 构建整棵 AST 树的巨大 CPU/GC 瓶颈
        val fastParsedModelId = initialModelId ?: FAST_MODEL_REGEX.find(rawBody)?.groupValues?.get(1)?.trim()?.removePrefix("models/")
        if (!fastParsedModelId.isNullOrBlank() && !RouteResolver.isPotentialCustomModelId(config, fastParsedModelId)) {
            officialForwarder.forwardOfficial(
                call = call,
                path = path,
                rawBody = rawBytes,
                modelId = fastParsedModelId,
                timing = timing
            )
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
                clientSource = clientSource,
                requestHeaders = reqHeaders,
                requestBody = if (isDebug) rawBody else null,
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
                clientSource = clientSource,
                requestHeaders = reqHeaders,
                requestBody = if (isDebug) rawBody else null,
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
                    clientSource = clientSource,
                    requestHeaders = reqHeaders,
                    requestBody = if (isDebug) rawBody else null,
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
                    clientSource = clientSource,
                    requestHeaders = reqHeaders,
                    requestBody = if (isDebug) rawBody else null,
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
        val clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call)
        val isDebug = configStore.currentConfig.isDebugMode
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
                    clientSource = clientSource,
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

    private suspend fun respondMethodNotAllowed(call: ApplicationCall) {
        respondError(call, HttpStatusCode.MethodNotAllowed, "Method not allowed for this route", "method_not_allowed")
    }

    private suspend fun respondError(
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
        val config = configStore.currentConfig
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
                    clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call),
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
            val contentLength = call.request.headers[HttpHeaders.ContentLength]?.toLongOrNull()
            if (contentLength != null && contentLength > MAX_REQUEST_BODY_BYTES) {
                throw PayloadTooLargeException("Request body exceeds 32 MiB limit (Content-Length: $contentLength)")
            }
            val channel = call.receiveChannel()
            if (contentLength != null && contentLength in 0L..MAX_PREALLOCATE_BYTES) {
                val total = contentLength.toInt()
                val target = ByteArray(total)
                var offset = 0
                while (offset < total && !channel.isClosedForRead) {
                    val read = channel.readAvailable(target, offset, total - offset)
                    if (read <= 0) break
                    offset += read
                }
                if (offset == total) target else target.copyOf(offset)
            } else {
                val initialCapacity = 65536
                val output = java.io.ByteArrayOutputStream(initialCapacity)
                val buffer = ByteArray(8192)
                var totalBytes = 0L
                while (!channel.isClosedForRead) {
                    val read = channel.readAvailable(buffer, 0, buffer.size)
                    if (read <= 0) break
                    totalBytes += read
                    if (totalBytes > MAX_REQUEST_BODY_BYTES) {
                        throw PayloadTooLargeException("Request body exceeds 32 MiB limit")
                    }
                    output.write(buffer, 0, read)
                }
                output.toByteArray()
            }
        }
    }

    private fun isOfficialCatalogFetchPath(path: String): Boolean {
        val lower = path.lowercase()
        return lower.contains("fetchavailablemodels") ||
                lower.contains("getavailablemodels") ||
                lower.contains("listavailablemodels")
    }

    private fun isGenerationPath(path: String): Boolean {
        val lower = path.lowercase()
        return lower.contains("generatecontent") ||
                lower.contains("streamgeneratecontent") ||
                lower.contains("/chat/completions") ||
                lower.contains("/messages") ||
                lower.contains("/responses") ||
                lower.contains("/completions")
    }

    private fun isFixedGetPath(path: String): Boolean {
        return when (path) {
            "/", "/health", "/healthz", "/v1/models", "/v1beta/models", "/antigravity/official-catalog" -> true
            else -> false
        }
    }

    private fun extractPathModelId(path: String): String? {
        return path.substringAfter("/models/", "")
            .substringBefore(":")
            .takeIf { it.isNotBlank() }
            ?.removePrefix("models/")
    }

    private fun normalizeProxyPath(path: String): String {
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

    private suspend fun respondFailure(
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
                    ModelObservation(requestedModelId = it, catalogModelId = it).resolveActivityIdentity()
                },
                clientSource = clientSource,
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
        const val MAX_PREALLOCATE_BYTES = 1024 * 1024L // 1 MiB 预分配安全阈值
        private val FAST_MODEL_REGEX = Regex("""["'](?:model|requestedModel|requested_model|planModel|plan_model|modelId|model_id)["']\s*:\s*["']([^"']+)["']""")

        internal fun fastSniffModelId(rawBody: String): String? {
            if (rawBody.isEmpty()) return null
            val headScope = if (rawBody.length > 4096) rawBody.subSequence(0, 4096) else rawBody
            for (match in FAST_MODEL_REGEX.findAll(headScope)) {
                if (isHeadRootLevel(headScope, match.range.first)) {
                    return match.groupValues[1].trim().removePrefix("models/")
                }
            }

            // 头部未命中且长度超过 4096 时，快速嗅探尾部 4096 字符（覆盖 contents/prompt 在前的大报文）
            if (rawBody.length > 4096) {
                val tailScope = rawBody.subSequence(rawBody.length - 4096, rawBody.length)
                for (match in FAST_MODEL_REGEX.findAll(tailScope)) {
                    if (isTailRootLevel(tailScope, match.range.last + 1)) {
                        return match.groupValues[1].trim().removePrefix("models/")
                    }
                }
            }
            return null
        }

        private fun isHeadRootLevel(scope: CharSequence, targetIndex: Int): Boolean {
            var braceDepth = 0
            var bracketDepth = 0
            var inString = false
            var escape = false
            for (i in 0 until targetIndex) {
                val c = scope[i]
                if (escape) {
                    escape = false
                    continue
                }
                if (c == '\\') {
                    escape = true
                    continue
                }
                if (c == '"') {
                    inString = !inString
                    continue
                }
                if (inString) continue
                when (c) {
                    '{' -> braceDepth++
                    '}' -> if (braceDepth > 0) braceDepth--
                    '[' -> bracketDepth++
                    ']' -> if (bracketDepth > 0) bracketDepth--
                }
            }
            return braceDepth == 1 && bracketDepth == 0
        }

        private fun isTailRootLevel(scope: CharSequence, afterIndex: Int): Boolean {
            var braceDepth = 0
            var bracketDepth = 0
            var inString = false
            var escape = false
            for (i in afterIndex until scope.length) {
                val c = scope[i]
                if (escape) {
                    escape = false
                    continue
                }
                if (c == '\\') {
                    escape = true
                    continue
                }
                if (c == '"') {
                    inString = !inString
                    continue
                }
                if (inString) continue
                when (c) {
                    '{' -> braceDepth++
                    '}' -> braceDepth--
                    '[' -> bracketDepth++
                    ']' -> bracketDepth--
                }
            }
            return braceDepth == -1 && bracketDepth == 0
        }

        internal fun isAllowedHost(hostHeader: String?): Boolean {
            if (hostHeader.isNullOrBlank()) return true
            val trimmed = hostHeader.trim().lowercase()
            val host = when {
                trimmed.startsWith('[') -> trimmed.substringBefore(']').removePrefix("[")
                trimmed.count { it == ':' } == 1 -> trimmed.substringBefore(':')
                else -> trimmed
            }
            return host == "127.0.0.1" || host == "localhost" || host == "::1"
        }

        internal fun isTrustedOrigin(origin: String?): Boolean {
            if (origin.isNullOrBlank() || origin.trim().lowercase() == "null") return true
            val lower = origin.trim().lowercase()
            // 扩展来源沿用既有兼容策略，HTTP(S) 必须精确匹配 host，不能匹配字符串前缀。
            if (lower.startsWith("vscode-webview://") || lower.startsWith("chrome-extension://")) return true
            val uri = try { java.net.URI(lower) } catch (_: java.net.URISyntaxException) { return false }
            if (uri.scheme !in setOf("http", "https") || uri.rawUserInfo != null ||
                !uri.rawPath.isNullOrEmpty() || uri.rawQuery != null || uri.rawFragment != null ||
                uri.port != -1 && uri.port !in 1..65535 || uri.rawAuthority?.endsWith(':') == true
            ) return false
            return uri.host in setOf("localhost", "127.0.0.1", "[::1]")
        }

        internal fun applyCorsHeaders(call: ApplicationCall) {
            val origin = call.request.headers[HttpHeaders.Origin]
            if (!origin.isNullOrBlank() && origin.trim().lowercase() != "null" && isTrustedOrigin(origin)) {
                call.response.header(HttpHeaders.AccessControlAllowOrigin, origin.trim())
                call.response.header(HttpHeaders.Vary, HttpHeaders.Origin)
                call.response.header(
                    HttpHeaders.AccessControlAllowMethods,
                    "GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS"
                )
                call.response.header(HttpHeaders.AccessControlAllowHeaders, "*")
            }
        }
    }
}

class PayloadTooLargeException(message: String) : IllegalArgumentException(message)


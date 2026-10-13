package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.ActivityToolCall
import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ContextCompressionDetector
import com.yuzhiqiang.antigravity.proxy.adapters.AdapterFactory
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.routing.ResolvedRoute
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.response.respondText
import io.ktor.server.response.respondTextWriter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.ReceiveChannel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.flow.toList
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnostic
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionLossException
import com.yuzhiqiang.antigravity.domain.model.proxy.ToolLossPolicy
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json

class ByokForwardHandler(
    private val configRepository: ConfigRepository,
    private val adapterProvider: (ProviderProtocol) -> ProviderAdapter = AdapterFactory::getAdapter
) {

    suspend fun forwardToByok(
        call: ApplicationCall,
        path: String,
        timing: RequestTiming,
        route: ResolvedRoute,
        rawBody: String? = null,
        diagnostics: ConversionDiagnosticCollector? = null,
        policy: ToolLossPolicy = ToolLossPolicy.SAFE
    ) {
        val downstreamProtocol = resolveDownstreamProtocol(path)
        val cloudCode = path.contains("/v1internal")
        val stream = route.request.stream
        val isDebug = configRepository.currentConfig.isDebugMode
        val reqHeaders = if (isDebug) extractRequestHeaders(call) else null
        val identity = route.modelExecutionIdentity
        val activityIdentity = ActivityModelIdentity(
            requestedModelId = identity.requestedModelId,
            variantId = identity.variantId,
            catalogModelId = identity.catalogModelId,
            runtimeModelId = identity.runtimeModelId,
            bindingId = identity.bindingId,
            providerConfigId = identity.providerConfigId,
            providerModelId = identity.providerModelId,
            canonicalModelId = identity.canonicalModelId,
            baseModelId = identity.baseModelId,
            providerVendor = identity.providerVendor,
            displayName = identity.displayName,
            reasoningProfile = identity.reasoningProfile,
            identityResolution = identity.identityResolution
        )

        val compressionDetection = ContextCompressionDetector.detect(rawBody, path)
        val sessionId = extractSessionId(call, rawBody) ?: compressionDetection.extractedSessionId
        val clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call, sessionId)

        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = path,
            modelIdentity = activityIdentity,
            clientSource = clientSource,
            providerName = route.provider.name,
            isOfficialPassthrough = false,
            timestamp = timing.wallTimeMs,
            sessionId = sessionId,
            compressionState = compressionDetection.state,
            checkpointIndex = compressionDetection.checkpointIndex,
            requestHeaders = reqHeaders,
            requestBody = OfficialPassthroughRequestSupport.debugBody(rawBody, isDebug)
        )

        val localPort = runCatching { call.request.local.localPort }.getOrNull()
        com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.registerAsyncPortResolutionIfNeeded(
            call = call,
            detectedSource = clientSource,
            sessionId = sessionId,
            logId = logId,
            proxyPort = localPort ?: configRepository.currentConfig.proxyPort
        )

        val adapter = adapterProvider(route.provider.protocol)
        adapter.preconvertOrValidate(route.provider, route.request, diagnostics)

        try {
            diagnostics?.checkLossPolicy(policy)
        } catch (error: ConversionLossException) {
            val failure = NeutralStreamChunk.Error(
                error.message ?: "Tool loss policy violation",
                422,
                source = StreamErrorSource.STUDIO_PROXY
            )
            logFailure(logId, error, failure)
            val allDiagnostics = diagnostics?.getAll().orEmpty()
            ActivityRecorder.finishActivity(
                id = logId,
                statusCode = 422,
                durationMs = timing.elapsedMs(),
                providerName = route.provider.name,
                errorMessage = failure.message,
                errorSource = failure.source.name,
                diagnostics = allDiagnostics
            )
            if (allDiagnostics.isNotEmpty()) {
                call.response.headers.append("X-Antigravity-Diagnostics", serializeDiagnosticsHeader(allDiagnostics))
            }
            val errBody = ResponseEncoder.encodeErrorToJson(downstreamProtocol, failure.message, 422, cloudCode)
            call.respondText(errBody, ContentType.Application.Json, HttpStatusCode.UnprocessableEntity)
            return
        }

        if (!stream) {
            try {
                forwardNonStreaming(call, route, cloudCode, timing, logId, isDebug, downstreamProtocol, diagnostics, policy)
            } catch (error: Throwable) {
                val failure = requestFailure(
                    if (error is DownstreamWriteException) error.cause ?: error else error,
                    if (error is DownstreamWriteException) StreamErrorSource.DOWNSTREAM_TRANSPORT else StreamErrorSource.STUDIO_PROXY
                )
                logFailure(logId, error, failure)
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = failure.statusCode,
                    durationMs = timing.elapsedMs(),
                    providerName = route.provider.name,
                    errorMessage = failure.message,
                    errorSource = failure.source.name,
                    diagnostics = diagnostics?.getAll() ?: emptyList()
                )
                throw error
            }
            return
        }

        val isAuxiliaryTask = compressionDetection.state == ContextCompressionState.TITLE_GENERATION ||
                compressionDetection.state == ContextCompressionState.TERMINAL_CLASSIFIER

        forwardTransactionalStream(call, route, cloudCode, timing, logId, isDebug, downstreamProtocol, diagnostics, policy, isAuxiliaryTask)
    }

    private suspend fun forwardNonStreaming(
        call: ApplicationCall,
        route: ResolvedRoute,
        cloudCode: Boolean,
        timing: RequestTiming,
        logId: String,
        isDebug: Boolean = false,
        downstreamProtocol: ProviderProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT,
        diagnostics: ConversionDiagnosticCollector? = null,
        policy: ToolLossPolicy = ToolLossPolicy.SAFE
    ) {

        val maxRetries = maxOf(0, route.provider.maxRetries)
        val baseDelayMs = maxOf(100L, route.provider.retryDelayMs)
        var attempt = 0
        var collected: List<NeutralStreamChunk> = emptyList()
        var encoded: Result<String> = Result.success("")
        var errorChunk: NeutralStreamChunk.Error? = null
        var emptyResponseRetries = 0

        while (attempt <= maxRetries) {
            attempt++
            if (attempt > 1) {
                ActivityRecorder.updateRetryCount(logId, attempt - 1)
            }
            ActivityRecorder.updateRequestPhase(logId, ActivityRequestPhase.WAITING_UPSTREAM)
            collected = try {
                collectProviderChunks(route, timing, diagnostics)
            } catch (error: Throwable) {
                if (error is CancellationException) throw error
                listOf(
                    NeutralStreamChunk.Error(
                        error.message ?: "上游请求失败",
                        ProviderAdapter.upstreamFailureStatus(error),
                        source = StreamErrorSource.UPSTREAM_TRANSPORT
                    )
                )
            }
            try {
                diagnostics?.checkLossPolicy(policy)
            } catch (error: ConversionLossException) {
                errorChunk = NeutralStreamChunk.Error(
                    error.message ?: "Tool loss policy violation",
                    422,
                    source = StreamErrorSource.STUDIO_PROXY
                )
                break
            }
            encoded = ResponseEncoder.encodeChunksToJsonResult(
                downstreamProtocol, collected, route.request.targetUpstreamModelId, cloudCode
            )
            errorChunk = collected.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
                ?: encoded.exceptionOrNull()?.let { error ->
                    (error as? ResponseEncoder.ResponseValidationException)?.error
                        ?: NeutralStreamChunk.Error(
                            error.message ?: "Failed to encode provider response",
                            502,
                            source = StreamErrorSource.STUDIO_ADAPTER
                        )
                }
            errorChunk = errorChunk?.let(::classifyErrorSource)?.let(::toUserFacingError)
            val failure = errorChunk ?: break
            if (!canRetryAttempt(failure, false, attempt, maxRetries, emptyResponseRetries)) break
            if (isEmptyResponse(failure)) emptyResponseRetries++
            delay((calculateBackoff(attempt, baseDelayMs, failure.retryAfterMs)).milliseconds)
        }

        val retryCount = attempt - 1
        val status = errorChunk?.statusCode ?: 200
        val usage = collected.filterIsInstance<NeutralStreamChunk.Completed>()
            .lastOrNull { it.usage != null }
            ?.usage
        val responseModelId = collected.filterIsInstance<NeutralStreamChunk.ResponseMetadata>()
            .lastOrNull()
            ?.responseModelId
        val body = errorChunk?.let { ResponseEncoder.encodeErrorToJson(downstreamProtocol, it.message, it.statusCode, cloudCode) }
            ?: encoded.getOrThrow()

        val allDiagnostics = diagnostics?.getAll().orEmpty()
        if (allDiagnostics.isNotEmpty()) {
            call.response.headers.append("X-Antigravity-Diagnostics", serializeDiagnosticsHeader(allDiagnostics))
        }

        try {
            call.respondText(body, ContentType.Application.Json, HttpStatusCode.fromValue(status))
            if (errorChunk == null && body.isNotEmpty()) {
                ActivityRecorder.updateRequestPhase(logId, ActivityRequestPhase.RECEIVING_RESPONSE)
            }
        } catch (error: Throwable) {
            if (error is CancellationException) throw error
            throw DownstreamWriteException(error)
        }
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = status,
            durationMs = timing.elapsedMs(),
            providerName = route.provider.name,
            errorMessage = errorChunk?.message,
            errorSource = errorChunk?.source?.name,
            usage = usage,
            responseModelId = responseModelId,
            retryCount = retryCount,
            responseBody = if (isDebug) body else null,
            diagnostics = allDiagnostics
        )
    }

    private suspend fun forwardTransactionalStream(
        call: ApplicationCall,
        route: ResolvedRoute,
        cloudCode: Boolean,
        timing: RequestTiming,
        logId: String,
        isDebug: Boolean = false,
        downstreamProtocol: ProviderProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT,
        diagnostics: ConversionDiagnosticCollector? = null,
        policy: ToolLossPolicy = ToolLossPolicy.SAFE,
        isAuxiliaryTask: Boolean = false
    ) {
        var status = 200
        var errorMessage: String? = null
        var errorSource: StreamErrorSource? = null
        var latestUsage: NeutralUsage? = null
        var latestResponseModelId: String? = null
        var attempt = 0
        val sseBuffer = if (isDebug) BoundedDebugTextBuffer() else null
        var timingTracker = StreamTimingTracker(timing.startTimeMs)
        var finalResult: StreamAttemptResult? = null

        val maxRetries = maxOf(0, route.provider.maxRetries)
        val baseDelayMs = maxOf(100L, route.provider.retryDelayMs)
        val idleTimeoutMs = if (route.provider.streamIdleTimeoutMs > 0) {
            route.provider.streamIdleTimeoutMs.coerceAtLeast(5_000L)
        } else {
            60_000L
        }

        try {
            call.response.headers.append("Cache-Control", "no-cache")
            call.response.headers.append("X-Accel-Buffering", "no")
            val preDiag = diagnostics?.getAll().orEmpty()
            if (preDiag.isNotEmpty()) {
                call.response.headers.append("X-Antigravity-Diagnostics", serializeDiagnosticsHeader(preDiag))
            }
            call.respondTextWriter(ContentType.Text.EventStream) {
                suspend fun writeFrames(frames: List<String>) {
                    if (frames.isEmpty()) return
                    try {
                        frames.forEach { frame ->
                            sseBuffer?.append(frame)
                            write(frame)
                        }
                        flush()
                    } catch (error: Throwable) {
                        if (error is CancellationException) throw error
                        throw DownstreamWriteException(error)
                    }
                }

                suspend fun writeHeartbeat() {
                    try {
                        flush()
                    } catch (error: Throwable) {
                        if (error is CancellationException) throw error
                        throw DownstreamWriteException(error)
                    }
                }

                // 先提交 HTTP 200 与响应头，但不向下游发送任何破坏严格 JSON 解析器的非业务注释帧
                try {
                    flush()
                } catch (error: Throwable) {
                    if (error is CancellationException) throw error
                    throw DownstreamWriteException(error)
                }

                var emptyResponseRetries = 0
                while (attempt <= maxRetries) {
                    attempt++
                    ActivityRecorder.beginStreamAttempt(
                        logId,
                        afterTools = route.request.messages.lastOrNull()?.role == NeutralRole.TOOL
                    )
                    if (attempt > 1) {
                        ActivityRecorder.updateRetryCount(logId, attempt - 1)
                    }

                    timingTracker = StreamTimingTracker(timing.startTimeMs)
                    latestUsage = null
                    latestResponseModelId = null
                    val streamEncoder = ResponseEncoder.newStreamEncoder(
                        protocol = downstreamProtocol,
                        cloudCodeEnvelope = cloudCode,
                        modelVersion = route.request.targetUpstreamModelId
                    )
                    var attemptCommitted = false

                    val attemptResult = try {
                        val channel = openProviderStream(route, timing, diagnostics)
                        try {
                            streamProviderAttempt(
                                channel = channel,
                                encoder = streamEncoder,
                                requestStartTimeMs = timing.startTimeMs,
                                clockMs = timing::nowMs,
                                idleTimeoutMs = idleTimeoutMs,
                                timingTracker = timingTracker,
                                mapError = { error ->
                                    toUserFacingError(classifyErrorSource(error))
                                },
                                onFrames = { frames ->
                                    writeFrames(frames)
                                    if (frames.isNotEmpty()) attemptCommitted = true
                                },
                                onFirstToken = { elapsedMs ->
                                    ActivityRecorder.updateFirstToken(logId, elapsedMs)
                                },
                                onFirstText = { elapsedMs -> ActivityRecorder.updateFirstText(logId, elapsedMs) },
                                onToolCall = { toolName ->
                                    ActivityRecorder.updateToolCallName(logId, toolName)
                                },
                                onToolPrepared = { tool ->
                                    ActivityRecorder.updateToolProgress(
                                        logId, ActivityToolCall(
                                            tool.choiceIndex, tool.index, tool.id, tool.name.orEmpty()
                                        )
                                    )
                                },
                                onToolsDelivered = { tools ->
                                    val deliveredAt = System.currentTimeMillis()
                                    tools.forEach { tool ->
                                        ActivityRecorder.updateToolProgress(
                                            logId, ActivityToolCall(
                                                tool.choiceIndex, tool.index, tool.id, tool.name, deliveredAt
                                            )
                                        )
                                    }
                                },
                                onContentDelivered = {
                                    ActivityRecorder.updateRequestPhase(logId, ActivityRequestPhase.RECEIVING_RESPONSE)
                                },
                                onResponseModel = { respModel ->
                                    ActivityRecorder.updateResponseModelId(logId, respModel)
                                },
                                onHeartbeat = ::writeHeartbeat
                            )
                        } finally {
                            channel.cancel()
                        }
                    } catch (error: Throwable) {
                        if (error is CancellationException || error is DownstreamWriteException) {
                            throw error
                        }
                        val failure = NeutralStreamChunk.Error(
                            error.message ?: "Studio 流式处理失败",
                            502,
                            source = StreamErrorSource.STUDIO_PROXY
                        )
                        if (attemptCommitted && !isAuxiliaryTask) {
                            val errorEncoder = ResponseEncoder.newStreamEncoder(
                                protocol = downstreamProtocol,
                                cloudCodeEnvelope = cloudCode,
                                modelVersion = route.request.targetUpstreamModelId
                            )
                            writeFrames(errorEncoder.encode(failure))
                        }
                        StreamAttemptResult(
                            error = failure,
                            usage = null,
                            committed = attemptCommitted,
                            completed = false
                        )
                    }

                    finalResult = attemptResult
                    latestUsage = attemptResult.usage
                    latestResponseModelId = attemptResult.responseModelId
                    if (attemptResult.isSuccessful || attemptResult.committed) break

                    val retryError = attemptResult.error ?: NeutralStreamChunk.Error(
                        "上游流在完成信令前关闭",
                        502,
                        source = StreamErrorSource.UPSTREAM_TRANSPORT
                    )
                    if (!canRetryAttempt(
                            retryError, attemptResult.committed, attempt, maxRetries, emptyResponseRetries
                        )
                    ) break
                    if (isEmptyResponse(retryError)) emptyResponseRetries++

                    ActivityRecorder.updateRequestPhase(logId, ActivityRequestPhase.RETRYING)
                    delay((calculateBackoff(attempt, baseDelayMs, retryError.retryAfterMs)).milliseconds)
                    writeHeartbeat()
                }

                val outcome = finalResult
                if (outcome == null || !outcome.isSuccessful) {
                    val finalError = outcome?.error ?: NeutralStreamChunk.Error(
                        "服务商未能提供有效响应",
                        502,
                        source = StreamErrorSource.UPSTREAM_TRANSPORT
                    )
                    status = finalError.statusCode
                    errorMessage = finalError.message
                    errorSource = finalError.source
                    if (outcome?.committed != true && !isAuxiliaryTask) {
                        val encoder = ResponseEncoder.newStreamEncoder(
                            protocol = downstreamProtocol,
                            cloudCodeEnvelope = cloudCode,
                            modelVersion = route.request.targetUpstreamModelId
                        )
                        writeFrames(outcome?.errorFrames?.takeIf { it.isNotEmpty() }
                            ?: encoder.encode(finalError))
                    }
                }
            }
        } catch (error: Throwable) {
            val failure = requestFailure(
                if (error is DownstreamWriteException) error.cause ?: error else error,
                if (error is DownstreamWriteException) StreamErrorSource.DOWNSTREAM_TRANSPORT else StreamErrorSource.STUDIO_PROXY
            )
            status = failure.statusCode
            errorMessage = failure.message
            errorSource = failure.source
            logFailure(logId, error, failure)
            if (error is CancellationException) throw error
        } finally {
            val snapshot = timingTracker.deliveredSnapshot()
            val responseDurationMs = finalResult?.durationMs ?: timing.elapsedMs()
            ActivityRecorder.finishActivity(
                id = logId,
                statusCode = status,
                durationMs = responseDurationMs,
                providerName = route.provider.name,
                errorMessage = errorMessage,
                errorSource = errorSource?.name,
                usage = latestUsage,
                responseModelId = latestResponseModelId,
                firstTokenMs = snapshot.firstTokenMs,
                firstTextMs = snapshot.firstTextMs,
                lastTokenMs = snapshot.lastTokenMs,
                maxChunkGapMs = snapshot.maxChunkGapMs,
                stallCount = snapshot.stallCount,
                stallDurationMs = snapshot.stallDurationMs,
                meaningfulChunkCount = snapshot.meaningfulEventCount,
                speedUnmeasurableReason = finalResult?.speedUnmeasurableReason
                    ?: if (finalResult?.performanceText != null) SpeedUnmeasurableReason.STATISTICS_PENDING
                    else SpeedUnmeasurableReason.OBSERVATION_LOST,
                isStreaming = true,
                retryCount = (attempt - 1).coerceAtLeast(0),
                toolCallName = finalResult?.toolCallName,
                responseBody = if (isDebug) sseBuffer?.toString() else null,
                diagnostics = diagnostics?.getAll().orEmpty()
            )
            finalResult?.takeIf { it.speedUnmeasurableReason == null }?.performanceText?.let { text ->
                ActivityRecorder.completePerformanceAsync(
                    logId,
                    text,
                    finalResult.firstChunkText,
                    snapshot.meaningfulEventCount
                )
            }
        }
    }

    private fun logFailure(logId: String, error: Throwable, failure: NeutralStreamChunk.Error) {
        if (error is CancellationException) {
            AppLog.d("Proxy/BYOK") {
                "请求中断 id=$logId source=${failure.source} status=${failure.statusCode}\n${error.stackTraceToString()}"
            }
        } else {
            AppLog.w(
                "Proxy/BYOK",
                throwable = error
            ) { "请求失败 id=$logId source=${failure.source} status=${failure.statusCode}" }
        }
    }

    private class DownstreamWriteException(cause: Throwable) : RuntimeException(cause)

    private suspend fun collectProviderChunks(
        route: ResolvedRoute,
        timing: RequestTiming,
        diagnostics: ConversionDiagnosticCollector? = null
    ): List<NeutralStreamChunk> {
        val adapter = adapterProvider(route.provider.protocol)
        val chunks = mutableListOf<NeutralStreamChunk>()
        adapter.sendStream(route.provider, route.request, timing::nowMs, diagnostics).map { it.chunk }.toList(chunks)
        return chunks
    }

    private suspend fun openProviderStream(
        route: ResolvedRoute,
        timing: RequestTiming,
        diagnostics: ConversionDiagnosticCollector? = null
    ): ReceiveChannel<ObservedChunk> {
        val adapter = adapterProvider(route.provider.protocol)
        val streamFlow = adapter.sendStream(route.provider, route.request, timing::nowMs, diagnostics)
        return streamFlow.produceIn(CoroutineScope(currentCoroutineContext()))
    }

    companion object {
        private val jsonSerializer = Json { ignoreUnknownKeys = true }

        fun resolveDownstreamProtocol(path: String): ProviderProtocol {
            val lower = path.lowercase()
            return when {
                lower.contains("/chat/completions") -> ProviderProtocol.OPENAI_CHAT_COMPLETIONS
                lower.contains("/messages") -> ProviderProtocol.ANTHROPIC_MESSAGES
                lower.contains("/responses") -> ProviderProtocol.OPENAI_RESPONSES
                else -> ProviderProtocol.GEMINI_GENERATE_CONTENT
            }
        }

        internal fun serializeDiagnosticsHeader(diagnostics: List<ConversionDiagnostic>): String {
            val jsonString = jsonSerializer.encodeToString(
                ListSerializer(ConversionDiagnostic.serializer()),
                diagnostics
            )
            val sb = StringBuilder()
            for (ch in jsonString) {
                if (ch.code in 32..126) {
                    sb.append(ch)
                } else {
                    sb.append(String.format("\\u%04x", ch.code))
                }
            }
            return sb.toString()
        }

        fun sanitizeSensitiveTokens(message: String): String {
            if (message.isBlank()) return message
            var sanitized = message
            sanitized = sanitized.replace(Regex("""(?i)\b(sk-[a-zA-Z0-9_-]{6})[a-zA-Z0-9_-]+([a-zA-Z0-9_-]{4})\b""")) {
                "${it.groupValues[1]}***${it.groupValues[2]}"
            }
            sanitized = sanitized.replace(Regex("""(?i)\b(AIza[a-zA-Z0-9_-]{4})[a-zA-Z0-9_-]+([a-zA-Z0-9_-]{4})\b""")) {
                "${it.groupValues[1]}***${it.groupValues[2]}"
            }
            sanitized = sanitized.replace(Regex("""(?i)\b(ya29\.[a-zA-Z0-9_.-]{4})[a-zA-Z0-9_.-]+([a-zA-Z0-9_.-]{4})\b""")) {
                "${it.groupValues[1]}***${it.groupValues[2]}"
            }
            sanitized = sanitized.replace(Regex("""(?i)([?&]key=)[^&\s]+""")) {
                "${it.groupValues[1]}***REDACTED***"
            }
            sanitized = sanitized.replace(Regex("""(?i)(bearer\s+)[a-zA-Z0-9_.-]{8,}""")) {
                "${it.groupValues[1]}***REDACTED***"
            }
            return sanitized
        }

        internal fun toUserFacingError(
            error: NeutralStreamChunk.Error,
            includeSystemProxyGuidance: Boolean = false
        ): NeutralStreamChunk.Error {
            val sanitizedOriginal = sanitizeSensitiveTokens(error.message.trim())
            if (error.source != StreamErrorSource.UPSTREAM_TRANSPORT) {
                return if (sanitizedOriginal != error.message) error.copy(message = sanitizedOriginal) else error
            }
            val normalized = sanitizedOriginal.lowercase()
            val guidance = when {
                normalized.contains("failed to connect") ||
                    normalized.contains("connection refused") ||
                    normalized.contains("connectexception") ||
                    normalized.contains("no route to host") ||
                    normalized.contains("network is unreachable") -> if (includeSystemProxyGuidance) {
                    "上游服务连接异常，请检查上游服务或系统网络代理是否正常运行，并确认地址与端口配置正确"
                } else {
                    "上游服务连接异常，请检查上游服务是否正常运行，并确认服务地址与端口配置正确"
                }

                normalized.contains("timed out") || normalized.contains("timeout") -> if (includeSystemProxyGuidance) {
                    "上游服务连接超时，请检查上游服务状态、网络连接与系统网络代理"
                } else {
                    "上游服务连接超时，请检查上游服务状态与网络连接"
                }

                else -> if (includeSystemProxyGuidance) {
                    "上游服务连接异常，请检查上游服务状态、网络连接与系统网络代理"
                } else {
                    "上游服务连接异常，请检查上游服务状态与网络连接"
                }
            }
            if (sanitizedOriginal.startsWith(guidance)) return error.copy(message = sanitizedOriginal)
            return error.copy(message = "$guidance（原始错误：$sanitizedOriginal）")
        }

        internal fun classifyErrorSource(error: NeutralStreamChunk.Error): NeutralStreamChunk.Error {
            if (error.source == StreamErrorSource.UPSTREAM_RESPONSE ||
                error.source == StreamErrorSource.UPSTREAM_PROTOCOL ||
                error.source == StreamErrorSource.UPSTREAM_TRANSPORT ||
                error.source == StreamErrorSource.REQUEST_CANCELLED ||
                error.source == StreamErrorSource.DOWNSTREAM_TRANSPORT
            ) {
                return error
            }
            val message = error.message.lowercase()
            val hasExplicitUpstreamErrorShape = message.contains("api error") ||
                message.contains("upstream error") ||
                message.contains("stream error:")
            if (error.source == StreamErrorSource.STUDIO_ADAPTER && !hasExplicitUpstreamErrorShape) {
                return error
            }
            val source = when {
                hasExplicitUpstreamErrorShape -> StreamErrorSource.UPSTREAM_RESPONSE

                message.contains("request failed") ||
                    message.contains("failed to read") ||
                    message.contains("stream ended before completion") ||
                    message.contains("stream disconnected") ||
                    message.contains("closed before") ||
                    message.contains("connection") ||
                    message.contains("socket") ||
                    message.contains("timeout") ||
                    message.contains("timed out") ||
                    message.contains("eof") ||
                    message.contains("tls") -> StreamErrorSource.UPSTREAM_TRANSPORT

                message.contains("invalid") ||
                    message.contains("parse") ||
                    message.contains("解析") -> if (message.contains("上游") || message.contains("upstream")) {
                        StreamErrorSource.UPSTREAM_PROTOCOL
                    } else {
                        StreamErrorSource.STUDIO_ADAPTER
                    }

                else -> StreamErrorSource.STUDIO_PROXY
            }
            return error.copy(source = source)
        }

        internal fun isEmptyResponse(error: NeutralStreamChunk.Error): Boolean =
            error.source == StreamErrorSource.UPSTREAM_RESPONSE &&
                error.message.startsWith("empty_upstream_response:")

        internal fun canRetryAttempt(
            error: NeutralStreamChunk.Error,
            committed: Boolean,
            attempt: Int,
            maxRetries: Int,
            emptyResponseRetries: Int
        ): Boolean = !committed && attempt <= maxRetries &&
            error.source != StreamErrorSource.STUDIO_PROXY &&
            error.source != StreamErrorSource.REQUEST_CANCELLED &&
            error.source != StreamErrorSource.DOWNSTREAM_TRANSPORT &&
            (!isEmptyResponse(error) || emptyResponseRetries == 0) && isRetryableError(error)

        fun isRetryableError(statusCode: Int): Boolean {
            return (statusCode in 500..599 && statusCode != 501) ||
                statusCode == 429 ||
                statusCode == 408 ||
                statusCode == 499
        }

        fun isRetryableError(error: NeutralStreamChunk.Error): Boolean {
            if (error.source == StreamErrorSource.STUDIO_ADAPTER || error.source == StreamErrorSource.UPSTREAM_PROTOCOL ||
                error.source == StreamErrorSource.REQUEST_CANCELLED || error.source == StreamErrorSource.DOWNSTREAM_TRANSPORT
            ) return false

            if (error.statusCode == 429) {
                val message = error.message.lowercase()
                val isFatalQuota = message.contains("insufficient_quota") ||
                    message.contains("billing_hard_limit_reached") ||
                    message.contains("credit balance is too low") ||
                    message.contains("account_deactivated") ||
                    message.contains("account has been deactivated") ||
                    message.contains("exceeded your current quota") ||
                    message.contains("quota exceeded")
                if (isFatalQuota) return false
                return true
            }

            if (isRetryableError(error.statusCode)) return true
            if (error.statusCode in 400..499) return false
            if (!error.responseStarted) return true
            val message = error.message.lowercase()
            return message.contains("tls handshake") ||
                message.contains("handshake") ||
                message.contains("eof") ||
                message.contains("connection reset") ||
                message.contains("connection refused") ||
                message.contains("broken pipe") ||
                message.contains("socket") ||
                message.contains("timed out") ||
                message.contains("timeout") ||
                message.contains("stream disconnected") ||
                message.contains("closed before") ||
                message.contains("overloaded") ||
                message.contains("rate limit") ||
                message.contains("cancel") ||
                message.contains("reset")
        }

        fun calculateBackoff(
            attempt: Int,
            baseDelayMs: Long,
            retryAfterMs: Long? = null,
            maxDelayMs: Long = 10_000L
        ): Long {
            val factor = 1L shl minOf(attempt - 1, 5)
            val exponentialDelay = minOf(baseDelayMs * factor, maxDelayMs)
            val rawDelay = if (retryAfterMs != null && retryAfterMs > 0L) {
                maxOf(exponentialDelay, minOf(retryAfterMs, maxDelayMs))
            } else {
                exponentialDelay
            }
            val jitter = (rawDelay * 0.15 * kotlin.random.Random.nextDouble(-1.0, 1.0)).toLong()
            return maxOf(50L, rawDelay + jitter)
        }
    }
}

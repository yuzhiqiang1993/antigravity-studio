package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.pool.AccountTelemetryTracker
import com.yuzhiqiang.antigravity.proxy.server.buffer.HeapReplayableRequestBody
import com.yuzhiqiang.antigravity.proxy.server.buffer.ReplayableRequestBody
import io.ktor.client.HttpClient
import io.ktor.client.request.prepareRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.request.queryString
import io.ktor.server.response.respondTextWriter
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay

/**
 * 官方云端代码透传转发器。
 *
 * 组装前置校验器 [OfficialPassthroughPreflight]、重试决策器 [OfficialPassthroughRetryHandler]
 * 与响应写出管道 [OfficialPassthroughResponseHandler]，负责请求转发全生命周期的编排与降级处理。
 */
internal class OfficialPassthroughForwarder(
    private val configRepository: ConfigRepository,
    private val actualPortProvider: () -> Int,
    private val accountPoolManager: AccountPoolManager? = null,
    private val messageFormatter: ProxyMessageFormatter = ProxyMessageFormatter.Default,
    private val externalFallbackEmailProvider: () -> String? = { null },
    private val modelRegistryPort: ModelRegistryPort,
    private val gatewayClientProvider: (AccountInfo?) -> HttpClient = { StudioHttpClientFactory.gatewayClient },
    circuitBreaker: AccountCircuitBreaker? = null,
    telemetryTracker: AccountTelemetryTracker? = null
) {
    private val logTag = "Proxy/Forwarder"

    private val circuitBreaker: AccountCircuitBreaker =
        circuitBreaker ?: accountPoolManager?.circuitBreaker ?: AccountCircuitBreaker()
    private val telemetryTracker: AccountTelemetryTracker =
        telemetryTracker ?: accountPoolManager?.telemetryTracker ?: AccountTelemetryTracker()

    private val preflight = OfficialPassthroughPreflight(
        configRepository = configRepository,
        accountPoolManager = accountPoolManager,
        messageFormatter = messageFormatter,
        externalFallbackEmailProvider = externalFallbackEmailProvider,
        modelRegistryPort = modelRegistryPort,
        actualPortProvider = actualPortProvider
    )

    private val retryHandler = OfficialPassthroughRetryHandler(
        accountPoolManager = accountPoolManager,
        circuitBreaker = this.circuitBreaker,
        telemetryTracker = this.telemetryTracker,
        messageFormatter = messageFormatter,
        maxRetries = MAX_RETRIES,
        baseDelayMs = BASE_DELAY_MS
    )

    private val responseHandler = OfficialPassthroughResponseHandler(
        actualPortProvider = actualPortProvider,
        modelRegistryPort = modelRegistryPort
    )

    suspend fun forwardOfficial(
        call: ApplicationCall,
        path: String,
        rawBody: ByteArray,
        modelId: String?,
        timing: RequestTiming
    ) {
        val replayable = HeapReplayableRequestBody(rawBody)
        forwardOfficial(call, path, replayable, modelId, timing)
    }

    suspend fun forwardOfficial(
        call: ApplicationCall,
        path: String,
        rawBody: ReplayableRequestBody,
        modelId: String?,
        timing: RequestTiming
    ) {
        // 1. 前置准备与配额拦截阶段
        val preflightOutcome = preflight.execute(call, path, rawBody, modelId, timing)
        if (preflightOutcome is PreflightOutcome.Handled) {
            return
        }
        val ctx = (preflightOutcome as PreflightOutcome.Proceed).context
        val requestId = ctx.requestId
        val logId = ctx.logId
        val resolvedModelId = ctx.resolvedModelId
        val family = ctx.family
        val isDebug = ctx.isDebug
        val isStreaming = ctx.isStreaming
        val sessionId = ctx.sessionId
        val hostEmail = ctx.hostEmail
        val hostAccount = ctx.hostAccount

        var currentAccount = ctx.initialAccount
        var isRelayed = ctx.isRelayed
        val effectiveAccountId = ctx.effectiveAccountId
        val effectiveAccountEmail = ctx.effectiveAccountEmail

        // 2. 解析上游目标地址
        val officialUrlResult = OfficialPassthroughRouting.officialUrl(
            path,
            call.request.queryString(),
            actualPortProvider
        )
        if (officialUrlResult.isFailure) {
            var deliveryFailure: NeutralStreamChunk.Error? = null
            val message = officialUrlResult.exceptionOrNull()?.message ?: "Invalid official Cloud Code endpoint"
            try {
                OfficialPassthroughErrorResponder.respondError(
                    call,
                    HttpStatusCode.BadGateway,
                    message,
                    "native_forwarding_failed"
                )
            } catch (error: Throwable) {
                deliveryFailure = requestFailure(error, StreamErrorSource.DOWNSTREAM_TRANSPORT)
                AppLog.w(logTag, throwable = error) {
                    "官方路由错误响应交付失败 requestId=$requestId stage=downstream-routing-error status=${deliveryFailure.statusCode} source=${deliveryFailure.source}"
                }
                throw error
            } finally {
                if (logId != null) {
                    ActivityRecorder.finishActivity(
                        id = logId,
                        statusCode = deliveryFailure?.statusCode ?: 502,
                        durationMs = timing.elapsedMs(),
                        errorMessage = deliveryFailure?.message ?: message,
                        errorSource = (deliveryFailure?.source ?: StreamErrorSource.STUDIO_PROXY).name,
                        responseBody = if (isDebug) message else null
                    )
                }
            }
            return
        }
        val officialUrl = officialUrlResult.getOrThrow()

        // 3. 循环发起请求与重试接力管道
        var lastInPlaceBackoffMs = 0L
        var attempt = 0
        var responseStarted = false
        var lastStatus = 200
        var lastErrorMessage: String? = null
        var lastErrorSource: StreamErrorSource? = null
        var failureStage = "upstream-request"

        var tokenRefreshed = false
        val currentRawBody = rawBody
        var forceSanitized = false

        try {
            while (attempt <= MAX_RETRIES) {
                attempt++
                if (attempt > 1 && logId != null) {
                    ActivityRecorder.updateRetryCount(logId, attempt - 1)
                }
                var retryNeeded = false
                failureStage = "upstream-request"
                try {
                    val overrideToken = if ((isRelayed || tokenRefreshed || (hostAccount == null && currentAccount != null)) && currentAccount != null) {
                        currentAccount.tokens.accessToken
                    } else {
                        null
                    }
                    logId?.let { ActivityRecorder.updateRequestPhase(it,
                        com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase.WAITING_UPSTREAM) }

                    val officialClient = gatewayClientProvider(currentAccount)
                    val result = officialClient.prepareRequest(officialUrl) {
                        OfficialPassthroughRequestSupport.applyRequest(
                            this,
                            call,
                            currentRawBody,
                            overrideAccessToken = overrideToken,
                            forceSanitize = forceSanitized,
                            modelId = resolvedModelId
                        )
                    }.execute { response ->
                        failureStage = "upstream-response"
                        lastStatus = response.status.value

                        // 委托给重试决策器评估响应状态（429/5xx/401/400/403）
                        val retryDecision = retryHandler.evaluateResponseStatus(
                            response = response,
                            currentAccount = currentAccount,
                            hostAccount = hostAccount,
                            family = family,
                            resolvedModelId = resolvedModelId,
                            sessionId = sessionId,
                            hostEmail = hostEmail,
                            attempt = attempt,
                            elapsedMs = timing.elapsedMs(),
                            forceSanitized = forceSanitized,
                            logId = logId
                        )

                        if (retryDecision != null) {
                            if (retryDecision.nextAccount != null) {
                                currentAccount = retryDecision.nextAccount
                            }
                            if (retryDecision.tokenRefreshed) {
                                tokenRefreshed = true
                            }
                            if (retryDecision.forceSanitized) {
                                forceSanitized = true
                            }
                            if (retryDecision.isRelayed) {
                                isRelayed = true
                            }
                            lastInPlaceBackoffMs = retryDecision.inPlaceBackoffMs
                            return@execute retryDecision.handlingResult
                        }

                        // 正常响应交由流式/非流式写出管道
                        responseHandler.handle(
                            call = call,
                            path = path,
                            modelId = resolvedModelId,
                            timing = timing,
                            logId = logId,
                            isDebug = isDebug,
                            isStreaming = isStreaming,
                            attempt = attempt,
                            canRetryStatus = attempt <= MAX_RETRIES,
                            onResponseStarted = { responseStarted = true },
                            response = response,
                            sessionId = sessionId,
                            hostAccountEmail = hostEmail,
                            routedAccountId = currentAccount?.id ?: effectiveAccountId,
                            routedAccountEmail = currentAccount?.email ?: effectiveAccountEmail,
                            isRelayed = isRelayed || (currentAccount?.id != hostAccount?.id)
                        )
                    }

                    lastStatus = result.status
                    responseStarted = result.responseStarted
                    retryNeeded = result.retryNeeded
                    if (result.errorMessage != null) lastErrorMessage = result.errorMessage
                    if (result.errorSource != null) lastErrorSource = result.errorSource

                    if (responseStarted) {
                        val respondingId = currentAccount?.id ?: hostAccount?.id ?: effectiveAccountId
                        if (respondingId != null) {
                            if (lastStatus in 200..299) {
                                circuitBreaker.recordSuccess(respondingId, family)
                                telemetryTracker.recordObservation(respondingId, timing.elapsedMs(), true)
                            } else if (lastErrorSource == StreamErrorSource.UPSTREAM_TRANSPORT || lastErrorSource == StreamErrorSource.UPSTREAM_RESPONSE) {
                                circuitBreaker.recordFailure(respondingId, family, lastStatus)
                                telemetryTracker.recordObservation(respondingId, timing.elapsedMs(), false)
                            }
                        }
                        return
                    }

                    if (!retryNeeded) {
                        val respondingId = currentAccount?.id ?: hostAccount?.id ?: effectiveAccountId
                        if (respondingId != null && lastStatus in 200..299) {
                            circuitBreaker.recordSuccess(respondingId, family)
                            telemetryTracker.recordObservation(respondingId, timing.elapsedMs(), true)
                        }
                        break
                    }
                } catch (error: Exception) {
                    if (responseStarted) throw error
                    if (error is CancellationException) throw error

                    val decision = retryHandler.evaluateTransportException(
                        error = error,
                        currentAccount = currentAccount,
                        hostAccount = hostAccount,
                        family = family,
                        resolvedModelId = resolvedModelId,
                        sessionId = sessionId,
                        attempt = attempt,
                        elapsedMs = timing.elapsedMs(),
                        logId = logId
                    )
                    lastStatus = decision.statusCode
                    lastErrorMessage = decision.errorMessage
                    lastErrorSource = decision.errorSource
                    AppLog.w(logTag, throwable = error) {
                        "官方透传失败 requestId=$requestId stage=$failureStage attempt=$attempt status=$lastStatus source=$lastErrorSource"
                    }

                    if (decision.nextAccount != null) {
                        currentAccount = decision.nextAccount
                        isRelayed = true
                        lastInPlaceBackoffMs = 0L
                        continue
                    }

                    if (decision.shouldRetry) {
                        failureStage = "retry-backoff"
                        delay(decision.backoffMs.milliseconds)
                        continue
                    }
                    break
                }

                if (retryNeeded && attempt <= MAX_RETRIES) {
                    val backoffMs = when {
                        lastInPlaceBackoffMs > 0L -> {
                            val d = lastInPlaceBackoffMs
                            lastInPlaceBackoffMs = 0L
                            d
                        }
                        isRelayed -> 50L
                        else -> com.yuzhiqiang.antigravity.core.concurrency.calculateExponentialBackoff(attempt, BASE_DELAY_MS)
                    }
                    failureStage = "retry-backoff"
                    delay(backoffMs.milliseconds)
                    continue
                }
            }
        } catch (error: CancellationException) {
            val failure = requestFailure(error)
            AppLog.w(logTag, throwable = error) {
                "官方透传取消 requestId=$requestId stage=$failureStage status=${failure.statusCode} source=${failure.source}"
            }
            if (!responseStarted && logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = failure.statusCode,
                    durationMs = timing.elapsedMs(),
                    errorMessage = failure.message,
                    errorSource = failure.source.name,
                    retryCount = attempt - 1
                )
            }
            throw error
        }

        // 4. 重试耗尽但未产生有效首包时的最终错误响应管道
        if (!responseStarted) {
            deliverFinalFailure(
                call = call,
                path = path,
                resolvedModelId = resolvedModelId,
                attempt = attempt,
                lastStatus = lastStatus,
                lastErrorMessage = lastErrorMessage,
                lastErrorSource = lastErrorSource,
                isStreaming = isStreaming,
                logId = logId,
                requestId = requestId,
                timing = timing,
                sessionId = sessionId,
                currentAccount = currentAccount,
                effectiveAccountId = effectiveAccountId,
                effectiveAccountEmail = effectiveAccountEmail,
                isRelayed = isRelayed
            )
        }
    }

    private suspend fun deliverFinalFailure(
        call: ApplicationCall,
        path: String,
        resolvedModelId: String?,
        attempt: Int,
        lastStatus: Int,
        lastErrorMessage: String?,
        lastErrorSource: StreamErrorSource?,
        isStreaming: Boolean,
        logId: String?,
        requestId: String,
        timing: RequestTiming,
        sessionId: String?,
        currentAccount: AccountInfo?,
        effectiveAccountId: String?,
        effectiveAccountEmail: String?,
        isRelayed: Boolean
    ) {
        val finalStatus = if (lastStatus >= 400) lastStatus else 502
        val effectiveMessage = if (attempt > MAX_RETRIES) {
            "上游服务持续异常 (HTTP $finalStatus)，已重试 ${attempt - 1} 次仍未恢复，请稍后再试"
        } else {
            lastErrorMessage ?: "上游服务转发失败（HTTP $finalStatus）"
        }
        val finalError = ByokForwardHandler.toUserFacingError(
            NeutralStreamChunk.Error(
                message = effectiveMessage,
                statusCode = finalStatus,
                source = lastErrorSource ?: StreamErrorSource.STUDIO_PROXY
            ),
            includeSystemProxyGuidance = true
        )
        val finalMessage = finalError.message
        try {
            if (isStreaming) {
                val cloudCode = path.contains("/v1internal")
                val encoder = ResponseEncoder.newStreamEncoder(cloudCode, resolvedModelId)
                val errFrames = encoder.encode(finalError)
                call.response.headers.append("Cache-Control", "no-cache")
                call.response.headers.append("X-Accel-Buffering", "no")
                call.respondTextWriter(ContentType.Text.EventStream) {
                    errFrames.forEach { frame ->
                        write(frame)
                        flush()
                    }
                }
            } else {
                OfficialPassthroughErrorResponder.respondError(
                    call,
                    HttpStatusCode.fromValue(finalStatus),
                    finalMessage,
                    if (finalStatus == 429) "resource_exhausted" else "native_forwarding_failed"
                )
            }
        } catch (error: Throwable) {
            val deliveryFailure = requestFailure(error, StreamErrorSource.DOWNSTREAM_TRANSPORT)
            AppLog.w(logTag, throwable = error) {
                "官方错误响应交付失败 requestId=$requestId stage=downstream-error-delivery status=${deliveryFailure.statusCode} source=${deliveryFailure.source}"
            }
            throw error
        } finally {
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = finalStatus,
                    durationMs = timing.elapsedMs(),
                    errorMessage = finalMessage,
                    errorSource = finalError.source.name,
                    retryCount = attempt - 1,
                    sessionId = sessionId,
                    routedAccountId = currentAccount?.id ?: effectiveAccountId,
                    routedAccountEmail = currentAccount?.email ?: effectiveAccountEmail,
                    isRelayed = isRelayed
                )
            }
        }
    }

    companion object {
        const val MAX_RETRIES = 6
        const val BASE_DELAY_MS = 500L
        const val DEFAULT_MAX_IN_PLACE_429_RETRIES = OfficialPassthroughRetryHandler.DEFAULT_MAX_IN_PLACE_429_RETRIES
        const val FAST_RELAY_MAX_IN_PLACE_429_RETRIES = OfficialPassthroughRetryHandler.FAST_RELAY_MAX_IN_PLACE_429_RETRIES

        internal fun resolveMaxInPlace429Retries(
            isRelayEnabled: Boolean,
            hasHealthyBackup: Boolean,
            isCurrentAccountLowOrDepleted: Boolean,
            strategy: AccountPoolRelayStrategy? = null
        ): Int = OfficialPassthroughRetryHandler.resolveMaxInPlace429Retries(
            isRelayEnabled = isRelayEnabled,
            hasHealthyBackup = hasHealthyBackup,
            isCurrentAccountLowOrDepleted = isCurrentAccountLowOrDepleted,
            strategy = strategy
        )

        internal fun calculateInPlace429BackoffMs(
            attemptCount: Int,
            hasHealthyBackup: Boolean,
            jitterMs: Long = (0L..100L).random()
        ): Long = OfficialPassthroughRetryHandler.calculateInPlace429BackoffMs(
            attemptCount = attemptCount,
            hasHealthyBackup = hasHealthyBackup,
            jitterMs = jitterMs
        )
    }
}

private val SESSION_ID_JSON_REGEX = Regex("""["'](?:conversationId|sessionId|session_id)["']\s*:\s*["']([^"']+)["']""")
private val CONVERSATION_PROMPT_REGEX = Regex("""Conversation ID:\s*([0-9a-fA-F\-]{36})""")
private const val MAX_SESSION_SNIPPET_CHARS = 8192

internal fun extractSessionIdFromContent(headerSessionId: String?, rawBodySnippet: CharSequence?): String? {
    if (!headerSessionId.isNullOrBlank()) {
        return headerSessionId.trim()
    }
    if (!rawBodySnippet.isNullOrEmpty()) {
        val snippet = if (rawBodySnippet.length > MAX_SESSION_SNIPPET_CHARS) rawBodySnippet.subSequence(0, MAX_SESSION_SNIPPET_CHARS) else rawBodySnippet
        com.yuzhiqiang.antigravity.proxy.activity.ContextCompressionDetector.extractSessionId(snippet)?.let { return it }
        SESSION_ID_JSON_REGEX.find(snippet)?.groupValues?.get(1)?.takeIf { it.isNotBlank() }?.let {
            return it.trim()
        }
        CONVERSATION_PROMPT_REGEX.find(snippet)?.groupValues?.get(1)?.takeIf { it.isNotBlank() }?.let {
            return it.trim()
        }
    }
    return null
}

internal fun extractSessionId(call: ApplicationCall, rawBodySnippet: CharSequence?): String? {
    val fromHeader = call.request.headers["X-Conversation-Id"]
        ?: call.request.headers["X-Session-Id"]
        ?: call.request.headers["conversation-id"]
        ?: call.request.headers["session-id"]
        ?: call.request.queryParameters["session_id"]
        ?: call.request.queryParameters["sessionId"]
    return extractSessionIdFromContent(fromHeader, rawBodySnippet)
}

internal fun extractSessionId(call: ApplicationCall, rawBody: ByteArray): String? {
    if (rawBody.isEmpty()) return extractSessionId(call, null as CharSequence?)
    val snippet = rawBody.decodeToString(0, minOf(rawBody.size, MAX_SESSION_SNIPPET_CHARS))
    return extractSessionId(call, snippet)
}

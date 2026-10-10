package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.service.resolveActivityIdentity
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ContextCompressionDetector
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import io.ktor.client.HttpClient
import io.ktor.client.request.prepareRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.request.httpMethod
import io.ktor.server.request.queryString
import io.ktor.server.response.respondTextWriter
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager

internal class OfficialPassthroughForwarder(
    private val configRepository: ConfigRepository,
    private val actualPortProvider: () -> Int,
    private val accountPoolManager: AccountPoolManager? = null,
    private val messageFormatter: ProxyMessageFormatter = ProxyMessageFormatter.Default,
    private val externalFallbackEmailProvider: () -> String? = { null },
    private val modelRegistryPort: ModelRegistryPort,
    private val gatewayClientProvider: (com.yuzhiqiang.antigravity.domain.model.account.AccountInfo?) -> HttpClient = { StudioHttpClientFactory.gatewayClient },
    circuitBreaker: com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker? = null,
    telemetryTracker: com.yuzhiqiang.antigravity.proxy.pool.AccountTelemetryTracker? = null
) {
    private val circuitBreaker: com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker =
        circuitBreaker ?: accountPoolManager?.circuitBreaker ?: com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker()
    private val telemetryTracker: com.yuzhiqiang.antigravity.proxy.pool.AccountTelemetryTracker =
        telemetryTracker ?: accountPoolManager?.telemetryTracker
        ?: com.yuzhiqiang.antigravity.proxy.pool.AccountTelemetryTracker()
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
        val replayable = com.yuzhiqiang.antigravity.proxy.server.buffer.HeapReplayableRequestBody(rawBody)
        forwardOfficial(call, path, replayable, modelId, timing)
    }

    suspend fun forwardOfficial(
        call: ApplicationCall,
        path: String,
        rawBody: com.yuzhiqiang.antigravity.proxy.server.buffer.ReplayableRequestBody,
        modelId: String?,
        timing: RequestTiming
    ) {
        val isDebug = configRepository.currentConfig.isDebugMode
        val requestHeaders = if (isDebug) extractRequestHeaders(call) else null
        val requestBody = OfficialPassthroughRequestSupport.debugBody(rawBody, isDebug)
        val resolvedModelId = modelId ?: extractPathModelId(path)
        val shouldRecord = isAiChatOrCompletion(path, resolvedModelId) || configRepository.currentConfig.collectNonChatLogs
        val snippetLen = minOf(rawBody.size, MAX_SESSION_SNIPPET_CHARS.toLong()).toInt()
        val bodySnippet = if (snippetLen > 0) rawBody.sniffPrefix(snippetLen).decodeToString() else ""
        val compressionDetection = ContextCompressionDetector.detect(bodySnippet, path)
        val sessionId = extractSessionId(call, bodySnippet) ?: compressionDetection.extractedSessionId

        val incomingAuth = call.request.headers[HttpHeaders.Authorization]
        val incomingToken = incomingAuth?.removePrefix("Bearer ")?.removePrefix("bearer ")?.trim()

        val hostFromToken = if (!incomingToken.isNullOrBlank()) {
            accountPoolManager?.findAccountByToken(incomingToken)
        } else null

        val clientSource = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(call, sessionId)
        val hostAccount = hostFromToken
            ?: accountPoolManager?.getEffectiveHostAccount(clientSource = clientSource)

        val isAiChat = isAiChatOrCompletion(path, resolvedModelId)
        val family = AccountQuotaSnapshot.resolveModelFamily(resolvedModelId)
        val isPoolEnabled = accountPoolManager?.isRelayEnabled == true
        val isAuxiliaryTask = compressionDetection.state == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.TITLE_GENERATION ||
                compressionDetection.state == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.WEB_SEARCH ||
                compressionDetection.state == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.TERMINAL_CLASSIFIER ||
                compressionDetection.state == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.COMPRESSION_TASK
        val servingAccount = if (isAiChat) {
            accountPoolManager?.getOrSelectServingAccount(
                hostAccount = hostAccount,
                clientSource = clientSource,
                modelId = resolvedModelId,
                sessionId = sessionId,
                isAuxiliaryTask = isAuxiliaryTask
            )
        } else {
            accountPoolManager?.getActiveServingAccountForControlPlane(
                hostAccount = hostAccount,
                clientSource = clientSource
            ) ?: hostAccount
        }
        var currentAccount = if (isAiChat && isPoolEnabled) {
            servingAccount
        } else {
            servingAccount ?: hostAccount
        }
        val activeStrategy = if (isPoolEnabled) accountPoolManager.activeStrategy else null
        val isDifferentAccount = currentAccount != null && hostAccount != null && currentAccount.id != hostAccount.id
        var isRelayed = isDifferentAccount
        val isFailoverRelayed = isDifferentAccount && (activeStrategy == null || activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY)

        val fallbackEmail = if (currentAccount == null && hostAccount == null) {
            externalFallbackEmailProvider()
        } else null
        val effectiveAccountId = currentAccount?.id ?: hostAccount?.id ?: fallbackEmail
        val effectiveAccountEmail = currentAccount?.email ?: hostAccount?.email ?: fallbackEmail
        val hostEmail = hostAccount?.email ?: fallbackEmail

        val routeTag = when {
            activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> "(🔄负载均衡)"
            activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> "(🔗粘性会话)"
            activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> "(⏳重置优先)"
            !isDifferentAccount -> "(主账号原生)"
            activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> "(⚡️故障转移)"
            else -> "(⚡️换号生效)"
        }

        AppLog.i("Proxy/Forwarder") {
            "🌐 官方转发 [$path] | 客户端=$clientSource | 原主账号=${hostEmail ?: "未知"} | 实际响应账号=${effectiveAccountEmail ?: "未知"} $routeTag | 压缩状态=${compressionDetection.state}"
        }

        val isStreaming = path.contains("streamGenerateContent") ||
                (call.request.headers[HttpHeaders.Accept]?.contains("text/event-stream") == true)

        if (isAiChat && isPoolEnabled && currentAccount == null) {
            val familyName = (family ?: "Gemini/Claude").replaceFirstChar { it.uppercase() }
            val reason = accountPoolManager?.resolvePreflightNoAccountReason(family, resolvedModelId)
            val config = configRepository.currentConfig.accountPoolRelayConfig
            val threshold = config.effectiveCandidateMinPercent
            val errorMessage = when (reason) {
                com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.PreflightNoAccountReason.NO_ACCOUNTS ->
                    messageFormatter.accountsNoneAvailableError(familyName)
                com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.PreflightNoAccountReason.CLAUDE_RESTRICTED ->
                    messageFormatter.accountsClaudeRestrictedError()
                com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.PreflightNoAccountReason.ALL_TRULY_EXHAUSTED ->
                    messageFormatter.accountsQuotaExhaustedError(familyName)
                com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.PreflightNoAccountReason.ALL_RATE_LIMITED ->
                    messageFormatter.accountsAllRateLimitedError(familyName)
                com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.PreflightNoAccountReason.ALL_BELOW_THRESHOLD ->
                    messageFormatter.accountsAllBelowThresholdError(familyName, threshold)
                com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.PreflightNoAccountReason.GENERIC_UNQUALIFIED, null ->
                    messageFormatter.accountsAllExhaustedError(familyName)
            }
            AppLog.w("Proxy/Forwarder") {
                "⚠️ 账号池无法为 [$familyName] 分配服务账号（原因=$reason）: $errorMessage，拦截请求并直接报错给下游"
            }
            val preLogId = if (shouldRecord) {
                ActivityRecorder.startActivity(
                    method = call.request.httpMethod.value,
                    path = path,
                    modelIdentity = resolvedModelId?.let {
                        ModelObservation(requestedModelId = it, catalogModelId = it).resolveActivityIdentity(modelRegistryPort.snapshot())
                    },
                    clientSource = clientSource,
                    providerName = "Official Cloud Code",
                    isOfficialPassthrough = true,
                    timestamp = timing.wallTimeMs,
                    sessionId = sessionId,
                    hostAccountEmail = hostEmail,
                    routedAccountId = null,
                    routedAccountEmail = null,
                    routingStrategy = activeStrategy,
                    isRelayed = false,
                    compressionState = compressionDetection.state,
                    checkpointIndex = compressionDetection.checkpointIndex,
                    requestHeaders = requestHeaders,
                    requestBody = requestBody
                )
            } else null
            respondExhaustedError(
                call = call,
                path = path,
                modelId = resolvedModelId,
                timing = timing,
                logId = preLogId,
                isStreaming = isStreaming,
                errorMessage = errorMessage,
                sessionId = sessionId,
                hostAccountEmail = hostEmail,
                effectiveAccountId = null,
                effectiveAccountEmail = null
            )
            return
        }

        val initialDecision = accountPoolManager?.resolveSelectionDecision(
            currentAccount = currentAccount,
            hostAccount = hostAccount,
            modelId = resolvedModelId,
            isRelayed = isRelayed
        )

        val logId = if (shouldRecord) {
            ActivityRecorder.startActivity(
                method = call.request.httpMethod.value,
                path = path,
                modelIdentity = resolvedModelId?.let {
                    ModelObservation(requestedModelId = it, catalogModelId = it).resolveActivityIdentity(modelRegistryPort.snapshot())
                },
                clientSource = clientSource,
                providerName = "Official Cloud Code",
                isOfficialPassthrough = true,
                timestamp = timing.wallTimeMs,
                sessionId = sessionId,
                hostAccountEmail = hostEmail,
                routedAccountId = effectiveAccountId,
                routedAccountEmail = effectiveAccountEmail,
                routingStrategy = activeStrategy,
                isRelayed = isFailoverRelayed,
                compressionState = compressionDetection.state,
                checkpointIndex = compressionDetection.checkpointIndex,
                requestHeaders = requestHeaders,
                requestBody = requestBody,
                selectionDecision = initialDecision
            )
        } else {
            null
        }
        if (logId != null) {
            com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.registerAsyncPortResolutionIfNeeded(
                call = call,
                detectedSource = clientSource,
                sessionId = sessionId,
                logId = logId,
                proxyPort = actualPortProvider()
            )
        }
        val requestId = logId ?: java.util.UUID.randomUUID().toString()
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
                AppLog.w("Proxy/Forwarder", throwable = error) {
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
        val maxRetries = 6
        var lastInPlaceBackoffMs = 0L
        val baseDelayMs = 500L
        var attempt = 0
        var responseStarted = false
        var lastStatus = 200
        var lastErrorMessage: String? = null
        var lastErrorSource: StreamErrorSource? = null
        var failureStage = "upstream-request"

        var tokenRefreshed = false

        var currentRawBody = rawBody
        var forceSanitized = false

        try {
            while (attempt <= maxRetries) {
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
                        val respondingAccountEmail = currentAccount?.email ?: hostEmail ?: messageFormatter.commonUnknown()

                        // 1. 首包前遭遇 429 ResourceExhausted / Rate Limit
                        if (lastStatus == 429) {
                            val failedId = currentAccount?.id ?: hostAccount?.id
                            if (failedId != null) {
                                circuitBreaker.recordFailure(failedId, family, 429)
                                telemetryTracker.recordObservation(failedId, timing.elapsedMs(), false)
                            }
                            val breakerState = if (failedId != null) circuitBreaker.getBreakerState(failedId, family) else null
                            val consecutiveFailures = breakerState?.consecutiveFailures ?: 1
                            val isBreakerOpen = breakerState?.state == com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker.State.OPEN

                            val hasHealthyBackup = if (accountPoolManager?.isRelayEnabled == true && failedId != null) {
                                accountPoolManager.getRankedBackupCandidates(hostAccountId = null, modelId = resolvedModelId)
                                    .any { it.id != failedId && accountPoolManager.hasFiveHourQuotaRemaining(it.id, family, resolvedModelId) }
                            } else {
                                false
                            }
                            val isCurrentAccountLowOrDepleted = if (accountPoolManager != null && failedId != null) {
                                !accountPoolManager.hasFiveHourQuotaRemaining(failedId, family, resolvedModelId) ||
                                        accountPoolManager.isAccountBelowThreshold(failedId, resolvedModelId)
                            } else {
                                false
                            }
                            val retryAfterMs = com.yuzhiqiang.antigravity.proxy.network.RetryAfterParser.parseRetryAfterMs(response.headers)
                            val hasLongRetryAfter = (retryAfterMs ?: 0L) > 2_000L
                            val effectiveMaxInPlaceRetries = if (hasLongRetryAfter && hasHealthyBackup) {
                                0 // 上游明确要求等待超过2秒且池中有备用账号，立刻换号接力，不浪费原地时间
                            } else {
                                resolveMaxInPlace429Retries(
                                    isRelayEnabled = accountPoolManager?.isRelayEnabled == true,
                                    hasHealthyBackup = hasHealthyBackup,
                                    isCurrentAccountLowOrDepleted = isCurrentAccountLowOrDepleted,
                                    strategy = activeStrategy
                                )
                            }
                            val totalSameAccountAttempts = effectiveMaxInPlaceRetries + 1

                            // 1.1 偶发瞬时速率/并发抖动：断路器未熔断且在原地重试限额内
                            if (!isBreakerOpen && consecutiveFailures <= effectiveMaxInPlaceRetries) {
                                val computedBackoff = calculateInPlace429BackoffMs(
                                    attemptCount = consecutiveFailures,
                                    hasHealthyBackup = hasHealthyBackup
                                )
                                val inPlaceBackoff = if (retryAfterMs != null && retryAfterMs > 0L) {
                                    maxOf(computedBackoff, minOf(retryAfterMs, 3_000L))
                                } else {
                                    computedBackoff
                                }
                                lastInPlaceBackoffMs = inPlaceBackoff
                                AppLog.w("Proxy/Forwarder") {
                                    "⚠️ 账号 $respondingAccountEmail 遭遇 429 速率限制（同账号第 $consecutiveFailures/$totalSameAccountAttempts 次，Retry-After=${retryAfterMs ?: 0}ms），原地退避 ${inPlaceBackoff}ms 后使用同一账号重试..."
                                }
                                return@execute OfficialResponseHandlingResult(
                                    status = 429,
                                    retryNeeded = true,
                                    errorMessage = "账号 $respondingAccountEmail 遇到瞬时速率限制，正在退避重试 ($consecutiveFailures/$totalSameAccountAttempts)...",
                                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                )
                            }

                            // 1.2 达到同账号重试上限或断路器已熔断：触发智能切号接力
                            if (accountPoolManager?.isRelayEnabled == true) {
                                AppLog.w("Proxy/Forwarder") {
                                    "⚠️ 账号 $respondingAccountEmail 遭遇 429 (连续失败 $consecutiveFailures 次, 断路器=${breakerState?.state})，触发智能切号接力..."
                                }
                                val nextAccount = if (failedId != null) {
                                    accountPoolManager.handle429AndSelectNext(
                                        failedAccountId = failedId,
                                        hostAccountId = hostAccount?.id,
                                        modelId = resolvedModelId,
                                        sessionId = sessionId
                                    )
                                } else null
                                if (nextAccount != null) {
                                    currentAccount = nextAccount
                                    isRelayed = true
                                    lastInPlaceBackoffMs = 0L // 换号后清空原地延迟，秒级发起请求
                                    if (logId != null) {
                                        val newDecision = accountPoolManager?.resolveSelectionDecision(
                                            currentAccount = nextAccount,
                                            hostAccount = hostAccount,
                                            modelId = resolvedModelId,
                                            isRelayed = true
                                        )
                                        ActivityRecorder.updateRoutedAccount(
                                            logId,
                                            nextAccount.id,
                                            nextAccount.email,
                                            isRelayed = (activeStrategy == null || activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY),
                                            routingStrategy = activeStrategy,
                                            selectionDecision = newDecision
                                        )
                                    }
                                    return@execute OfficialResponseHandlingResult(
                                        status = 429,
                                        retryNeeded = true,
                                        errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, messageFormatter.accountsRelayReasonRateLimit()),
                                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                    )
                                } else {
                                    if (attempt < maxRetries) {
                                        val fallbackBackoff = minOf(2000L, 800L * attempt) + (0L..150L).random()
                                        lastInPlaceBackoffMs = fallbackBackoff
                                        AppLog.w("Proxy/Forwarder") {
                                            "⚠️ 账号池暂无其他可用账号，当前账号 $respondingAccountEmail 退避 ${fallbackBackoff}ms 后进行第 ${attempt + 1} 次重试保底..."
                                        }
                                        return@execute OfficialResponseHandlingResult(
                                            status = 429,
                                            retryNeeded = true,
                                            errorMessage = "账号 $respondingAccountEmail 遇到 429 限流，正在退避重试...",
                                            errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                        )
                                    } else {
                                        val familyName = (family ?: "Gemini/Claude").replaceFirstChar { it.uppercase() }
                                        val respondingId = currentAccount?.id ?: hostAccount?.id
                                        val isCurrentAccountQuotaZero = if (respondingId != null) {
                                            accountPoolManager.isAccountQuotaZero(respondingId, family, resolvedModelId)
                                        } else false

                                        val exhaustedMsg = if (isCurrentAccountQuotaZero) {
                                            messageFormatter.accountsQuotaExhaustedError(familyName)
                                        } else {
                                            messageFormatter.accountRateLimitedError(respondingAccountEmail, familyName)
                                        }
                                        AppLog.w("Proxy/Forwarder") {
                                            "⚠️ 账号 $respondingAccountEmail 持续遭遇 429 且重试耗尽（额度清零=$isCurrentAccountQuotaZero），账号池针对 [$familyName] 无可用备用账号，停止重试并报错给下游: $exhaustedMsg"
                                        }
                                        return@execute OfficialResponseHandlingResult(
                                            status = 429,
                                            retryNeeded = false,
                                            errorMessage = exhaustedMsg,
                                            errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                        )
                                    }
                                }
                            }
                        }

                        // 1.3 首包前遭遇 5xx Upstream Server Error (500..599)
                        if (lastStatus in 500..599) {
                            val failedId = currentAccount?.id ?: hostAccount?.id
                            if (failedId != null) {
                                circuitBreaker.recordFailure(failedId, family, lastStatus)
                                telemetryTracker.recordObservation(failedId, timing.elapsedMs(), false)
                            }
                            val breakerState = if (failedId != null) circuitBreaker.getBreakerState(failedId, family) else null
                            val consecutiveFailures = breakerState?.consecutiveFailures ?: 1
                            val isBreakerOpen = breakerState?.state == com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker.State.OPEN

                            // 1.3.1 偶发上游抖动（503 等）：当前账号首先允许 1 次原地退避重试
                            if (!isBreakerOpen && consecutiveFailures <= 1 && attempt < maxRetries) {
                                val inPlaceBackoff = 400L + (attempt * 200L).coerceAtMost(800L) + (0L..150L).random()
                                lastInPlaceBackoffMs = inPlaceBackoff
                                AppLog.w("Proxy/Forwarder") {
                                    "⚠️ 账号 $respondingAccountEmail 遭遇上游服务错误 HTTP $lastStatus（同账号初次遇到），原地退避 ${inPlaceBackoff}ms 重试当前账号..."
                                }
                                return@execute OfficialResponseHandlingResult(
                                    status = lastStatus,
                                    retryNeeded = true,
                                    errorMessage = "账号 $respondingAccountEmail 遇到上游服务异常 HTTP $lastStatus，正在退避重试...",
                                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                )
                            }

                            // 1.3.2 当前账号重试依旧失败，或断路器已熔断：触发换到其他账号尝试
                            if (accountPoolManager?.isRelayEnabled == true && failedId != null) {
                                AppLog.w("Proxy/Forwarder") {
                                    "⚠️ 账号 $respondingAccountEmail 遭遇上游服务错误 HTTP $lastStatus（同账号重试仍失败，连续失败 $consecutiveFailures 次），触发智能换号..."
                                }
                                val nextAccount = accountPoolManager.handle429AndSelectNext(
                                    failedAccountId = failedId,
                                    hostAccountId = hostAccount?.id,
                                    reason = RelayReason.Custom("上游服务错误 HTTP $lastStatus"),
                                    modelId = resolvedModelId,
                                    sessionId = sessionId
                                )
                                if (nextAccount != null) {
                                    currentAccount = nextAccount
                                    isRelayed = true
                                    lastInPlaceBackoffMs = 0L
                                    if (logId != null) {
                                        val newDecision = accountPoolManager?.resolveSelectionDecision(
                                            currentAccount = nextAccount,
                                            hostAccount = hostAccount,
                                            modelId = resolvedModelId,
                                            isRelayed = true
                                        )
                                        ActivityRecorder.updateRoutedAccount(
                                            logId,
                                            nextAccount.id,
                                            nextAccount.email,
                                            isRelayed = (activeStrategy == null || activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY),
                                            routingStrategy = activeStrategy,
                                            selectionDecision = newDecision
                                        )
                                    }
                                    return@execute OfficialResponseHandlingResult(
                                        status = lastStatus,
                                        retryNeeded = true,
                                        errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, "上游服务异常(HTTP $lastStatus)重试失败已换号"),
                                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                    )
                                }
                            }

                            // 1.3.3 若无其他账号可换或未开启接力，只要总重试未超限，继续退避重试保底
                            if (attempt < maxRetries) {
                                val backoff = minOf(2000L, 500L * attempt) + (0L..150L).random()
                                lastInPlaceBackoffMs = backoff
                                AppLog.w("Proxy/Forwarder") {
                                    "⚠️ 账号 $respondingAccountEmail 遭遇上游错误 HTTP $lastStatus，无可用候选账号，退避 ${backoff}ms 继续重试..."
                                }
                                return@execute OfficialResponseHandlingResult(
                                    status = lastStatus,
                                    retryNeeded = true,
                                    errorMessage = "上游服务持续异常(HTTP $lastStatus)，正在重试...",
                                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                )
                            }
                        }

                        // 2. 首包前遭遇 401 Unauthorized：触发后台静默续签
                        val account = currentAccount
                        if (lastStatus == 401 && accountPoolManager?.isRelayEnabled == true && account != null) {
                            val refreshResult = accountPoolManager.refreshAccountToken(account.id)
                            if (refreshResult.isSuccess) {
                                currentAccount = refreshResult.getOrThrow()
                                tokenRefreshed = true
                                return@execute OfficialResponseHandlingResult(
                                    status = 401,
                                    retryNeeded = true,
                                    errorMessage = messageFormatter.accountsRelayTokenRefreshed(),
                                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                )
                            } else {
                                val nextAccount = accountPoolManager.handle429AndSelectNext(
                                    failedAccountId = account.id,
                                    hostAccountId = hostAccount?.id,
                                    reason = RelayReason.AuthFailed,
                                    modelId = resolvedModelId,
                                    sessionId = sessionId
                                )
                                if (nextAccount != null) {
                                    currentAccount = nextAccount
                                    isRelayed = true
                                    return@execute OfficialResponseHandlingResult(
                                        status = 401,
                                        retryNeeded = true,
                                        errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, messageFormatter.accountsRelayReasonAuth()),
                                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                    )
                                }
                            }
                        }

                        // 3. 首包前遭遇 400 INVALID_ARGUMENT（跨模型切换脏历史/未签名 tool call）：触发强制全量消毒自愈重试
                        if (lastStatus == 400 && !forceSanitized) {
                            forceSanitized = true
                            AppLog.i("Proxy/Forwarder") { "官方返回 400 INVALID_ARGUMENT，检测到跨模型上下文异常，触发强制深度消毒自愈重试..." }
                            return@execute OfficialResponseHandlingResult(
                                status = 400,
                                retryNeeded = true,
                                errorMessage = "官方返回 400 INVALID_ARGUMENT，已触发强制上下文消毒重试",
                                errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                            )
                        }

                        // 4. 首包前遭遇 403 Forbidden（权限不足或模型受限）：自动接力到账号池下一个健康备用号
                        if (lastStatus == 403 && accountPoolManager?.isRelayEnabled == true) {
                            val failedId = currentAccount?.id ?: hostAccount?.id
                            val nextAccount = if (failedId != null) {
                                accountPoolManager.handle429AndSelectNext(
                                    failedAccountId = failedId,
                                    hostAccountId = hostAccount?.id,
                                    reason = RelayReason.Forbidden,
                                    modelId = resolvedModelId,
                                    sessionId = sessionId
                                )
                            } else null
                            if (nextAccount != null) {
                                currentAccount = nextAccount
                                isRelayed = true
                                if (logId != null) {
                                    val newDecision = accountPoolManager?.resolveSelectionDecision(
                                        currentAccount = nextAccount,
                                        hostAccount = hostAccount,
                                        modelId = resolvedModelId,
                                        isRelayed = true
                                    )
                                    ActivityRecorder.updateRoutedAccount(
                                        logId,
                                        nextAccount.id,
                                        nextAccount.email,
                                        isRelayed = (activeStrategy == null || activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY),
                                        routingStrategy = activeStrategy,
                                        selectionDecision = newDecision
                                    )
                                }
                                return@execute OfficialResponseHandlingResult(
                                    status = 403,
                                    retryNeeded = true,
                                    errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, messageFormatter.accountsRelayReasonForbidden()),
                                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                )
                            } else {
                                val familyName = (family ?: "Gemini/Claude").replaceFirstChar { it.uppercase() }
                                val forbiddenMsg = messageFormatter.accountForbiddenError(respondingAccountEmail, familyName)
                                AppLog.w("Proxy/Forwarder") {
                                    "⚠️ 账号 $respondingAccountEmail 遭遇 403，且账号池针对 [$familyName] 无可用备用账号，果断停止重试并报错给下游: $forbiddenMsg"
                                }
                                return@execute OfficialResponseHandlingResult(
                                    status = 403,
                                    retryNeeded = false,
                                    errorMessage = forbiddenMsg,
                                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                                )
                            }
                        }

                        responseHandler.handle(
                            call = call,
                            path = path,
                            modelId = resolvedModelId,
                            timing = timing,
                            logId = logId,
                            isDebug = isDebug,
                            isStreaming = isStreaming,
                            attempt = attempt,
                            canRetryStatus = attempt <= maxRetries,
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
                    if (error is kotlinx.coroutines.CancellationException) throw error
                    val failure = requestFailure(error, StreamErrorSource.UPSTREAM_TRANSPORT)
                    lastStatus = failure.statusCode
                    lastErrorMessage = failure.message
                    lastErrorSource = failure.source
                    AppLog.w("Proxy/Forwarder", throwable = error) {
                        "官方透传失败 requestId=$requestId stage=$failureStage attempt=$attempt status=$lastStatus source=$lastErrorSource"
                    }
                    val failedId = currentAccount?.id ?: hostAccount?.id
                    if (failedId != null) {
                        circuitBreaker.recordFailure(failedId, family, lastStatus)
                        telemetryTracker.recordObservation(failedId, timing.elapsedMs(), false)
                    }

                    // 遇到上游异常立即故障转移至健康备用账号，避免在同一故障账号上盲目耗时等待
                    if (accountPoolManager?.isRelayEnabled == true && failedId != null && attempt <= maxRetries) {
                        val nextAccount = accountPoolManager.handle429AndSelectNext(
                            failedAccountId = failedId,
                            hostAccountId = hostAccount?.id,
                            reason = RelayReason.Custom(lastErrorMessage),
                            modelId = resolvedModelId,
                            sessionId = sessionId
                        )
                        if (nextAccount != null) {
                            currentAccount = nextAccount
                            isRelayed = true
                            lastInPlaceBackoffMs = 0L
                            if (logId != null) {
                                val newDecision = accountPoolManager?.resolveSelectionDecision(
                                    currentAccount = nextAccount,
                                    hostAccount = hostAccount,
                                    modelId = resolvedModelId,
                                    isRelayed = true
                                )
                                ActivityRecorder.updateRoutedAccount(
                                    logId,
                                    nextAccount.id,
                                    nextAccount.email,
                                    isRelayed = (activeStrategy == null || activeStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY),
                                    routingStrategy = activeStrategy,
                                    selectionDecision = newDecision
                                )
                            }
                            continue
                        }
                    }

                    if (attempt <= maxRetries) {
                        val backoffMs = com.yuzhiqiang.antigravity.core.concurrency.calculateExponentialBackoff(
                            attempt,
                            baseDelayMs
                        )
                        failureStage = "retry-backoff"
                        delay(backoffMs.milliseconds)
                        continue
                    }
                    break
                }

                if (retryNeeded && attempt <= maxRetries) {
                    val backoffMs = when {
                        lastInPlaceBackoffMs > 0L -> {
                            val d = lastInPlaceBackoffMs
                            lastInPlaceBackoffMs = 0L
                            d
                        }

                        isRelayed -> 50L // 若发生账号接力换号，仅做 50ms 极短平滑延迟，立即重新发请求
                        else -> com.yuzhiqiang.antigravity.core.concurrency.calculateExponentialBackoff(attempt, baseDelayMs)
                    }
                    failureStage = "retry-backoff"
                    delay(backoffMs.milliseconds)
                    continue
                }
            }
        } catch (error: kotlinx.coroutines.CancellationException) {
            val failure = requestFailure(error)
            AppLog.w("Proxy/Forwarder", throwable = error) {
                "官方透传取消 requestId=$requestId stage=$failureStage status=${failure.statusCode} source=${failure.source}"
            }
            // 包含重试退避等待期间的取消；已交付的响应由 handler 自行收口。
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

        if (!responseStarted) {
            val finalStatus = if (lastStatus >= 400) lastStatus else 502
            // 当重试全部耗尽时（attempt > maxRetries），lastErrorMessage 可能残留的是中间态的
            // "接力通知"（如 "A 上游服务异常，已自动切换至 B 接力服务"），这类运维级消息不应
            // 作为最终错误发给宿主。此处合成面向用户的汇总错误，原始 lastErrorMessage 仍保留
            // 在下方 ActivityRecorder.finishActivity 中用于运维日志。
            val effectiveMessage = if (attempt > maxRetries) {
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
                AppLog.w("Proxy/Forwarder", throwable = error) {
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
    }

    private suspend fun respondExhaustedError(
        call: ApplicationCall,
        path: String,
        modelId: String?,
        timing: RequestTiming,
        logId: String?,
        isStreaming: Boolean,
        errorMessage: String,
        sessionId: String?,
        hostAccountEmail: String?,
        effectiveAccountId: String?,
        effectiveAccountEmail: String?
    ) {
        val finalStatus = 429
        val requestId = logId ?: java.util.UUID.randomUUID().toString()
        var deliveryFailure: NeutralStreamChunk.Error? = null
        try {
            if (isStreaming) {
                val cloudCode = path.contains("/v1internal")
                val encoder = ResponseEncoder.newStreamEncoder(cloudCode, modelId)
                val errFrames = encoder.encode(NeutralStreamChunk.Error(errorMessage, finalStatus))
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
                    HttpStatusCode.TooManyRequests,
                    errorMessage,
                    "resource_exhausted"
                )
            }
        } catch (error: Throwable) {
            deliveryFailure = requestFailure(error, StreamErrorSource.DOWNSTREAM_TRANSPORT)
            AppLog.w("Proxy/Forwarder", throwable = error) {
                "官方额度错误响应交付失败 requestId=$requestId stage=downstream-quota-error status=${deliveryFailure.statusCode} source=${deliveryFailure.source}"
            }
            throw error
        } finally {
            if (logId != null) {
                ActivityRecorder.finishActivity(
                    id = logId,
                    statusCode = deliveryFailure?.statusCode ?: finalStatus,
                    durationMs = timing.elapsedMs(),
                    errorMessage = deliveryFailure?.message ?: errorMessage,
                    errorSource = (deliveryFailure?.source ?: StreamErrorSource.STUDIO_PROXY).name,
                    retryCount = 0,
                    sessionId = sessionId,
                    hostAccountEmail = hostAccountEmail,
                    routedAccountId = effectiveAccountId,
                    routedAccountEmail = effectiveAccountEmail,
                    isRelayed = false,
                    isStreaming = isStreaming
                )
            }
        }
    }

    private fun isAiChatOrCompletion(path: String, modelId: String?): Boolean {
        if (!modelId.isNullOrBlank()) return true
        val lower = path.lowercase()
        return lower.contains("generatecontent") ||
                lower.contains("streamgeneratecontent") ||
                lower.contains("completecode") ||
                lower.contains("inlinecompletion") ||
                lower.contains("getcompletions") ||
                lower.contains("chat")
    }

    private fun extractPathModelId(path: String): String? {
        if (!path.contains("/models/")) return null
        return path.substringAfter("/models/", "")
            .substringBefore(":")
            .takeIf { it.isNotBlank() }
            ?.removePrefix("models/")
    }

    companion object {
        const val DEFAULT_MAX_IN_PLACE_429_RETRIES = 2
        const val FAST_RELAY_MAX_IN_PLACE_429_RETRIES = 1

        internal fun resolveMaxInPlace429Retries(
            isRelayEnabled: Boolean,
            hasHealthyBackup: Boolean,
            isCurrentAccountLowOrDepleted: Boolean,
            strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null
        ): Int {
            if (!isRelayEnabled || !hasHealthyBackup) {
                return DEFAULT_MAX_IN_PLACE_429_RETRIES
            }
            if (isCurrentAccountLowOrDepleted ||
                strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN
            ) {
                return 0
            }
            return FAST_RELAY_MAX_IN_PLACE_429_RETRIES
        }

        internal fun calculateInPlace429BackoffMs(
            attemptCount: Int,
            hasHealthyBackup: Boolean,
            jitterMs: Long = (0L..100L).random()
        ): Long {
            val boundedJitter = jitterMs.coerceIn(0L, 150L)
            return when {
                hasHealthyBackup -> 250L + boundedJitter
                attemptCount <= 1 -> 300L + boundedJitter
                else -> 700L + boundedJitter
            }
        }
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
        ContextCompressionDetector.extractSessionId(snippet)?.let { return it }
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

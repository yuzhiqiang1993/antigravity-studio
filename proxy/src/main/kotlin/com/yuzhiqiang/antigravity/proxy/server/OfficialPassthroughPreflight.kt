package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.service.resolveActivityIdentity
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.CompressionDetectionResult
import com.yuzhiqiang.antigravity.proxy.activity.ContextCompressionDetector
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.buffer.ReplayableRequestBody
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.request.httpMethod
import io.ktor.server.response.respondTextWriter

internal data class OfficialPassthroughPreflightContext(
    val isDebug: Boolean,
    val requestHeaders: Map<String, String>?,
    val requestBody: String?,
    val resolvedModelId: String?,
    val family: String?,
    val shouldRecord: Boolean,
    val compressionDetection: CompressionDetectionResult,
    val sessionId: String?,
    val clientSource: String,
    val hostAccount: AccountInfo?,
    val initialAccount: AccountInfo?,
    val activeStrategy: AccountPoolRelayStrategy?,
    val isRelayed: Boolean,
    val isFailoverRelayed: Boolean,
    val effectiveAccountId: String?,
    val effectiveAccountEmail: String?,
    val hostEmail: String?,
    val isStreaming: Boolean,
    val initialDecision: AccountSelectionDecision?,
    val logId: String?,
    val requestId: String
)

internal sealed interface PreflightOutcome {
    data class Proceed(val context: OfficialPassthroughPreflightContext) : PreflightOutcome
    data object Handled : PreflightOutcome
}

/**
 * 官方透传转发前置校验器。
 *
 * 职责：
 * 1. 提取请求元数据、调试头与会话标识；
 * 2. 检测会话压缩状态并解析归属客户端来源；
 * 3. 门面解析有效主账号与目标调度服务账号；
 * 4. 账号池配额前置耗尽判定与直接拦截错误下发；
 * 5. 登记请求观测审计日志。
 */
internal class OfficialPassthroughPreflight(
    private val configRepository: ConfigRepository,
    private val accountPoolManager: AccountPoolManager?,
    private val messageFormatter: ProxyMessageFormatter,
    private val externalFallbackEmailProvider: () -> String?,
    private val modelRegistryPort: ModelRegistryPort,
    private val actualPortProvider: () -> Int
) {
    private val logTag = "Proxy/Preflight"

    suspend fun execute(
        call: ApplicationCall,
        path: String,
        rawBody: ReplayableRequestBody,
        modelId: String?,
        timing: RequestTiming
    ): PreflightOutcome {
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

        val currentAccount = if (isAiChat && isPoolEnabled) {
            servingAccount
        } else {
            servingAccount ?: hostAccount
        }
        val activeStrategy = if (isPoolEnabled) accountPoolManager.activeStrategy else null
        val isDifferentAccount = currentAccount != null && hostAccount != null && currentAccount.id != hostAccount.id
        val isRelayed = isDifferentAccount
        val isFailoverRelayed = isDifferentAccount && (activeStrategy == null || activeStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY)

        val fallbackEmail = if (currentAccount == null && hostAccount == null) {
            externalFallbackEmailProvider()
        } else null
        val effectiveAccountId = currentAccount?.id ?: hostAccount?.id ?: fallbackEmail
        val effectiveAccountEmail = currentAccount?.email ?: hostAccount?.email ?: fallbackEmail
        val hostEmail = hostAccount?.email ?: fallbackEmail

        val routeTag = when {
            activeStrategy == AccountPoolRelayStrategy.ROUND_ROBIN -> "(🔄负载均衡)"
            activeStrategy == AccountPoolRelayStrategy.STICKY_SESSION -> "(🔗粘性会话)"
            activeStrategy == AccountPoolRelayStrategy.RESET_FIRST -> "(⏳重置优先)"
            !isDifferentAccount -> "(主账号原生)"
            activeStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY -> "(⚡️故障转移)"
            else -> "(⚡️换号生效)"
        }

        AppLog.i(logTag) {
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
                AccountPoolManager.PreflightNoAccountReason.NO_ACCOUNTS ->
                    messageFormatter.accountsNoneAvailableError(familyName)
                AccountPoolManager.PreflightNoAccountReason.CLAUDE_RESTRICTED ->
                    messageFormatter.accountsClaudeRestrictedError()
                AccountPoolManager.PreflightNoAccountReason.ALL_TRULY_EXHAUSTED ->
                    messageFormatter.accountsQuotaExhaustedError(familyName)
                AccountPoolManager.PreflightNoAccountReason.ALL_RATE_LIMITED ->
                    messageFormatter.accountsAllRateLimitedError(familyName)
                AccountPoolManager.PreflightNoAccountReason.ALL_BELOW_THRESHOLD ->
                    messageFormatter.accountsAllBelowThresholdError(familyName, threshold)
                AccountPoolManager.PreflightNoAccountReason.GENERIC_UNQUALIFIED, null ->
                    messageFormatter.accountsAllExhaustedError(familyName)
            }
            AppLog.w(logTag) {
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
                isAuxiliaryTask = isAuxiliaryTask,
                errorMessage = errorMessage,
                sessionId = sessionId,
                hostAccountEmail = hostEmail,
                effectiveAccountId = null,
                effectiveAccountEmail = null
            )
            return PreflightOutcome.Handled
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

        return PreflightOutcome.Proceed(
            OfficialPassthroughPreflightContext(
                isDebug = isDebug,
                requestHeaders = requestHeaders,
                requestBody = requestBody,
                resolvedModelId = resolvedModelId,
                family = family,
                shouldRecord = shouldRecord,
                compressionDetection = compressionDetection,
                sessionId = sessionId,
                clientSource = clientSource,
                hostAccount = hostAccount,
                initialAccount = currentAccount,
                activeStrategy = activeStrategy,
                isRelayed = isRelayed,
                isFailoverRelayed = isFailoverRelayed,
                effectiveAccountId = effectiveAccountId,
                effectiveAccountEmail = effectiveAccountEmail,
                hostEmail = hostEmail,
                isStreaming = isStreaming,
                initialDecision = initialDecision,
                logId = logId,
                requestId = requestId
            )
        )
    }

    private suspend fun respondExhaustedError(
        call: ApplicationCall,
        path: String,
        modelId: String?,
        timing: RequestTiming,
        logId: String?,
        isStreaming: Boolean,
        isAuxiliaryTask: Boolean,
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
            if (isStreaming && !isAuxiliaryTask) {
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
            AppLog.w(logTag, throwable = error) {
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
        private const val MAX_SESSION_SNIPPET_CHARS = 8192
    }
}

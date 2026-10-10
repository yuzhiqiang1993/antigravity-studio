package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.pool.AccountCircuitBreaker
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.pool.AccountTelemetryTracker
import io.ktor.client.statement.HttpResponse

internal data class RetryDecision(
    val handlingResult: OfficialResponseHandlingResult,
    val nextAccount: AccountInfo? = null,
    val tokenRefreshed: Boolean = false,
    val forceSanitized: Boolean = false,
    val inPlaceBackoffMs: Long = 0L,
    val isRelayed: Boolean = false
)

internal data class TransportExceptionDecision(
    val statusCode: Int,
    val errorMessage: String?,
    val errorSource: StreamErrorSource,
    val nextAccount: AccountInfo? = null,
    val isRelayed: Boolean = false,
    val backoffMs: Long = 0L,
    val shouldRetry: Boolean = false
)

/**
 * 官方透传重试与接力决策器。
 *
 * 负责评估上游响应状态（429 限流、5xx 服务故障、401 凭据失效、400 参数格式异常、403 权限受限）
 * 及传输层网络异常，决定是原地退避重试、切号接力还是终止重试。
 */
internal class OfficialPassthroughRetryHandler(
    private val accountPoolManager: AccountPoolManager?,
    private val circuitBreaker: AccountCircuitBreaker,
    private val telemetryTracker: AccountTelemetryTracker,
    private val messageFormatter: ProxyMessageFormatter,
    private val maxRetries: Int = 6,
    private val baseDelayMs: Long = 500L
) {
    private val logTag = "Proxy/RetryHandler"

    suspend fun evaluateResponseStatus(
        response: HttpResponse,
        currentAccount: AccountInfo?,
        hostAccount: AccountInfo?,
        family: String?,
        resolvedModelId: String?,
        sessionId: String?,
        hostEmail: String?,
        attempt: Int,
        elapsedMs: Long,
        forceSanitized: Boolean,
        logId: String?
    ): RetryDecision? {
        val status = response.status.value
        val respondingAccountEmail = currentAccount?.email ?: hostEmail ?: messageFormatter.commonUnknown()
        val activeStrategy = if (accountPoolManager?.isRelayEnabled == true) accountPoolManager.activeStrategy else null

        // 1. 首包前遭遇 429 ResourceExhausted / Rate Limit
        if (status == 429) {
            val failedId = currentAccount?.id ?: hostAccount?.id
            if (failedId != null) {
                circuitBreaker.recordFailure(failedId, family, 429)
                telemetryTracker.recordObservation(failedId, elapsedMs, false)
            }
            val breakerState = if (failedId != null) circuitBreaker.getBreakerState(failedId, family) else null
            val consecutiveFailures = breakerState?.consecutiveFailures ?: 1
            val isBreakerOpen = breakerState?.state == AccountCircuitBreaker.State.OPEN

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
                0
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
                AppLog.w(logTag) {
                    "⚠️ 账号 $respondingAccountEmail 遭遇 429 速率限制（同账号第 $consecutiveFailures/$totalSameAccountAttempts 次，Retry-After=${retryAfterMs ?: 0}ms），原地退避 ${inPlaceBackoff}ms 后使用同一账号重试..."
                }
                return RetryDecision(
                    handlingResult = OfficialResponseHandlingResult(
                        status = 429,
                        retryNeeded = true,
                        errorMessage = "账号 $respondingAccountEmail 遇到瞬时速率限制，正在退避重试 ($consecutiveFailures/$totalSameAccountAttempts)...",
                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                    ),
                    inPlaceBackoffMs = inPlaceBackoff
                )
            }

            // 1.2 达到同账号重试上限或断路器已熔断：触发智能切号接力
            if (accountPoolManager?.isRelayEnabled == true) {
                AppLog.w(logTag) {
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
                    if (logId != null) {
                        val newDecision = accountPoolManager.resolveSelectionDecision(
                            currentAccount = nextAccount,
                            hostAccount = hostAccount,
                            modelId = resolvedModelId,
                            isRelayed = true
                        )
                        ActivityRecorder.updateRoutedAccount(
                            logId,
                            nextAccount.id,
                            nextAccount.email,
                            isRelayed = (activeStrategy == null || activeStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY),
                            routingStrategy = activeStrategy,
                            selectionDecision = newDecision
                        )
                    }
                    return RetryDecision(
                        handlingResult = OfficialResponseHandlingResult(
                            status = 429,
                            retryNeeded = true,
                            errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, messageFormatter.accountsRelayReasonRateLimit()),
                            errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                        ),
                        nextAccount = nextAccount,
                        isRelayed = true,
                        inPlaceBackoffMs = 0L
                    )
                } else {
                    if (attempt < maxRetries) {
                        val fallbackBackoff = minOf(2000L, 800L * attempt) + (0L..150L).random()
                        AppLog.w(logTag) {
                            "⚠️ 账号池暂无其他可用账号，当前账号 $respondingAccountEmail 退避 ${fallbackBackoff}ms 后进行第 ${attempt + 1} 次重试保底..."
                        }
                        return RetryDecision(
                            handlingResult = OfficialResponseHandlingResult(
                                status = 429,
                                retryNeeded = true,
                                errorMessage = "账号 $respondingAccountEmail 遇到 429 限流，正在退避重试...",
                                errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                            ),
                            inPlaceBackoffMs = fallbackBackoff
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
                        AppLog.w(logTag) {
                            "⚠️ 账号 $respondingAccountEmail 持续遭遇 429 且重试耗尽（额度清零=$isCurrentAccountQuotaZero），账号池针对 [$familyName] 无可用备用账号，停止重试并报错给下游: $exhaustedMsg"
                        }
                        return RetryDecision(
                            handlingResult = OfficialResponseHandlingResult(
                                status = 429,
                                retryNeeded = false,
                                errorMessage = exhaustedMsg,
                                errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                            )
                        )
                    }
                }
            }
        }

        // 1.3 首包前遭遇 5xx Upstream Server Error (500..599)
        if (status in 500..599) {
            val failedId = currentAccount?.id ?: hostAccount?.id
            if (failedId != null) {
                circuitBreaker.recordFailure(failedId, family, status)
                telemetryTracker.recordObservation(failedId, elapsedMs, false)
            }
            val breakerState = if (failedId != null) circuitBreaker.getBreakerState(failedId, family) else null
            val consecutiveFailures = breakerState?.consecutiveFailures ?: 1
            val isBreakerOpen = breakerState?.state == AccountCircuitBreaker.State.OPEN

            // 1.3.1 偶发上游抖动（503 等）：当前账号首先允许 1 次原地退避重试
            if (!isBreakerOpen && consecutiveFailures <= 1 && attempt < maxRetries) {
                val inPlaceBackoff = 400L + (attempt * 200L).coerceAtMost(800L) + (0L..150L).random()
                AppLog.w(logTag) {
                    "⚠️ 账号 $respondingAccountEmail 遭遇上游服务错误 HTTP $status（同账号初次遇到），原地退避 ${inPlaceBackoff}ms 重试当前账号..."
                }
                return RetryDecision(
                    handlingResult = OfficialResponseHandlingResult(
                        status = status,
                        retryNeeded = true,
                        errorMessage = "账号 $respondingAccountEmail 遇到上游服务异常 HTTP $status，正在退避重试...",
                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                    ),
                    inPlaceBackoffMs = inPlaceBackoff
                )
            }

            // 1.3.2 当前账号重试依旧失败，或断路器已熔断：触发换到其他账号尝试
            if (accountPoolManager?.isRelayEnabled == true && failedId != null) {
                AppLog.w(logTag) {
                    "⚠️ 账号 $respondingAccountEmail 遭遇上游服务错误 HTTP $status（同账号重试仍失败，连续失败 $consecutiveFailures 次），触发智能换号..."
                }
                val nextAccount = accountPoolManager.handle429AndSelectNext(
                    failedAccountId = failedId,
                    hostAccountId = hostAccount?.id,
                    reason = RelayReason.Custom("上游服务错误 HTTP $status"),
                    modelId = resolvedModelId,
                    sessionId = sessionId
                )
                if (nextAccount != null) {
                    if (logId != null) {
                        val newDecision = accountPoolManager.resolveSelectionDecision(
                            currentAccount = nextAccount,
                            hostAccount = hostAccount,
                            modelId = resolvedModelId,
                            isRelayed = true
                        )
                        ActivityRecorder.updateRoutedAccount(
                            logId,
                            nextAccount.id,
                            nextAccount.email,
                            isRelayed = (activeStrategy == null || activeStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY),
                            routingStrategy = activeStrategy,
                            selectionDecision = newDecision
                        )
                    }
                    return RetryDecision(
                        handlingResult = OfficialResponseHandlingResult(
                            status = status,
                            retryNeeded = true,
                            errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, "上游服务异常(HTTP $status)重试失败已换号"),
                            errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                        ),
                        nextAccount = nextAccount,
                        isRelayed = true,
                        inPlaceBackoffMs = 0L
                    )
                }
            }

            // 1.3.3 若无其他账号可换或未开启接力，只要总重试未超限，继续退避重试保底
            if (attempt < maxRetries) {
                val backoff = minOf(2000L, 500L * attempt) + (0L..150L).random()
                AppLog.w(logTag) {
                    "⚠️ 账号 $respondingAccountEmail 遭遇上游错误 HTTP $status，无可用候选账号，退避 ${backoff}ms 继续重试..."
                }
                return RetryDecision(
                    handlingResult = OfficialResponseHandlingResult(
                        status = status,
                        retryNeeded = true,
                        errorMessage = "上游服务持续异常(HTTP $status)，正在重试...",
                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                    ),
                    inPlaceBackoffMs = backoff
                )
            }
        }

        // 2. 首包前遭遇 401 Unauthorized：触发后台静默续签
        val account = currentAccount
        if (status == 401 && accountPoolManager?.isRelayEnabled == true && account != null) {
            val refreshResult = accountPoolManager.refreshAccountToken(account.id)
            if (refreshResult.isSuccess) {
                val refreshed = refreshResult.getOrThrow()
                return RetryDecision(
                    handlingResult = OfficialResponseHandlingResult(
                        status = 401,
                        retryNeeded = true,
                        errorMessage = messageFormatter.accountsRelayTokenRefreshed(),
                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                    ),
                    nextAccount = refreshed,
                    tokenRefreshed = true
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
                    return RetryDecision(
                        handlingResult = OfficialResponseHandlingResult(
                            status = 401,
                            retryNeeded = true,
                            errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, messageFormatter.accountsRelayReasonAuth()),
                            errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                        ),
                        nextAccount = nextAccount,
                        isRelayed = true
                    )
                }
            }
        }

        // 3. 首包前遭遇 400 INVALID_ARGUMENT（跨模型切换脏历史/未签名 tool call）：触发强制全量消毒自愈重试
        if (status == 400 && !forceSanitized) {
            AppLog.i(logTag) { "官方返回 400 INVALID_ARGUMENT，检测到跨模型上下文异常，触发强制深度消毒自愈重试..." }
            return RetryDecision(
                handlingResult = OfficialResponseHandlingResult(
                    status = 400,
                    retryNeeded = true,
                    errorMessage = "官方返回 400 INVALID_ARGUMENT，已触发强制上下文消毒重试",
                    errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                ),
                forceSanitized = true
            )
        }

        // 4. 首包前遭遇 403 Forbidden（权限不足或模型受限）：自动接力到账号池下一个健康备用号
        if (status == 403 && accountPoolManager?.isRelayEnabled == true) {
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
                if (logId != null) {
                    val newDecision = accountPoolManager.resolveSelectionDecision(
                        currentAccount = nextAccount,
                        hostAccount = hostAccount,
                        modelId = resolvedModelId,
                        isRelayed = true
                    )
                    ActivityRecorder.updateRoutedAccount(
                        logId,
                        nextAccount.id,
                        nextAccount.email,
                        isRelayed = (activeStrategy == null || activeStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY),
                        routingStrategy = activeStrategy,
                        selectionDecision = newDecision
                    )
                }
                return RetryDecision(
                    handlingResult = OfficialResponseHandlingResult(
                        status = 403,
                        retryNeeded = true,
                        errorMessage = messageFormatter.accountsRelayNotice(respondingAccountEmail, nextAccount.email, messageFormatter.accountsRelayReasonForbidden()),
                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                    ),
                    nextAccount = nextAccount,
                    isRelayed = true
                )
            } else {
                val familyName = (family ?: "Gemini/Claude").replaceFirstChar { it.uppercase() }
                val forbiddenMsg = messageFormatter.accountForbiddenError(respondingAccountEmail, familyName)
                AppLog.w(logTag) {
                    "⚠️ 账号 $respondingAccountEmail 遭遇 403，且账号池针对 [$familyName] 无可用备用账号，果断停止重试并报错给下游: $forbiddenMsg"
                }
                return RetryDecision(
                    handlingResult = OfficialResponseHandlingResult(
                        status = 403,
                        retryNeeded = false,
                        errorMessage = forbiddenMsg,
                        errorSource = StreamErrorSource.UPSTREAM_RESPONSE
                    )
                )
            }
        }

        return null
    }

    fun evaluateTransportException(
        error: Throwable,
        currentAccount: AccountInfo?,
        hostAccount: AccountInfo?,
        family: String?,
        resolvedModelId: String?,
        sessionId: String?,
        attempt: Int,
        elapsedMs: Long,
        logId: String?
    ): TransportExceptionDecision {
        val failure = requestFailure(error, StreamErrorSource.UPSTREAM_TRANSPORT)
        val lastStatus = failure.statusCode
        val lastErrorMessage = failure.message
        val lastErrorSource = failure.source

        val failedId = currentAccount?.id ?: hostAccount?.id
        if (failedId != null) {
            circuitBreaker.recordFailure(failedId, family, lastStatus)
            telemetryTracker.recordObservation(failedId, elapsedMs, false)
        }

        val activeStrategy = if (accountPoolManager?.isRelayEnabled == true) accountPoolManager.activeStrategy else null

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
                if (logId != null) {
                    val newDecision = accountPoolManager.resolveSelectionDecision(
                        currentAccount = nextAccount,
                        hostAccount = hostAccount,
                        modelId = resolvedModelId,
                        isRelayed = true
                    )
                    ActivityRecorder.updateRoutedAccount(
                        logId,
                        nextAccount.id,
                        nextAccount.email,
                        isRelayed = (activeStrategy == null || activeStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY),
                        routingStrategy = activeStrategy,
                        selectionDecision = newDecision
                    )
                }
                return TransportExceptionDecision(
                    statusCode = lastStatus,
                    errorMessage = lastErrorMessage,
                    errorSource = lastErrorSource,
                    nextAccount = nextAccount,
                    isRelayed = true,
                    backoffMs = 0L,
                    shouldRetry = true
                )
            }
        }

        if (attempt <= maxRetries) {
            val backoffMs = com.yuzhiqiang.antigravity.core.concurrency.calculateExponentialBackoff(
                attempt,
                baseDelayMs
            )
            return TransportExceptionDecision(
                statusCode = lastStatus,
                errorMessage = lastErrorMessage,
                errorSource = lastErrorSource,
                backoffMs = backoffMs,
                shouldRetry = true
            )
        }

        return TransportExceptionDecision(
            statusCode = lastStatus,
            errorMessage = lastErrorMessage,
            errorSource = lastErrorSource,
            shouldRetry = false
        )
    }

    companion object {
        const val DEFAULT_MAX_IN_PLACE_429_RETRIES = 2
        const val FAST_RELAY_MAX_IN_PLACE_429_RETRIES = 1

        internal fun resolveMaxInPlace429Retries(
            isRelayEnabled: Boolean,
            hasHealthyBackup: Boolean,
            isCurrentAccountLowOrDepleted: Boolean,
            strategy: AccountPoolRelayStrategy? = null
        ): Int {
            if (!isRelayEnabled || !hasHealthyBackup) {
                return DEFAULT_MAX_IN_PLACE_429_RETRIES
            }
            if (isCurrentAccountLowOrDepleted ||
                strategy == AccountPoolRelayStrategy.ROUND_ROBIN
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

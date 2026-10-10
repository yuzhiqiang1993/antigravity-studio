package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.ConcurrentHashMap

/**
 * 账号 429 冷却与耗尽状态追踪器。
 * 负责维护各账号按模型族划分的 429 冷却截止时间戳与耗尽版本，并在配额恢复且冷却期已满时执行状态清除。
 */
class AccountCooldownTracker(
    val circuitBreaker: AccountCircuitBreaker = AccountCircuitBreaker()
) {
    private val logTag = "Proxy/AccountCooldown"

    // 记录遭遇 429 时的配额版本；key 格式为 "$accountId:$family" 或 "$accountId:default"
    internal val exhaustedQuotaVersions = ConcurrentHashMap<String, Long>()

    // 记录账号遭遇 429 限流的冷却截止时间戳 ("$accountId:$family" -> expiresAtMs)
    internal val rateLimitExpirations = ConcurrentHashMap<String, Long>()

    // 单元测试中可临时覆盖冷却时间 (为 0L 时即时响应配额版本恢复)
    var testCooldownMsOverride: Long? = null

    fun calculateEffectiveCooldownMs(configuredSeconds: Long): Long {
        return testCooldownMsOverride ?: (configuredSeconds * 1000L)
    }

    fun calculateSmartCooldownMs(
        snapshot: AccountQuotaSnapshot?,
        family: String,
        configuredCooldownMs: Long
    ): Long {
        val override = testCooldownMsOverride
        if (override != null) {
            return override
        }
        if (snapshot == null) {
            return configuredCooldownMs
        }
        val relevantBuckets = if (family != "default") {
            snapshot.relevantQuotasForFamily(family, null)
        } else {
            snapshot.relayCheckQuotas()
        }
        val exhaustedResetSec = relevantBuckets
            .filter { it.isExhausted || it.percentage <= 0 }
            .mapNotNull { it.secondsUntilReset() }
            .filter { it > 0 }
            .minOrNull()

        if (exhaustedResetSec != null && exhaustedResetSec > 0) {
            val smartMs = (exhaustedResetSec + 5L) * 1000L
            return maxOf(smartMs, 10_000L)
        }

        val hasHealthyQuota = relevantBuckets.isNotEmpty() && relevantBuckets.all { !it.isExhausted && it.percentage > 5 }
        if (hasHealthyQuota) {
            return minOf(configuredCooldownMs, 15_000L)
        }

        return configuredCooldownMs
    }

    fun isAccountRateLimited(accountId: String, family: String?, effectiveCooldownMs: Long, dryRun: Boolean = true): Boolean {
        if (!circuitBreaker.canAcquireLease(accountId, family, dryRun = dryRun)) {
            return true
        }
        if (family == null && circuitBreaker.isAnyOpen(accountId)) {
            return true
        }

        if (effectiveCooldownMs > 0L) {
            val now = System.currentTimeMillis()
            val targetFamily = family ?: "default"
            val expFamily = rateLimitExpirations["$accountId:$targetFamily"] ?: 0L
            if (expFamily > now) return true
            val expDefault = rateLimitExpirations["$accountId:default"] ?: 0L
            if (expDefault > now) return true
            val expGlobal = rateLimitExpirations[accountId] ?: 0L
            if (expGlobal > now) return true
        }

        return if (family != null) {
            exhaustedQuotaVersions.containsKey("$accountId:$family") ||
                    exhaustedQuotaVersions.containsKey("$accountId:default") ||
                    exhaustedQuotaVersions.containsKey(accountId)
        } else {
            exhaustedQuotaVersions.keys.any { it.startsWith("$accountId:") || it == accountId }
        }
    }

    fun tryAcquireCircuitLease(accountId: String, family: String? = null): Boolean {
        return circuitBreaker.canAcquireLease(accountId, family, dryRun = false)
    }

    fun record429(
        failedAccountId: String,
        targetFamily: String,
        effectiveCooldownMs: Long,
        fetchedAt: Long
    ) {
        val now = System.currentTimeMillis()
        if (effectiveCooldownMs > 0L) {
            rateLimitExpirations["$failedAccountId:$targetFamily"] = now + effectiveCooldownMs
        }
        exhaustedQuotaVersions["$failedAccountId:$targetFamily"] = fetchedAt
        circuitBreaker.recordFailure(failedAccountId, targetFamily, 429)
    }

    /**
     * 记录 403 Forbidden 权限或地区受限，保留长冷却但不锁定配额耗尽版本锁。
     */
    fun recordForbidden(
        failedAccountId: String,
        targetFamily: String,
        effectiveCooldownMs: Long
    ) {
        val now = System.currentTimeMillis()
        if (effectiveCooldownMs > 0L) {
            rateLimitExpirations["$failedAccountId:$targetFamily"] = now + effectiveCooldownMs
        }
        circuitBreaker.recordFailure(failedAccountId, targetFamily, 403)
    }

    /**
     * 记录 5xx 上游异常或网络传输故障等瞬态错误。
     * 仅交由断路器指数退避与探针管理，绝不写入配额耗尽版本锁，避免误杀配额充足的健康账号。
     */
    fun recordTransientFailure(
        failedAccountId: String,
        targetFamily: String,
        statusCode: Int = 503
    ) {
        circuitBreaker.recordFailure(failedAccountId, targetFamily, statusCode)
    }

    fun cleanRecoveredExpirations(
        quotas: Map<String, AccountQuotaSnapshot>,
        effectiveCooldownMs: Long,
        thresholdFraction: Double,
        thresholdPercent: Int,
        onRecovered: ((accountId: String, targetFamily: String) -> Unit)? = null
    ) {
        val now = System.currentTimeMillis()
        exhaustedQuotaVersions.forEach { (exhaustedKey, failedVersion) ->
            val accountId = exhaustedKey.substringBefore(":")
            val targetFamily = exhaustedKey.substringAfter(":", "default")
            val expiration = rateLimitExpirations[exhaustedKey] ?: 0L
            val cooldownExpired = effectiveCooldownMs <= 0L || now >= expiration

            // 若仍在 429 冷却期内，坚决不清除
            if (!cooldownExpired) {
                return@forEach
            }

            val snapshot = quotas[accountId] ?: return@forEach
            if (snapshot.isError || snapshot.isForbidden) {
                return@forEach
            }

            // 若记录了有效失败版本，必须等待拉取到更新的快照（fetchedAt > failedVersion）
            if (failedVersion > 0L && snapshot.fetchedAt <= failedVersion) {
                return@forEach
            }

            val checkQuotas = if (targetFamily != "default") {
                snapshot.relevantQuotasForFamily(targetFamily, null)
            } else {
                snapshot.relayCheckQuotas()
            }
            val isHealthy = checkQuotas.isNotEmpty() && checkQuotas.all {
                !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > thresholdPercent
            }
            if (isHealthy && exhaustedQuotaVersions.remove(exhaustedKey, failedVersion)) {
                rateLimitExpirations.remove(exhaustedKey)
                circuitBreaker.recordSuccess(accountId, targetFamily)
                AppLog.i(logTag) { "账号 $accountId 针对模型族 [$targetFamily] 配额已恢复健康且冷却期已满，自动解除耗尽标记" }
                onRecovered?.invoke(accountId, targetFamily)
            }
        }
    }

    fun clear() {
        exhaustedQuotaVersions.clear()
        rateLimitExpirations.clear()
        circuitBreaker.resetAll()
    }
}

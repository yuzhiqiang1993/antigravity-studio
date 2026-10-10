package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.ConcurrentHashMap

/**
 * 账号 429 冷却与耗尽状态追踪器。
 *
 * ## 核心职责与并发安全模型
 * 1. **模型族粒度状态分片**：
 *    - 维护各账号按模型族划分的 429 冷却截止时间戳（[rateLimitExpirations]）与配额耗尽版本锁（[exhaustedQuotaVersions]）。
 *    - 容器采用 [ConcurrentHashMap]，支持多代理请求协程并发无锁读取与原子 CAS 更新。
 * 2. **双重阻断校验（时间窗口 + 配额版本锁）**：
 *    - **时间锁**：在指定冷却窗口（如 60s）内坚决阻断该账号对应模型族的路由分发；
 *    - **版本锁**：即便时间冷却结束，若未拉取到更新的配额快照（即配额版本未前进），仍保持耗尽锁定，防范“冷却一过立即被再次打崩”的颠簸震荡。
 * 3. **智能自适应冷却与健康恢复**：
 *    - 联动 [AccountCircuitBreaker] 断路器管理半开探针租约；
 *    - 在配额定时同步后，通过 [cleanRecoveredExpirations] 验证实际剩余配额健康度，精准原子解除耗尽标记。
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

    /**
     * 计算生效的基础冷却时长（毫秒）。
     *
     * @param configuredSeconds 配置中的冷却秒数
     * @return 实际应用的冷却毫秒数（优先响应单测覆盖 override）
     */
    fun calculateEffectiveCooldownMs(configuredSeconds: Long): Long {
        return testCooldownMsOverride ?: (configuredSeconds * 1000L)
    }

    /**
     * 根据实时配额重置倒计时与剩余状态，计算智能自适应冷却时长。
     *
     * 策略：
     * 1. 若对应模型族配额桶已耗尽且包含明确的重置时间（`secondsUntilReset`），自适应扩展冷却至“重置时间 + 5 秒”，最小保底 10 秒；
     * 2. 若当前快照显示配额健康度良好（剩余 > 5%），则缩短冷却至最多 15 秒以便尽早恢复利用；
     * 3. 兜底返回静态配置的冷却时长。
     *
     * @param snapshot 账号当前配额快照
     * @param family 目标模型族
     * @param configuredCooldownMs 静态配置的基础冷却时长（毫秒）
     */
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

    /**
     * 判断指定账号针对某模型族是否处于限流冷却或配额耗尽阻断状态。
     *
     * 判定流水线：
     * 1. **断路器检查**：若断路器处于 OPEN 状态且无法获取半开探针租约，立即裁定为限流；
     * 2. **时间窗检查**：若存在未过期的 429 截止时间戳（家族级、default 级或全局级），判定为限流；
     * 3. **版本锁检查**：若耗尽版本表中仍存在对应的 key，表明尚未拉取到刷新后的健康配额快照，坚决阻断。
     *
     * @param accountId 账号唯一标识
     * @param family 目标模型族（若为 null 则检查账号级或任意族状态）
     * @param effectiveCooldownMs 生效的冷却窗口时长（毫秒）
     * @param dryRun 为 true 时仅探测状态，不消费断路器 HALF_OPEN 探针租约；为 false 时会尝试占用租约
     */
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

    /**
     * 尝试竞选断路器 HALF_OPEN 半开探针租约（消费式获取，非 dryRun）。
     */
    fun tryAcquireCircuitLease(accountId: String, family: String? = null): Boolean {
        return circuitBreaker.canAcquireLease(accountId, family, dryRun = false)
    }

    /**
     * 记录账号遭遇 429 ResourceExhausted 限流。
     *
     * 同步写入：
     * 1. 冷却截止绝对时间戳（当前时间 + effectiveCooldownMs）；
     * 2. 配额耗尽版本锁（记录发生 429 时的快照抓取时间 [fetchedAt]）；
     * 3. 驱动内部断路器记录一次 429 失败。
     */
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

    /**
     * 在配额全量刷新或定时同步后，扫描并清除已恢复健康的账号冷却状态与耗尽版本锁。
     *
     * 清除防御前提（全部满足方可解锁）：
     * 1. **时间窗口已过**：当前系统时间必须已越过 [rateLimitExpirations] 截止时间戳；
     * 2. **配额快照有效且无错误**：快照不可呈现 isError 或 isForbidden；
     * 3. **配额版本已刷新**：快照抓取时间必须严格大于遭遇 429 时的历史版本（fetchedAt > failedVersion）；
     * 4. **健康度达标**：对应模型族的所有配额桶均未耗尽，且剩余百分比与分数值高于健康阈值；
     * 5. **原子 CAS 移除**：使用 [ConcurrentHashMap.remove(key, value)] 原子撤销耗尽标记并驱动断路器恢复。
     */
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

    /**
     * 重置并清空所有账号的耗尽版本锁、冷却倒计时以及断路器状态。
     */
    fun clear() {
        exhaustedQuotaVersions.clear()
        rateLimitExpirations.clear()
        circuitBreaker.resetAll()
    }
}

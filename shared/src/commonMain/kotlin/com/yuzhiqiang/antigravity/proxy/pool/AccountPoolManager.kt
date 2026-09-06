package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号接力事件，当代理层因 429 发生无感换号时向外广播。
 */
data class AccountRelayEvent(
    val fromAccount: AccountInfo,
    val toAccount: AccountInfo,
    val reason: String,
    val timestamp: Long = System.currentTimeMillis()
)

/**
 * 代理层账号池运行时管理器。
 *
 * 核心职能：
 * 1. 监控池内账号健康状态与 429 冷却倒计时；
 * 2. 毫秒级调度当前出口凭据（支持主备故障转移与平滑轮询）；
 * 3. 监控配额临界值并支持自动提前平滑接力；
 * 4. 协调 401 令牌并发安全刷新；
 * 5. 广播换号接力事件以供通知与用量归因。
 */
class AccountPoolManager(
    private val accountStore: AccountStore,
    private val configStore: ConfigStore,
    private val googleAuthService: GoogleAuthService = GoogleAuthService(),
    initialQuotasProvider: () -> Map<String, AccountQuotaSnapshot> = { emptyMap() }
) {
    private val logTag = "Proxy/AccountPool"

    var quotasProvider: () -> Map<String, AccountQuotaSnapshot> = initialQuotasProvider

    // 记录各账号 429 冷却截止时间戳 (accountId -> coolingUntilMs)
    private val coolingUntilMap = ConcurrentHashMap<String, Long>()

    // Token 刷新并发互斥锁池 (accountId -> Mutex)
    private val refreshLocks = ConcurrentHashMap<String, Mutex>()

    // 轮询计数器
    private val roundRobinCounter = AtomicInteger(0)

    // 当前实际对外充当出口凭据的账号 ID
    private val _servingAccountId = MutableStateFlow<String?>(null)
    val servingAccountId: StateFlow<String?> = _servingAccountId.asStateFlow()

    // 接力事件广播流
    private val _relayEvents = MutableSharedFlow<AccountRelayEvent>(extraBufferCapacity = 64)
    val relayEvents: SharedFlow<AccountRelayEvent> = _relayEvents.asSharedFlow()

    val isRelayEnabled: Boolean
        get() = configStore.currentConfig.accountPoolRelayConfig.enabled

    /**
     * 判断账号是否已耗尽或低于用户设置的临界值
     */
    fun isAccountBelowThreshold(accountId: String): Boolean {
        val config = configStore.currentConfig.accountPoolRelayConfig
        if (!config.enablePreemptiveRelay || config.preemptiveThresholdPercent <= 0) {
            return false
        }
        val quotas = quotasProvider()
        val snapshot = quotas[accountId] ?: return false
        val primary = snapshot.primaryQuotas()
        if (primary.isEmpty()) return false
        val thresholdFraction = config.preemptiveThresholdPercent / 100.0
        return primary.any {
            it.isExhausted ||
                    it.percentage <= config.preemptiveThresholdPercent ||
                    it.remainingFraction <= thresholdFraction
        }
    }

    /**
     * 获取当前用于转发的有效账号。
     * 如果未开启接力或无可用候选，回退至当前宿主主账号。
     */
    fun getOrSelectServingAccount(): AccountInfo? {
        val allAccounts = accountStore.currentAccounts()
        if (allAccounts.isEmpty()) return null

        val activeHostAccount = accountStore.currentActiveAccount() ?: allAccounts.firstOrNull()

        if (!isRelayEnabled) {
            return activeHostAccount
        }

        pruneExpiredCooldowns()

        val currentServingId = _servingAccountId.value
        if (currentServingId != null) {
            val account = allAccounts.firstOrNull { it.id == currentServingId }
            if (account != null && !isAccountInCooldown(account.id)) {
                // 临界值提前交接：若当前账号已低于设定阈值，且池内存在高于阈值的健康备用号，提前平滑交接
                if (isAccountBelowThreshold(account.id)) {
                    val next = selectCandidate(failedAccountId = account.id)
                    if (next != null && next.id != account.id) {
                        _servingAccountId.value = next.id
                        val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
                        AppLog.i(logTag) {
                            "⚡️ 触发临界值提前接力：账号 ${account.email} 额度已低于 $threshold%，自动交接至 ${next.email}"
                        }
                        _relayEvents.tryEmit(
                            AccountRelayEvent(
                                fromAccount = account,
                                toAccount = next,
                                reason = "额度见底(≤$threshold%)"
                            )
                        )
                        return next
                    }
                }
                return account
            }
        }

        // 若当前未指定服务账号或当前服务账号已进入冷却/耗尽，触发重新选取
        val selected = selectCandidate(failedAccountId = null) ?: activeHostAccount
        if (selected != null && selected.id != _servingAccountId.value) {
            _servingAccountId.value = selected.id
        }
        return selected
    }

    /**
     * 当遇到 429 或需要强制换号时，将指定账号标记为冷却，并立即获取下一个可用备用账号。
     */
    fun handle429AndSelectNext(failedAccountId: String, retryAfterSeconds: Long? = null): AccountInfo? {
        val config = configStore.currentConfig.accountPoolRelayConfig
        val cooldownMs = if (retryAfterSeconds != null && retryAfterSeconds > 0) {
            retryAfterSeconds * 1000L
        } else {
            config.defaultCooldownMinutes * 60 * 1000L
        }

        markCooldown(failedAccountId, cooldownMs, reason = "Google 429 ResourceExhausted")

        val allAccounts = accountStore.currentAccounts()
        val fromAccount = allAccounts.firstOrNull { it.id == failedAccountId }
        val nextAccount = selectCandidate(failedAccountId = failedAccountId)

        if (nextAccount != null) {
            _servingAccountId.value = nextAccount.id
            if (fromAccount != null && fromAccount.id != nextAccount.id) {
                AppLog.i(logTag) {
                    "⚡️ 触发自动接力：账号 ${fromAccount.email} 额度耗尽(429)，已自动切换至 ${nextAccount.email} 接力服务"
                }
                _relayEvents.tryEmit(
                    AccountRelayEvent(
                        fromAccount = fromAccount,
                        toAccount = nextAccount,
                        reason = "额度耗尽(429)"
                    )
                )
            }
        } else {
            AppLog.w(logTag) { "⚠️ 账号池所有备用账号均处于冷却或已被排除，无可用候选账号！" }
            _servingAccountId.value = null
        }

        return nextAccount
    }

    /**
     * 将账号标记为 429 冷却
     */
    fun markCooldown(accountId: String, durationMs: Long, reason: String = "429 ResourceExhausted") {
        val until = System.currentTimeMillis() + durationMs
        coolingUntilMap[accountId] = until
        AppLog.w(logTag) { "账号 $accountId 进入冷却至 ${until}ms (时长 ${durationMs / 1000}s), 原因: $reason" }
        if (_servingAccountId.value == accountId) {
            _servingAccountId.value = null
        }
    }

    /**
     * 检查账号是否处于冷却中
     */
    fun isAccountInCooldown(accountId: String): Boolean {
        val until = coolingUntilMap[accountId] ?: return false
        val now = System.currentTimeMillis()
        if (now >= until) {
            coolingUntilMap.remove(accountId)
            return false
        }
        return true
    }

    /**
     * 获取账号剩余冷却秒数
     */
    fun getRemainingCooldownSeconds(accountId: String): Long {
        val until = coolingUntilMap[accountId] ?: return 0L
        val remainingMs = until - System.currentTimeMillis()
        return if (remainingMs > 0) remainingMs / 1000L else 0L
    }

    /**
     * 从候选池中选出下一个可用账号
     */
    private fun selectCandidate(failedAccountId: String?): AccountInfo? {
        val config = configStore.currentConfig.accountPoolRelayConfig
        val allAccounts = accountStore.currentAccounts()
        val excludedIds = config.excludedAccountIds.toSet()

        pruneExpiredCooldowns()

        val candidates = allAccounts.filter { account ->
            account.id != failedAccountId &&
                    !excludedIds.contains(account.id) &&
                    !isAccountInCooldown(account.id) &&
                    account.tokens.refreshToken.isNotBlank()
        }

        if (candidates.isEmpty()) {
            return null
        }

        // 优先筛选高于临界值的健康账号；若所有备用账号均已达到临界值，降级使用未冷却账号（直到真正 429）
        val effectiveCandidates = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            val aboveThreshold = candidates.filter { !isAccountBelowThreshold(it.id) }
            if (aboveThreshold.isNotEmpty()) aboveThreshold else candidates
        } else {
            candidates
        }

        return when (config.strategy) {
            AccountPoolRelayStrategy.FAILOVER_RELAY,
            AccountPoolRelayStrategy.STICKY_SESSION -> {
                // 主备接力模式：优先使用宿主主账号（若主号也高于阈值）；否则挑选列表首个健康备用号
                val activeHost = accountStore.currentActiveAccount()
                if (activeHost != null && effectiveCandidates.any { it.id == activeHost.id }) {
                    activeHost
                } else {
                    effectiveCandidates.firstOrNull()
                }
            }

            AccountPoolRelayStrategy.ROUND_ROBIN -> {
                val idx = (roundRobinCounter.getAndIncrement() and Int.MAX_VALUE) % effectiveCandidates.size
                effectiveCandidates[idx]
            }
        }
    }

    /**
     * 带并发锁安全刷新指定账号的 OAuth Access Token
     */
    suspend fun refreshAccountToken(accountId: String): Result<AccountInfo> {
        val mutex = refreshLocks.computeIfAbsent(accountId) { Mutex() }
        return mutex.withLock {
            val account = accountStore.currentAccounts().firstOrNull { it.id == accountId }
                ?: return Result.failure(IllegalArgumentException("账号不存在: $accountId"))

            if (account.tokens.refreshToken.isBlank()) {
                return Result.failure(IllegalStateException("账号缺失 RefreshToken"))
            }

            AppLog.i(logTag) { "正在为账号 ${account.email} 刷新 Access Token..." }
            val refreshResult = googleAuthService.refreshAccessToken(account.tokens.refreshToken)
            if (refreshResult.isFailure) {
                val err = refreshResult.exceptionOrNull() ?: IllegalStateException("Token 刷新失败")
                AppLog.e(logTag, err) { "账号 ${account.email} Token 刷新失败" }
                return Result.failure(err)
            }

            val newTokens = refreshResult.getOrThrow()
            val mergedAccount = account.copy(tokens = account.tokens.mergeRefreshResult(newTokens))
            accountStore.updateTokens(
                email = mergedAccount.email,
                tokens = mergedAccount.tokens,
                name = mergedAccount.profile.name,
                avatarUrl = mergedAccount.profile.avatarUrl
            )
            AppLog.i(logTag) { "账号 ${account.email} Token 刷新成功并已持久化" }
            Result.success(mergedAccount)
        }
    }

    /**
     * 清理已过期的冷却记录
     */
    private fun pruneExpiredCooldowns() {
        val now = System.currentTimeMillis()
        val expired = coolingUntilMap.filterValues { it <= now }.keys
        expired.forEach { coolingUntilMap.remove(it) }
    }

    /**
     * 重置当前服务账号（例如用户手动在 UI 上重置为宿主主号）
     */
    fun resetToHostActive() {
        val active = accountStore.currentActiveAccount()
        _servingAccountId.value = active?.id
    }

    /**
     * 手动强制指定代理层服务账号（例如用户在 UI 上点击免重启立即接力）
     */
    fun forceServingAccount(accountId: String) {
        coolingUntilMap.remove(accountId)
        _servingAccountId.value = accountId
        AppLog.i(logTag) { "已手动指定代理层出口服务账号: $accountId" }
    }
}

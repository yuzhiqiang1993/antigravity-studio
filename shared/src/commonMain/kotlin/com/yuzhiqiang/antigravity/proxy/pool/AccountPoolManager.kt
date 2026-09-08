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
import java.util.concurrent.atomic.AtomicBoolean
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
    private val s get() = com.yuzhiqiang.antigravity.i18n.currentStrings()

    var quotasProvider: () -> Map<String, AccountQuotaSnapshot> = initialQuotasProvider

    /**
     * 宿主（IDE 与 App&CLI）当前登录主账号提供者
     */
    var activeHostAccountsProvider: (() -> List<AccountInfo>)? = null
    var ideActiveEmailProvider: (() -> String?)? = null
    var appCliActiveEmailProvider: (() -> String?)? = null

    // 记录各宿主主账号独立的接力服务映射 (hostAccountId -> servingAccountId)
    private val hostServingMap = ConcurrentHashMap<String, String>()

    // 记录各账号 429 冷却截止时间戳 (accountId -> coolingUntilMs)
    private val coolingUntilMap = ConcurrentHashMap<String, Long>()

    // Token 刷新并发互斥锁池 (accountId -> Mutex)
    private val refreshLocks = ConcurrentHashMap<String, Mutex>()

    // 轮询计数器
    private val roundRobinCounter = AtomicInteger(0)

    // 是否为用户在 UI 上手动指定替补账号（手动指定时优先保持，直到冷却或用户重置）
    private val isManualOverride = AtomicBoolean(false)

    // 当前实际对外充当出口凭据的账号 ID (仅在替补生效时非空且不等于主账号)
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
     * 根据请求头中的 Token 匹配对应的已知账号 (支持 AccessToken、IdToken 及 JWT Payload 邮箱匹配)
     */
    fun findAccountByToken(token: String): AccountInfo? {
        if (token.isBlank()) return null
        val accounts = accountStore.currentAccounts()
        accounts.firstOrNull { it.tokens.accessToken == token }?.let { return it }
        accounts.firstOrNull { it.tokens.idToken == token }?.let { return it }

        if (token.startsWith("ey") && token.contains(".")) {
            try {
                val parts = token.split(".")
                if (parts.size >= 2) {
                    val payloadBytes = java.util.Base64.getUrlDecoder().decode(parts[1])
                    val payloadJson = String(payloadBytes, Charsets.UTF_8)
                    val email = JWT_EMAIL_REGEX.find(payloadJson)?.groupValues?.get(1)
                    if (!email.isNullOrBlank()) {
                        accounts.firstOrNull { it.email.equals(email, ignoreCase = true) }?.let { return it }
                    }
                }
            } catch (_: Exception) {}
        }
        return null
    }

    /**
     * 解析当前环境或指定客户端来源下的有效宿主主账号（IDE / App&CLI）
     */
    fun getEffectiveHostAccount(
        hintAccount: AccountInfo? = null,
        clientSource: String? = null
    ): AccountInfo? {
        if (hintAccount != null) return hintAccount
        val allAccounts = accountStore.currentAccounts()

        // 1. 若指明了客户端来源，精准定位对应宿主绑定的活跃账号
        if (!clientSource.isNullOrBlank()) {
            val isAppOrCli = clientSource.contains("App", ignoreCase = true) || clientSource.contains("CLI", ignoreCase = true)
            val isIde = clientSource.contains("IDE", ignoreCase = true) || clientSource.contains("Plugin", ignoreCase = true) || clientSource.contains("Cockpit", ignoreCase = true)

            if (isAppOrCli) {
                val appCliEmail = appCliActiveEmailProvider?.invoke()
                if (!appCliEmail.isNullOrBlank()) {
                    allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { return it }
                }
            } else if (isIde) {
                val ideEmail = ideActiveEmailProvider?.invoke()
                if (!ideEmail.isNullOrBlank()) {
                    allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { return it }
                }
            }
        }

        // 2. 回退到首个已知活跃宿主
        val hosts = activeHostAccountsProvider?.invoke().orEmpty()
        return hosts.firstOrNull()
            ?: accountStore.currentActiveAccount()
            ?: allAccounts.firstOrNull()
    }

    /**
     * 获取当前用于转发的有效账号。
     * 核心规则：
     * - 各宿主主账号（如 IDE 宿主 vs App&CLI 宿主）接力状态彼此隔离，互不踩踏；
     * - 仅当对应宿主主账号处于 429 冷却中或额度低于用户设置的临界阈值时，替补账号才会介入接管；
     * - 只要对应宿主账号额度充足，严格使用该宿主主账号原生服务。
     */
    fun getOrSelectServingAccount(
        hostAccount: AccountInfo? = null,
        clientSource: String? = null
    ): AccountInfo? {
        val allAccounts = accountStore.currentAccounts()
        if (allAccounts.isEmpty()) return null

        val effectiveHost = getEffectiveHostAccount(hostAccount, clientSource)

        if (!isRelayEnabled) {
            hostServingMap.clear()
            _servingAccountId.value = null
            return effectiveHost
        }

        pruneExpiredCooldowns()

        // 1. 若用户在 UI 手动强制指定了备用号 (免重启立即换用)
        if (isManualOverride.get()) {
            val manualId = _servingAccountId.value
            if (manualId != null) {
                val manualAccount = allAccounts.firstOrNull { it.id == manualId }
                if (manualAccount != null && !isAccountInCooldown(manualAccount.id)) {
                    if (isAccountBelowThreshold(manualAccount.id)) {
                        val next = selectCandidate(failedAccountId = manualAccount.id, hostAccountId = effectiveHost?.id)
                        if (next != null && next.id != manualAccount.id) {
                            _servingAccountId.value = next.id
                            effectiveHost?.let { hostServingMap[it.id] = next.id }
                            val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
                            _relayEvents.tryEmit(
                                AccountRelayEvent(
                                    fromAccount = manualAccount,
                                    toAccount = next,
                                    reason = s.accountsRelayReasonThreshold(threshold)
                                )
                            )
                            return next
                        }
                    }
                    return manualAccount
                }
            }
        }

        if (effectiveHost == null) {
            return selectCandidate(failedAccountId = null, hostAccountId = null)
        }

        // 2. 检查当前宿主主账号当前的健康状态
        val isHostInCooldown = isAccountInCooldown(effectiveHost.id)
        val isHostBelowThreshold = isAccountBelowThreshold(effectiveHost.id)

        // 2.1 当前宿主主账号状态健康 (未受限 429 且额度高于临界阈值)：
        if (!isHostInCooldown && !isHostBelowThreshold) {
            // 如果该宿主此前处于被替补状态，现在已完全恢复健康，仅解除该宿主自己的替补，绝不影响其他宿主
            if (hostServingMap.remove(effectiveHost.id) != null && !isManualOverride.get()) {
                AppLog.i(logTag) { "宿主主账号 ${effectiveHost.email} 状态健康，恢复由主账号服务" }
                _servingAccountId.value = hostServingMap.values.firstOrNull()
            }
            return effectiveHost
        }

        // 2.2 当前宿主主账号受限 (处于 429 冷却中 或 额度低于临界阈值)：替补账号生效接管
        val currentRelayId = hostServingMap[effectiveHost.id] ?: _servingAccountId.value
        if (currentRelayId != null && currentRelayId != effectiveHost.id) {
            val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
            val isExcluded = configStore.currentConfig.accountPoolRelayConfig.excludedAccountIds.contains(currentRelayId)
            if (currentRelay != null && !isAccountInCooldown(currentRelay.id) && !isExcluded) {
                // 检查当前替补账号是否自身也需要交接
                if (isAccountBelowThreshold(currentRelay.id)) {
                    val next = selectCandidate(failedAccountId = currentRelay.id, hostAccountId = effectiveHost.id)
                    if (next != null && next.id != currentRelay.id) {
                        hostServingMap[effectiveHost.id] = next.id
                        _servingAccountId.value = next.id
                        val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
                        _relayEvents.tryEmit(
                            AccountRelayEvent(
                                fromAccount = currentRelay,
                                toAccount = next,
                                reason = s.accountsRelayReasonThreshold(threshold)
                            )
                        )
                        return next
                    }
                }
                hostServingMap[effectiveHost.id] = currentRelay.id
                _servingAccountId.value = currentRelay.id
                return currentRelay
            } else if (isExcluded) {
                hostServingMap.remove(effectiveHost.id)
                if (_servingAccountId.value == currentRelayId) {
                    _servingAccountId.value = null
                }
            }
        }

        // 首次为该宿主主账号挑选替补账号
        val candidate = selectCandidate(failedAccountId = effectiveHost.id, hostAccountId = effectiveHost.id)
        if (candidate != null) {
            hostServingMap[effectiveHost.id] = candidate.id
            _servingAccountId.value = candidate.id
            val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
            val reason = if (isHostInCooldown) s.accountsRelayReasonRateLimit else s.accountsRelayReasonThreshold(threshold)
            AppLog.i(logTag) {
                "⚡️ 宿主主账号 ${effectiveHost.email}${if (clientSource != null) " [$clientSource]" else ""} $reason，自动换由备用账号 ${candidate.email} 替补服务"
            }
            _relayEvents.tryEmit(
                AccountRelayEvent(
                    fromAccount = effectiveHost,
                    toAccount = candidate,
                    reason = reason
                )
            )
            return candidate
        }

        // 池内无可用备用账号，回退由主账号勉力响应
        hostServingMap.remove(effectiveHost.id)
        _servingAccountId.value = hostServingMap.values.firstOrNull()
        return effectiveHost
    }

    /**
     * 当遇到 429 或需要强制换号时，将指定账号标记为冷却，并立即获取下一个可用备用账号。
     */
    fun handle429AndSelectNext(
        failedAccountId: String,
        retryAfterSeconds: Long? = null,
        hostAccountId: String? = null,
        reason: String = s.accountsRelayReasonRateLimit
    ): AccountInfo? {
        val config = configStore.currentConfig.accountPoolRelayConfig
        val cooldownMs = if (retryAfterSeconds != null && retryAfterSeconds > 0) {
            retryAfterSeconds * 1000L
        } else {
            config.defaultCooldownMinutes * 60 * 1000L
        }

        markCooldown(failedAccountId, cooldownMs, reason = "Google 429 ResourceExhausted")

        val allAccounts = accountStore.currentAccounts()
        val fromAccount = allAccounts.firstOrNull { it.id == failedAccountId }
        val effectiveHostId = hostAccountId ?: hostServingMap.entries.firstOrNull { it.value == failedAccountId }?.key
        val nextAccount = selectCandidate(failedAccountId = failedAccountId, hostAccountId = effectiveHostId)

        if (nextAccount != null) {
            if (effectiveHostId != null) {
                hostServingMap[effectiveHostId] = nextAccount.id
            }
            _servingAccountId.value = nextAccount.id
            if (fromAccount != null && fromAccount.id != nextAccount.id) {
                AppLog.i(logTag) {
                    "⚡️ 触发自动替补：账号 ${fromAccount.email} 额度耗尽(429)，已自动切换至 ${nextAccount.email} 替补服务"
                }
                _relayEvents.tryEmit(
                    AccountRelayEvent(
                        fromAccount = fromAccount,
                        toAccount = nextAccount,
                        reason = reason
                    )
                )
            }
        } else {
            AppLog.w(logTag) { "⚠️ 账号池所有备用账号均处于冷却或已被排除，无可用候选账号！" }
            if (effectiveHostId != null) {
                hostServingMap.remove(effectiveHostId)
            }
            _servingAccountId.value = hostServingMap.values.firstOrNull()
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
     * 获取当前按优先级排序的可用备用账号队列（自动排除宿主主账号、已排除账号及冷却中账号）
     */
    fun getRankedBackupCandidates(hostAccountId: String? = null): List<AccountInfo> {
        val config = configStore.currentConfig.accountPoolRelayConfig
        val allAccounts = accountStore.currentAccounts()
        val excludedIds = config.excludedAccountIds.toSet()

        pruneExpiredCooldowns()

        val activeHostIds = mutableSetOf<String>()
        if (hostAccountId != null) activeHostIds.add(hostAccountId)
        activeHostAccountsProvider?.invoke()?.map { it.id }?.let { activeHostIds.addAll(it) }
        val ideEmail = ideActiveEmailProvider?.invoke()
        if (!ideEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }
        val appCliEmail = appCliActiveEmailProvider?.invoke()
        if (!appCliEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }

        val candidates = allAccounts.filter { account ->
            !activeHostIds.contains(account.id) &&
                    !excludedIds.contains(account.id) &&
                    !isAccountInCooldown(account.id) &&
                    account.tokens.refreshToken.isNotBlank()
        }

        if (candidates.isEmpty()) {
            return emptyList()
        }

        // 优先筛选高于临界阈值且满足备用号最低额度门槛的健康备用账号
        val aboveThreshold = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            candidates.filter { !isAccountBelowThreshold(it.id) }
        } else {
            candidates
        }

        val effectiveCandidates = if (aboveThreshold.isNotEmpty()) aboveThreshold else candidates

        return effectiveCandidates.sortedByDescending { acc ->
            val snapshot = quotasProvider()[acc.id] ?: return@sortedByDescending 0.0
            snapshot.primaryQuotas().map { it.remainingFraction }.minOrNull() ?: 0.0
        }
    }

    /**
     * 获取当前处于高优先级的替补账号梯队（包含当前最高替补账号与下一个待命替补账号）
     */
    fun getTopRelayBackupAccounts(hostAccountId: String? = null): List<AccountInfo> {
        val config = configStore.currentConfig.accountPoolRelayConfig
        if (!config.enabled) return emptyList()

        val allAccounts = accountStore.currentAccounts()
        val candidates = getRankedBackupCandidates(hostAccountId)
        val servingId = _servingAccountId.value

        // 判断当前是否正在替补 (非主账号提供替补服务)
        val isCurrentlyRelaying = servingId != null && servingId != hostAccountId

        val result = mutableListOf<AccountInfo>()

        // 1. 最高替补账号: 优先取当前正在提供替补服务的账号，否则取候选池首位
        val topRelay = if (isCurrentlyRelaying) {
            allAccounts.firstOrNull { it.id == servingId } ?: candidates.firstOrNull()
        } else {
            candidates.firstOrNull()
        }
        if (topRelay != null) {
            result.add(topRelay)
        }

        // 2. 下一个替补账号: 排除当前最高替补账号后的下一顺位账号
        val nextRelay = if (isCurrentlyRelaying) {
            candidates.firstOrNull { it.id != servingId }
        } else {
            candidates.getOrNull(1)
        }
        if (nextRelay != null && nextRelay.id != topRelay?.id) {
            result.add(nextRelay)
        }

        return result
    }

    /**
     * 从候选池中选出下一个可用备用账号（自动排除失败账号与主账号自身）
     */
    private fun selectCandidate(failedAccountId: String?, hostAccountId: String? = null): AccountInfo? {
        val candidates = getRankedBackupCandidates(hostAccountId).filter { it.id != failedAccountId }
        if (candidates.isEmpty()) return null

        val config = configStore.currentConfig.accountPoolRelayConfig
        return when (config.strategy) {
            AccountPoolRelayStrategy.FAILOVER_RELAY,
            AccountPoolRelayStrategy.STICKY_SESSION -> {
                candidates.firstOrNull()
            }

            AccountPoolRelayStrategy.ROUND_ROBIN -> {
                val idx = (roundRobinCounter.getAndIncrement() and Int.MAX_VALUE) % candidates.size
                candidates[idx]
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
        isManualOverride.set(false)
        hostServingMap.clear()
        _servingAccountId.value = null
        AppLog.i(logTag) { "已重置代理层出口，恢复由主账号原生服务" }
    }

    /**
     * 手动强制指定代理层服务账号（例如用户在 UI 上点击免重启立即接力）
     */
    fun forceServingAccount(accountId: String) {
        coolingUntilMap.remove(accountId)
        isManualOverride.set(true)
        _servingAccountId.value = accountId
        AppLog.i(logTag) { "已手动指定代理层出口服务账号: $accountId" }
    }

    private companion object {
        val JWT_EMAIL_REGEX = Regex(""""email"\s*:\s*"([^"]+)"""")
    }
}

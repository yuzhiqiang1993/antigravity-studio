package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.isNetworkError
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import java.util.Collections
import java.util.LinkedHashSet
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号接力事件，当代理层发生账号调度或故障转移时向外广播。
 */
data class AccountRelayEvent(
    val fromAccount: AccountInfo,
    val toAccount: AccountInfo,
    val reason: RelayReason,
    val strategy: AccountPoolRelayStrategy? = null,
    val timestamp: Long = System.currentTimeMillis()
)

/**
 * 代理层账号池运行时管理器（门面分发、Token 刷新与事件广播）。
 *
 * 核心职能：
 * 1. 监控池内账号健康状态与 429 冷却倒计时；
 * 2. 毫秒级门面分发出口凭据（委托给各策略独立选择器）；
 * 3. 监控配额临界值并自动解除恢复账号的接力映射；
 * 4. 协调 401 令牌并发安全刷新；
 * 5. 广播换号接力事件以供通知与用量归因。
 */
class AccountPoolManager(
    private val accountOperations: PoolAccountOperations,
    private val configRepository: ConfigRepository,
    val quotaSnapshots: StateFlow<Map<String, AccountQuotaSnapshot>>,
    private val dispatcher: CoroutineDispatcher = Dispatchers.IO,
    private val parentSessionQuery: ParentSessionQuery = ParentSessionQuery { null }
) : com.yuzhiqiang.antigravity.contracts.app.account.AccountPoolService {
    private val logTag = "Proxy/AccountPool"

    // 接力事件广播流
    private val _relayEvents = MutableSharedFlow<AccountRelayEvent>(
        extraBufferCapacity = 64,
        onBufferOverflow = BufferOverflow.DROP_OLDEST
    )
    val relayEvents: SharedFlow<AccountRelayEvent> = _relayEvents.asSharedFlow()

    // 核心组件与独立选择器
    private val poolJob = SupervisorJob()
    private val scope = CoroutineScope(dispatcher + poolJob)
    private val closeLock = Any()
    private val shutdownMutex = Mutex()
    private var isClosed = false
    private val pendingJobs = Collections.synchronizedSet(LinkedHashSet<Job>())

    fun submitBackgroundTask(action: suspend CoroutineScope.() -> Unit): Boolean {
        val job: Job
        synchronized(closeLock) {
            if (isClosed || !poolJob.isActive) {
                return false
            }
            job = scope.launch {
                try {
                    action()
                } finally {
                    // completion recorded below
                }
            }
            pendingJobs.add(job)
        }
        job.invokeOnCompletion {
            pendingJobs.remove(job)
        }
        return true
    }

    suspend fun closeAndJoin(drainTimeoutMs: Long = DEFAULT_DRAIN_TIMEOUT_MS) {
        shutdownMutex.withLock {
            synchronized(closeLock) {
                if (!isClosed) {
                    isClosed = true
                    poolJob.complete()
                }
            }
            if (poolJob.isCompleted) {
                return@withLock
            }
            try {
                val completedCleanly = withTimeoutOrNull(drainTimeoutMs) {
                    poolJob.join()
                    true
                }
                if (completedCleanly == null) {
                    val unfinishedCount = pendingTaskCount
                    AppLog.w(logTag) { "关闭排空超时 (${drainTimeoutMs}ms)，仍有 $unfinishedCount 个后台写入任务未完成，正在请求取消" }
                    poolJob.cancel()
                }
            } finally {
                if (!poolJob.isCompleted) {
                    poolJob.cancel()
                }
            }
        }
    }

    internal val pendingTaskCount: Int
        get() = synchronized(pendingJobs) { pendingJobs.count { !it.isCompleted } }
    internal val isClosedForTesting: Boolean get() = synchronized(closeLock) { isClosed }

    private val cooldownTracker = AccountCooldownTracker()
    private val quotaEvaluator = AccountQuotaEvaluator()
    val telemetryTracker = AccountTelemetryTracker()
    val circuitBreaker: AccountCircuitBreaker get() = cooldownTracker.circuitBreaker

    val failoverRelaySelector = FailoverRelayAccountSelector(
        onRelayEvent = { _relayEvents.tryEmit(it) }
    )
    val stickySessionSelector = StickySessionAccountSelector(parentSessionQuery = parentSessionQuery)
    val roundRobinSelector = RoundRobinAccountSelector(
        stickySessionSelector = stickySessionSelector,
        parentSessionQuery = parentSessionQuery,
        telemetryTracker = telemetryTracker
    )
    private var bindingStrategy = configRepository.currentConfig.accountPoolRelayConfig.strategy

    private val strategyEngine = AccountSelectionStrategyEngine(
        cooldownTracker = cooldownTracker,
        quotaEvaluator = quotaEvaluator,
        failoverRelaySelector = failoverRelaySelector,
        stickySessionSelector = stickySessionSelector,
        roundRobinSelector = roundRobinSelector
    )

    // 记录各宿主主账号独立的接力服务映射 (hostAccountId -> servingAccountId)
    override val hostServingAccounts: StateFlow<Map<String, String>> get() = failoverRelaySelector.hostServingAccounts

    // 记录所有当前正在承载接力服务的账号 ID 集合（支持多模型族分别接力的全息展示）
    override val allServingAccountIds: StateFlow<Set<String>> get() = failoverRelaySelector.allServingAccountIds

    // 记录所有各宿主及模型族的活跃接力分配列表 (hostAccountId, servingAccountId, family)
    override val activeRelayAssignments: StateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>> get() = failoverRelaySelector.activeRelayAssignments

    // 记录会话隔离模式下各会话绑定的账号 ("sessionKey:family" -> servingAccountId)
    override val sessionServingAccounts: StateFlow<Map<String, String>> get() = stickySessionSelector.sessionServingAccounts

    // 单元测试中可临时覆盖冷却时间 (为 0L 时即时响应配额版本恢复)
    var testCooldownMsOverride: Long?
        get() = cooldownTracker.testCooldownMsOverride
        set(value) { cooldownTracker.testCooldownMsOverride = value }

    val effectiveCooldownMs: Long
        get() = cooldownTracker.calculateEffectiveCooldownMs(configRepository.currentConfig.accountPoolRelayConfig.rateLimitCooldownSeconds.toLong())

    // Token 刷新并发互斥锁池 (accountId -> Mutex)
    private val refreshLocks = ConcurrentHashMap<String, Mutex>()

    // 轮询计数器
    val roundRobinCounter: AtomicInteger get() = strategyEngine.roundRobinCounter

    val isRelayEnabled: Boolean
        get() = configRepository.currentConfig.accountPoolRelayConfig.enabled && accountOperations.currentAccounts().size >= 2

    val activeStrategy: AccountPoolRelayStrategy
        get() = configRepository.currentConfig.accountPoolRelayConfig.strategy

    fun cleanInvalidSessionKeys() {
        stickySessionSelector.cleanInvalidSessionKeys()
    }

    fun setHostServingAccount(hostId: String, servingId: String?, family: String? = null) {
        failoverRelaySelector.setHostServingAccount(hostId, servingId, family)
    }

    fun getHostServingAccount(hostId: String, family: String? = null): String? {
        return failoverRelaySelector.getHostServingAccount(hostId, family)
    }

    /**
     * 获取用于控制面与非生成类请求（如 loadCodeAssist、fetchUserInfo 等）的有效账号。
     */
    fun getActiveServingAccountForControlPlane(
        hostAccount: AccountInfo? = null,
        clientSource: String? = null
    ): AccountInfo? {
        val effectiveHost = getEffectiveHostAccount(hostAccount, clientSource) ?: return null
        if (!isRelayEnabled) return effectiveHost

        val hasExhaustion = isAccountRateLimited(effectiveHost.id, null)
        if (hasExhaustion) {
            val servingId = hostServingAccounts.value[effectiveHost.id]
            if (servingId != null) {
                accountOperations.currentAccounts().firstOrNull { it.id == servingId }?.let { return it }
            }
        }
        return effectiveHost
    }

    override fun isAccountRateLimited(accountId: String, family: String?): Boolean {
        return cooldownTracker.isAccountRateLimited(accountId, family, effectiveCooldownMs)
    }

    override fun resolveParentSessionId(sessionId: String?): String? {
        return parentSessionQuery.resolveParentSessionId(sessionId)
    }

    fun resolveRelayReason(accountId: String, family: String?, modelId: String? = null): RelayReason {
        return quotaEvaluator.resolveRelayReason(
            accountId = accountId,
            family = family,
            modelId = modelId,
            isRateLimited = isAccountRateLimited(accountId, family),
            quotas = quotaSnapshots.value,
            preemptiveThresholdPercent = configRepository.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent,
            accounts = accountOperations.currentAccounts()
        )
    }

    @Synchronized
    private fun syncBindingStrategy(config: AccountPoolRelayConfig) {
        if (!config.enabled || bindingStrategy != config.strategy) {
            failoverRelaySelector.clear()
            stickySessionSelector.clear()
            bindingStrategy = config.strategy
        }
    }

    /**
     * 检查并自动恢复已恢复健康的账号。
     */
    override fun checkAndRestoreHostRelay() {
        val config = configRepository.currentConfig.accountPoolRelayConfig
        syncBindingStrategy(config)
        if (!config.enabled) return

        val quotas = quotaSnapshots.value
        val thresholdPercent = config.effectiveCandidateMinPercent
        val thresholdFraction = thresholdPercent / 100.0

        // 1. 检查并清理所有账号的 429 耗尽记录（冷却期内坚决不清除）
        cooldownTracker.cleanRecoveredExpirations(
            quotas = quotas,
            effectiveCooldownMs = effectiveCooldownMs,
            thresholdFraction = thresholdFraction,
            thresholdPercent = thresholdPercent
        )

        // 2. 轮询借用会话映射供子请求跟随，切换策略时已在入口清理旧绑定。
        if (config.strategy != AccountPoolRelayStrategy.FAILOVER_RELAY) {
            failoverRelaySelector.clear()
        } else {
            stickySessionSelector.clear()
        }

        // 3. 智能接力模式检查宿主恢复
        if (config.strategy == AccountPoolRelayStrategy.FAILOVER_RELAY) {
            failoverRelaySelector.checkAndRestoreHostRelay(
                quotas = quotas,
                allAccounts = accountOperations.currentAccounts(),
                tracker = cooldownTracker,
                effectiveCooldownMs = effectiveCooldownMs,
                thresholdFraction = thresholdFraction,
                thresholdPercent = thresholdPercent,
                excludedAccountIds = config.excludedAccountIds.toSet()
            )
        }
    }

    private fun restoreRecoveredAccounts() {
        checkAndRestoreHostRelay()
    }

    fun isAccountBelowThreshold(accountId: String, modelId: String? = null): Boolean {
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val isRateLimited = isAccountRateLimited(accountId, family)
        return quotaEvaluator.isAccountBelowThreshold(
            quotas = quotaSnapshots.value,
            accountId = accountId,
            thresholdPercent = configRepository.currentConfig.accountPoolRelayConfig.effectiveCandidateMinPercent,
            enablePreemptiveRelay = true,
            isRateLimited = isRateLimited,
            modelId = modelId
        )
    }

    private val jwtEmailCache = ConcurrentHashMap<String, String>()

    fun findAccountByToken(token: String): AccountInfo? {
        if (token.isBlank()) return null
        val accounts = accountOperations.currentAccounts()
        accounts.firstOrNull { it.tokens.accessToken == token }?.let { return it }
        accounts.firstOrNull { it.tokens.idToken == token }?.let { return it }

        if (token.startsWith("ey") && token.contains(".")) {
            val email = jwtEmailCache.computeIfAbsent(token) {
                try {
                    val firstDot = token.indexOf('.')
                    val secondDot = token.indexOf('.', firstDot + 1)
                    val payloadSegment = if (secondDot > firstDot) {
                        token.substring(firstDot + 1, secondDot)
                    } else {
                        token.substring(firstDot + 1)
                    }
                    if (payloadSegment.isNotEmpty()) {
                        val payloadBytes = java.util.Base64.getUrlDecoder().decode(payloadSegment)
                        val payloadJson = String(payloadBytes, Charsets.UTF_8)
                        JWT_EMAIL_REGEX.find(payloadJson)?.groupValues?.get(1).orEmpty()
                    } else ""
                } catch (_: Exception) {
                    ""
                }
            }
            if (jwtEmailCache.size > 256) {
                val toRemove = jwtEmailCache.keys.take(jwtEmailCache.size - 128)
                toRemove.forEach { jwtEmailCache.remove(it) }
            }
            if (email.isNotBlank()) {
                accounts.firstOrNull { it.email.equals(email, ignoreCase = true) }?.let { return it }
            }
        }
        return null
    }

    fun getEffectiveHostAccount(
        hintAccount: AccountInfo? = null,
        clientSource: String? = null
    ): AccountInfo? {
        val allAccounts = accountOperations.currentAccounts()
        if (hintAccount != null) {
            return allAccounts.firstOrNull { it.id == hintAccount.id } ?: hintAccount
        }

        if (!clientSource.isNullOrBlank()) {
            val isAppOrCli = clientSource.contains("App", ignoreCase = true) ||
                    clientSource.contains("CLI", ignoreCase = true) ||
                    clientSource.contains("2.0", ignoreCase = true) ||
                    clientSource.contains("VS Code", ignoreCase = true) ||
                    clientSource.contains("vscode", ignoreCase = true)
            val isIde = clientSource.contains("IDE", ignoreCase = true) ||
                    clientSource.contains("Plugin", ignoreCase = true) ||
                    clientSource.contains("Cockpit", ignoreCase = true) ||
                    clientSource.contains("JetBrains", ignoreCase = true) ||
                    clientSource.contains("Zed", ignoreCase = true) ||
                    clientSource.contains("Xcode", ignoreCase = true)

            if (isAppOrCli) {
                val appCliEmail = accountOperations.appCliActiveEmail.value
                if (!appCliEmail.isNullOrBlank()) {
                    allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { return it }
                }
            } else if (isIde) {
                val ideEmail = accountOperations.ideActiveEmail.value
                if (!ideEmail.isNullOrBlank()) {
                    allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { return it }
                }
            }
        }

        val hosts = accountOperations.resolveActiveHostAccounts()
        return hosts.firstOrNull()
            ?: accountOperations.currentActiveAccount()
            ?: allAccounts.firstOrNull()
    }

    fun resolveActiveHostIds(effectiveHost: AccountInfo?): Set<String> {
        val activeHostIds = mutableSetOf<String>()
        if (effectiveHost != null) activeHostIds.add(effectiveHost.id)
        activeHostIds.addAll(accountOperations.resolveActiveHostAccounts().map { it.id })
        val allAccounts = accountOperations.currentAccounts()
        val ideEmail = accountOperations.ideActiveEmail.value
        if (!ideEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }
        val appCliEmail = accountOperations.appCliActiveEmail.value
        if (!appCliEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }
        return activeHostIds
    }

    private fun buildSelectionContext(
        effectiveHost: AccountInfo?,
        modelId: String?,
        sessionId: String?,
        isAuxiliaryTask: Boolean,
        clientSource: String?
    ): AccountSelectionContext {
        val activeHostIds = resolveActiveHostIds(effectiveHost)
        val parentSessionId = if (!sessionId.isNullOrBlank()) {
            parentSessionQuery.resolveParentSessionId(sessionId)
        } else null
        return AccountSelectionContext(
            allAccounts = accountOperations.currentAccounts(),
            effectiveHost = effectiveHost,
            config = configRepository.currentConfig.accountPoolRelayConfig,
            quotas = quotaSnapshots.value,
            effectiveCooldownMs = effectiveCooldownMs,
            modelId = modelId,
            sessionId = sessionId,
            parentSessionId = parentSessionId,
            isAuxiliaryTask = isAuxiliaryTask,
            isRelayEnabled = isRelayEnabled,
            activeHostIds = activeHostIds,
            clientSource = clientSource
        )
    }

    fun getWeeklyFraction(accountId: String, family: String?): Double {
        return quotaEvaluator.getWeeklyFraction(quotaSnapshots.value, accountId, family)
    }

    fun getFiveHourFraction(accountId: String, family: String?, modelId: String? = null): Double {
        return quotaEvaluator.getFiveHourFraction(quotaSnapshots.value, accountId, family, modelId)
    }

    fun compareAccountsByWeeklyThenFiveHour(
        a: AccountInfo,
        b: AccountInfo,
        family: String?,
        modelId: String? = null
    ): Int {
        return quotaEvaluator.compareAccountsByWeeklyThenFiveHour(quotaSnapshots.value, a, b, family, modelId)
    }

    fun hasFiveHourQuotaRemaining(
        accountId: String,
        family: String?,
        modelId: String? = null
    ): Boolean {
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val isRateLimited = isAccountRateLimited(accountId, targetFamily)
        return quotaEvaluator.hasFiveHourQuotaRemaining(
            quotas = quotaSnapshots.value,
            accountId = accountId,
            family = targetFamily,
            modelId = modelId,
            isRateLimited = isRateLimited
        )
    }

    fun hasAnyAccountWithFiveHourQuota(
        family: String?,
        modelId: String? = null,
        clientSource: String? = null
    ): Boolean {
        val allAccounts = accountOperations.currentAccounts()
        if (allAccounts.isEmpty()) return false

        val config = configRepository.currentConfig.accountPoolRelayConfig
        val excludedIds = config.excludedAccountIds.toSet()

        val candidateAccounts = mutableListOf<AccountInfo>()
        val effectiveHost = getEffectiveHostAccount(clientSource = clientSource)
        if (effectiveHost != null && !excludedIds.contains(effectiveHost.id)) {
            candidateAccounts.add(effectiveHost)
        }
        for (acc in allAccounts) {
            if (!excludedIds.contains(acc.id) &&
                (acc.tokens.refreshToken.isNotBlank() || acc.tokens.accessToken.isNotBlank()) &&
                candidateAccounts.none { it.id == acc.id }
            ) {
                candidateAccounts.add(acc)
            }
        }

        if (candidateAccounts.isEmpty()) return false
        val resolvedFamily = family ?: AccountQuotaSnapshot.resolveModelFamily(modelId)
        return candidateAccounts.any { hasFiveHourQuotaRemaining(it.id, resolvedFamily, modelId) }
    }

    fun selectLastGaspFallbackAccount(
        effectiveHost: AccountInfo?,
        family: String?,
        modelId: String? = null
    ): AccountInfo? {
        val context = buildSelectionContext(
            effectiveHost = effectiveHost,
            modelId = modelId,
            sessionId = null,
            isAuxiliaryTask = false,
            clientSource = null
        )
        return AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, cooldownTracker, quotaEvaluator)
    }

    fun getHealthyRoutingPool(
        effectiveHost: AccountInfo?,
        modelId: String? = null
    ): List<AccountInfo> {
        restoreRecoveredAccounts()
        val host = effectiveHost ?: getEffectiveHostAccount()
        val context = buildSelectionContext(
            effectiveHost = host,
            modelId = modelId,
            sessionId = null,
            isAuxiliaryTask = false,
            clientSource = null
        )
        return AccountSelectionStrategyEngine.getHealthyRoutingPool(context, cooldownTracker, quotaEvaluator)
    }

    fun getOrSelectServingAccount(
        hostAccount: AccountInfo? = null,
        clientSource: String? = null,
        modelId: String? = null,
        sessionId: String? = null,
        isAuxiliaryTask: Boolean = false
    ): AccountInfo? {
        val allAccounts = accountOperations.currentAccounts()
        if (allAccounts.isEmpty()) return null

        val effectiveHost = getEffectiveHostAccount(hostAccount, clientSource)
        if (!isRelayEnabled) {
            failoverRelaySelector.clear()
            stickySessionSelector.clear()
            return effectiveHost
        }

        cleanInvalidSessionKeys()
        restoreRecoveredAccounts()

        val context = buildSelectionContext(
            effectiveHost = effectiveHost,
            modelId = modelId,
            sessionId = sessionId,
            isAuxiliaryTask = isAuxiliaryTask,
            clientSource = clientSource
        )

        return strategyEngine.selectAccount(context, cooldownTracker, quotaEvaluator)
    }

    fun handle429AndSelectNext(
        failedAccountId: String,
        hostAccountId: String? = null,
        reason: RelayReason = RelayReason.RateLimited,
        modelId: String? = null,
        sessionId: String? = null
    ): AccountInfo? {
        syncBindingStrategy(configRepository.currentConfig.accountPoolRelayConfig)
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val targetFamily = family ?: "default"
        val isForbidden = reason == RelayReason.Forbidden

        val snapshot = quotaSnapshots.value[failedAccountId]
        val cooldownMs = if (isForbidden) {
            cooldownTracker.testCooldownMsOverride ?: maxOf(effectiveCooldownMs, 30 * 60 * 1000L)
        } else {
            cooldownTracker.calculateSmartCooldownMs(
                snapshot = snapshot,
                family = targetFamily,
                configuredCooldownMs = effectiveCooldownMs
            )
        }

        cooldownTracker.record429(
            failedAccountId = failedAccountId,
            targetFamily = targetFamily,
            effectiveCooldownMs = cooldownMs,
            fetchedAt = snapshot?.fetchedAt ?: 0L
        )

        if (cooldownMs > 0L) {
            submitBackgroundTask {
                delay(cooldownMs + 500L)
                checkAndRestoreHostRelay()
            }
        }

        val isKnownNetworkError = snapshot.isNetworkError

        if (family == "claude" && isForbidden && !isKnownNetworkError) {
            submitBackgroundTask {
                runCatchingCancellable { accountOperations.updateClaudeStatus(failedAccountId, ClaudeStatus.RESTRICTED) }
                    .onFailure { e -> AppLog.e(logTag, e) { "更新 Claude 受限状态失败: ${e.message}" } }
            }
        }

        val allAccounts = accountOperations.currentAccounts()
        val fromAccount = allAccounts.firstOrNull { it.id == failedAccountId }
        val effectiveHostId = hostAccountId ?: hostServingAccounts.value.entries.firstOrNull { it.value == failedAccountId }?.key
            ?: failedAccountId
        val effectiveHost = allAccounts.firstOrNull { it.id == effectiveHostId }

        val context = buildSelectionContext(
            effectiveHost = effectiveHost,
            modelId = modelId,
            sessionId = sessionId,
            isAuxiliaryTask = false,
            clientSource = null
        )

        val config = configRepository.currentConfig.accountPoolRelayConfig
        val selector = strategyEngine.selectorFor(config.strategy)
        val nextAccount = selector.selectNextAfterFailure(
            failedAccountId = failedAccountId,
            context = context,
            tracker = cooldownTracker,
            evaluator = quotaEvaluator
        )

        if (nextAccount != null) {
            if (fromAccount != null && fromAccount.id != nextAccount.id) {
                AppLog.i(logTag) {
                    when (config.strategy) {
                        AccountPoolRelayStrategy.ROUND_ROBIN -> "🔄 负载均衡自动切号：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 遭遇限流(429)，已自动切换至 ${nextAccount.email}"
                        AccountPoolRelayStrategy.STICKY_SESSION -> "🔗 会话重新绑定：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 遭遇限流(429)，已自动绑定至 ${nextAccount.email}"
                        AccountPoolRelayStrategy.FAILOVER_RELAY -> "⚡️ 触发自动接力：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 额度耗尽(429)，已自动切换至 ${nextAccount.email} 接力服务"
                    }
                }
                _relayEvents.tryEmit(
                    AccountRelayEvent(
                        fromAccount = fromAccount,
                        toAccount = nextAccount,
                        reason = reason,
                        strategy = config.strategy
                    )
                )
            }
        } else {
            AppLog.w(logTag) { "⚠️ 账号池针对模型族 [$targetFamily] 所有备用账号均已排除或无可用候选账号！" }
        }

        return nextAccount
    }

    fun getRankedBackupCandidates(
        hostAccountId: String? = null,
        modelId: String? = null
    ): List<AccountInfo> {
        restoreRecoveredAccounts()
        val allAccounts = accountOperations.currentAccounts()
        val effectiveHost = if (hostAccountId != null) allAccounts.firstOrNull { it.id == hostAccountId } else getEffectiveHostAccount()
        val context = buildSelectionContext(
            effectiveHost = effectiveHost,
            modelId = modelId,
            sessionId = null,
            isAuxiliaryTask = false,
            clientSource = null
        )

        return strategyEngine.rankBackupCandidates(
            allAccounts = allAccounts,
            config = configRepository.currentConfig.accountPoolRelayConfig,
            quotas = quotaSnapshots.value,
            effectiveCooldownMs = effectiveCooldownMs,
            activeHostIds = context.activeHostIds,
            modelId = modelId
        )
    }

    /**
     * 返回指定模型的备用候选预览，不承诺负载均衡的下一次轮询结果。
     * 页面与后台待命刷新显式传入 Gemini，实际请求仍按各自模型隔离。
     */
    override fun getTopRelayBackupAccounts(
        hostAccountId: String?,
        modelId: String?
    ): List<AccountInfo> {
        val config = configRepository.currentConfig.accountPoolRelayConfig
        if (!config.enabled) return emptyList()

        val effectiveHostId = hostAccountId ?: getEffectiveHostAccount()?.id
        val candidates = getRankedBackupCandidates(effectiveHostId, modelId)
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val servingId = effectiveHostId?.let { getHostServingAccount(it, family) }
        val standby = candidates.firstOrNull { it.id != servingId }

        return listOfNotNull(standby)
    }

    private fun selectCandidate(
        failedAccountId: String?,
        hostAccountId: String? = null,
        modelId: String? = null
    ): AccountInfo? {
        val candidates = getRankedBackupCandidates(hostAccountId, modelId).filter { it.id != failedAccountId }
        if (candidates.isEmpty()) return null

        val config = configRepository.currentConfig.accountPoolRelayConfig
        return strategyEngine.selectCandidate(candidates, config.strategy)
    }

    suspend fun refreshAccountToken(accountId: String): Result<AccountInfo> {
        val mutex = refreshLocks.computeIfAbsent(accountId) { Mutex() }
        return mutex.withLock {
            val account = accountOperations.currentAccounts().firstOrNull { it.id == accountId }
                ?: return Result.failure(IllegalArgumentException("账号不存在: $accountId"))

            if (account.tokens.refreshToken.isBlank()) {
                return Result.failure(IllegalStateException("账号缺失 RefreshToken"))
            }

            AppLog.i(logTag) { "正在为账号 ${account.email} 刷新 Access Token..." }
            val refreshResult = accountOperations.refreshAccessToken(account.tokens.refreshToken, account.id)
            if (refreshResult.isFailure) {
                val err = refreshResult.exceptionOrNull() ?: IllegalStateException("Token 刷新失败")
                AppLog.e(logTag, err) { "账号 ${account.email} Token 刷新失败" }
                return Result.failure(err)
            }

            val newTokens = refreshResult.getOrThrow()
            val mergedAccount = account.copy(tokens = account.tokens.mergeRefreshResult(newTokens))
            val updateResult = accountOperations.updateTokens(
                email = mergedAccount.email,
                tokens = mergedAccount.tokens,
                name = mergedAccount.profile.name,
                avatarUrl = mergedAccount.profile.avatarUrl
            )
            if (updateResult.isFailure) {
                return Result.failure(updateResult.exceptionOrNull() ?: IllegalStateException("Token 持久化失败"))
            }
            AppLog.i(logTag) { "账号 ${account.email} Token 刷新成功并已持久化" }
            Result.success(mergedAccount)
        }
    }

    override fun resetToHostActive() {
        cooldownTracker.clear()
        failoverRelaySelector.clear()
        stickySessionSelector.clear()
        telemetryTracker.resetAll()
        AppLog.i(logTag) { "已重置代理层出口，恢复由主账号原生服务" }
    }

    companion object {
        const val DEFAULT_DRAIN_TIMEOUT_MS = 1500L
        const val RATE_LIMIT_COOLDOWN_MS = 60_000L
        private val JWT_EMAIL_REGEX = Regex(""""email"\s*:\s*"([^"]+)"""")

        fun ClaudeStatus.priorityRank(): Int =
            com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator.run { priorityRank() }
    }
}

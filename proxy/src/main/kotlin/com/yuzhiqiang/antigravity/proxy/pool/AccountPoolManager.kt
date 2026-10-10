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
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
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
                } catch (e: CancellationException) {
                    throw e
                } catch (t: Throwable) {
                    AppLog.w(logTag, t) { "后台任务执行异常" }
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
                    jwtEmailCache.clear()
                    poolJob.complete()
                }
            }
            if (poolJob.isCompleted) {
                return@withLock
            }
            try {
                val completedCleanly = withTimeoutOrNull(drainTimeoutMs.milliseconds) {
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
        onRelayEvent = { _relayEvents.tryEmit(it) },
        onStateChanged = { syncServingState() }
    )
    val resetFirstSelector = ResetFirstAccountSelector(
        onRelayEvent = { _relayEvents.tryEmit(it) },
        onStateChanged = { syncServingState() }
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
        resetFirstSelector = resetFirstSelector,
        stickySessionSelector = stickySessionSelector,
        roundRobinSelector = roundRobinSelector
    )

    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    override val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()

    private val _allServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    override val allServingAccountIds: StateFlow<Set<String>> = _allServingAccountIds.asStateFlow()

    private val _activeRelayAssignments = MutableStateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>>(emptyList())
    override val activeRelayAssignments: StateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>> = _activeRelayAssignments.asStateFlow()

    @Synchronized
    private fun syncServingState() {
        val (servingMap, servingSet, assignments) = when (activeStrategy) {
            AccountPoolRelayStrategy.RESET_FIRST -> Triple(
                resetFirstSelector.hostServingAccounts.value,
                resetFirstSelector.allServingAccountIds.value,
                resetFirstSelector.activeRelayAssignments.value
            )
            AccountPoolRelayStrategy.FAILOVER_RELAY -> Triple(
                failoverRelaySelector.hostServingAccounts.value,
                failoverRelaySelector.allServingAccountIds.value,
                failoverRelaySelector.activeRelayAssignments.value
            )
            else -> Triple(emptyMap(), emptySet(), emptyList())
        }
        _hostServingAccounts.value = servingMap
        _allServingAccountIds.value = servingSet
        _activeRelayAssignments.value = assignments
    }

    init {
        syncServingState()
    }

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
        when (activeStrategy) {
            AccountPoolRelayStrategy.RESET_FIRST -> resetFirstSelector.setHostServingAccount(hostId, servingId, family)
            else -> failoverRelaySelector.setHostServingAccount(hostId, servingId, family)
        }
    }

    fun getHostServingAccount(hostId: String, family: String? = null): String? {
        return when (activeStrategy) {
            AccountPoolRelayStrategy.RESET_FIRST -> resetFirstSelector.getHostServingAccount(hostId, family)
            else -> failoverRelaySelector.getHostServingAccount(hostId, family)
        }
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
            resetFirstSelector.clear()
            stickySessionSelector.clear()
            bindingStrategy = config.strategy
            syncServingState()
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

        // 2. 根据策略派发健康检查与恢复
        when (config.strategy) {
            AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                resetFirstSelector.clear()
                stickySessionSelector.clear()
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
            AccountPoolRelayStrategy.RESET_FIRST -> {
                failoverRelaySelector.clear()
                stickySessionSelector.clear()
                val activeHosts = accountOperations.resolveActiveHostAccounts().ifEmpty {
                    listOfNotNull(getEffectiveHostAccount())
                }
                resetFirstSelector.checkAndRebalance(
                    quotas = quotas,
                    allAccounts = accountOperations.currentAccounts(),
                    tracker = cooldownTracker,
                    effectiveCooldownMs = effectiveCooldownMs,
                    thresholdPercent = thresholdPercent,
                    thresholdFraction = thresholdFraction,
                    excludedAccountIds = config.excludedAccountIds.toSet(),
                    evaluator = quotaEvaluator,
                    activeHostAccounts = activeHosts
                )
            }
            AccountPoolRelayStrategy.ROUND_ROBIN -> {
                failoverRelaySelector.clear()
                resetFirstSelector.clear()
            }
            AccountPoolRelayStrategy.STICKY_SESSION -> {
                failoverRelaySelector.clear()
                resetFirstSelector.clear()
            }
        }
        syncServingState()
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

        val usesAppCli = com.yuzhiqiang.antigravity.domain.model.resolveActivityClientSource(clientSource).usesAppCliCredentials
        val sourceEmail = when (usesAppCli) {
            true -> accountOperations.appCliActiveEmail.value
            false -> accountOperations.ideActiveEmail.value
            null -> null
        }
        if (!sourceEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(sourceEmail, ignoreCase = true) }?.let { return it }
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

    enum class PreflightNoAccountReason {
        NO_ACCOUNTS,
        CLAUDE_RESTRICTED,
        ALL_TRULY_EXHAUSTED,
        ALL_RATE_LIMITED,
        ALL_BELOW_THRESHOLD,
        GENERIC_UNQUALIFIED
    }

    fun isAccountQuotaZero(
        accountId: String,
        family: String?,
        modelId: String? = null
    ): Boolean {
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        return quotaEvaluator.isQuotaZero(
            quotas = quotaSnapshots.value,
            accountId = accountId,
            family = targetFamily,
            modelId = modelId
        )
    }

    fun resolvePreflightNoAccountReason(
        family: String?,
        modelId: String? = null
    ): PreflightNoAccountReason {
        val allAccounts = accountOperations.currentAccounts()
        if (allAccounts.isEmpty()) return PreflightNoAccountReason.NO_ACCOUNTS

        val config = configRepository.currentConfig.accountPoolRelayConfig
        val excludedIds = config.excludedAccountIds.toSet()
        val candidateAccounts = allAccounts.filter {
            it.id !in excludedIds && (it.tokens.refreshToken.isNotBlank() || it.tokens.accessToken.isNotBlank())
        }
        if (candidateAccounts.isEmpty()) return PreflightNoAccountReason.NO_ACCOUNTS

        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId) ?: "gemini").lowercase()
        if (targetFamily == "claude" && candidateAccounts.all { it.claudeStatus == ClaudeStatus.RESTRICTED }) {
            return PreflightNoAccountReason.CLAUDE_RESTRICTED
        }

        val quotas = quotaSnapshots.value

        // 1. 检查是否所有候选账号的额度真的清零了 (0%)
        val allTrulyExhausted = candidateAccounts.all { acc ->
            quotaEvaluator.isQuotaZero(quotas, acc.id, targetFamily, modelId)
        }
        if (allTrulyExhausted) {
            return PreflightNoAccountReason.ALL_TRULY_EXHAUSTED
        }

        // 2. 额度未全部清零，检查是否全都处于 429 限流冷却中
        val allRateLimited = candidateAccounts.all { acc ->
            isAccountRateLimited(acc.id, targetFamily)
        }
        if (allRateLimited) {
            return PreflightNoAccountReason.ALL_RATE_LIMITED
        }

        // 3. 检查是否是因为都低于准入门槛
        val threshold = config.effectiveCandidateMinPercent
        if (threshold > 0) {
            val allBelowThreshold = candidateAccounts.all { acc ->
                quotaEvaluator.isAccountBelowThreshold(
                    quotas = quotas,
                    accountId = acc.id,
                    thresholdPercent = threshold,
                    enablePreemptiveRelay = true,
                    isRateLimited = false,
                    modelId = modelId
                )
            }
            if (allBelowThreshold) {
                return PreflightNoAccountReason.ALL_BELOW_THRESHOLD
            }
        }

        return PreflightNoAccountReason.GENERIC_UNQUALIFIED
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
            resetFirstSelector.clear()
            stickySessionSelector.clear()
            syncServingState()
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
        val snapshot = quotaSnapshots.value[failedAccountId]
        val isRateLimited = reason == RelayReason.RateLimited
        val isForbidden = reason == RelayReason.Forbidden

        when {
            isRateLimited -> {
                val cooldownMs = cooldownTracker.calculateSmartCooldownMs(
                    snapshot = snapshot,
                    family = targetFamily,
                    configuredCooldownMs = effectiveCooldownMs
                )
                cooldownTracker.record429(
                    failedAccountId = failedAccountId,
                    targetFamily = targetFamily,
                    effectiveCooldownMs = cooldownMs,
                    fetchedAt = snapshot?.fetchedAt ?: 0L
                )
                if (cooldownMs > 0L) {
                    submitBackgroundTask {
                        delay((cooldownMs + 500L).milliseconds)
                        checkAndRestoreHostRelay()
                    }
                }
            }
            isForbidden -> {
                val cooldownMs = cooldownTracker.testCooldownMsOverride ?: maxOf(effectiveCooldownMs, 30 * 60 * 1000L)
                cooldownTracker.recordForbidden(
                    failedAccountId = failedAccountId,
                    targetFamily = targetFamily,
                    effectiveCooldownMs = cooldownMs
                )
                if (cooldownMs > 0L) {
                    submitBackgroundTask {
                        delay((cooldownMs + 500L).milliseconds)
                        checkAndRestoreHostRelay()
                    }
                }
            }
            else -> {
                // 5xx 上游错误、网络传输异常、401 刷新失败等瞬态非配额错误
                val statusCode = when (reason) {
                    is RelayReason.Custom -> {
                        val msg = reason.description
                        msg.substringAfter("HTTP ", "").substringBefore(" ").substringBefore(")").toIntOrNull()
                            ?: msg.substringAfter("status=", "").substringBefore(" ").toIntOrNull()
                            ?: 503
                    }
                    RelayReason.AuthFailed -> 401
                    else -> 503
                }
                cooldownTracker.recordTransientFailure(
                    failedAccountId = failedAccountId,
                    targetFamily = targetFamily,
                    statusCode = statusCode
                )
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
                        AccountPoolRelayStrategy.FAILOVER_RELAY -> "故障转移：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 遭遇 429，已切换至合格账号 ${nextAccount.email}"
                        AccountPoolRelayStrategy.RESET_FIRST -> "⏳ 重置优先自动切号：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 遭遇限流(429)，已自动切换至 ${nextAccount.email}"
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
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val servingId = effectiveHostId?.let { getHostServingAccount(it, family) }

        if (config.strategy == AccountPoolRelayStrategy.RESET_FIRST) {
            val context = buildSelectionContext(
                effectiveHost = getEffectiveHostAccount(clientSource = null),
                modelId = modelId,
                sessionId = null,
                isAuxiliaryTask = false,
                clientSource = null
            )
            val ranked = resetFirstSelector.rankResetCandidates(context, cooldownTracker, quotaEvaluator)
            val standby = ranked.firstOrNull { it.id != servingId && it.id != effectiveHostId }
                ?: ranked.firstOrNull { it.id != servingId }
            return listOfNotNull(standby)
        }

        val candidates = getRankedBackupCandidates(effectiveHostId, modelId)
        val standby = candidates.firstOrNull { it.id != servingId }

        return listOfNotNull(standby)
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
        resetFirstSelector.clear()
        stickySessionSelector.clear()
        telemetryTracker.resetAll()
        syncServingState()
        AppLog.i(logTag) { "已重置代理层出口，恢复由主账号原生服务" }
    }

    fun resolveSelectionDecision(
        currentAccount: AccountInfo?,
        hostAccount: AccountInfo?,
        modelId: String?,
        isRelayed: Boolean
    ): com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision? {
        if (currentAccount == null) return null
        val allAccounts = accountOperations.currentAccounts()
        val family = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot.resolveModelFamily(modelId)
        val isRateLimited = hostAccount?.let { cooldownTracker.isAccountRateLimited(it.id, family, effectiveCooldownMs) } ?: false
        val isHostBelowThreshold = hostAccount?.let {
            quotaEvaluator.isAccountBelowThreshold(
                quotas = quotaSnapshots.value,
                accountId = it.id,
                thresholdPercent = configRepository.currentConfig.accountPoolRelayConfig.effectiveCandidateMinPercent,
                enablePreemptiveRelay = true,
                isRateLimited = isRateLimited,
                modelId = modelId
            )
        } ?: false

        val comparator = com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator(
            quotas = quotaSnapshots.value,
            family = family,
            modelId = modelId,
            quotaEvaluator = quotaEvaluator
        )
        val diag = comparator.diagnose(currentAccount)
        val strategy = activeStrategy

        val isCurrentBelowThreshold = quotaEvaluator.isAccountBelowThreshold(
            quotas = quotaSnapshots.value,
            accountId = currentAccount.id,
            thresholdPercent = configRepository.currentConfig.accountPoolRelayConfig.effectiveCandidateMinPercent,
            enablePreemptiveRelay = true,
            isRateLimited = isAccountRateLimited(currentAccount.id, family),
            modelId = modelId
        )

        val supportsQuotaFallback = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION ||
                strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN
        val isLastGasp = supportsQuotaFallback && isCurrentBelowThreshold &&
                (isHostBelowThreshold || hostAccount == null || !isRelayed)

        val category = when {
            allAccounts.size <= 1 -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.SOLE_ACTIVE
            isRateLimited -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.FAILOVER_RATE_LIMIT
            !isRelayed -> {
                when {
                    supportsQuotaFallback && isCurrentBelowThreshold -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.LAST_GASP_FALLBACK
                    strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY && isCurrentBelowThreshold ->
                        com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.FAILOVER_EXHAUSTED
                    else -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.HOST_PRIMARY
                }
            }
            isLastGasp -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.LAST_GASP_FALLBACK
            strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.STICKY_SESSION
            strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.ROUND_ROBIN
            strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST || (!isHostBelowThreshold && diag.isWeeklyUrgent) ->
                com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.PREEMPTIVE_RELAY
            else -> com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.FAILOVER_EXHAUSTED
        }

        val (summary, explanation) = when (category) {
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.SOLE_ACTIVE ->
                "唯一可用号" to "当前仅配置了单个可用账号，直接由它响应。"
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.HOST_PRIMARY -> {
                when (strategy) {
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY ->
                        "主号稳定服务" to "主号额度充足，作为主力优先提供服务。"
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST ->
                        "重置优先服务" to "当前主号为最快重置账号，优先响应抢先消耗额度。"
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION ->
                        "粘性会话服务" to "主号已绑定至当前会话，稳定提供服务。"
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN ->
                        "负载均衡服务" to "轮流调度至主号提供服务。"
                }
            }
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.STICKY_SESSION ->
                "粘性会话专属分发" to "当前处于粘性会话模式，保持会话独立绑定与上下文稳定。"
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.ROUND_ROBIN ->
                "负载均衡轮流分发" to "当前处于负载均衡模式，请求在可用账号间均衡分发。"
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.FAILOVER_RATE_LIMIT ->
                "遇限流冷却避让" to "账号 ${hostAccount?.email ?: currentAccount.email} 遭遇限流，正在冷却避让中，由 ${currentAccount.email} 临时顶替。"
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.PREEMPTIVE_RELAY -> {
                val weeklySec = diag.weeklyResetSec
                val fiveHourSec = diag.fiveHourResetSec
                val isResetStrategy = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST
                val (windowName, countdownText) = when {
                    (isResetStrategy || diag.isWeeklyUrgent) && weeklySec != null -> {
                        "周额度" to com.yuzhiqiang.antigravity.domain.model.routing.formatFriendlyCountdown(weeklySec)
                    }
                    fiveHourSec != null -> {
                        "5小时额度" to com.yuzhiqiang.antigravity.domain.model.routing.formatFriendlyCountdown(fiveHourSec)
                    }
                    else -> "额度" to "不久"
                }
                val title = if (isResetStrategy) "重置优先调度" else "备用号临期抢跑"
                val desc = if (isResetStrategy) {
                    "当前处于重置优先模式，$windowName 约 $countdownText 后清零，优先调用它抢先消耗，拒绝浪费。"
                } else {
                    "备用号 $windowName 约 $countdownText 后清零，优先由它代跑消耗，免得浪费。"
                }
                title to desc
            }
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.FAILOVER_EXHAUSTED ->
                "主号资格失效" to "主号周额度为零或 5 小时余量低于阈值，已按周重置顺序转移至合格备用号。"
            com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory.LAST_GASP_FALLBACK ->
                "全池见底·低额保底" to "全池账号额度均已见底，选择相对充裕的账号尽量保底响应。"
        }

        return com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision(
            accountId = currentAccount.id,
            accountEmail = currentAccount.email,
            category = category,
            reasonSummary = summary,
            detailExplanation = explanation,
            candidateCount = allAccounts.size,
            winnerScore = if (strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY ||
                strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST
            ) diag.weeklyResetPriorityScore else diag.combinedScore,
            winnerResetCountdownSec = if (strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY ||
                strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST
            ) diag.weeklyResetSec else diag.weeklyResetSec ?: diag.fiveHourResetSec,
            isRelayed = isRelayed,
            triggeredByFailure = isRateLimited
        )
    }

    companion object {
        const val DEFAULT_DRAIN_TIMEOUT_MS = 1500L
        const val RATE_LIMIT_COOLDOWN_MS = 60_000L
        private val JWT_EMAIL_REGEX = Regex(""""email"\s*:\s*"([^"]+)"""")

        fun ClaudeStatus.priorityRank(): Int =
            com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator.run { priorityRank() }
    }
}

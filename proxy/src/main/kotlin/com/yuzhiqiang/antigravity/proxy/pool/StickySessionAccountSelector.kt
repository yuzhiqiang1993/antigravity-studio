package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.LinkedHashMap

/**
 * 会话隔离策略选择器。
 *
 * 核心机制：
 * 1. 独占优先原则 (Exclusive Binding First)：在账号充裕 (存在空闲账号) 时，新会话必须独占绑定一个全新账号；
 *    仅在账号不够用 (全池账号均已被占用) 时，才退化为在绑定数最少的账号群体中平滑共享分摊；
 * 2. 长效强粘性保留 (Long-term Sticky Retention)：运行期间永久保留会话 ID 与账号映射 (容量限制扩至 1000)，
 *    同一会话发起的后续所有请求 100% 直奔原账号，最大化守护服务端 Prompt Cache (上下文缓存)；
 * 3. 子代理穿透：自动穿透为父会话维度，透明复用父会话绑定账号；
 * 4. 辅助任务不占坑：后台轻量任务仅复用已有绑定，未绑定时不创建独立会话映射。
 */
class StickySessionAccountSelector(
    private val maxCapacity: Int = DEFAULT_MAX_CAPACITY,
    private val onBindingsChanged: ((Map<String, String>) -> Unit)? = null,
    private val parentSessionQuery: ParentSessionQuery = ParentSessionQuery { null }
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.STICKY_SESSION

    companion object {
        const val DEFAULT_MAX_CAPACITY = 1000
        private const val LOG_TAG = "Proxy/StickySession"
    }

    private val lock = Any()

    /**
     * 会话绑定映射 LRU 缓存（Key 为 "sessionId:family"，Value 为绑定的账号 ID）。
     *
     * ## LRU 淘汰与持久性
     * - 设置 `accessOrder = true`，当活跃会话超过 [maxCapacity]（默认 1000）时自动逐出最旧会话；
     * - 所有读写访问均由内部监视器锁 [lock] 互斥保护，确保复合操作的线程安全。
     */
    private val sessionServingAccountsMap = object : LinkedHashMap<String, String>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
            return size > maxCapacity
        }
    }

    private val _sessionServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    /** 当前会话与服务账号绑定的响应式只读状态流。 */
    val sessionServingAccounts: StateFlow<Map<String, String>> = _sessionServingAccounts.asStateFlow()

    private fun syncState() {
        val map = synchronized(lock) { sessionServingAccountsMap.toMap() }
        _sessionServingAccounts.value = map
        onBindingsChanged?.invoke(map)
    }

    /**
     * 获取指定会话 Key 当前绑定的账号 ID。
     */
    fun getBoundAccountId(sessionKey: String): String? = synchronized(lock) {
        sessionServingAccountsMap[sessionKey]
    }

    /**
     * 将会话 Key 原子绑定至指定账号 ID。
     */
    fun bindSession(sessionKey: String, accountId: String) {
        val changed = synchronized(lock) {
            val previous = sessionServingAccountsMap.put(sessionKey, accountId)
            previous != accountId
        }
        if (changed) {
            syncState()
        }
    }

    fun removeBindingsForAccount(accountId: String, family: String? = null) = synchronized(lock) {
        val removed = if (family == null) {
            sessionServingAccountsMap.entries.removeIf { it.value == accountId }
        } else {
            val suffix = ":$family"
            sessionServingAccountsMap.entries.removeIf {
                it.value == accountId && (it.key.endsWith(suffix) || it.key.endsWith(":default"))
            }
        }
        if (removed) syncState()
    }

    fun clear() = synchronized(lock) {
        sessionServingAccountsMap.clear()
        lastCleanTimestamp = 0L
        syncState()
    }

    fun currentBindings(): Map<String, String> = synchronized(lock) {
        sessionServingAccountsMap.toMap()
    }

    @Volatile
    private var lastCleanTimestamp = 0L
    private val cleanThrottleMs = 5000L

    fun cleanInvalidSessionKeys() {
        val now = System.currentTimeMillis()
        if (now - lastCleanTimestamp < cleanThrottleMs) return
        lastCleanTimestamp = now

        val keysSnapshot = synchronized(lock) {
            if (sessionServingAccountsMap.isEmpty()) return
            sessionServingAccountsMap.keys.toList()
        }

        val removedKeys = keysSnapshot.filter { key ->
            val rawId = key.substringBeforeLast(':').trim()
            isInvalidSessionKey(rawId) || parentSessionQuery.resolveParentSessionId(rawId) != null
        }

        if (removedKeys.isNotEmpty()) {
            synchronized(lock) {
                var anyRemoved = false
                removedKeys.forEach {
                    if (sessionServingAccountsMap.remove(it) != null) anyRemoved = true
                }
                if (anyRemoved) {
                    syncState()
                    AppLog.d(LOG_TAG) { "已清洗无效或子代理历史残留会话绑定: $removedKeys" }
                }
            }
        }
    }

    private fun isInvalidSessionKey(rawId: String): Boolean {
        return rawId.isBlank()
    }

    override fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val allAccounts = context.allAccounts
        if (allAccounts.isEmpty()) return null

        cleanInvalidSessionKeys()

        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val routingPool = AccountSelectionStrategyEngine.getHealthyRoutingPool(context, tracker, evaluator)

        val parentSessionId = context.parentSessionId ?: (if (!context.sessionId.isNullOrBlank()) {
            parentSessionQuery.resolveParentSessionId(context.sessionId)
        } else null)
        val effectiveSessionId = parentSessionId?.takeIf { it.isNotBlank() } ?: context.sessionId
        val isSubagentSession = !parentSessionId.isNullOrBlank()

        val utilityComparator = AccountUtilityComparator(
            quotas = context.quotas,
            family = family,
            modelId = context.modelId,
            quotaEvaluator = evaluator,
            thresholdPercent = context.config.effectiveCandidateMinPercent
        )

        // 场景 A：无明确会话 ID 的孤立/单次请求（绝不伪造会话 ID，避免污染粘性映射）
        if (context.sessionId.isNullOrBlank()) {
            return routingPool.minWithOrNull(utilityComparator)
                ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
        }

        // 场景 B：后台辅助轻量任务（标题生成、联网搜索等复用已有绑定，不独立开卡）
        if (context.isAuxiliaryTask) {
            val effectiveKey = "$effectiveSessionId:${family ?: "default"}"
            val existingBoundId = getBoundAccountId(effectiveKey)
                ?: synchronized(lock) {
                    sessionServingAccountsMap.entries.firstOrNull { it.key.startsWith("$effectiveSessionId:") }?.value
                }
            if (existingBoundId != null) {
                val boundAccount = routingPool.firstOrNull { it.id == existingBoundId }
                if (boundAccount != null) return boundAccount
            }
            return routingPool.minWithOrNull(utilityComparator)
                ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
        }

        // 场景 C：真实交互会话
        val sessionKey = "$effectiveSessionId:${family ?: "default"}"
        synchronized(lock) {
            val currentBoundId = sessionServingAccountsMap[sessionKey]
            val currentBoundAccount = if (currentBoundId != null) {
                routingPool.firstOrNull { it.id == currentBoundId }
            } else null

            if (currentBoundAccount != null) {
                if (isSubagentSession) {
                    AppLog.d(LOG_TAG) { "子代理会话 ${context.sessionId} 透明复用父会话 $parentSessionId 的绑定账号: ${currentBoundAccount.email}" }
                }
                return currentBoundAccount
            }

            // 全新会话（或父会话首次被触发）：独占优先与平滑分摊
            if (routingPool.isNotEmpty()) {
                val boundCounts = mutableMapOf<String, Int>()
                for ((_, accId) in sessionServingAccountsMap) {
                    boundCounts[accId] = (boundCounts[accId] ?: 0) + 1
                }

                // 核心原则：账号充裕 (存在空闲账号) 时绝对独占；账号不足时才平滑共享分摊！
                val unallocatedAccounts = routingPool.filter { (boundCounts[it.id] ?: 0) == 0 }
                val candidate = if (unallocatedAccounts.isNotEmpty()) {
                    // 1. 账号充裕：强制从空闲账号中通过最新算法挑选最优账号独占绑定，绝不与已有会话共用！
                    unallocatedAccounts.minWithOrNull(utilityComparator) ?: unallocatedAccounts.first()
                } else {
                    // 2. 账号不足：全池账号均已被占用，在绑定数最少的账号群体中按评分最优平滑分摊
                    routingPool.minWithOrNull(
                        compareBy<AccountInfo> { boundCounts[it.id] ?: 0 }
                            .thenComparator { a, b -> utilityComparator.compare(a, b) }
                    ) ?: routingPool.first()
                }

                sessionServingAccountsMap[sessionKey] = candidate.id
                syncState()
                if (isSubagentSession) {
                    AppLog.i(LOG_TAG) { "子代理会话 ${context.sessionId} 触发父会话 $parentSessionId 首次绑定账号: ${candidate.email}" }
                }
                return candidate
            } else {
                return AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
            }
        }
    }

    override fun selectNextAfterFailure(
        failedAccountId: String,
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val targetFamily = family ?: "default"

        synchronized(lock) {
            removeBindingsForAccount(failedAccountId, targetFamily)

            val routingPool = AccountSelectionStrategyEngine.getHealthyRoutingPool(context, tracker, evaluator)
                .filter { it.id != failedAccountId }

            val utilityComparator = AccountUtilityComparator(
                quotas = context.quotas,
                family = family,
                modelId = context.modelId,
                quotaEvaluator = evaluator,
                thresholdPercent = context.config.effectiveCandidateMinPercent
            )

            val boundCounts = mutableMapOf<String, Int>()
            for ((_, accId) in sessionServingAccountsMap) {
                boundCounts[accId] = (boundCounts[accId] ?: 0) + 1
            }

            val unallocatedAccounts = routingPool.filter { (boundCounts[it.id] ?: 0) == 0 }
            val nextAccount = if (unallocatedAccounts.isNotEmpty()) {
                unallocatedAccounts.minWithOrNull(utilityComparator) ?: unallocatedAccounts.first()
            } else {
                routingPool.minWithOrNull(
                    compareBy<AccountInfo> { boundCounts[it.id] ?: 0 }
                        .thenComparator { a, b -> utilityComparator.compare(a, b) }
                ) ?: AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
                    .firstOrNull { it.id != failedAccountId }
                    ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
                        ?.takeIf { it.id != failedAccountId }
            }

            if (nextAccount != null && context.sessionId != null && !context.isAuxiliaryTask) {
                val parentId = context.parentSessionId ?: parentSessionQuery.resolveParentSessionId(context.sessionId)
                val effectiveSid = parentId ?: context.sessionId
                sessionServingAccountsMap["$effectiveSid:$targetFamily"] = nextAccount.id
                syncState()
            }
            return nextAccount
        }
    }
}

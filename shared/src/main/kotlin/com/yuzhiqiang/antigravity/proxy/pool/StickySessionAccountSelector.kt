package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.LinkedHashMap

/**
 * 会话隔离策略选择器。
 *
 * 核心机制：
 * 1. 防泄漏 LRU 机制：维护容量限制 (默认 300) 的访问淘汰有序映射，防止无界会话导致内存膨胀；
 * 2. 子代理跟随：自动穿透为父会话维度，透明复用父会话绑定账号；
 * 3. 辅助任务不占坑：后台轻量任务仅复用已有绑定，未绑定时不创建独立会话映射；
 * 4. 新会话均衡绑定：minBy { 绑定数 } -> thenBy { AccountUtilityComparator 评分 }。
 */
class StickySessionAccountSelector(
    private val maxCapacity: Int = DEFAULT_MAX_CAPACITY,
    private val onBindingsChanged: ((Map<String, String>) -> Unit)? = null
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.STICKY_SESSION

    companion object {
        const val DEFAULT_MAX_CAPACITY = 300
        private const val LOG_TAG = "Proxy/StickySession"
    }

    private val lock = Any()
    private val sessionServingAccountsMap = object : LinkedHashMap<String, String>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
            return size > maxCapacity
        }
    }

    private val _sessionServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    val sessionServingAccounts: StateFlow<Map<String, String>> = _sessionServingAccounts.asStateFlow()

    private fun syncState() {
        val map = synchronized(lock) { sessionServingAccountsMap.toMap() }
        _sessionServingAccounts.value = map
        onBindingsChanged?.invoke(map)
    }

    fun getBoundAccountId(sessionKey: String): String? = synchronized(lock) {
        sessionServingAccountsMap[sessionKey]
    }

    fun bindSession(sessionKey: String, accountId: String) = synchronized(lock) {
        sessionServingAccountsMap[sessionKey] = accountId
        syncState()
    }

    fun removeBinding(sessionKey: String): String? = synchronized(lock) {
        val removed = sessionServingAccountsMap.remove(sessionKey)
        if (removed != null) syncState()
        removed
    }

    fun removeBindingsForAccount(accountId: String) = synchronized(lock) {
        val removed = sessionServingAccountsMap.entries.removeIf { it.value == accountId }
        if (removed) syncState()
    }

    fun clear() = synchronized(lock) {
        sessionServingAccountsMap.clear()
        syncState()
    }

    fun currentBindings(): Map<String, String> = synchronized(lock) {
        sessionServingAccountsMap.toMap()
    }

    fun cleanInvalidSessionKeys() = synchronized(lock) {
        if (sessionServingAccountsMap.isNotEmpty()) {
            val removedKeys = sessionServingAccountsMap.keys.filter { key ->
                val rawId = key.substringBeforeLast(':').trim()
                isInvalidSessionKey(key) ||
                    ParentSessionResolver.resolveParentSessionId(rawId) != null
            }
            if (removedKeys.isNotEmpty()) {
                removedKeys.forEach { sessionServingAccountsMap.remove(it) }
                syncState()
                AppLog.d(LOG_TAG) { "已清洗无效或子代理历史残留会话绑定: $removedKeys" }
            }
        }
    }

    private fun isInvalidSessionKey(key: String): Boolean {
        val rawId = key.substringBeforeLast(':').trim()
        return rawId.isBlank() ||
                rawId.equals("default_session", ignoreCase = true) ||
                rawId.equals("Antigravity 2.0", ignoreCase = true) ||
                rawId.equals("VS Code", ignoreCase = true) ||
                rawId.equals("VS Code Extension", ignoreCase = true) ||
                rawId.equals("CLI", ignoreCase = true)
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

        val parentSessionId = if (!context.sessionId.isNullOrBlank()) {
            ParentSessionResolver.resolveParentSessionId(context.sessionId)
        } else null
        val isSubagentSession = !parentSessionId.isNullOrBlank()
        val effectiveSessionId = if (isSubagentSession) parentSessionId!! else context.sessionId

        val utilityComparator = AccountUtilityComparator(
            quotas = context.quotas,
            family = family,
            modelId = context.modelId,
            quotaEvaluator = evaluator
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

            // 全新会话（或父会话首次被触发）：进行负载均衡绑定
            if (routingPool.isNotEmpty()) {
                val boundCounts = mutableMapOf<String, Int>()
                for ((_, accId) in sessionServingAccountsMap) {
                    boundCounts[accId] = (boundCounts[accId] ?: 0) + 1
                }
                val utilityComparator = AccountUtilityComparator(
                    quotas = context.quotas,
                    family = family,
                    modelId = context.modelId,
                    quotaEvaluator = evaluator
                )
                val candidate = routingPool.minWithOrNull(
                    compareBy<AccountInfo> { boundCounts[it.id] ?: 0 }
                        .thenComparator { a, b -> utilityComparator.compare(a, b) }
                ) ?: routingPool.first()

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

        removeBindingsForAccount(failedAccountId)

        val routingPool = AccountSelectionStrategyEngine.getHealthyRoutingPool(context, tracker, evaluator)
            .filter { it.id != failedAccountId }

        val utilityComparator = AccountUtilityComparator(
            quotas = context.quotas,
            family = family,
            modelId = context.modelId,
            quotaEvaluator = evaluator
        )

        val boundCounts = mutableMapOf<String, Int>()
        synchronized(lock) {
            for ((_, accId) in sessionServingAccountsMap) {
                boundCounts[accId] = (boundCounts[accId] ?: 0) + 1
            }
        }

        val nextAccount = routingPool.minWithOrNull(
            compareBy<AccountInfo> { boundCounts[it.id] ?: 0 }
                .thenComparator { a, b -> utilityComparator.compare(a, b) }
        ) ?: AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
            .firstOrNull { it.id != failedAccountId }
            ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
                ?.takeIf { it.id != failedAccountId }

        if (nextAccount != null && context.sessionId != null) {
            val parentId = ParentSessionResolver.resolveParentSessionId(context.sessionId)
            val effectiveSid = parentId ?: context.sessionId
            bindSession("$effectiveSid:$targetFamily", nextAccount.id)
        }
        return nextAccount
    }
}

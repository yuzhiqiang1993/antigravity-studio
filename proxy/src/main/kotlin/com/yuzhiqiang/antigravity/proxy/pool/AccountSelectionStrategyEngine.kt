package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.WeeklyResetPriority
import com.yuzhiqiang.antigravity.domain.model.quota.WeeklyResetPriorityComparator
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号池候选账号选取与调度策略引擎。
 *
 * ## 核心职责与调度架构
 * 1. **统一策略路由**：
 *    - 维护并协调四类选择器：
 *      - [FailoverRelayAccountSelector]：单号主力日常首选，主号优先，主号健康时独占，异常时接力切备用号；
 *      - [ResetFirstAccountSelector]：周配额防浪费，全池账号按周重置时间先后选举，最早重置者优先消耗；
 *      - [StickySessionAccountSelector]：会话强粘性与隔离，新会话独占绑定账号，守护上游 Prompt Cache；
 *      - [RoundRobinAccountSelector]：平滑加权轮询 (SWRR)，根据紧迫度与健康分平滑分摊请求负载。
 * 2. **通用健康过滤与候选仲裁**：
 *    - 提供静态仲裁逻辑 [rankEligibleCandidates]、健康池构造 [getHealthyRoutingPool] 以及极度匮乏下的保底兜底 [selectLastGaspFallbackAccount]。
 */
class AccountSelectionStrategyEngine(
    private val cooldownTracker: AccountCooldownTracker,
    private val quotaEvaluator: AccountQuotaEvaluator,
    val failoverRelaySelector: FailoverRelayAccountSelector = FailoverRelayAccountSelector(),
    val resetFirstSelector: ResetFirstAccountSelector = ResetFirstAccountSelector(),
    val stickySessionSelector: StickySessionAccountSelector = StickySessionAccountSelector(),
    val roundRobinSelector: RoundRobinAccountSelector = RoundRobinAccountSelector(stickySessionSelector)
) {
    val roundRobinCounter: AtomicInteger get() = roundRobinSelector.roundRobinCounter

    /**
     * 根据配置的 [AccountPoolRelayStrategy] 获取对应的选择器实例。
     */
    fun selectorFor(strategy: AccountPoolRelayStrategy): AccountSelector = when (strategy) {
        AccountPoolRelayStrategy.RESET_FIRST -> resetFirstSelector
        AccountPoolRelayStrategy.FAILOVER_RELAY -> failoverRelaySelector
        AccountPoolRelayStrategy.STICKY_SESSION -> stickySessionSelector
        AccountPoolRelayStrategy.ROUND_ROBIN -> roundRobinSelector
    }

    /**
     * 根据请求上下文及当前配额与限流状态，派发至目标策略执行账号挑选。
     */
    fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker = cooldownTracker,
        evaluator: AccountQuotaEvaluator = quotaEvaluator
    ): AccountInfo? {
        return selectorFor(context.config.strategy).selectAccount(context, tracker, evaluator)
    }

    /**
     * 为外部管理界面或备用列表排序候选可用账号。
     */
    fun rankBackupCandidates(
        allAccounts: List<AccountInfo>,
        config: AccountPoolRelayConfig,
        quotas: Map<String, AccountQuotaSnapshot>,
        effectiveCooldownMs: Long,
        activeHostIds: Set<String>,
        modelId: String? = null
    ): List<AccountInfo> {
        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = null,
            config = config,
            quotas = quotas,
            effectiveCooldownMs = effectiveCooldownMs,
            modelId = modelId,
            sessionId = null,
            activeHostIds = activeHostIds
        )
        return rankBackupCandidates(context, cooldownTracker, quotaEvaluator)
    }

    companion object {
        /**
         * 排除宿主主账号及外部活跃账号后，对池内剩余备用候选账号进行健康排序。
         */
        fun rankBackupCandidates(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): List<AccountInfo> {
            val excludedIds = buildSet {
                context.effectiveHost?.id?.let(::add)
                addAll(context.activeHostIds)
            }
            return rankEligibleCandidates(context, tracker, evaluator, excludedIds)
        }

        /**
         * 针对指定模型族筛选合格候选账号，并按「周重置优先（Reset First）」规则完成精准排序。
         *
         * ## 准入过滤条件
         * 1. 凭据有效（持有非空 RefreshToken 或 AccessToken）；
         * 2. 未被用户在设置中显式排除（`excludedAccountIds`）；
         * 3. 未处于该模型族的 429 速率限制冷却窗口期（`cooldownTracker`）；
         * 4. 针对 Claude 模型族时账号未受限（`claudeStatus != RESTRICTED`）；
         * 5. 配额准入门槛：周额度大于 0、周重置时间戳有效且 5 小时剩余比例不低于门槛百分比。
         *
         * ## 排序权重
         * - 基于 [WeeklyResetPriorityComparator] 计算周重置剩余秒数优先分（越早重置优先级越高，避免额度清零浪费）；
         * - 优先分相同时按账号加入时间（`addedAt`）与账号 ID 稳定二次排序。
         */
        fun rankEligibleCandidates(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator,
            excludedAccountIds: Set<String> = emptySet()
        ): List<AccountInfo> {
            val family = (AccountQuotaSnapshot.resolveModelFamily(context.modelId) ?: "gemini").lowercase()
            val nowEpochSeconds = System.currentTimeMillis() / 1000L
            val threshold = context.config.effectiveCandidateMinPercent
            val eligible = context.allAccounts.filter { account ->
                val hasCredential = account.tokens.refreshToken.isNotBlank() || account.tokens.accessToken.isNotBlank()
                val snapshot = context.quotas[account.id]
                val isClaudeRestricted = family == "claude" && (
                    account.claudeStatus == com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus.RESTRICTED ||
                    snapshot?.proChannelTier == com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY ||
                    account.tags.any { it.equals("jio", ignoreCase = true) } ||
                    (snapshot != null && snapshot.groups.isNotEmpty() && snapshot.groups.none { it.family.equals("claude", ignoreCase = true) })
                )
                !isClaudeRestricted &&
                        account.id !in context.config.excludedAccountIds &&
                        account.id !in excludedAccountIds &&
                        hasCredential &&
                        !account.isCredentialExpired(context.quotas[account.id]) &&
                        !tracker.isAccountRateLimited(account.id, family, context.effectiveCooldownMs) &&
                        evaluator.isEligibleForWeeklyResetSelection(
                            snapshot = context.quotas[account.id],
                            family = family,
                            thresholdPercent = threshold,
                            nowEpochSeconds = nowEpochSeconds,
                            modelId = context.modelId
                        )
            }
            if (eligible.isEmpty()) return emptyList()

            val comparator = WeeklyResetPriorityComparator(context.quotas, family, nowEpochSeconds)
                .thenBy { it.addedAt }
                .thenBy { it.id }
            val sorted = eligible.sortedWith(comparator)

            AppLog.d("Proxy/WeeklyReset") {
                buildString {
                    append("周重置选号顺序 [模型族: $family, 模型: ${context.modelId ?: "未指定"}]:\n")
                    sorted.forEachIndexed { index, account ->
                        val reset = context.quotas[account.id]?.weeklyQuotaForFamily(family)?.resetTimeEpochSeconds
                        val seconds = reset?.minus(nowEpochSeconds)
                        val score = WeeklyResetPriority.score(seconds)
                        append("  #${index + 1} ${account.email} -> 周重置 ${seconds}s, 优先分 ${score?.let { "%.1f".format(java.util.Locale.US, it) } ?: "—"}\n")
                    }
                }.trimEnd()
            }

            return sorted
        }

        /**
         * 构建用于负载均衡与会话绑定的健康候选账号池。
         *
         * ## 两级门槛降级设计
         * 1. **健康主池**：优先获取满足配置门槛百分比（例如 5 小时余量 >= 20%）的优质账号，主号若健康优先排在首位；
         * 2. **退守底池**：若全池无一账号满足配置门槛，自动降级为「放宽门槛（checkThreshold = false）」，
         *    仅保留 5 小时额度非零且未被 429 限流的账号，防止请求被硬性拦截报错。
         */
        fun getHealthyRoutingPool(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): List<AccountInfo> {
            val config = context.config
            val allAccounts = context.allAccounts
            val excludedIds = config.excludedAccountIds.toSet()
            val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
            val threshold = config.effectiveCandidateMinPercent

            fun isAccountUsable(account: AccountInfo, checkThreshold: Boolean): Boolean {
                if (excludedIds.contains(account.id)) return false
                if (account.isCredentialExpired(context.quotas[account.id])) return false
                if (account.tokens.refreshToken.isBlank() && account.tokens.accessToken.isBlank()) return false
                val isRateLimited = tracker.isAccountRateLimited(account.id, family, context.effectiveCooldownMs)
                if (isRateLimited) return false
                if (!evaluator.hasFiveHourQuotaRemaining(context.quotas, account.id, family, context.modelId, isRateLimited)) {
                    return false
                }
                if (checkThreshold) {
                    return !evaluator.isAccountBelowThreshold(
                        quotas = context.quotas,
                        accountId = account.id,
                        thresholdPercent = threshold,
                        enablePreemptiveRelay = true,
                        isRateLimited = isRateLimited,
                        modelId = context.modelId
                    )
                }
                return true
            }

            // 1. 优先获取满足配置门槛的健康账号
            val pool = mutableListOf<AccountInfo>()
            val effectiveHost = context.effectiveHost
            if (effectiveHost != null && isAccountUsable(effectiveHost, checkThreshold = true)) {
                pool.add(effectiveHost)
            }

            val backups = allAccounts.filter {
                it.id != effectiveHost?.id && !context.activeHostIds.contains(it.id) && isAccountUsable(it, checkThreshold = true)
            }
            pool.addAll(backups)

            if (pool.isNotEmpty()) {
                return pool
            }

            // Sticky Session 与 Round Robin 保留原有无健康候选退守行为。
            AppLog.w("Proxy/StrategyEngine") { "全池无满足最低额度门槛 (${threshold}%) 的账号，使用剩余非零额度候选" }
            val fallbackPool = mutableListOf<AccountInfo>()
            if (effectiveHost != null && isAccountUsable(effectiveHost, checkThreshold = false)) {
                fallbackPool.add(effectiveHost)
            }
            val fallbackBackups = allAccounts.filter {
                it.id != effectiveHost?.id && !context.activeHostIds.contains(it.id) && isAccountUsable(it, checkThreshold = false)
            }
            fallbackPool.addAll(fallbackBackups)

            return fallbackPool
        }

        /**
         * 绝境保底兜底（榨干模式 Last-Gasp Fallback）。
         *
         * 当健康池彻底枯竭时被唤醒：
         * 1. 优先检查宿主主号是否仍有残存的 5 小时额度；
         * 2. 若主号耗尽，寻找池中 5 小时剩余配额比例最大的备用账号保底服务。
         */
        fun selectLastGaspFallbackAccount(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): AccountInfo? {
            val allAccounts = context.allAccounts
            val config = context.config
            val excludedIds = config.excludedAccountIds.toSet()
            val effectiveHost = context.effectiveHost
            val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)

            fun hasQuota(accId: String): Boolean {
                val isRateLimited = tracker.isAccountRateLimited(accId, family, context.effectiveCooldownMs)
                return evaluator.hasFiveHourQuotaRemaining(context.quotas, accId, family, context.modelId, isRateLimited)
            }

            // 1. 优先检查主账号是否有可用额度
            if (effectiveHost != null && !excludedIds.contains(effectiveHost.id) &&
                !effectiveHost.isCredentialExpired(context.quotas[effectiveHost.id])
            ) {
                if (hasQuota(effectiveHost.id)) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 全池已无健康账号，优先使用宿主主号 ${effectiveHost.email} 剩余 5 小时额度保底服务" }
                    return effectiveHost
                }
            }

            // 2. 主号不可用，检查勾选的备用账号中是否有 5 小时额度 > 0 的账号
            val availableBackups = allAccounts.filter { acc ->
                acc.id != effectiveHost?.id &&
                        !excludedIds.contains(acc.id) &&
                        acc.tokens.refreshToken.isNotBlank() &&
                        !acc.isCredentialExpired(context.quotas[acc.id]) &&
                        hasQuota(acc.id)
            }
            if (availableBackups.isNotEmpty()) {
                val fallback = availableBackups.maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                if (fallback != null) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 宿主主号已耗尽，调度备用账号 ${fallback.email} (5小时额度仍有剩余) 顶上保底" }
                    return fallback
                }
            }

            return null
        }
    }
}

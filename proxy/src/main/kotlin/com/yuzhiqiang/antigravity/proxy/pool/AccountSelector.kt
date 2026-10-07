package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy

/**
 * 账号池策略选择器统一契约接口。
 * 各路由策略（故障转移 FAILOVER_RELAY、重置优先 RESET_FIRST、会话隔离 STICKY_SESSION、负载均衡 ROUND_ROBIN）独立实现本接口。
 */
interface AccountSelector {
    val strategy: AccountPoolRelayStrategy

    /**
     * 根据上下文与当前健康状态挑选服务账号。
     */
    fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo?

    /**
     * 当指定账号发生 429 或故障时，挑选下一个接力账号。
     */
    fun selectNextAfterFailure(
        failedAccountId: String,
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? = null
}

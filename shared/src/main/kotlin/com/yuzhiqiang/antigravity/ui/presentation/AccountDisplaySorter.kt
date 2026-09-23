package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode

/**
 * 账号列表展示排序器（纯函数模型）。
 *
 * 负责根据当前调度模式中真正正在消耗额度的账号（接力代跑中、会话绑定中、负载均衡成员）、
 * 宿主活跃登录态以及用户选择的排序模式，计算最终在 UI 呈现的账号卡片列表。
 */
object AccountDisplaySorter {

    fun calculateDisplayAccounts(
        accounts: List<AccountInfo>,
        searchQuery: String,
        sortMode: AccountsSortMode,
        quotas: Map<String, AccountQuotaSnapshot>,
        effectiveHostAccount: AccountInfo?,
        ideActiveEmail: String?,
        appCliActiveEmail: String?,
        isRelayEnabled: Boolean,
        topRelayAccounts: List<AccountInfo>,
        servingAccountIds: Set<String> = emptySet(),
        strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
        boundAccountIds: Set<String> = emptySet(),
        boundAccountCounts: Map<String, Int> = emptyMap(),
        poolAccountIds: Set<String> = emptySet()
    ): List<AccountInfo> {
        val query = searchQuery.trim().lowercase()
        val list = if (query.isEmpty()) {
            accounts
        } else {
            accounts.filter { acc ->
                acc.email.lowercase().contains(query) ||
                        acc.displayName.lowercase().contains(query)
            }
        }

        val hasExplicitHostLogin = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()
        val standbyAccountIds = if (isRelayEnabled) topRelayAccounts.map { it.id }.toSet() else emptySet()
        val activeServingAccountIds = if (isRelayEnabled) servingAccountIds else emptySet()
        val effectivePoolAccountIds = if (isRelayEnabled) {
            if (poolAccountIds.isNotEmpty()) poolAccountIds else standbyAccountIds
        } else emptySet()

        fun isHost(acc: AccountInfo): Boolean {
            val isIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(appCliActiveEmail, ignoreCase = true)
            if (isIde || isAppCli) return true
            return !hasExplicitHostLogin && ((effectiveHostAccount != null && acc.id == effectiveHostAccount.id) || acc.isActive)
        }

        fun hostRank(acc: AccountInfo): Int {
            val isIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(appCliActiveEmail, ignoreCase = true)
            if (isIde && isAppCli) return 0
            if (isIde) return 1
            if (isAppCli) return 2
            return 3
        }

        /**
         * 调度消耗额度优先级打分：
         * 数字越小，代表当前正在活跃消耗额度，越靠前展示。
         */
        fun servingConsumptionRank(acc: AccountInfo): Int {
            if (!isRelayEnabled) {
                // 未开启调度：由宿主活跃登录账号排在最前
                return if (isHost(acc)) hostRank(acc) else 10
            }

            return when (strategy) {
                AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                    when {
                        // 1. 正在接力代跑中，真正正在消耗额度的账号排第一首位！
                        acc.id in activeServingAccountIds -> 0
                        // 2. 宿主账号（正常服务或已挂起）
                        isHost(acc) -> 1 + hostRank(acc)
                        // 3. 首选待命账号（准备接力）
                        acc.id in standbyAccountIds -> 5
                        // 4. 备用池其他成员
                        acc.id in effectivePoolAccountIds -> 6
                        else -> 10
                    }
                }
                AccountPoolRelayStrategy.STICKY_SESSION -> {
                    val count = boundAccountCounts[acc.id] ?: if (acc.id in boundAccountIds) 1 else 0
                    when {
                        // 1. 已绑定会话、正在处理会话请求消耗额度的账号排在最前！
                        count > 0 -> 0
                        // 2. 宿主活跃账号
                        isHost(acc) -> 1 + hostRank(acc)
                        // 3. 待分配候选账号
                        acc.id in effectivePoolAccountIds -> 5
                        else -> 10
                    }
                }
                AccountPoolRelayStrategy.ROUND_ROBIN -> {
                    when {
                        // 1. 宿主活跃账号
                        isHost(acc) -> hostRank(acc)
                        // 2. 参与请求均匀分发的在池健康账号
                        acc.id in effectivePoolAccountIds -> 4
                        else -> 10
                    }
                }
            }
        }

        fun getBoundCount(acc: AccountInfo): Int {
            return boundAccountCounts[acc.id] ?: if (acc.id in boundAccountIds) 1 else 0
        }

        return when (sortMode) {
            AccountsSortMode.DEFAULT -> {
                list.sortedWith(
                    compareBy<AccountInfo> { servingConsumptionRank(it) }
                        .thenByDescending { getBoundCount(it) } // 会话隔离下，绑定会话数多的排更前
                        .thenByDescending { it.isActive }
                        .thenByDescending { quotas[it.id]?.lowestQuotaPct() ?: 0 }
                        .thenBy { it.addedAt }
                )
            }

            AccountsSortMode.QUOTA_DESC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { servingConsumptionRank(it) }
                        .thenByDescending { getBoundCount(it) }
                        .thenByDescending { quotas[it.id]?.lowestQuotaPct() ?: 0 }
                )
            }

            AccountsSortMode.CLAUDE_AVAILABILITY -> {
                list.sortedWith(
                    compareBy<AccountInfo> { servingConsumptionRank(it) }
                        .thenByDescending {
                            when (it.claudeStatus) {
                                ClaudeStatus.AVAILABLE -> 3
                                ClaudeStatus.RATE_LIMITED -> 2
                                ClaudeStatus.UNTESTED -> 1
                                ClaudeStatus.RESTRICTED -> 0
                            }
                        }
                        .thenByDescending { getBoundCount(it) }
                        .thenByDescending { quotas[it.id]?.lowestQuotaPct() ?: 0 }
                        .thenBy { it.addedAt }
                )
            }

            AccountsSortMode.EMAIL_ASC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { servingConsumptionRank(it) }
                        .thenBy { it.email.lowercase() }
                )
            }
        }
    }
}

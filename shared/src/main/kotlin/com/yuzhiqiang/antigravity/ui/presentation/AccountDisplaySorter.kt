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
        poolAccountIds: Set<String> = emptySet(),
        currentlyActiveAccountIds: Set<String> = emptySet(),
        accountLastActiveTime: Map<String, Long> = emptyMap()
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
         * 数字越小，代表展示优先级越高。
         *
         * 核心铁律：
         * 1. 已登录宿主账号永远第一优先级置顶 (Rank 0..3)
         * 2. 当前正在处理请求消耗额度的活跃账号紧随其后 (Rank 10，跑马灯亮起)
         * 3. 曾经被使用过/活跃过的账号保持在前面 (Rank 15)，会话结束后原地不动，不回退
         * 4. 其余未使用的候选账号与池内成员排在后面 (Rank 20..30)
         * 5. 未在池账号最后 (Rank 50)
         */
        fun servingConsumptionRank(acc: AccountInfo): Int {
            // 1. 目前已登录的宿主账号永远第一优先级置顶
            if (isHost(acc)) {
                return hostRank(acc)
            }

            // 2. 当前正在处理请求消耗额度（跑马灯活跃中）的账号，排在宿主之后最高优先级
            if (acc.id in currentlyActiveAccountIds) {
                return 10
            }

            // 3. 曾经活跃过（使用过）的账号：紧随活跃账号之后，保持在前面不回退！
            val lastActive = accountLastActiveTime[acc.id] ?: 0L
            if (lastActive > 0L) {
                return 15
            }

            if (!isRelayEnabled) {
                return 50
            }

            return when (strategy) {
                AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                    when {
                        acc.id in activeServingAccountIds -> 10
                        acc.id in standbyAccountIds -> 20
                        acc.id in effectivePoolAccountIds -> 30
                        else -> 50
                    }
                }
                AccountPoolRelayStrategy.STICKY_SESSION -> {
                    val count = boundAccountCounts[acc.id] ?: if (acc.id in boundAccountIds) 1 else 0
                    when {
                        count > 0 -> 18
                        acc.id in effectivePoolAccountIds -> 20
                        else -> 50
                    }
                }
                AccountPoolRelayStrategy.ROUND_ROBIN -> {
                    when {
                        acc.id in effectivePoolAccountIds -> 20
                        else -> 50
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
                        .thenByDescending { accountLastActiveTime[it.id] ?: 0L } // 最近活跃时间倒序（越新使用的越靠前）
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

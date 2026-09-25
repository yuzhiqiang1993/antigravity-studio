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
        accountLastActiveTime: Map<String, Long> = emptyMap(),
        activeAccountStartTimes: Map<String, Long> = emptyMap()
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

        fun servingConsumptionRank(acc: AccountInfo): Int {
            if (isHost(acc)) {
                return hostRank(acc)
            }
            if (acc.id in currentlyActiveAccountIds || (isRelayEnabled && strategy == AccountPoolRelayStrategy.FAILOVER_RELAY && acc.id in activeServingAccountIds)) {
                return 10
            }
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
                list.sortedWith { a, b ->
                    val rankA = servingConsumptionRank(a)
                    val rankB = servingConsumptionRank(b)
                    if (rankA != rankB) {
                        return@sortedWith rankA.compareTo(rankB)
                    }

                    when (rankA) {
                        0, 1, 2, 3 -> {
                            // 宿主内部: 按 hostRank (IDE&CLI > IDE > CLI > Default)
                            val rankCmp = hostRank(a).compareTo(hostRank(b))
                            if (rankCmp != 0) rankCmp else a.id.compareTo(b.id)
                        }
                        10 -> {
                            // 当前活跃账号内部: 先命中的在前面，后命中的在后面 (升序 ASC)
                            val startA = activeAccountStartTimes[a.id] ?: (accountLastActiveTime[a.id] ?: Long.MAX_VALUE)
                            val startB = activeAccountStartTimes[b.id] ?: (accountLastActiveTime[b.id] ?: Long.MAX_VALUE)
                            val startCmp = startA.compareTo(startB)
                            if (startCmp != 0) startCmp else a.id.compareTo(b.id)
                        }
                        15 -> {
                            // 曾活跃等待账号内部: 越晚结束/越新使用的在越前面 (降序 DESC)
                            val lastA = accountLastActiveTime[a.id] ?: 0L
                            val lastB = accountLastActiveTime[b.id] ?: 0L
                            val lastCmp = lastB.compareTo(lastA)
                            if (lastCmp != 0) lastCmp else a.id.compareTo(b.id)
                        }
                        18 -> {
                            // 会话隔离绑定账号: 绑定会话数多的排更前
                            val boundCmp = getBoundCount(b).compareTo(getBoundCount(a))
                            if (boundCmp != 0) boundCmp else a.addedAt.compareTo(b.addedAt)
                        }
                        else -> {
                            // 待命/在池/普通账号内部: 绝对稳定！按添加时间升序与 ID 排序，彻底杜绝跳动
                            val addedCmp = a.addedAt.compareTo(b.addedAt)
                            if (addedCmp != 0) addedCmp else a.id.compareTo(b.id)
                        }
                    }
                }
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

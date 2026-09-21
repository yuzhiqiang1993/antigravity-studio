package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode

/**
 * 账号列表展示排序器（纯函数模型）。
 *
 * 负责根据宿主活跃登录态（IDE / App & CLI）、自动换号接力优先级以及用户选择的排序模式，
 * 计算最终在 UI 呈现的账号卡片列表。从 Compose 视图层彻底解耦复杂的打分算法。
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
        strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY,
        boundAccountIds: Set<String> = emptySet(),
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

        fun hostActiveRank(acc: AccountInfo): Int {
            val isIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(appCliActiveEmail, ignoreCase = true)

            // 1. 优先展示 App&CLI, IDE 正在登录的账号
            if (isIde && isAppCli) return 0 // 多宿主共同活跃排第 1 位
            if (isIde) return 1             // IDE 登录
            if (isAppCli) return 2          // App & CLI 登录

            // 若宿主未检测到任何明确的 IDE/CLI 登录，则以系统主账号作为兜底展示
            if (!hasExplicitHostLogin && ((effectiveHostAccount != null && acc.id == effectiveHostAccount.id) || acc.isActive)) {
                return 2
            }

            if (isRelayEnabled) {
                when (strategy) {
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                        // 主备接力模式：优先展示正在执行接力的账号（紧随宿主之后）
                        if (acc.id in activeServingAccountIds) return 3
                        // 然后展示当前选举出的待命接力账号
                        if (acc.id in standbyAccountIds) return 4
                        // 备用候选池其他账号
                        if (acc.id in effectivePoolAccountIds) return 5
                    }
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> {
                        // 负载均衡模式：在池健康账号排第 3（全池协同成员）
                        if (acc.id in effectivePoolAccountIds || acc.id in standbyAccountIds || acc.id in activeServingAccountIds) return 3
                    }
                    com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> {
                        // 会话隔离模式：已绑定会话的账号排第 3，待分配候选账号排第 4
                        if (acc.id in boundAccountIds || acc.id in activeServingAccountIds) return 3
                        if (acc.id in effectivePoolAccountIds || acc.id in standbyAccountIds) return 4
                    }
                }
            }

            // 其他账号正常展示
            return 6
        }

        return when (sortMode) {
            AccountsSortMode.DEFAULT -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenByDescending { it.isActive }
                        .thenBy { it.addedAt }
                )
            }

            AccountsSortMode.QUOTA_DESC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenByDescending { quotas[it.id]?.lowestQuotaPct() ?: 0 }
                )
            }

            AccountsSortMode.CLAUDE_AVAILABILITY -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenByDescending {
                            when (it.claudeStatus) {
                                ClaudeStatus.AVAILABLE -> 3
                                ClaudeStatus.RATE_LIMITED -> 2
                                ClaudeStatus.UNTESTED -> 1
                                ClaudeStatus.RESTRICTED -> 0
                            }
                        }
                        .thenByDescending { quotas[it.id]?.lowestQuotaPct() ?: 0 }
                        .thenBy { it.addedAt }
                )
            }

            AccountsSortMode.EMAIL_ASC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenBy { it.email.lowercase() }
                )
            }
        }
    }
}

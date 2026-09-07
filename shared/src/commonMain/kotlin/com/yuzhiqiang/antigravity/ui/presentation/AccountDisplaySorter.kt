package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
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
        topRelayAccounts: List<AccountInfo>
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
        val currentRelayAccount: AccountInfo? = topRelayAccounts.firstOrNull()
        val nextRelayAccount: AccountInfo? = topRelayAccounts.getOrNull(1)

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

            // 2. 然后显示最高的替补账号，然后展示下一个替补的账号
            if (isRelayEnabled) {
                if (currentRelayAccount != null && acc.id == currentRelayAccount.id) {
                    return 3 // 最高的替补账号（当前替补服务中或首选待命）
                }
                if (nextRelayAccount != null && acc.id == nextRelayAccount.id) {
                    return 4 // 下一个替补账号（下个待命或次选待命）
                }
            }

            // 3. 其他账号正常展示
            return 5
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

            AccountsSortMode.EMAIL_ASC -> {
                list.sortedWith(
                    compareBy<AccountInfo> { hostActiveRank(it) }
                        .thenBy { it.email.lowercase() }
                )
            }
        }
    }
}

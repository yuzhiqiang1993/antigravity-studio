package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.flow.StateFlow

/**
 * 账号配额服务契约：
 * 负责账号配额快照的响应式暴露、后台定时轮询与手动触发刷新。
 */
interface QuotaService {
    val quotaSnapshots: StateFlow<Map<String, AccountQuotaSnapshot>>
    val isRefreshing: StateFlow<Boolean>
    val refreshingAccountIds: StateFlow<Set<String>>

    fun refreshActiveAccountsNow()
    suspend fun refreshAllNow(accounts: List<AccountInfo>, activeAccounts: List<AccountInfo>): Result<Unit>
    suspend fun refreshSingle(account: AccountInfo, isActive: Boolean): Result<AccountQuotaSnapshot>
    fun restart()
}

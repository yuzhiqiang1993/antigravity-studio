package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot

interface AccountQuotaSource {
    suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot>
    suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot>
}

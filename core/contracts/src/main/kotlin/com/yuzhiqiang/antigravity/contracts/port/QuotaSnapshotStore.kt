package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot

/** 配额缓存读写边界；读写失败显式交给调用方决定恢复策略。 */
interface QuotaSnapshotStore {
    fun load(): Result<Map<String, AccountQuotaSnapshot>>
    fun save(snapshots: Map<String, AccountQuotaSnapshot>): Result<Unit>
}

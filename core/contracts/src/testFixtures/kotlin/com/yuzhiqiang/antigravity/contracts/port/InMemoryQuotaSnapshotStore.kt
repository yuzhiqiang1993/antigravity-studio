package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot

/** 纯内存替身，供轮询与桌面装配测试隔离真实缓存。 */
class InMemoryQuotaSnapshotStore(
    @Volatile var snapshots: Map<String, AccountQuotaSnapshot> = emptyMap()
) : QuotaSnapshotStore {
    @Volatile var saveCount = 0
    @Volatile var saveError: Throwable? = null
    var loadError: Throwable? = null

    override fun load(): Result<Map<String, AccountQuotaSnapshot>> =
        loadError?.let { Result.failure(it) } ?: Result.success(snapshots)

    override fun save(snapshots: Map<String, AccountQuotaSnapshot>): Result<Unit> {
        saveError?.let { return Result.failure(it) }
        this.snapshots = snapshots.toMap()
        saveCount++
        return Result.success(Unit)
    }
}

package com.yuzhiqiang.antigravity.services.usage

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageRepository
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService

/**
 * Token 用量统计与计费展示服务默认实现。
 *
 * 聚合底层 [UsageRepository] 用量持久化仓储与 [UsageRuntime] 定时刷新运行时，
 * 提供模型调用 Token 统计聚合、自定义价格表路径更新及统计数据重算能力。
 *
 * 采用 Kotlin 接口委托（`by repository`）实现仓储能力的轻量透明暴露。
 *
 * @param repository 底层用量仓储
 * @param runtime 用量刷新运行时
 * @param savePricing 自定义价格表路径落盘回调
 */
class DefaultUsageService(
    private val repository: UsageRepository,
    private val runtime: UsageRuntime,
    private val savePricing: suspend (String?) -> Unit
) : UsageService, UsageRepository by repository {
    override val autoRefreshInterval get() = runtime.autoRefreshInterval
    override fun setAutoRefreshInterval(seconds: Int) = runtime.setAutoRefreshInterval(seconds)
    override suspend fun refresh(force: Boolean) = runtime.refresh(force)

    override suspend fun updateCustomPricingPath(path: String?) {
        runtime.prepare()
        savePricing(path)
        repository.recomputeStats()
    }
}

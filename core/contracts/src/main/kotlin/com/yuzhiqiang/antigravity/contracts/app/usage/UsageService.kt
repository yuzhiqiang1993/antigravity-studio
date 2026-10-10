package com.yuzhiqiang.antigravity.contracts.app.usage

import kotlinx.coroutines.flow.StateFlow

/**
 * 使用量与费用统计门面服务契约接口。
 *
 * 继承自 [UsageRepository]，在此基础上扩展了前台/后台自动定时刷新的轮询间隔控制，
 * 以及动态更新自定义价格模型文件路径的能力。
 *
 * 线程安全：实现类必须保证并发安全，支持在不同线程或协程上下文中调用。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface UsageService : UsageRepository {
    /** 当前配置的后台自动刷新间隔时间流（单位：秒）。 */
    val autoRefreshInterval: StateFlow<Int>

    /**
     * 调整后台自动刷新间隔时间。
     *
     * @param seconds 刷新间隔秒数（传入非正数通常代表停用自动刷新）
     */
    fun setAutoRefreshInterval(seconds: Int)

    /**
     * 更新自定义模型定价配置文件路径并触发数据重新计算。
     *
     * @param path 本地定价配置文件的绝对路径；若为 null 则恢复系统内置默认费率
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateCustomPricingPath(path: String?)

    companion object {
        /** 默认自动刷新时间间隔：60 秒。 */
        const val DEFAULT_AUTO_REFRESH_INTERVAL_SECONDS = 60
    }
}

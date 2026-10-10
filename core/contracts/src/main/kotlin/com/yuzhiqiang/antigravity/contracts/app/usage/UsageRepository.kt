package com.yuzhiqiang.antigravity.contracts.app.usage

import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import kotlinx.coroutines.flow.StateFlow

/**
 * Token 使用量与统计分析数据仓库契约接口。
 *
 * 负责聚合、计算与过滤本地会话及代理请求的 Token 使用量、费用明细以及调用统计。
 * 对外暴露统计快照、刷新状态与筛选条件（时间范围、数据来源应用、特定模型），并支持条件过滤重算。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数支持在任意协程上下文调度。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface UsageRepository {
    /** 当前已计算出的深度使用量统计数据流（包含汇总指标、趋势序列、模型分布等）。 */
    val usageStats: StateFlow<DeepUsageStats>

    /** 当前是否正在后台执行使用量扫描与数据刷新的状态流。 */
    val isRefreshing: StateFlow<Boolean>

    /** 首次启动是否正在加载基础统计数据的状态流。 */
    val isInitialLoading: StateFlow<Boolean>

    /** 当前选中的时间筛选维度状态流（如当日、近 7 天、当月、自定义等）。 */
    val selectedTimeRange: StateFlow<UsageTimeRange>

    /** 当前配置的自定义日期区间；未选择自定义模式时为 null。 */
    val customDateRange: StateFlow<CustomDateRange?>

    /** 当前参与统计筛选的数据来源标识集合（例如 "vs_code", "cursor", "app"）。 */
    val selectedSources: StateFlow<Set<String>>

    /** 当前特别指定的单个筛选模型标识；若为 null 表示不过滤特定模型。 */
    val selectedModel: StateFlow<String?>

    /**
     * 触发使用量数据刷新，重新扫描本地会话文件并重新计算。
     *
     * @param force 是否忽略扫描文件哈希/修改时间缓存强制全量重算
     * @return 成功返回重算后的深度使用量统计数据 [Result.success]，异常返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun refresh(force: Boolean = false): Result<DeepUsageStats>

    /**
     * 调整使用量统计的时间范围维度。
     *
     * @param timeRange 目标时间维度 [UsageTimeRange]
     * @param customRange 当维度为自定义时传入的起止日期区间 [CustomDateRange]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange? = null)

    /**
     * 设置参与统计筛选的应用来源集合。
     *
     * @param sources 来源标识集合
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun setSelectedSources(sources: Set<String>)

    /**
     * 设置参与统计筛选的目标模型标识。
     *
     * @param model 目标模型 ID；为 null 则取消模型过滤
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun setSelectedModel(model: String?)

    /**
     * 根据当前已缓存的明细数据及最新筛选条件重新计算聚合统计指标。
     *
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun recomputeStats()
}

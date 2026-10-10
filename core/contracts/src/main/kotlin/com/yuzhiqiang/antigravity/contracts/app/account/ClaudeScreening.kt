package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

/**
 * Claude 模型可用性筛查服务契约接口。
 *
 * 负责编排针对各个账号对 Claude 系列模型的连通性与权限探测任务。
 * 支持多轮并发探测、探测进度跟踪、模型目录更新以及将筛查出的有效/限制状态批量应用至账号池。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数支持在任意协程上下文调度。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface ClaudeScreening {
    /** 当前筛查任务的执行进度状态流（包含运行状态、成功数、失败数、各账号明细等）。 */
    val progress: StateFlow<ClaudeScreeningProgress>

    /** 筛查过程中发现或更新的官方模型目录流。 */
    val catalogUpdates: StateFlow<List<OfficialCatalogModel>>

    /**
     * 获取当前支持筛查探测的预置 Claude 模型选项列表。
     *
     * @return 可用的 Claude 模型配置选项列表
     */
    fun getAvailableClaudeModels(): List<ClaudeModelOption>

    /**
     * 动态从远端拉取最新的官方 Claude 模型列表。
     *
     * @param account 用于请求远端目录的账号凭据；若为 null 则使用系统首选有效账号
     * @return 成功返回拉取到的模型选项列表，失败返回包装了异常的 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun fetchOfficialClaudeModels(account: AccountInfo? = null): Result<List<ClaudeModelOption>>

    /**
     * 初始化准备筛查上下文（重置进度状态，初始化待测账号及其默认勾选状态）。
     *
     * @param accounts 参与本次筛查备选的账号列表
     * @param defaultRounds 默认测试轮数（默认为 3 轮）
     * @param modelCount 参与测试的模型数量（至少为 1）
     */
    fun prepareScreening(
        accounts: List<AccountInfo>,
        defaultRounds: Int = 3,
        modelCount: Int = getAvailableClaudeModels().size.coerceAtLeast(1)
    )

    /**
     * 切换指定账号是否参与本次筛查测试。
     *
     * @param accountId 账号唯一标识 ID
     * @param isSelected 是否选中参与测试
     */
    fun toggleAccountSelection(accountId: String, isSelected: Boolean)

    /**
     * 全选或全不选所有备选账号。
     *
     * @param selected true 表示全选，false 表示全部取消选中
     */
    fun setAllSelected(selected: Boolean)

    /**
     * 启动 Claude 模型并发筛查任务。
     *
     * @param accounts 参与筛查的账号列表
     * @param selectedModels 选中的目标 Claude 模型列表
     * @param rounds 每模型重复探测的轮数（默认为 3 轮）
     * @param concurrency 并发协程探测数（默认为 2）
     * @param onComplete 全部测试结束后的回调通知函数，参数为成功账号数与失败账号数
     * @return 负责控制本次测试生命周期的协程 [Job]，若无法启动或已在运行中可返回 null
     */
    fun startScreening(
        accounts: List<AccountInfo>,
        selectedModels: List<ClaudeModelOption> = getAvailableClaudeModels(),
        rounds: Int = 3,
        concurrency: Int = 2,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)? = null
    ): Job?

    /**
     * 中断并停止当前正在执行的筛查任务。
     */
    fun stopScreening()

    /**
     * 将本次筛查的最终探测结论（例如 Claude 限制/正常标记）持久化应用至各账号。
     *
     * @return 成功返回受影响更新的账号数量 [Result.success]，持久化失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun applyScreeningResults(): Result<Int>
}

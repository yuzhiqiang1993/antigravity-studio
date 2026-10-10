package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

/**
 * 账号预热与配额唤醒向导服务契约。
 *
 * 负责针对长时间未请求、休眠或配额未激活的 Google 账号批量发起端到端探测唤醒请求（Gemini / Claude PA 接口），
 * 促使官方网关为账号分配配额窗口并刷新配额状态缓存。管理唤醒选择集、并发度控制与实时进度通知。
 *
 * 线程安全：本契约的所有实现类必须保证并发安全，支持在 UI 与调度器任意线程并发调用。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface AccountWakeServiceContract {
    /** 批量唤醒任务的实时进度模型状态流（包含当前阶段、成功数、失败数、日志等）。 */
    val progress: StateFlow<AccountWakeProgress>

    /**
     * 根据候选账号列表初始化唤醒向导准备状态。
     *
     * @param accounts 候选账号列表
     */
    fun prepareWakeup(accounts: List<AccountInfo>)

    /**
     * 切换指定账号是否勾选参与本次批量唤醒。
     *
     * @param accountId 账号唯一标识
     * @param isSelected true 为勾选，false 为取消勾选
     */
    fun toggleAccountSelection(accountId: String, isSelected: Boolean)

    /**
     * 全选或全不选当前列表中的全部账号。
     *
     * @param selected true 表示全选，false 表示全部取消选择
     */
    fun setAllSelected(selected: Boolean)

    /**
     * 批量设置指定账号集合的勾选状态。
     *
     * @param accountIds 账号标识集合
     * @param selected true 为勾选，false 为取消勾选
     */
    fun setAccountsSelected(accountIds: Collection<String>, selected: Boolean)

    /**
     * 智能仅选中未激活或非活跃状态的休眠账号。
     *
     * @param accounts 全部候选账号列表
     * @param inactiveAccountIds 经由配额与用量判定为休眠的账号 ID 集合
     * @param scopeAccountIds 可选的作用域限定集合；若非 null 则仅在该子集内应用筛选
     */
    fun selectOnlyInactive(
        accounts: List<AccountInfo>,
        inactiveAccountIds: Set<String>,
        scopeAccountIds: Collection<String>? = null
    )

    /**
     * 启动批量唤醒执行作业。
     *
     * @param accounts 参与唤醒的账号列表
     * @param targets 唤醒目标服务类型集合（如 Gemini、Claude）
     * @param concurrency 并发执行的工作协程数量（受系统资源上限约束）
     * @param prompt 发送给模型的试探性测试提示词
     * @param geminiModel 针对 Gemini 服务使用的模型标识，传 null 使用默认模型
     * @param claudeModel 针对 Claude 服务使用的模型标识，传 null 使用默认模型
     * @param onComplete 唤醒全部完成后的回调函数，包含成功数与失败数
     * @return 代表本次唤醒作业的协程 [Job]，若无有效选中账号可唤醒则返回 null
     */
    fun startWakeup(
        accounts: List<AccountInfo>,
        targets: Set<AccountWakeTarget>,
        concurrency: Int,
        prompt: String = "hi，你是什么模型",
        geminiModel: String? = null,
        claudeModel: String? = null,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)? = null
    ): Job?

    /**
     * 强制中断并停止当前正在运行的批量唤醒作业。
     */
    fun stopWakeup()
}


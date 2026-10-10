package com.yuzhiqiang.antigravity.contracts.app.host

import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

/**
 * 宿主环境观察与状态发布服务契约。
 *
 * 作为全工程各宿主（IDE、App、CLI、Extension）详细运行与代理接入状态的唯一权威真理源（Single Source of Truth），
 * 负责统一管理宿主生命周期事件监听、心跳轮询调度与状态流向分发。
 * 遵循严格单向数据流（UDF）架构规范，对外仅暴露只读的 [StateFlow]，UI 表现层与路由协调器作为纯观察者订阅消费。
 *
 * 线程安全：本契约的所有实现类必须保证并发安全，支持在任意线程或协程上下文中安全观察与触发。
 * 生命周期：应用单例级生命周期，由应用组合根或依赖注入容器持有与管理。
 */
interface HostObservationService {
    /** 宿主状态刷新版本号流，每次状态变更或完成一轮检测后自增，供监听方感知新一轮状态变更。 */
    val statusRefreshRevision: StateFlow<Long>

    /** IDE 宿主 (Antigravity IDE) 的最新详细运行与接入状态流。 */
    val ideStatus: StateFlow<HostDetailedStatus>

    /** App 宿主 (Antigravity 2.0 独立桌面端) 的最新详细运行与接入状态流。 */
    val appStatus: StateFlow<HostDetailedStatus>

    /** CLI 宿主 (antigravity 命令行工具) 的最新详细运行与接入状态流。 */
    val cliStatus: StateFlow<HostDetailedStatus>

    /** Extension 宿主 (VS Code 插件端) 的最新详细运行与接入状态流。 */
    val extensionStatus: StateFlow<HostDetailedStatus>

    /**
     * 启动跨进程宿主事件监听（包括文件变动与进程退出事件）。
     * 若已启动或处于关闭状态则幂等忽略。
     */
    fun startWatching()

    /**
     * 启动后台周期性心跳轮询任务（默认 30 秒轮询间隔）。
     * 若已启动或处于关闭状态则幂等忽略。
     */
    fun startPolling()

    /**
     * 桌面窗口重获焦点时的快速同步触发入口，立即触发账号与配额刷新。
     *
     * @return 代表本次焦点唤醒同步任务的协程 [Job]
     */
    fun onWindowFocusGained(): Job

    /**
     * 主动触发全量宿主检测并发布最新状态至状态流。
     *
     * @param actualPort 当前本地代理服务实际监听的端口号
     * @param forceVersionCheck 是否强制向远端检查宿主版本更新信息
     * @throws kotlinx.coroutines.CancellationException 当外部协程被取消时正常冒泡抛出
     */
    suspend fun refreshHostStatus(actualPort: Int, forceVersionCheck: Boolean = false)

    /**
     * 更新指定宿主的详细运行状态。
     * 通常在宿主接入开关切换、进程重置或局部单宿主探测完成时由执行方回写状态真理源。
     *
     * @param status 待写入的宿主最新详细状态模型
     */
    fun updateHostStatus(status: HostDetailedStatus)
}


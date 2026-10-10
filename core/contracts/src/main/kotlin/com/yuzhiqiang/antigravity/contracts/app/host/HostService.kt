package com.yuzhiqiang.antigravity.contracts.app.host

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.flow.StateFlow

/**
 * 宿主环境控制与集成服务契约接口。
 *
 * 负责与各类宿主客户端（VS Code / Cursor / Windsurf 等 IDE、App、CLI、Extension）进行深度交互。
 * 覆盖宿主安装路径嗅探、状态巡检、版本更新检测、集成配置注入/移除、进程拉起与重启、CLI 命令生成等能力。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数调度在 I/O 线程池中执行。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface HostService {
    /** 当前应用全局配置状态流。 */
    val config: StateFlow<AppConfig>

    /** 当前内置代理核心服务是否正在运行的状态流。 */
    val isProxyRunning: StateFlow<Boolean>

    /** 当前内置代理核心服务实际监听的本地端口号状态流。 */
    val actualProxyPort: StateFlow<Int>

    /** 各宿主组件版本更新检测结果映射表流（Key 为宿主标识，如 "ide", "cli" 等）。 */
    val versionUpdates: StateFlow<Map<String, HostVersionInfo>>

    /**
     * 深度巡检指定宿主组件的当前安装、运行与代理集成状态。
     *
     * @param hostKey 宿主唯一标识（如 "ide", "app", "cli", "extension"）
     * @param port 期望匹配的代理服务端口号
     * @return 该宿主的详细状态信息 [HostDetailedStatus]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun inspectHost(hostKey: String, port: Int): HostDetailedStatus

    /**
     * 一键巡检全部宿主组件的当前运行与代理集成状态。
     *
     * @param port 期望匹配的代理服务端口号
     * @return 包含所有宿主状态的汇总检查结果 [HostInspectionResult]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun inspectAll(port: Int): HostInspectionResult

    /**
     * 检查并对比各宿主组件的最新版本信息。
     *
     * @param versions 宿主标识与当前检测到的版本号键值对
     * @param force 是否忽略缓存强制发起远端版本检查
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun checkVersions(versions: Map<String, String?>, force: Boolean)

    /**
     * 启用或停用针对指定宿主组件的本地代理配置集成（如写入/清理配置文件或环境变量）。
     *
     * @param hostKey 宿主唯一标识
     * @param enabled true 为启用集成，false 为还原/停用集成
     * @param wasRunning 修改配置前该宿主进程是否处于运行中
     * @param port 代理服务监听端口
     * @return 宿主集成操作执行结果 [HostIntegrationResult]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun setIntegration(hostKey: String, enabled: Boolean, wasRunning: Boolean, port: Int): HostIntegrationResult

    /**
     * 对指定宿主执行系统级进程操作（如启动、终止、重启、重置状态等）。
     *
     * @param hostKey 宿主唯一标识
     * @param action 目标进程动作 [HostProcessAction]
     * @param port 代理服务监听端口
     * @return 进程操作执行结果 [HostProcessResult]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun executeProcess(hostKey: String, action: HostProcessAction, port: Int): HostProcessResult

    /**
     * 执行多宿主或历史版本的共享环境配置迁移。
     *
     * @return 迁移操作结果包装 [Result.success] 或 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun migrateSharedEnvironment(): Result<Unit>

    /**
     * 生成用于启动 CLI 终端并自动注入代理环境的完整 Shell 命令脚本。
     *
     * @param port 代理服务端口
     * @return 成功返回可直接执行的命令文本 [Result.success]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun buildCliLaunchCommand(port: Int): Result<String>

    /**
     * 标记指定端口下的 CLI 启动命令已被用户复制到剪贴板。
     *
     * @param port 代理服务端口
     * @return 标记是否成功
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun markCliLaunchCommandCopied(port: Int): Boolean

    /**
     * 保存用户为指定宿主自定义指定的程序安装根路径。
     *
     * @param hostKey 宿主唯一标识
     * @param path 自定义文件/目录绝对路径；为 null 或空则恢复默认探测
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun saveCustomHostPath(hostKey: String, path: String?)

    /**
     * 在操作系统中自动探测指定宿主所有可能的安装路径候选列表。
     *
     * @param hostKey 宿主唯一标识
     * @return 探测到的宿主路径候选列表 [HostPathCandidate]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun discoverCandidatePaths(hostKey: String): List<HostPathCandidate>

    /**
     * 检查本地文件系统中指定路径是否存在且有效。
     *
     * @param path 待检验的绝对路径
     * @return 若路径存在且可访问则返回 true，否则返回 false
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun pathExists(path: String): Boolean

    /**
     * 检测宿主 IDE 中是否已安装配套的 Cockpit 控制插件。
     *
     * @return true 表示已安装，false 表示未检测到安装
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun isCockpitPluginInstalled(): Boolean
}

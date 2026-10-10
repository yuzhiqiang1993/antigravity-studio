package com.yuzhiqiang.antigravity.services.host

import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.port.HostOperations
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.StateFlow

/**
 * 宿主环境管理服务默认实现。
 *
 * 封装 IDE、CLI 及集成宿主的探测、生命周期进程控制（启动/重启/重置）与环境补丁注入。
 * 遵循职责分明原则，将底层操作系统交互与文件检测委托给 [HostOperations]，配置读取委托给 [ConfigRepository]。
 *
 * 线程安全性：所有挂起方法均在 [Dispatchers.IO] 上下文中安全调度，并确保正确的协程取消传播。
 *
 * @param store 配置持久化仓储接口
 * @param operations 宿主底层操作适配器
 * @param isProxyRunning 代理服务当前运行状态流
 * @param actualProxyPort 代理服务当前实际监听端口流
 */
class DefaultHostService(
    private val store: ConfigRepository,
    private val operations: HostOperations,
    override val isProxyRunning: StateFlow<Boolean>,
    override val actualProxyPort: StateFlow<Int>
) : HostService {
    override val config = store.configState
    override val versionUpdates = operations.versionUpdates

    override suspend fun inspectHost(hostKey: String, port: Int) = withContext(Dispatchers.IO) {
        operations.inspect(hostKey, port, isProxyRunning.value, config.value.customHostPaths)
    }
    override suspend fun inspectAll(port: Int) = withContext(Dispatchers.IO) {
        operations.inspectAll(port, isProxyRunning.value, config.value.customHostPaths)
    }
    override suspend fun checkVersions(versions: Map<String, String?>, force: Boolean) = withContext(Dispatchers.IO) {
        versions.map { (key, version) -> async { operations.checkVersion(key, version, force) } }.awaitAll()
        Unit
    }

    override suspend fun setIntegration(hostKey: String, enabled: Boolean, wasRunning: Boolean, port: Int) = withContext(Dispatchers.IO) {
        val paths = config.value.customHostPaths
        val running = hostKey != "cli" && (wasRunning || operations.isRunning(hostKey, paths[hostKey]))
        val result = operations.setIntegration(hostKey, enabled, port, paths[hostKey]).propagateCancellation()
        currentCoroutineContext().ensureActive()
        val status = if (hostKey == "ide" || hostKey == "extension") {
            operations.inspect(hostKey, port, isProxyRunning.value, paths)
        } else null
        val succeeded = result.isSuccess && when {
            hostKey == "ide" -> status?.isProxyActive == enabled
            hostKey == "extension" && enabled -> status?.isProxyActive == true
            else -> true
        }
        HostIntegrationResult(succeeded, running, status, result.exceptionOrNull()?.message)
    }

    override suspend fun executeProcess(hostKey: String, action: HostProcessAction, port: Int) = withContext(Dispatchers.IO) {
        val path = config.value.customHostPaths[hostKey]
        if (hostKey == "ide" && action == HostProcessAction.LAUNCH && operations.isIdeActive(port) && !isProxyRunning.value) {
            return@withContext HostProcessResult(false, requiresProxy = true)
        }
        if (hostKey == "app" && action in setOf(HostProcessAction.LAUNCH, HostProcessAction.RESTART)) {
            val endpoint = operations.configuredAppLaunchEndpoint().propagateCancellation()
            if (endpoint.isFailure) return@withContext HostProcessResult(false, error = endpoint.exceptionOrNull()?.message)
            if (endpoint.getOrNull() != null && !isProxyRunning.value) {
                return@withContext HostProcessResult(false, requiresProxy = true)
            }
        }
        if (hostKey == "ide" && action == HostProcessAction.RESET) {
            val running = operations.isRunning(hostKey, path)
            val reset = operations.process(hostKey, action, port, path)
            currentCoroutineContext().ensureActive()
            return@withContext HostProcessResult(reset && (!running || operations.process(hostKey, HostProcessAction.RESTART, port, path)))
        }
        HostProcessResult(operations.process(hostKey, action, port, path))
    }

    override suspend fun migrateSharedEnvironment() = withContext(Dispatchers.IO) {
        operations.migrateSharedEnvironment().propagateCancellation()
    }
    override suspend fun buildCliLaunchCommand(port: Int) = withContext(Dispatchers.IO) {
        operations.buildCliLaunchCommand(port, config.value.customHostPaths["cli"]).propagateCancellation()
    }
    override suspend fun markCliLaunchCommandCopied(port: Int) = withContext(Dispatchers.IO) {
        operations.markCliLaunchCommandCopied(port)
    }
    override suspend fun saveCustomHostPath(hostKey: String, path: String?) = withContext(Dispatchers.IO) {
        val cleanPath = path?.trim()?.takeIf { it.isNotEmpty() }
        store.updateConfig { current ->
            val paths = current.customHostPaths.toMutableMap()
            if (cleanPath == null) paths.remove(hostKey) else paths[hostKey] = cleanPath
            current.copy(customHostPaths = paths)
        }
        Unit
    }

    private fun <T> Result<T>.propagateCancellation(): Result<T> = also {
        (exceptionOrNull() as? CancellationException)?.let { throw it }
    }

    override suspend fun discoverCandidatePaths(hostKey: String) = withContext(Dispatchers.IO) { operations.discoverCandidatePaths(hostKey) }
    override suspend fun pathExists(path: String) = withContext(Dispatchers.IO) { operations.pathExists(path) }
    override suspend fun isCockpitPluginInstalled() = withContext(Dispatchers.IO) { operations.isCockpitPluginInstalled() }
}

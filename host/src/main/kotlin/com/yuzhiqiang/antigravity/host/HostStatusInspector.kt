package com.yuzhiqiang.antigravity.host

import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
import com.yuzhiqiang.antigravity.domain.model.host.HostInspectionResult
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.host.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/**
 * 宿主探针状态监测器。
 * 负责与各宿主管理层交互，探测进程状态、反代注入状态及版本信息。
 */
class HostStatusInspector {
    private val autoInjectScope = CoroutineScope(Dispatchers.IO + SupervisorJob())

    private fun ensureHotInjectedIfNeeded(status: HostDetailedStatus, actualPort: Int, isProxyRunning: Boolean) {
        if (!isProxyRunning || !status.isRunning || actualPort !in 1..65535) return
        if (status.integrationState == ClientIntegrationState.MANAGED) {
            val targetEndpoint = "http://127.0.0.1:$actualPort"
            autoInjectScope.launch {
                try {
                    LanguageServerRpcNotifier.ensureInjectedIfManaged(status.type, targetEndpoint)
                } catch (cancelled: kotlinx.coroutines.CancellationException) {
                    throw cancelled
                } catch (error: Exception) {
                    AppLog.w("Host/StatusInspector", error) {
                        "自动补注入失败: host=${status.type}, endpoint=$targetEndpoint"
                    }
                }
            }
        }
    }

    fun inspectSingle(
        hostKey: String,
        actualPort: Int,
        isProxyRunning: Boolean,
        hostPaths: Map<String, String?>
    ): HostDetailedStatus {
        return when (hostKey) {
            "ide" -> {
                val status = IdeHostManager.inspect(actualPort, isProxyRunning, hostPaths["ide"])
                if (status.isRunning) {
                    HostProcessWatcher.trackPids(
                        "Antigravity IDE",
                        IdeHostManager.findPids(hostPaths["ide"])
                    )
                    ensureHotInjectedIfNeeded(status, actualPort, isProxyRunning)
                }
                status
            }
            "app" -> {
                val status = AppHostManager.inspect(actualPort, isProxyRunning, hostPaths["app"])
                if (status.isRunning) {
                    HostProcessWatcher.trackPids(
                        "Antigravity App",
                        AppHostManager.findPids(hostPaths["app"])
                    )
                    ensureHotInjectedIfNeeded(status, actualPort, isProxyRunning)
                }
                status
            }
            "cli" -> CliHostManager.inspect(actualPort, isProxyRunning, hostPaths["cli"])
            "extension" -> {
                val status = ExtensionHostManager.inspect(actualPort, isProxyRunning, hostPaths["extension"])
                if (status.isRunning) {
                    HostProcessWatcher.trackPids(
                        "Visual Studio Code",
                        ExtensionHostManager.findPids(hostPaths["extension"])
                    )
                    ensureHotInjectedIfNeeded(status, actualPort, isProxyRunning)
                }
                status
            }
            else -> throw IllegalArgumentException("Unknown host key: $hostKey")
        }
    }

    fun inspectAll(actualPort: Int, isProxyRunning: Boolean, hostPaths: Map<String, String?>): HostInspectionResult {
        val ideStatus = IdeHostManager.inspect(actualPort, isProxyRunning, hostPaths["ide"])
        val appStatus = AppHostManager.inspect(actualPort, isProxyRunning, hostPaths["app"])
        val cliStatus = CliHostManager.inspect(actualPort, isProxyRunning, hostPaths["cli"])
        val extensionStatus = ExtensionHostManager.inspect(actualPort, isProxyRunning, hostPaths["extension"])

        if (ideStatus.isRunning) {
            HostProcessWatcher.trackPids(
                "Antigravity IDE",
                IdeHostManager.findPids(hostPaths["ide"])
            )
            ensureHotInjectedIfNeeded(ideStatus, actualPort, isProxyRunning)
        }
        if (appStatus.isRunning) {
            HostProcessWatcher.trackPids(
                "Antigravity App",
                AppHostManager.findPids(hostPaths["app"])
            )
            ensureHotInjectedIfNeeded(appStatus, actualPort, isProxyRunning)
        }
        if (extensionStatus.isRunning) {
            HostProcessWatcher.trackPids(
                "Visual Studio Code",
                ExtensionHostManager.findPids(hostPaths["extension"])
            )
            ensureHotInjectedIfNeeded(extensionStatus, actualPort, isProxyRunning)
        }

        return HostInspectionResult(
            ideStatus = ideStatus,
            appStatus = appStatus,
            cliStatus = cliStatus,
            extensionStatus = extensionStatus
        )
    }
}

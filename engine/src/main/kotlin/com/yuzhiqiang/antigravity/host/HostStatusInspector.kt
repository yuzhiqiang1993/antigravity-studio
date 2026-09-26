package com.yuzhiqiang.antigravity.host

import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher

/**
 * 宿主探针状态结果载体
 */
data class HostInspectionResult(
    val ideStatus: HostDetailedStatus,
    val appStatus: HostDetailedStatus,
    val cliStatus: HostDetailedStatus,
    val extensionStatus: HostDetailedStatus
)

/**
 * 宿主探针状态监测器。
 * 负责与各宿主管理层交互，探测进程状态、反代注入状态及版本信息。
 */
class HostStatusInspector {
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
        }
        if (appStatus.isRunning) {
            HostProcessWatcher.trackPids(
                "Antigravity App",
                AppHostManager.findPids(hostPaths["app"])
            )
        }
        if (extensionStatus.isRunning) {
            HostProcessWatcher.trackPids(
                "Visual Studio Code",
                ExtensionHostManager.findPids(hostPaths["extension"])
            )
        }

        return HostInspectionResult(
            ideStatus = ideStatus,
            appStatus = appStatus,
            cliStatus = cliStatus,
            extensionStatus = extensionStatus
        )
    }
}

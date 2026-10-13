package com.yuzhiqiang.antigravity.host

import com.yuzhiqiang.antigravity.contracts.port.HostOperations
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.host.ide.CockpitPluginDetector
import com.yuzhiqiang.antigravity.domain.model.host.*
import com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
import com.yuzhiqiang.antigravity.host.version.HostVersionChecker
import java.io.File

/** Dispatches platform operations without owning configuration or application policy. */
class HostProcessOperations : HostOperations {
    private val inspector = HostStatusInspector()
    override val versionUpdates get() = HostVersionChecker.versionUpdates

    override fun inspect(hostKey: String, port: Int, proxyRunning: Boolean, paths: Map<String, String?>) =
        inspector.inspectSingle(hostKey, port, proxyRunning, paths)

    override fun inspectAll(port: Int, proxyRunning: Boolean, paths: Map<String, String?>) =
        inspector.inspectAll(port, proxyRunning, paths)

    override suspend fun checkVersion(hostKey: String, version: String?, force: Boolean) {
        HostVersionChecker.checkSingle(hostKey, version, force)
    }

    override fun isRunning(hostKey: String, path: String?): Boolean = when (hostKey) {
        "ide" -> IdeHostManager.isRunning(path)
        "app" -> AppHostManager.isRunning(path)
        "extension" -> ExtensionHostManager.isRunning(path)
        else -> error("Unsupported running check: $hostKey")
    }

    override suspend fun setIntegration(hostKey: String, enabled: Boolean, port: Int, path: String?): Result<Unit> {
        if (hostKey == "app" && enabled) return AppHostManager.enableDetailed(port, path)
        val succeeded = when (hostKey) {
            "ide" -> if (enabled) IdeHostManager.enable(port) else IdeHostManager.forceReset()
            "app" -> AppHostManager.disable(path)
            "cli" -> if (enabled) CliHostManager.enable(port, path) else CliHostManager.disable()
            "extension" -> if (enabled) ExtensionHostManager.enable(port) else ExtensionHostManager.forceReset()
            else -> error("Unknown host key: $hostKey")
        }
        return if (succeeded) Result.success(Unit) else Result.failure(IllegalStateException())
    }

    override suspend fun process(hostKey: String, action: HostProcessAction, port: Int, path: String?): Boolean = when (hostKey) {
        "ide" -> when (action) {
            HostProcessAction.LAUNCH -> IdeHostManager.launch(path, port)
            HostProcessAction.RESTART -> IdeHostManager.restart(path, port)
            HostProcessAction.KILL -> IdeHostManager.terminate(path, force = true)
            HostProcessAction.RESET -> IdeHostManager.forceReset()
        }
        "app" -> when (action) {
            HostProcessAction.LAUNCH -> AppHostManager.launch(path, port)
            HostProcessAction.RESTART -> AppHostManager.restart(path, port)
            HostProcessAction.KILL -> AppHostManager.terminate(path, force = true)
            HostProcessAction.RESET -> error("App reset uses integration removal")
        }
        "extension" -> when (action) {
            HostProcessAction.LAUNCH -> ExtensionHostManager.launch(path, port)
            HostProcessAction.RESTART -> ExtensionHostManager.restart(path, port)
            HostProcessAction.KILL -> ExtensionHostManager.terminate(path, force = true)
            HostProcessAction.RESET -> error("Extension reset uses integration removal")
        }
        else -> error("Unsupported process host: $hostKey")
    }

    override fun isIdeActive(port: Int) = IdeHostManager.isActive(port)
    override fun configuredAppLaunchEndpoint() =
        HostOwnershipStore.configuredLaunchEndpoint(HostOwnershipStore.EnvironmentOwner.APP)
    override fun migrateSharedEnvironment() = HostOwnershipStore.migrateLegacyEnvironment()
    override fun buildCliLaunchCommand(port: Int, path: String?) = CliHostManager.buildLaunchCommand(port, path)
    override fun markCliLaunchCommandCopied(port: Int) = CliHostManager.enable(port)

    override fun discoverCandidatePaths(hostKey: String): List<HostPathCandidate> {
        val files = when (hostKey) {
            "ide" -> IdeHostManager.getCandidateInstallations()
            "app" -> AppHostManager.getCandidateInstallations()
            "cli" -> CliHostManager.getCandidateInstallations()
            "extension" -> ExtensionHostManager.getCandidateInstallations()
            else -> emptyList()
        }
        return files.map { it.absolutePath }.distinct()
            .map { HostPathCandidate(it, File(it).exists()) }
            .sortedWith(compareByDescending<HostPathCandidate> { it.exists }.thenBy { it.path })
    }
    override fun pathExists(path: String) = File(path).exists()
    override fun isCockpitPluginInstalled() = CockpitPluginDetector.isInstalled()
}

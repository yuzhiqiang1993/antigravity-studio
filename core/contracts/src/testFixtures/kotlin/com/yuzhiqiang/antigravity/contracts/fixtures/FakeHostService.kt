package com.yuzhiqiang.antigravity.contracts.fixtures

import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.flow.MutableStateFlow

class FakeHostService : HostService {
    override val config = MutableStateFlow(AppConfig())
    override val isProxyRunning = MutableStateFlow(false)
    override val actualProxyPort = MutableStateFlow(8321)
    override val versionUpdates = MutableStateFlow<Map<String, HostVersionInfo>>(emptyMap())
    var inspect: suspend (String, Int) -> HostDetailedStatus = { key, _ -> status(key) }
    var inspectAllHosts: suspend (Int) -> HostInspectionResult = {
        HostInspectionResult(status("ide"), status("app"), status("cli"), status("extension"))
    }
    var versions: suspend (Map<String, String?>, Boolean) -> Unit = { _, _ -> }
    var integration: suspend (String, Boolean, Boolean, Int) -> HostIntegrationResult = { _, _, running, _ -> HostIntegrationResult(true, running) }
    var process: suspend (String, HostProcessAction, Int) -> HostProcessResult = { _, _, _ -> HostProcessResult(true) }
    var savePath: suspend (String, String?) -> Unit = { _, _ -> }
    var command: suspend (Int) -> Result<String> = { Result.success("launch-test") }
    var markCopied: suspend (Int) -> Boolean = { true }
    var start: suspend () -> Result<Int> = { Result.success(actualProxyPort.value) }
    var stop: suspend () -> Unit = {}

    override suspend fun startProxy(): Result<Int> = start()
    override suspend fun stopProxy() = stop()
    override suspend fun inspectHost(hostKey: String, port: Int) = inspect(hostKey, port)
    override suspend fun inspectAll(port: Int) = inspectAllHosts(port)
    override suspend fun checkVersions(versions: Map<String, String?>, force: Boolean) = this.versions(versions, force)
    override suspend fun setIntegration(hostKey: String, enabled: Boolean, wasRunning: Boolean, port: Int) = integration(hostKey, enabled, wasRunning, port)
    override suspend fun executeProcess(hostKey: String, action: HostProcessAction, port: Int) = process(hostKey, action, port)
    override suspend fun migrateSharedEnvironment() = Result.success(Unit)
    override suspend fun buildCliLaunchCommand(port: Int) = command(port)
    override suspend fun markCliLaunchCommandCopied(port: Int) = markCopied(port)
    override suspend fun saveCustomHostPath(hostKey: String, path: String?) = savePath(hostKey, path)
    override suspend fun discoverCandidatePaths(hostKey: String) = emptyList<HostPathCandidate>()
    override suspend fun pathExists(path: String) = false
    override suspend fun isCockpitPluginInstalled() = false

    companion object {
        fun status(key: String, active: Boolean = false, running: Boolean = false) = HostDetailedStatus(
            HostType.valueOf(key.uppercase()), true, running,
            if (active) ClientIntegrationState.MANAGED else ClientIntegrationState.OFFICIAL,
            if (active) ClientConfigurationState.MATCHED else ClientConfigurationState.NOT_ENABLED
        )
    }
}

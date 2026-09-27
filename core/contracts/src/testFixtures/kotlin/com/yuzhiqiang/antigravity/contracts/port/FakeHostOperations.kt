package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

open class FakeHostOperations(
    var inspectionStatus: HostDetailedStatus = HostDetailedStatus(
        type = HostType.IDE,
        isInstalled = true,
        isRunning = true,
        integrationState = ClientIntegrationState.MANAGED,
        configurationState = ClientConfigurationState.MATCHED
    )
) : HostOperations {
    private val _versionUpdates = MutableStateFlow<Map<String, HostVersionInfo>>(emptyMap())
    override val versionUpdates: StateFlow<Map<String, HostVersionInfo>> = _versionUpdates

    override fun inspect(hostKey: String, port: Int, proxyRunning: Boolean, paths: Map<String, String?>): HostDetailedStatus =
        inspectionStatus.copy(type = when(hostKey) {
            "app" -> HostType.APP
            "cli" -> HostType.CLI
            "extension" -> HostType.EXTENSION
            else -> HostType.IDE
        })

    override fun inspectAll(port: Int, proxyRunning: Boolean, paths: Map<String, String?>): HostInspectionResult =
        HostInspectionResult(inspectionStatus, inspectionStatus, inspectionStatus, inspectionStatus)

    override suspend fun checkVersion(hostKey: String, version: String?, force: Boolean) {}
    override fun isRunning(hostKey: String, path: String?): Boolean = true
    override suspend fun setIntegration(hostKey: String, enabled: Boolean, port: Int, path: String?): Result<Unit> = Result.success(Unit)
    override suspend fun process(hostKey: String, action: HostProcessAction, port: Int, path: String?): Boolean = true
    override fun isIdeActive(port: Int): Boolean = true
    override fun configuredAppLaunchEndpoint(): Result<String?> = Result.success(null)
    override fun migrateSharedEnvironment(): Result<Unit> = Result.success(Unit)
    override fun buildCliLaunchCommand(port: Int, path: String?): Result<String> = Result.success("cli")
    override fun markCliLaunchCommandCopied(port: Int): Boolean = true
    override fun discoverCandidatePaths(hostKey: String): List<HostPathCandidate> = emptyList()
    override fun pathExists(path: String): Boolean = true
    override fun isCockpitPluginInstalled(): Boolean = false
}


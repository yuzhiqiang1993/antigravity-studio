package com.yuzhiqiang.antigravity.contracts.app.host

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.flow.StateFlow

interface HostService {
    val config: StateFlow<AppConfig>
    val isProxyRunning: StateFlow<Boolean>
    val actualProxyPort: StateFlow<Int>
    val versionUpdates: StateFlow<Map<String, HostVersionInfo>>

    suspend fun startProxy(): Result<Int>
    suspend fun stopProxy()
    suspend fun inspectHost(hostKey: String, port: Int): HostDetailedStatus
    suspend fun inspectAll(port: Int): HostInspectionResult
    suspend fun checkVersions(versions: Map<String, String?>, force: Boolean)
    suspend fun setIntegration(hostKey: String, enabled: Boolean, wasRunning: Boolean, port: Int): HostIntegrationResult
    suspend fun executeProcess(hostKey: String, action: HostProcessAction, port: Int): HostProcessResult
    suspend fun migrateSharedEnvironment(): Result<Unit>
    suspend fun buildCliLaunchCommand(port: Int): Result<String>
    suspend fun markCliLaunchCommandCopied(port: Int): Boolean
    suspend fun saveCustomHostPath(hostKey: String, path: String?)
    suspend fun discoverCandidatePaths(hostKey: String): List<HostPathCandidate>
    suspend fun pathExists(path: String): Boolean
    suspend fun isCockpitPluginInstalled(): Boolean
}

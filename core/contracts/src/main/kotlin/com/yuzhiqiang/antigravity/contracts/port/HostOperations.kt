package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.flow.StateFlow

/** Platform operations. Application policy and UI presentation belong to callers. */
interface HostOperations {
    val versionUpdates: StateFlow<Map<String, HostVersionInfo>>
    fun inspect(hostKey: String, port: Int, proxyRunning: Boolean, paths: Map<String, String?>): HostDetailedStatus
    fun inspectAll(port: Int, proxyRunning: Boolean, paths: Map<String, String?>): HostInspectionResult
    suspend fun checkVersion(hostKey: String, version: String?, force: Boolean)
    fun isRunning(hostKey: String, path: String?): Boolean
    suspend fun setIntegration(hostKey: String, enabled: Boolean, port: Int, path: String?): Result<Unit>
    suspend fun process(hostKey: String, action: HostProcessAction, port: Int, path: String?): Boolean
    fun isIdeActive(port: Int): Boolean
    fun configuredAppLaunchEndpoint(): Result<String?>
    fun migrateSharedEnvironment(): Result<Unit>
    fun buildCliLaunchCommand(port: Int, path: String?): Result<String>
    fun markCliLaunchCommandCopied(port: Int): Boolean
    fun discoverCandidatePaths(hostKey: String): List<HostPathCandidate>
    fun pathExists(path: String): Boolean
    fun isCockpitPluginInstalled(): Boolean
}

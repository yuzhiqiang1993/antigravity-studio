package com.yuzhiqiang.antigravity.domain.model.host

data class HostInspectionResult(
    val ideStatus: HostDetailedStatus,
    val appStatus: HostDetailedStatus,
    val cliStatus: HostDetailedStatus,
    val extensionStatus: HostDetailedStatus
)

data class HostVersionInfo(
    val hostKey: String,
    val currentVersion: String? = null,
    val latestVersion: String? = null,
    val hasUpdate: Boolean = false,
    val releaseUrl: String? = null,
    val lastCheckedAt: Long = 0L,
    val rolloutPercent: Int? = null
) {
    val isStagedRollout: Boolean
        get() = rolloutPercent != null && rolloutPercent < 100
}

data class HostIntegrationResult(
    val succeeded: Boolean,
    val wasRunning: Boolean,
    val status: HostDetailedStatus? = null,
    val error: String? = null
)

enum class HostProcessAction { LAUNCH, RESTART, KILL, RESET }

data class HostPathCandidate(val path: String, val exists: Boolean)

data class HostProcessResult(
    val succeeded: Boolean,
    val requiresProxy: Boolean = false,
    val error: String? = null
)

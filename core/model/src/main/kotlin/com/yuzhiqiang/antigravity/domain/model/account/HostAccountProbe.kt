package com.yuzhiqiang.antigravity.domain.model.account

data class HostAccountProfile(
    val email: String,
    val name: String? = null,
    val avatarUrl: String? = null,
    val tierText: String? = null
)

enum class HostAccountProbeSource {
    RUNTIME_API,
    STATE_DB,
    SHARED_CREDENTIALS
}

data class HostAccountProbe(
    val profile: HostAccountProfile,
    val source: HostAccountProbeSource
)

data class HostAccountObservation(
    val runtimeEmail: String? = null,
    val configuredEmail: String? = null
)

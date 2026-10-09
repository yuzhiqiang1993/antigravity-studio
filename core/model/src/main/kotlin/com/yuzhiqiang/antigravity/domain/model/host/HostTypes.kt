package com.yuzhiqiang.antigravity.domain.model.host

enum class HostType(val officialUrl: String) {
    APP("https://antigravity.google/download#antigravity-2"),
    EXTENSION("https://marketplace.visualstudio.com/items?itemName=google.google-antigravity"),
    CLI("https://antigravity.google/download#antigravity-cli"),
    IDE("https://antigravity.google/download#antigravity-ide");

    /**
     * 拓扑大盘与宿主看板固定自上而下的视觉展示优先级：2.0 -> VS Code -> CLI -> IDE
     */
    val displayOrder: Int
        get() = when (this) {
            APP -> 0
            EXTENSION -> 1
            CLI -> 2
            IDE -> 3
        }
}


enum class ClientIntegrationState {
    OFFICIAL,
    MANAGED,
    EXTERNAL,
    MISMATCH,
    CONFLICT,
    UNAVAILABLE;

    val isReady: Boolean
        get() = this == MANAGED || this == EXTERNAL
}

enum class ClientConfigurationState {
    NOT_ENABLED,
    MATCHED,
    NOT_RUNNING,
    SERVICE_STOPPED,
    NEEDS_UPDATE,
    UNAVAILABLE
}

data class HostDetailedStatus(
    val type: HostType,
    val isInstalled: Boolean,
    val isRunning: Boolean,
    val integrationState: ClientIntegrationState,
    val configurationState: ClientConfigurationState,
    val configuredEndpoint: String? = null,
    val targetEndpoint: String = "",
    val configPath: String? = null,
    val canEnable: Boolean = false,
    val canDisable: Boolean = false,
    val canLaunch: Boolean = false,
    val customPath: String? = null,
    val version: String? = null,
    val externalEndpoint: String? = null
) {
    val needsUpdate: Boolean
        get() = integrationState == ClientIntegrationState.MISMATCH || configurationState == ClientConfigurationState.NEEDS_UPDATE

    val isProxyActive: Boolean
        get() = integrationState.isReady && !needsUpdate
}



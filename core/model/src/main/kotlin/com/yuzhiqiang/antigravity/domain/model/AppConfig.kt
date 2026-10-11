package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 账号切换默认目标应用偏好枚举
 */
enum class DefaultSwitchTarget(val value: String) {
    ALL("all"),                  // 全部目标应用 (默认)
    IDE_ONLY("ide_only"),        // 仅 IDE
    APP_CLI_ONLY("app_cli_only"),// 仅 App & CLI
    REMEMBER_LAST("remember_last"); // 记住上次手动选择

    companion object {
        fun fromValue(value: String?): DefaultSwitchTarget {
            return entries.firstOrNull { it.value.equals(value, ignoreCase = true) } ?: ALL
        }
    }
}

@Serializable
data class AppConfig(
    @SerialName("schema_version")
    val schemaVersion: Int = CURRENT_SCHEMA_VERSION,
    @SerialName("proxy_port")
    val proxyPort: Int = 8321,
    @SerialName("outbound_proxy")
    val outboundProxy: OutboundProxyConfig = OutboundProxyConfig(),
    @SerialName("providers")
    val providers: List<Provider> = emptyList(),
    @SerialName("canonical_models")
    val canonicalModels: List<CanonicalModel> = emptyList(),
    @SerialName("provider_model_bindings")
    val providerModelBindings: List<ProviderModelBinding> = emptyList(),
    @SerialName("model_route_variants")
    val modelRouteVariants: List<ModelRouteVariant> = emptyList(),
    @SerialName("compression_policy_assignments")
    val compressionPolicyAssignments: List<ModelCompressionPolicyAssignment> = emptyList(),
    @SerialName("disabled_official_catalog_model_ids")
    val disabledOfficialCatalogModelIds: List<String> = emptyList(),
    @SerialName("custom_host_paths")
    val customHostPaths: Map<String, String?> = emptyMap(),
    @SerialName("account_pool_relay_config")
    val accountPoolRelayConfig: AccountPoolRelayConfig = AccountPoolRelayConfig(),
    @SerialName("default_switch_target")
    val defaultSwitchTarget: String = "all",
    @SerialName("last_switch_apply_to_ide")
    val lastSwitchApplyToIde: Boolean? = null,
    @SerialName("last_switch_apply_to_app_cli")
    val lastSwitchApplyToAppCli: Boolean? = null,
    @SerialName("language")
    val language: String = "zh-CN",
    @SerialName("theme_mode")
    val themeMode: String = "system",
    @SerialName("reduce_motion")
    val reduceMotion: Boolean = false,
    @SerialName("theme_palette")
    val themePalette: String = "dawn",
    @SerialName("auto_check_update")
    val autoCheckUpdate: Boolean = true,
    @SerialName("include_prerelease")
    val includePrerelease: Boolean = false,
    @SerialName("ignored_version")
    val ignoredVersion: String? = null,
    @SerialName("last_check_update_timestamp")
    val lastCheckUpdateTimestamp: Long = 0L,
    @SerialName("developer_mode")
    val developerMode: Boolean = false,
    @SerialName("activity_auto_scroll")
    val activityAutoScroll: Boolean = true,
    @SerialName("collect_non_chat_logs")
    val collectNonChatLogs: Boolean = false,
    @SerialName("activity_persistence_enabled")
    val activityPersistenceEnabled: Boolean = true,
    @SerialName("activity_retention_days")
    val activityRetentionDays: Int = DEFAULT_RETENTION_DAYS,
    @SerialName("quota_auto_refresh_enabled")
    val quotaAutoRefreshEnabled: Boolean = true,

    @SerialName("quota_active_interval_seconds")
    val quotaActiveIntervalSeconds: Int = 60,
    @SerialName("quota_background_interval_seconds")
    val quotaBackgroundIntervalSeconds: Int = 600,
    @SerialName("custom_pricing_path")
    val customPricingPath: String? = null,
    @SerialName("ai_title_model")
    val aiTitleModel: String = "gemini-3.8-flash-high",
    @SerialName("has_completed_onboarding")
    val hasCompletedOnboarding: Boolean = false,
    @SerialName("window_state")
    val windowState: WindowStateConfig = WindowStateConfig(),
    @SerialName("desktop_notifications_enabled")
    val desktopNotificationsEnabled: Boolean = true,
    @SerialName("subagent_model_policy")
    val subagentModelPolicy: SubagentModelPolicy = SubagentModelPolicy()
) {

    val isDebugMode: Boolean
        get() = developerMode

    val customProviders: List<Provider>
        get() = providers

    companion object {
        const val CURRENT_SCHEMA_VERSION = 2
        const val DEFAULT_RETENTION_DAYS = 7
        const val MIN_RETENTION_DAYS = 1
        const val MAX_RETENTION_DAYS = 30

        val OFFICIAL_GEMINI_TITLE_MODELS = listOf(
            "gemini-3.8-flash-high",
            "gemini-3.8-flash-medium",
            "gemini-3.8-flash-low",
            "gemini-3.7-flash-high",
            "gemini-3.7-flash-medium",
            "gemini-3.7-flash-low",
            "gemini-3.6-flash-high",
            "gemini-3.6-flash-medium",
            "gemini-3.6-flash-low",
            "gemini-3.1-pro-high",
            "gemini-3.1-pro-low"
        )
    }
}

/**
 * 桌面主窗口尺寸、屏幕坐标与最大化状态持久化配置
 */
@Serializable
data class WindowStateConfig(
    @SerialName("width")
    val width: Int = 1280,
    @SerialName("height")
    val height: Int = 820,
    @SerialName("x")
    val x: Int? = null,
    @SerialName("y")
    val y: Int? = null,
    @SerialName("is_maximized")
    val isMaximized: Boolean = false
)

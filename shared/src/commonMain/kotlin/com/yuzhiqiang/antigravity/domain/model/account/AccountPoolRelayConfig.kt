package com.yuzhiqiang.antigravity.domain.model.account

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
enum class AccountPoolRelayStrategy {
    @SerialName("FAILOVER_RELAY")
    FAILOVER_RELAY,

    @SerialName("STICKY_SESSION")
    STICKY_SESSION,

    @SerialName("ROUND_ROBIN")
    ROUND_ROBIN;

    val displayName: String
        get() = when (this) {
            FAILOVER_RELAY -> "主备接力 (额度低于阈值自动接力)"
            STICKY_SESSION -> "会话粘性 (同会话固定账号)"
            ROUND_ROBIN -> "平滑轮询 (打散并发)"
        }
}

/**
 * 代理层账号池负载均衡与接力配置
 */
@Serializable
data class AccountPoolRelayConfig(
    @SerialName("enabled")
    val enabled: Boolean = false,

    @SerialName("strategy")
    val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY,

    @SerialName("excluded_account_ids")
    val excludedAccountIds: List<String> = emptyList(),

    @SerialName("default_cooldown_minutes")
    val defaultCooldownMinutes: Int = 15,

    @SerialName("notify_on_relay")
    val notifyOnRelay: Boolean = true,

    @SerialName("enable_preemptive_relay")
    val enablePreemptiveRelay: Boolean = true,

    @SerialName("preemptive_threshold_percent")
    val preemptiveThresholdPercent: Int = 5,

    @SerialName("candidate_min_percent")
    val candidateMinPercent: Int = 15
)

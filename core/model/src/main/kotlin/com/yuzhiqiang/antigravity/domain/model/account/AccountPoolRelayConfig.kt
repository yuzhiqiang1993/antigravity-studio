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
            FAILOVER_RELAY -> "主备智能接力 (主力号优先，耗尽最优接棒)"
            STICKY_SESSION -> "会话固定绑定 (一会话一账号，隔离上下文)"
            ROUND_ROBIN -> "多号轮流分发 (请求级负载均衡，平摊配额)"
        }

    companion object {
        private val LOOKUP = entries.associateBy { it.name.uppercase() }

        fun fromString(value: String?): AccountPoolRelayStrategy? {
            if (value.isNullOrBlank()) return null
            return LOOKUP[value.trim().uppercase()]
        }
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

    @SerialName("candidate_min_percent")
    val candidateMinPercent: Int = DEFAULT_CANDIDATE_MIN_PERCENT,

    @SerialName("rate_limit_cooldown_seconds")
    val rateLimitCooldownSeconds: Int = 60
) {
    val effectiveCandidateMinPercent: Int
        get() = if (candidateMinPercent >= MIN_CANDIDATE_MIN_PERCENT) candidateMinPercent else DEFAULT_CANDIDATE_MIN_PERCENT

    // 向后兼容历史属性调用
    val preemptiveThresholdPercent: Int
        get() = effectiveCandidateMinPercent

    val enablePreemptiveRelay: Boolean
        get() = true

    companion object {
        const val DEFAULT_CANDIDATE_MIN_PERCENT = 5
        const val MIN_CANDIDATE_MIN_PERCENT = 3
        val PRESET_CANDIDATE_MIN_PERCENTS = listOf(3, 5, 10, 15, 20)
    }
}

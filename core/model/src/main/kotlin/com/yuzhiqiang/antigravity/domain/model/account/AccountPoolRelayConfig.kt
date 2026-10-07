package com.yuzhiqiang.antigravity.domain.model.account

import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder

object AccountPoolRelayStrategySerializer : KSerializer<AccountPoolRelayStrategy> {
    override val descriptor: SerialDescriptor =
        PrimitiveSerialDescriptor("AccountPoolRelayStrategy", PrimitiveKind.STRING)

    override fun serialize(encoder: Encoder, value: AccountPoolRelayStrategy) {
        encoder.encodeString(value.name)
    }

    override fun deserialize(decoder: Decoder): AccountPoolRelayStrategy {
        val raw = try {
            decoder.decodeString()
        } catch (_: Exception) {
            return AccountPoolRelayStrategy.DEFAULT
        }
        return AccountPoolRelayStrategy.fromString(raw) ?: AccountPoolRelayStrategy.DEFAULT
    }
}

@Serializable(with = AccountPoolRelayStrategySerializer::class)
enum class AccountPoolRelayStrategy {
    @SerialName("FAILOVER_RELAY")
    FAILOVER_RELAY,

    @SerialName("RESET_FIRST")
    RESET_FIRST,

    @SerialName("STICKY_SESSION")
    STICKY_SESSION,

    @SerialName("ROUND_ROBIN")
    ROUND_ROBIN;

    val displayName: String
        get() = when (this) {
            FAILOVER_RELAY -> "故障转移 (平时只用主力号，耗尽或限流时备用号接力救场)"
            RESET_FIRST -> "重置优先 (谁快重置谁先跑，全池竞跑)"
            STICKY_SESSION -> "粘性会话 (每个对话/窗口独立绑定专属账号，上下文稳定不串号)"
            ROUND_ROBIN -> "负载均衡 (每个请求在可用账号间轮流分发，均摊配额流速)"
        }

    companion object {
        val DEFAULT = FAILOVER_RELAY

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

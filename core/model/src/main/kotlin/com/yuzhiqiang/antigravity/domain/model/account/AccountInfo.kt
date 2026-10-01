package com.yuzhiqiang.antigravity.domain.model.account

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 账号专属网络代理配置
 */
@Serializable
data class AccountProxyConfig(
    val enabled: Boolean = false,
    val protocol: OutboundProxyProtocol = OutboundProxyProtocol.SOCKS5,
    val host: String = "",
    val port: Int = 1080,
    val username: String? = null,
    val password: String? = null
) {
    fun isValid(): Boolean = enabled && host.isNotBlank() && port in 1..65535
}

@Serializable
enum class ModelAvailabilityStatus {
    @SerialName("UNTESTED")
    UNTESTED,
    @SerialName("AVAILABLE")
    AVAILABLE,
    @SerialName("RATE_LIMITED")
    RATE_LIMITED,
    @SerialName("RESTRICTED")
    RESTRICTED;

    val isAvailable: Boolean get() = this == AVAILABLE
    val isRateLimited: Boolean get() = this == RATE_LIMITED
    val isRestricted: Boolean get() = this == RESTRICTED
}

/**
 * 兼容旧命名别名
 */
typealias ClaudeStatus = ModelAvailabilityStatus

/**
 * 完整账号聚合模型
 */
@Serializable
data class AccountInfo(
    val id: String,
    val profile: AccountProfile,
    val tokens: OAuthTokens,
    @SerialName("is_active")
    val isActive: Boolean = false,
    @SerialName("is_pinned")
    val isPinned: Boolean = false,
    @SerialName("sort_order")
    val sortOrder: Int = 0,
    @SerialName("status")
    val status: AccountStatus = AccountStatus.STANDBY,
    @SerialName("added_at")
    val addedAt: Long = System.currentTimeMillis(),
    @SerialName("last_refreshed_at")
    val lastRefreshedAt: Long = System.currentTimeMillis(),
    @SerialName("last_error_message")
    val lastErrorMessage: String? = null,
    @SerialName("custom_note")
    val customNote: String? = null,
    @SerialName("tags")
    val tags: List<String> = emptyList(),
    @SerialName("proxy_config")
    val proxyConfig: AccountProxyConfig? = null,
    @SerialName("gemini_status")
    val geminiStatus: ModelAvailabilityStatus = ModelAvailabilityStatus.UNTESTED,
    @SerialName("claude_status")
    val claudeStatus: ModelAvailabilityStatus = ModelAvailabilityStatus.UNTESTED
) {
    val email: String
        get() = profile.email

    val displayName: String
        get() = customNote?.takeIf { it.isNotBlank() }
            ?: profile.name?.takeIf { it.isNotBlank() }
            ?: email

    fun maskedEmail(): String {
        val parts = email.split('@')
        if (parts.size != 2) return email
        val local = parts[0]
        val domain = parts[1]
        val visibleLength = (local.length / 2).coerceIn(2, 4)
        return local.take(visibleLength) + "****@" + domain
    }

    fun matchesSearchQuery(rawQuery: String): Boolean {
        val q = rawQuery.trim().lowercase()
        if (q.isEmpty()) return true
        return email.lowercase().contains(q) ||
            customNote?.lowercase()?.contains(q) == true ||
            tags.any { it.lowercase().contains(q) } ||
            profile.name?.lowercase()?.contains(q) == true
    }
}


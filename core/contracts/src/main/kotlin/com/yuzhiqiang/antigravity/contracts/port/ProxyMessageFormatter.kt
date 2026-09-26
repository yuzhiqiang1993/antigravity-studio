package com.yuzhiqiang.antigravity.contracts.port

/**
 * 代理转发层消息与错误通知格式化端口。
 * 解耦 proxy 模块对 i18n 多语言包的直接依赖。
 */
interface ProxyMessageFormatter {
    fun accountsAllExhaustedError(familyName: String): String
    fun accountsRelayNotice(fromEmail: String, toEmail: String, reason: String): String
    fun accountsRelayReasonRateLimit(): String
    fun accountsRelayReasonAuth(): String
    fun accountsRelayReasonForbidden(): String
    fun accountsRelayTokenRefreshed(): String
    fun commonUnknown(): String

    companion object Default : ProxyMessageFormatter {
        override fun accountsAllExhaustedError(familyName: String): String =
            "All accounts for $familyName are exhausted."

        override fun accountsRelayNotice(fromEmail: String, toEmail: String, reason: String): String =
            "Relayed from $fromEmail to $toEmail due to $reason."

        override fun accountsRelayReasonRateLimit(): String = "rate limit (429)"

        override fun accountsRelayReasonAuth(): String = "authentication failure (401)"

        override fun accountsRelayReasonForbidden(): String = "access restricted (403)"

        override fun accountsRelayTokenRefreshed(): String = "Access token refreshed."

        override fun commonUnknown(): String = "unknown"
    }
}

package com.yuzhiqiang.antigravity.contracts.port

/**
 * 代理转发层消息与错误通知格式化端口。
 * 解耦 proxy 模块对 i18n 多语言包的直接依赖。
 */
interface ProxyMessageFormatter {
    fun accountsAllExhaustedError(familyName: String): String
    fun accountsQuotaExhaustedError(familyName: String): String
    fun accountRateLimitedError(accountEmail: String, familyName: String): String
    fun accountsAllRateLimitedError(familyName: String): String
    fun accountsAllBelowThresholdError(familyName: String, thresholdPercent: Int): String
    fun accountsNoneAvailableError(familyName: String): String
    fun accountsClaudeRestrictedError(): String
    fun accountForbiddenError(accountEmail: String, familyName: String): String
    fun accountsRelayNotice(fromEmail: String, toEmail: String, reason: String): String
    fun accountsRelayReasonRateLimit(): String
    fun accountsRelayReasonAuth(): String
    fun accountsRelayReasonForbidden(): String
    fun accountsRelayTokenRefreshed(): String
    fun commonUnknown(): String

    companion object Default : ProxyMessageFormatter {
        override fun accountsAllExhaustedError(familyName: String): String =
            "No account meets the scheduling criteria for $familyName in the pool. Retries stopped."

        override fun accountsQuotaExhaustedError(familyName: String): String =
            "Accounts in the pool for $familyName have exhausted their quota. Retries stopped."

        override fun accountRateLimitedError(accountEmail: String, familyName: String): String =
            "Account $accountEmail encountered an official 429 rate limit. Retries stopped."

        override fun accountsAllRateLimitedError(familyName: String): String =
            "All accounts for $familyName in the pool are currently rate-limited (429). Retries stopped."

        override fun accountsAllBelowThresholdError(familyName: String, thresholdPercent: Int): String =
            "All accounts for $familyName in the pool are below the threshold ($thresholdPercent%). Retries stopped."

        override fun accountsNoneAvailableError(familyName: String): String =
            "No valid accounts available for $familyName in the pool. Retries stopped."

        override fun accountsClaudeRestrictedError(): String =
            "All accounts for Claude in the pool are restricted. Retries stopped."

        override fun accountForbiddenError(accountEmail: String, familyName: String): String =
            "Account $accountEmail encountered a 403 forbidden error with no backups available. Retries stopped."

        override fun accountsRelayNotice(fromEmail: String, toEmail: String, reason: String): String =
            "Relayed from $fromEmail to $toEmail due to $reason."

        override fun accountsRelayReasonRateLimit(): String = "rate limit (429)"

        override fun accountsRelayReasonAuth(): String = "authentication failure (401)"

        override fun accountsRelayReasonForbidden(): String = "access restricted (403)"

        override fun accountsRelayTokenRefreshed(): String = "Access token refreshed."

        override fun commonUnknown(): String = "unknown"
    }
}

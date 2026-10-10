package com.yuzhiqiang.antigravity.services.proxy

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.Strings

class I18nProxyMessageFormatter(
    private val configStore: ConfigRepository? = null
) : ProxyMessageFormatter {
    private val s: Strings
        get() {
            val languageCode = configStore?.currentConfig?.language
            val language = if (languageCode != null) AppLanguage.fromCode(languageCode) else AppLanguage.ZH_CN
            return language.strings
        }

    override fun accountsAllExhaustedError(familyName: String): String =
        s.accountsAllExhaustedError(familyName)

    override fun accountsQuotaExhaustedError(familyName: String): String =
        s.accountsQuotaExhaustedError(familyName)

    override fun accountRateLimitedError(accountEmail: String, familyName: String): String =
        s.accountRateLimitedError(accountEmail, familyName)

    override fun accountsAllRateLimitedError(familyName: String): String =
        s.accountsAllRateLimitedError(familyName)

    override fun accountsAllBelowThresholdError(familyName: String, thresholdPercent: Int): String =
        s.accountsAllBelowThresholdError(familyName, thresholdPercent)

    override fun accountsNoneAvailableError(familyName: String): String =
        s.accountsNoneAvailableError(familyName)

    override fun accountsClaudeRestrictedError(): String =
        s.accountsClaudeRestrictedError()

    override fun accountForbiddenError(accountEmail: String, familyName: String): String =
        s.accountForbiddenError(accountEmail, familyName)

    override fun accountsRelayNotice(fromEmail: String, toEmail: String, reason: String): String =
        s.accountsRelayNotice(fromEmail, toEmail, reason)

    override fun accountsRelayReasonRateLimit(): String = s.accountsRelayReasonRateLimit

    override fun accountsRelayReasonAuth(): String = s.accountsRelayReasonAuth

    override fun accountsRelayReasonForbidden(): String = s.accountsRelayReasonForbidden

    override fun accountsRelayTokenRefreshed(): String = s.accountsRelayTokenRefreshed

    override fun commonUnknown(): String = s.commonUnknown
}

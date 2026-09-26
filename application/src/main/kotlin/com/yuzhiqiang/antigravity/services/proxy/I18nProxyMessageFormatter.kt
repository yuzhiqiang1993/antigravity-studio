package com.yuzhiqiang.antigravity.services.proxy

import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.i18n.currentStrings

class I18nProxyMessageFormatter : ProxyMessageFormatter {
    private val s get() = currentStrings()

    override fun accountsAllExhaustedError(familyName: String): String =
        s.accountsAllExhaustedError(familyName)

    override fun accountsRelayNotice(fromEmail: String, toEmail: String, reason: String): String =
        s.accountsRelayNotice(fromEmail, toEmail, reason)

    override fun accountsRelayReasonRateLimit(): String = s.accountsRelayReasonRateLimit

    override fun accountsRelayReasonAuth(): String = s.accountsRelayReasonAuth

    override fun accountsRelayReasonForbidden(): String = s.accountsRelayReasonForbidden

    override fun accountsRelayTokenRefreshed(): String = s.accountsRelayTokenRefreshed

    override fun commonUnknown(): String = s.commonUnknown
}

package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason

/**
 * 账号接力与调度原因的本地化文案扩展。
 */
fun RelayReason.toDisplayText(strings: Strings): String = when (this) {
    RelayReason.RateLimited -> strings.accountsRelayReasonRateLimit
    RelayReason.Exhausted -> strings.accountsRelayReasonThreshold(0)
    is RelayReason.BelowThreshold -> strings.accountsRelayReasonThreshold(thresholdPercent)
    RelayReason.AuthFailed -> strings.accountsRelayReasonAuth
    RelayReason.Forbidden -> strings.accountsRelayReasonForbidden
    RelayReason.ClaudeRestricted -> strings.accountsRelayReasonClaudeRestricted
    is RelayReason.Custom -> description
}

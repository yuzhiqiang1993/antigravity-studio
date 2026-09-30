package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import kotlin.test.Test
import kotlin.test.assertEquals

class RelayReasonTest {

    @Test
    fun testRelayReasonChineseFormatting() {
        val strings = StringsZh
        assertEquals("遇到限流（429）", RelayReason.RateLimited.toDisplayText(strings))
        assertEquals("模型配额已耗尽", RelayReason.Exhausted.toDisplayText(strings))
        assertEquals("模型配额达到接力阈值（≤10%）", RelayReason.BelowThreshold(10).toDisplayText(strings))
        assertEquals("凭据刷新失败", RelayReason.AuthFailed.toDisplayText(strings))
        assertEquals("权限受限（403）", RelayReason.Forbidden.toDisplayText(strings))
        assertEquals("Claude 会话避障调度 (账号待验证)", RelayReason.ClaudeRestricted.toDisplayText(strings))
        assertEquals("自定义原因", RelayReason.Custom("自定义原因").toDisplayText(strings))
    }

    @Test
    fun testRelayReasonEnglishFormatting() {
        val strings = StringsEn
        assertEquals("rate-limited (429)", RelayReason.RateLimited.toDisplayText(strings))
        assertEquals("model quota exhausted", RelayReason.Exhausted.toDisplayText(strings))
        assertEquals("model quota reached relay threshold (≤10%)", RelayReason.BelowThreshold(10).toDisplayText(strings))
        assertEquals("credential refresh failed", RelayReason.AuthFailed.toDisplayText(strings))
        assertEquals("permission denied (403)", RelayReason.Forbidden.toDisplayText(strings))
        assertEquals("Claude session evasion (pending verification)", RelayReason.ClaudeRestricted.toDisplayText(strings))
        assertEquals("Custom reason", RelayReason.Custom("Custom reason").toDisplayText(strings))
    }
}

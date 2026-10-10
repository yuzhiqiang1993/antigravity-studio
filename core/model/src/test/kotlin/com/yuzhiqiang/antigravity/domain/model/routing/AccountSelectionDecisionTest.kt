package com.yuzhiqiang.antigravity.domain.model.routing

import kotlin.test.Test
import kotlin.test.assertEquals

class AccountSelectionDecisionTest {

    @Test
    fun testFormatFriendlyCountdownHoursAndMinutes() {
        // 2小时 30分钟 (9000秒)
        assertEquals("2 小时 30 分钟", formatFriendlyCountdown(2 * 3600L + 30 * 60L, isEnglish = false))
        assertEquals("2h 30m", formatFriendlyCountdown(2 * 3600L + 30 * 60L, isEnglish = true))

        // 3小时 44分钟 (13440秒)
        assertEquals("3 小时 44 分钟", formatFriendlyCountdown(3 * 3600L + 44 * 60L, isEnglish = false))
        assertEquals("3h 44m", formatFriendlyCountdown(3 * 3600L + 44 * 60L, isEnglish = true))
    }

    @Test
    fun testFormatFriendlyCountdownExactHours() {
        // 整 11 小时
        assertEquals("11 小时", formatFriendlyCountdown(11 * 3600L, isEnglish = false))
        assertEquals("11h", formatFriendlyCountdown(11 * 3600L, isEnglish = true))

        // 整 1 小时
        assertEquals("1 小时", formatFriendlyCountdown(3600L, isEnglish = false))
        assertEquals("1h", formatFriendlyCountdown(3600L, isEnglish = true))
    }

    @Test
    fun testFormatFriendlyCountdownDaysAndHours() {
        // 2天 23小时 (71小时)
        assertEquals("2 天 23 小时", formatFriendlyCountdown(71 * 3600L, isEnglish = false))
        assertEquals("2d 23h", formatFriendlyCountdown(71 * 3600L, isEnglish = true))

        // 整 1 天 (24小时)
        assertEquals("1 天", formatFriendlyCountdown(24 * 3600L, isEnglish = false))
        assertEquals("1d", formatFriendlyCountdown(24 * 3600L, isEnglish = true))

        // 23小时 50分钟 (不应进位到 24小时)
        assertEquals("23 小时 50 分钟", formatFriendlyCountdown(23 * 3600L + 50 * 60L, isEnglish = false))
        assertEquals("23h 50m", formatFriendlyCountdown(23 * 3600L + 50 * 60L, isEnglish = true))
    }

    @Test
    fun testFormatFriendlyCountdownMinutesAndSoon() {
        // 30分钟
        assertEquals("30 分钟", formatFriendlyCountdown(30 * 60L, isEnglish = false))
        assertEquals("30m", formatFriendlyCountdown(30 * 60L, isEnglish = true))

        // 45秒 (不足1分钟)
        assertEquals("1 分钟", formatFriendlyCountdown(45L, isEnglish = false))
        assertEquals("1m", formatFriendlyCountdown(45L, isEnglish = true))

        // 0秒或负数
        assertEquals("即将", formatFriendlyCountdown(0L, isEnglish = false))
        assertEquals("Soon", formatFriendlyCountdown(0L, isEnglish = true))
        assertEquals("即将", formatFriendlyCountdown(-10L, isEnglish = false))
        assertEquals("Soon", formatFriendlyCountdown(null, isEnglish = true))
    }
}

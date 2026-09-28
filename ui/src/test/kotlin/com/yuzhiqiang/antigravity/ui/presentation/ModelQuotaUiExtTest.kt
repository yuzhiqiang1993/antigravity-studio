package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ModelQuotaUiExtTest {

    @Test
    fun testQuotaWindowDisplayName() {
        assertEquals("5 小时额度", QuotaWindow.FIVE_HOUR.displayName(StringsZh))
        assertEquals("5-Hour Quota", QuotaWindow.FIVE_HOUR.displayName(StringsEn))

        assertEquals("周度额度", QuotaWindow.WEEKLY.displayName(StringsZh))
        assertEquals("Weekly Quota", QuotaWindow.WEEKLY.displayName(StringsEn))

        assertEquals("每日额度", QuotaWindow.DAILY.displayName(StringsZh))
        assertEquals("Daily Quota", QuotaWindow.DAILY.displayName(StringsEn))

        assertEquals("周期额度", QuotaWindow.UNKNOWN.displayName(StringsZh))
        assertEquals("Period Quota", QuotaWindow.UNKNOWN.displayName(StringsEn))
    }

    @Test
    fun testDisplayTitle() {
        val fiveHourInfo = ModelQuotaInfo(id = "claude", displayName = "Claude", window = QuotaWindow.FIVE_HOUR)
        assertEquals("5 小时配额", fiveHourInfo.displayTitle(StringsZh))
        assertEquals("5-Hour Quota", fiveHourInfo.displayTitle(StringsEn))

        val weeklyInfo = ModelQuotaInfo(id = "claude-w", displayName = "Claude Weekly", window = QuotaWindow.WEEKLY)
        assertEquals("周配额", weeklyInfo.displayTitle(StringsZh))
        assertEquals("Weekly Quota", weeklyInfo.displayTitle(StringsEn))

        val dailyInfo = ModelQuotaInfo(id = "gemini-d", displayName = "Gemini Daily", window = QuotaWindow.DAILY)
        assertEquals("每日额度", dailyInfo.displayTitle(StringsZh))
        assertEquals("Daily Quota", dailyInfo.displayTitle(StringsEn))

        val unknownInfo = ModelQuotaInfo(id = "custom", displayName = "Custom Model", window = QuotaWindow.UNKNOWN)
        assertEquals("Custom Model", unknownInfo.displayTitle(StringsZh))
        assertEquals("Custom Model", unknownInfo.displayTitle(StringsEn))

        val blankUnknownInfo = ModelQuotaInfo(id = "custom", displayName = "", window = QuotaWindow.UNKNOWN)
        assertEquals("周期额度", blankUnknownInfo.displayTitle(StringsZh))
        assertEquals("Period Quota", blankUnknownInfo.displayTitle(StringsEn))
    }

    @Test
    fun testFormattedCountdownVariations() {
        val now = System.currentTimeMillis() / 1000L

        // Expired (resetTime in the past)
        val expired = ModelQuotaInfo(
            id = "m",
            displayName = "M",
            resetTimeEpochSeconds = now - 100L
        )
        assertNull(expired.formattedCountdown(StringsZh))
        assertNull(expired.formattedCountdown(StringsEn))

        // No reset timestamp
        val noTimestamp = ModelQuotaInfo(id = "m", displayName = "M", resetTimeEpochSeconds = null)
        assertNull(noTimestamp.formattedCountdown(StringsZh))

        // Less than a minute (< 60s)
        val underMinute = ModelQuotaInfo(id = "m", displayName = "M", resetTimeEpochSeconds = now + 40L)
        assertEquals("< 1分钟", underMinute.formattedCountdown(StringsZh))
        assertEquals("< 1m", underMinute.formattedCountdown(StringsEn))

        // Minutes only (e.g. 5 minutes)
        val fiveMins = ModelQuotaInfo(id = "m", displayName = "M", resetTimeEpochSeconds = now + 300L)
        val zhMins = fiveMins.formattedCountdown(StringsZh)
        assertNotNull(zhMins)
        assertTrue(zhMins.endsWith("分钟"))

        // Hours only (e.g. 2 hours exact)
        val twoHours = ModelQuotaInfo(id = "m", displayName = "M", resetTimeEpochSeconds = now + 7200L)
        val zhHours = twoHours.formattedCountdown(StringsZh)
        assertNotNull(zhHours)
        assertTrue(zhHours.contains("小时"))

        // Hours and minutes (e.g. 2 hours 15 mins)
        val hoursAndMins = ModelQuotaInfo(id = "m", displayName = "M", resetTimeEpochSeconds = now + 7200L + 900L)
        val zhHoursMins = hoursAndMins.formattedCountdown(StringsZh)
        assertNotNull(zhHoursMins)
        assertTrue(zhHoursMins.contains("小时") && zhHoursMins.contains("分钟"))

        // Days and hours (e.g. 2 days 3 hours)
        val daysAndHours = ModelQuotaInfo(id = "m", displayName = "M", resetTimeEpochSeconds = now + 2 * 86400L + 3 * 3600L)
        val zhDays = daysAndHours.formattedCountdown(StringsZh)
        assertNotNull(zhDays)
        assertTrue(zhDays.contains("天") && zhDays.contains("小时"))
    }

    @Test
    fun testNaturalLanguageDescription() {
        val now = System.currentTimeMillis() / 1000L

        // Full quota (100%)
        val fullFiveHour = ModelQuotaInfo(
            id = "claude",
            displayName = "Claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 1.0
        )
        assertTrue(fullFiveHour.naturalLanguageDescription(StringsZh).contains("满格") || fullFiveHour.naturalLanguageDescription(StringsZh).contains("可用"))
        assertTrue(fullFiveHour.naturalLanguageDescription(StringsEn).contains("full") || fullFiveHour.naturalLanguageDescription(StringsEn).contains("ready"))

        val fullWeekly = ModelQuotaInfo(
            id = "claude-w",
            displayName = "Claude Weekly",
            window = QuotaWindow.WEEKLY,
            remainingFraction = 1.0
        )
        assertTrue(fullWeekly.naturalLanguageDescription(StringsZh).contains("满格") || fullWeekly.naturalLanguageDescription(StringsZh).contains("可用"))

        // Partially consumed with active countdown
        val partialFiveHour = ModelQuotaInfo(
            id = "claude",
            displayName = "Claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.5,
            resetTimeEpochSeconds = now + 3600L
        )
        val zhPartial = partialFiveHour.naturalLanguageDescription(StringsZh)
        assertTrue(zhPartial.contains("部分") && (zhPartial.contains("回满") || zhPartial.contains("重置")))

        // Partially consumed but reset time is null/soon
        val resetSoon = ModelQuotaInfo(
            id = "claude",
            displayName = "Claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.1,
            resetTimeEpochSeconds = null
        )
        val zhSoon = resetSoon.naturalLanguageDescription(StringsZh)
        assertTrue(zhSoon.contains("即将重置") || zhSoon.contains("回满"))
    }

    @Test
    fun testExhaustedQuotaCountdownAndDescription() {
        val currentNow = System.currentTimeMillis() / 1000L
        val exhaustedQuota = ModelQuotaInfo(
            id = "claude-3-5-haiku",
            displayName = "Claude 3.5 Haiku",
            family = "claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.0,
            resetTimeEpochSeconds = currentNow + 125L
        )
        val zhCountdown = exhaustedQuota.formattedCountdown(StringsZh)
        val enCountdown = exhaustedQuota.formattedCountdown(StringsEn)
        assertTrue(zhCountdown == "2分钟" || zhCountdown == "1分钟")
        assertTrue(enCountdown == "2m" || enCountdown == "1m")
        val zhDesc = exhaustedQuota.naturalLanguageDescription(StringsZh)
        val enDesc = exhaustedQuota.naturalLanguageDescription(StringsEn)
        assertTrue(zhDesc.contains("回满") || zhDesc.contains("重置"))
        assertTrue(enDesc.contains("resets in") || enDesc.contains("partially"))
    }
    @Test
    fun resetDisplayKeepsFullFutureTimesForBothFamiliesWindowsAndLanguages() {
        val now = 1_800_000_000L
        val reset = now + 8100
        val date = java.time.Instant.ofEpochSecond(reset).atZone(java.time.ZoneId.systemDefault())
            .format(java.time.format.DateTimeFormatter.ofPattern("MM/dd HH:mm"))
        for (strings in listOf(StringsZh, StringsEn)) {
            for (family in listOf("gemini", "claude")) {
                for (window in listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY)) {
                    for (fraction in listOf(1.0, 0.5, 0.0)) {
                        val quota = ModelQuotaInfo(id = family, displayName = family, family = family,
                            window = window, remainingFraction = fraction, resetTimeEpochSeconds = reset)
                        val countdown = if (strings === StringsZh) "2小时 15分钟" else "2h 15m"
                        assertEquals(countdown, quota.formattedCountdown(strings, now))
                        assertEquals(countdown + strings.accountsQuotaResetInSuffix to date,
                            quota.resetDisplayText(strings, now), "$family / $window / $fraction")
                    }
                }
            }
        }
    }

    @Test
    fun resetDisplayHandlesMissingPastCurrentAndInvalidEpochWithoutInventingRecovery() {
        val now = 1_800_000_000L
        for (strings in listOf(StringsZh, StringsEn)) {
            for (fraction in listOf(1.0, 0.5, 0.0)) {
                val quota = ModelQuotaInfo("gemini", "Gemini", remainingFraction = fraction)
                val main = if (fraction == 1.0) strings.accountsQuotaFull else strings.accountsQuotaResetSoon
                assertEquals(main to null, quota.resetDisplayText(strings, now))
                for (reset in listOf(now - 60, now)) {
                    val date = if (fraction == 1.0) null else java.time.Instant.ofEpochSecond(reset)
                        .atZone(java.time.ZoneId.systemDefault()).format(java.time.format.DateTimeFormatter.ofPattern("MM/dd HH:mm"))
                    assertEquals(main to date, quota.copy(resetTimeEpochSeconds = reset).resetDisplayText(strings, now))
                    assertNull(quota.copy(resetTimeEpochSeconds = reset).formattedCountdown(strings, now))
                }
                for (reset in listOf(Long.MIN_VALUE, Long.MAX_VALUE)) {
                    assertNull(quota.copy(resetTimeEpochSeconds = reset).resetDisplayText(strings, now).second)
                }
            }
        }
    }

    @Test
    fun fixedClockCountdownCoversExactMinuteHourAndDayBoundaries() {
        val now = 1_800_000_000L
        val cases = listOf(
            Triple(1L, "< 1分钟", "< 1m"), Triple(60L, "1分钟", "1m"),
            Triple(3600L, "1小时", "1h"), Triple(86400L, "1天", "1d"),
            Triple(90000L, "1天 1小时", "1d 1h")
        )
        for ((seconds, zh, en) in cases) {
            val quota = ModelQuotaInfo("gemini", "Gemini", resetTimeEpochSeconds = now + seconds)
            assertEquals(zh, quota.formattedCountdown(StringsZh, now))
            assertEquals(en, quota.formattedCountdown(StringsEn, now))
        }
    }

}

package com.yuzhiqiang.antigravity.ui.presentation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.currentStrings

fun QuotaWindow.displayName(s: Strings = currentStrings()): String = when (this) {
    QuotaWindow.FIVE_HOUR -> s.quotaWindowFiveHour
    QuotaWindow.WEEKLY -> s.quotaWindowWeekly
    QuotaWindow.DAILY -> s.quotaWindowDaily
    QuotaWindow.UNKNOWN -> s.quotaWindowGeneral
}

val QuotaWindow.displayName: String
    @Composable
    @ReadOnlyComposable
    get() = displayName(currentStrings())

/**
 * 格式化紧凑倒计时文本 (如 "2小时 12分钟" / "2h 12m" 或 "2天 2小时" / "2d 2h")
 * 当剩余时间 <= 0 时返回 null，由调用方展示“即将重置”状态
 */
fun ModelQuotaInfo.formattedCountdown(s: Strings = currentStrings()): String? {
    val seconds = secondsUntilReset() ?: return null
    if (seconds <= 0L) return null
    val totalMinutes = seconds / 60L
    val hours = totalMinutes / 60L
    val minutes = totalMinutes % 60L
    val days = hours / 24L
    val remHours = hours % 24L

    return when {
        days > 0L -> if (remHours > 0L) s.formatCountdownDaysHours(days, remHours) else s.formatCountdownDays(days)
        hours > 0L -> if (minutes > 0L) s.formatCountdownHoursMinutes(hours, minutes) else s.formatCountdownHours(hours)
        minutes > 0L -> s.formatCountdownMinutes(minutes)
        else -> s.formatCountdownLessThanMinute
    }
}

val ModelQuotaInfo.formattedCountdown: String?
    @Composable
    @ReadOnlyComposable
    get() = formattedCountdown(currentStrings())

/**
 * 获取多语言友好的槽位显示标题
 */
fun ModelQuotaInfo.displayTitle(s: Strings = currentStrings()): String = when (window) {
    QuotaWindow.FIVE_HOUR -> s.accountsQuotaFiveHour
    QuotaWindow.WEEKLY -> s.accountsQuotaWeekly
    QuotaWindow.DAILY -> s.quotaWindowDaily
    QuotaWindow.UNKNOWN -> displayName.ifBlank { s.quotaWindowGeneral }
}

val ModelQuotaInfo.displayTitle: String
    @Composable
    @ReadOnlyComposable
    get() = displayTitle(currentStrings())

/**
 * 对齐 Cockpit 插件的标准自然语言配额描述文案
 */
fun ModelQuotaInfo.naturalLanguageDescription(s: Strings = currentStrings()): String {
    if (percentage >= 100) {
        return when (window) {
            QuotaWindow.FIVE_HOUR -> s.quotaDescFiveHourFull
            QuotaWindow.WEEKLY -> s.quotaDescWeeklyFull
            else -> s.quotaDescGeneralFull
        }
    }

    val countdown = formattedCountdown(s)
    val timeStr = countdown ?: s.accountsQuotaResetSoon
    return when (window) {
        QuotaWindow.FIVE_HOUR -> s.quotaDescFiveHourResetting(timeStr)
        QuotaWindow.WEEKLY -> s.quotaDescWeeklyResetting(timeStr)
        else -> s.quotaDescGeneralResetting(timeStr)
    }
}

val ModelQuotaInfo.naturalLanguageDescription: String
    @Composable
    @ReadOnlyComposable
    get() = naturalLanguageDescription(currentStrings())

package com.yuzhiqiang.antigravity.ui.presentation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.currentStrings
import java.time.DateTimeException
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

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
fun ModelQuotaInfo.formattedCountdown(
    s: Strings = currentStrings(),
    nowEpochSeconds: Long = System.currentTimeMillis() / 1000L
): String? {
    val reset = resetTimeEpochSeconds ?: return null
    if (reset <= nowEpochSeconds) return null
    val seconds = reset - nowEpochSeconds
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

private val RESET_TIME_FORMATTER = DateTimeFormatter.ofPattern("MM/dd HH:mm")
    .withZone(ZoneId.systemDefault())

/** 配额行复用原有一行空间：满额有未来时间也显示，无有效时间才显示满额状态。 */
internal fun ModelQuotaInfo.resetDisplayText(
    s: Strings,
    nowEpochSeconds: Long = System.currentTimeMillis() / 1000L
): Pair<String, String?> {
    val full = percentage >= 100
    val reset = resetTimeEpochSeconds
    if (reset == null || (full && reset <= nowEpochSeconds)) {
        return (if (full) s.accountsQuotaFull else s.accountsQuotaResetSoon) to null
    }
    val date = try {
        RESET_TIME_FORMATTER.format(Instant.ofEpochSecond(reset))
    } catch (_: DateTimeException) {
        // 外部异常时间按缺失处理，避免秒转毫秒溢出或打断整个卡片渲染。
        return (if (full) s.accountsQuotaFull else s.accountsQuotaResetSoon) to null
    }
    val description = formattedCountdown(s, nowEpochSeconds)?.let { it + s.accountsQuotaResetInSuffix }
        ?: s.accountsQuotaResetSoon
    return description to date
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

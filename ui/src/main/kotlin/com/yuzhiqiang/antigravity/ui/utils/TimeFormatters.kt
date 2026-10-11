@file:OptIn(kotlin.time.ExperimentalTime::class)

package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.usage.calculatePromptCacheHitRatio
import com.yuzhiqiang.antigravity.ui.screens.usage.UsageNumberFormatter
import kotlin.time.Instant
import kotlinx.datetime.TimeZone
import kotlinx.datetime.toLocalDateTime
import kotlin.math.round

private fun Int.pad2(): String = if (this in 0..9) "0$this" else this.toString()
private fun Int.pad3(): String = when {
    this in 0..9 -> "00$this"
    this in 10..99 -> "0$this"
    else -> this.toString()
}

/**
 * 格式化账号卡片上次更新时间 (yyyy/MM/dd HH:mm)
 */
fun formatAccountCardDate(timestampMs: Long): String {
    if (timestampMs <= 0L) return "--"
    return try {
        val dt = Instant.fromEpochMilliseconds(timestampMs).toLocalDateTime(TimeZone.currentSystemDefault())
        val m = dt.month.ordinal + 1
        val d = dt.day
        "${dt.year}/${m.pad2()}/${d.pad2()} ${dt.hour.pad2()}:${dt.minute.pad2()}"
    } catch (_: Throwable) {
        "--"
    }
}

/**
 * 格式化配额重置时间 (MM/dd HH:mm)
 */
fun formatQuotaResetTime(resetEpochSeconds: Long): String? {
    if (resetEpochSeconds <= 0L) return null
    return try {
        val dt = Instant.fromEpochSeconds(resetEpochSeconds).toLocalDateTime(TimeZone.currentSystemDefault())
        val m = dt.month.ordinal + 1
        val d = dt.day
        "${m.pad2()}/${d.pad2()} ${dt.hour.pad2()}:${dt.minute.pad2()}"
    } catch (_: Throwable) {
        null
    }
}

/**
 * 格式化活动日志时间戳 (HH:mm:ss.SSS)
 */
fun formatLogTimestamp(timestampMs: Long): String {
    if (timestampMs <= 0L) return "-"
    return try {
        val dt = Instant.fromEpochMilliseconds(timestampMs).toLocalDateTime(TimeZone.currentSystemDefault())
        "${dt.hour.pad2()}:${dt.minute.pad2()}:${dt.second.pad2()}.${(dt.nanosecond / 1_000_000).pad3()}"
    } catch (_: Throwable) {
        "-"
    }
}

/**
 * 格式化完整时间戳 (yyyy-MM-dd HH:mm:ss.SSS)
 */
fun formatFullTimestamp(timestampMs: Long): String {
    if (timestampMs <= 0L) return "--"
    return try {
        val dt = Instant.fromEpochMilliseconds(timestampMs).toLocalDateTime(TimeZone.currentSystemDefault())
        val m = dt.month.ordinal + 1
        val d = dt.day
        "${dt.year}-${m.pad2()}-${d.pad2()} ${dt.hour.pad2()}:${dt.minute.pad2()}:${dt.second.pad2()}.${(dt.nanosecond / 1_000_000).pad3()}"
    } catch (_: Throwable) {
        "--"
    }
}

/**
 * 格式化仅时间 (HH:mm:ss)
 */
fun formatTimeOnly(timestampMs: Long): String {
    if (timestampMs <= 0L) return "--:--:--"
    return try {
        val dt = Instant.fromEpochMilliseconds(timestampMs).toLocalDateTime(TimeZone.currentSystemDefault())
        "${dt.hour.pad2()}:${dt.minute.pad2()}:${dt.second.pad2()}"
    } catch (_: Throwable) {
        "--:--:--"
    }
}

/**
 * 格式化耗时展示：
 * - < 1000 ms: 显示为 "xxx ms"（如 "362 ms"）
 * - 1s ~ 60s: 换算为秒，保留 1 位有效小数（如 "7.5s", "57.1s", "1s"）
 * - >= 60s: 换算为分秒（如 "1m 5s", "2m"）
 */
fun formatDuration(durationMs: Long?): String = com.yuzhiqiang.antigravity.domain.model.formatDuration(durationMs)

/**
 * 将上次刷新时间戳转换为自然语言相对时间描述 (刚刚更新、上次刷新 2 分钟前、上次刷新 3 小时前等)
 */
fun formatLastRefreshedText(
    lastRefreshedAt: Long,
    now: Long = System.currentTimeMillis(),
    s: com.yuzhiqiang.antigravity.i18n.Strings = com.yuzhiqiang.antigravity.i18n.currentStrings()
): String {
    if (lastRefreshedAt <= 0L) return s.timeNeverRefreshed
    val diffMs = (now - lastRefreshedAt).coerceAtLeast(0L)
    val diffSec = diffMs / 1000L
    if (diffSec < 60L) return s.timeJustNow
    val diffMin = diffSec / 60L
    if (diffMin < 60L) return s.timeMinutesAgo(diffMin)
    val diffHours = diffMin / 60L
    if (diffHours < 24L) return s.timeHoursAgo(diffHours)
    val diffDays = diffHours / 24L
    return s.timeDaysAgo(diffDays)
}



/**
 * 格式化 Token 数量（添加千分位逗号）：
 * - 例如: 292 -> "292", 16512 -> "16,512", 55532 -> "55,532", 1000000 -> "1,000,000"
 */
fun formatTokens(tokens: Long?): String {
    if (tokens == null) return "—"
    if (tokens < 0L) return tokens.toString()
    return UsageNumberFormatter.formatCount(tokens)
}

/**
 * 接口与会话延迟等级（正常、有点慢、非常慢 三级标准）
 */
enum class LatencyTier {
    FAST,      // 正常 (绿色)
    MODERATE,  // 有点慢 (琥珀黄/橙色)
    SLOW       // 非常慢 (红色)
}

/**
 * 评估首字/首包响应时间 (TTFT / Time To First Token) 等级：
 * - <= 2000 ms: FAST (正常，极速流畅)
 * - 2001 ms ~ 5000 ms: MODERATE (有点慢，轻微等待)
 * - > 5000 ms: SLOW (非常慢，延迟较高)
 */
fun getFirstTokenLatencyTier(ttftMs: Long?): LatencyTier? {
    if (ttftMs == null || ttftMs <= 0L) return null
    return when {
        ttftMs <= 2000L -> LatencyTier.FAST
        ttftMs <= 5000L -> LatencyTier.MODERATE
        else -> LatencyTier.SLOW
    }
}

/**
 * 评估总请求耗时 (Duration) 等级：
 * - <= 5000 ms: FAST (正常，快速完成)
 * - 5001 ms ~ 15000 ms: MODERATE (有点慢，常规生成耗时)
 * - > 15000 ms: SLOW (非常慢，超长深度推理或网络阻塞)
 */
fun getDurationLatencyTier(durationMs: Long?): LatencyTier? {
    if (durationMs == null || durationMs <= 0L) return null
    return when {
        durationMs <= 5000L -> LatencyTier.FAST
        durationMs <= 15000L -> LatencyTier.MODERATE
        else -> LatencyTier.SLOW
    }
}

/**
 * 格式化输出速率 TPS (Tokens per second)：
 * - 例如: 42.5 -> "42.5 t/s", 120.0 -> "120 t/s"
 */
fun formatTps(tps: Double?): String {
    if (tps == null || tps <= 0.0) return "—"
    val rounded = round(tps * 10) / 10.0
    return if (rounded == rounded.toLong().toDouble()) {
        "${rounded.toLong()} t/s"
    } else {
        "${rounded} t/s"
    }
}




/**
 * 计算 Prompt Token 缓存命中率（百分比数值 0.0 ~ 100.0%）。
 * 分母为普通输入、缓存读取与缓存创建之和；缺少缓存读取或普通输入时不可计算。
 */
fun calculateCacheHitRate(
    cacheReadTokens: Long?,
    uncachedInputTokens: Long?,
    cacheWriteTokens: Long? = 0L
): Double? = calculatePromptCacheHitRatio(
    cacheReadTokens = cacheReadTokens,
    uncachedInputTokens = uncachedInputTokens,
    cacheWriteTokens = cacheWriteTokens
)?.times(100.0)

/**
 * 格式化缓存命中率展示（如 "82.5%", "100%", "0%"）
 */
fun formatHitRate(rate: Double?): String {
    if (rate == null) return "—"
    val rounded = round(rate * 10) / 10.0
    return if (rounded == rounded.toLong().toDouble()) {
        "${rounded.toLong()}%"
    } else {
        "${rounded}%"
    }
}

/**
 * 获取缓存命中率的健康色彩展示：
 * - >= 60%: 绿色（极高命中，大幅提速降本）
 * - >= 20%: 琥珀黄色（中等命中）
 * - > 0%: 次要高亮色（低命中）
 * - 其他/null: 默认中性色
 */
@androidx.compose.runtime.Composable
fun getCacheHitRateColor(
    rate: Double?,
    defaultColor: androidx.compose.ui.graphics.Color = androidx.compose.material3.MaterialTheme.colorScheme.onSurfaceVariant
): androidx.compose.ui.graphics.Color {
    val statusColors = com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
    return when {
        rate == null -> defaultColor
        rate >= 60.0 -> statusColors.success
        rate >= 20.0 -> statusColors.warning
        rate > 0.0 -> androidx.compose.material3.MaterialTheme.colorScheme.secondary
        else -> defaultColor
    }
}

/**
 * 将耗时拆分为数值与单位二元组，用于精细化 UI 排版（如 "2.7" to "s", "360" to "ms"）
 */
fun splitDuration(durationMs: Long?): Pair<String, String>? {
    if (durationMs == null || durationMs <= 0L) return null
    if (durationMs < 1000L) return "$durationMs" to "ms"
    if (durationMs < 60_000L) {
        val seconds = durationMs / 1000.0
        val rounded = round(seconds * 10) / 10.0
        val text = if (rounded == rounded.toLong().toDouble()) "${rounded.toLong()}" else "$rounded"
        return text to "s"
    }
    val minutes = durationMs / 60_000L
    val remainingSeconds = (durationMs % 60_000L) / 1000L
    return if (remainingSeconds > 0L) {
        "${minutes}m ${remainingSeconds}" to "s"
    } else {
        "$minutes" to "m"
    }
}

/**
 * 将 TPS 拆分为数值与单位二元组（如 "488.7" to "t/s"）
 */
fun splitTps(tps: Double?): Pair<String, String>? {
    if (tps == null || tps <= 0.0) return null
    val rounded = round(tps * 10) / 10.0
    val text = if (rounded == rounded.toLong().toDouble()) "${rounded.toLong()}" else "$rounded"
    return text to "t/s"
}

/**
 * 将缓存命中率拆分为数值与百分号二元组（如 "74.6" to "%"）
 */
fun splitHitRate(rate: Double?): Pair<String, String>? {
    if (rate == null) return null
    val rounded = round(rate * 10) / 10.0
    val text = if (rounded == rounded.toLong().toDouble()) "${rounded.toLong()}" else "$rounded"
    return text to "%"
}

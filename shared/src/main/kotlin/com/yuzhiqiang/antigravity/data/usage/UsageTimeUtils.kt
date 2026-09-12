package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.TemporalAdjusters

internal data class TimeBounds(
    val from: Instant?,
    val toExclusive: Instant?,
    val valid: Boolean = true
)

internal object UsageTimeUtils {

    fun resolveTimeBounds(
        timeRange: UsageTimeRange,
        nowInstant: Instant,
        zoneId: ZoneId,
        customDateRange: CustomDateRange?
    ): TimeBounds {
        val today = nowInstant.atZone(zoneId).toLocalDate()
        return when (timeRange) {
            UsageTimeRange.CALENDAR_TODAY -> TimeBounds(today.atStartOfDay(zoneId).toInstant(), nowInstant)
            UsageTimeRange.ROLLING_24H -> TimeBounds(nowInstant.minusSeconds(24 * 3600), nowInstant)
            UsageTimeRange.ROLLING_7D -> TimeBounds(nowInstant.minusSeconds(7 * 24 * 3600), nowInstant)
            UsageTimeRange.ROLLING_14D -> TimeBounds(nowInstant.minusSeconds(14 * 24 * 3600), nowInstant)
            UsageTimeRange.ROLLING_30D -> TimeBounds(nowInstant.minusSeconds(30 * 24 * 3600), nowInstant)
            UsageTimeRange.CALENDAR_THIS_WEEK -> TimeBounds(
                today.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))
                    .atStartOfDay(zoneId).toInstant(),
                nowInstant
            )

            UsageTimeRange.CALENDAR_THIS_MONTH -> TimeBounds(
                LocalDate.of(today.year, today.monthValue, 1).atStartOfDay(zoneId).toInstant(),
                nowInstant
            )

            UsageTimeRange.ALL_TIME -> TimeBounds(null, null)
            UsageTimeRange.CUSTOM -> {
                if (customDateRange == null) return TimeBounds(null, null, valid = false)
                val start = parseFlexibleInstant(
                    dateText = customDateRange.startDate,
                    timeText = customDateRange.startTime,
                    isEnd = false,
                    zoneId = zoneId
                )
                val end = if (customDateRange.followNow || customDateRange.endDate.isBlank()) {
                    nowInstant
                } else {
                    parseFlexibleInstant(
                        dateText = customDateRange.endDate,
                        timeText = customDateRange.endTime,
                        isEnd = true,
                        zoneId = zoneId
                    )
                }
                if (start == null || end == null || !start.isBefore(end)) {
                    TimeBounds(start, end, valid = false)
                } else {
                    TimeBounds(start, end)
                }
            }
        }
    }

    fun parseFlexibleInstant(
        dateText: String,
        timeText: String = "",
        isEnd: Boolean,
        zoneId: ZoneId
    ): Instant? {
        val trimmedDate = dateText.trim()
        if (trimmedDate.isBlank()) return null

        val direct = parseInstant(trimmedDate)
        if (direct != null) return direct

        val localDate = parseIsoLocalDate(trimmedDate) ?: parseSlashLocalDate(trimmedDate)
        if (localDate != null) {
            val localTime = parseLocalTime(timeText)
            return if (localTime != null) {
                if (isEnd) {
                    localDate.atTime(localTime).plusMinutes(1).atZone(zoneId).toInstant()
                } else {
                    localDate.atTime(localTime).atZone(zoneId).toInstant()
                }
            } else {
                if (isEnd) {
                    localDate.plusDays(1).atStartOfDay(zoneId).toInstant()
                } else {
                    localDate.atStartOfDay(zoneId).toInstant()
                }
            }
        }

        return null
    }

    fun parseSlashLocalDate(str: String): LocalDate? {
        return try {
            val normalized = str.replace('/', '-')
            LocalDate.parse(normalized, DateTimeFormatter.ISO_LOCAL_DATE)
        } catch (_: Exception) {
            null
        }
    }

    fun parseLocalTime(str: String): java.time.LocalTime? {
        val trimmed = str.trim()
        if (trimmed.isBlank()) return null
        return try {
            java.time.LocalTime.parse(trimmed, DateTimeFormatter.ofPattern("HH:mm"))
        } catch (_: Exception) {
            try {
                java.time.LocalTime.parse(trimmed, DateTimeFormatter.ISO_LOCAL_TIME)
            } catch (_: Exception) {
                null
            }
        }
    }

    fun parseInstant(ts: String): Instant? {
        if (ts.isBlank()) return null
        return try {
            Instant.parse(ts)
        } catch (_: Exception) {
            null
        }
    }

    fun parseIsoLocalDate(str: String): LocalDate? {
        return try {
            LocalDate.parse(str, DateTimeFormatter.ISO_LOCAL_DATE)
        } catch (_: Exception) {
            null
        }
    }

    fun isLaterTimestamp(candidate: String, current: String): Boolean {
        if (current.isBlank()) return true
        return try {
            Instant.parse(candidate).isAfter(Instant.parse(current))
        } catch (_: Exception) {
            candidate > current
        }
    }



    fun fillMissingMonthlyBuckets(monthlyMap: MutableMap<String, MonthlyBucketAccumulator>) {
        val first = monthlyMap.keys.minOrNull() ?: return
        val last = monthlyMap.keys.maxOrNull() ?: return
        var cursor = parseIsoLocalDate("$first-01") ?: return
        val end = parseIsoLocalDate("$last-01") ?: return
        while (!cursor.isAfter(end)) {
            val yearMonth = cursor.toString().substring(0, 7)
            monthlyMap.getOrPut(yearMonth) {
                MonthlyBucketAccumulator(yearMonth, formatMonthLabel(yearMonth))
            }
            cursor = cursor.plusMonths(1)
        }
    }

    fun formatMonthLabel(ym: String): String {
        return try {
            val parts = ym.split("-")
            "${parts[0]}年${parts[1].toInt()}月"
        } catch (_: Exception) {
            ym
        }
    }



}

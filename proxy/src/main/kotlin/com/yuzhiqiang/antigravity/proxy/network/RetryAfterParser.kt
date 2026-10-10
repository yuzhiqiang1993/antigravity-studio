package com.yuzhiqiang.antigravity.proxy.network

import java.time.Instant
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException

/**
 * 上游 HTTP 429/503 响应头 Retry-After 解析器。
 * 遵循 RFC 7231 标准与常见大模型服务商（OpenAI, Anthropic, Google）的重试时间头。
 */
object RetryAfterParser {

    private val HTTP_DATE_FORMATTER = DateTimeFormatter.RFC_1123_DATE_TIME

    fun parseRetryAfterMs(headerGetter: (String) -> String?): Long? {
        val msHeader = headerGetter("retry-after-ms")
        if (!msHeader.isNullOrBlank()) {
            msHeader.trim().toLongOrNull()?.let { if (it > 0) return it }
        }

        val raw = headerGetter("Retry-After") ?: headerGetter("retry-after")
        if (!raw.isNullOrBlank()) {
            val trimmed = raw.trim()
            trimmed.toLongOrNull()?.let { seconds ->
                if (seconds > 0) return seconds * 1000L
            }
            try {
                val resetInstant = Instant.from(HTTP_DATE_FORMATTER.parse(trimmed))
                val diffMs = resetInstant.toEpochMilli() - System.currentTimeMillis()
                if (diffMs > 0) return diffMs
            } catch (_: DateTimeParseException) {
                // Ignore invalid date format
            }
        }

        val rateLimitReset = headerGetter("x-ratelimit-reset-requests")
            ?: headerGetter("x-ratelimit-reset-tokens")
            ?: headerGetter("x-ratelimit-reset")
        if (!rateLimitReset.isNullOrBlank()) {
            val trimmed = rateLimitReset.trim().removeSuffix("s").removeSuffix("S")
            trimmed.toDoubleOrNull()?.let { seconds ->
                val ms = (seconds * 1000L).toLong()
                if (ms > 0) return ms
            }
        }

        return null
    }

    fun parseRetryAfterMs(headers: io.ktor.http.Headers): Long? =
        parseRetryAfterMs { headers[it] }
}

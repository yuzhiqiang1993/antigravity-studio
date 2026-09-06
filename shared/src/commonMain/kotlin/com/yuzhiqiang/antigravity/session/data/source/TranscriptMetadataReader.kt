package com.yuzhiqiang.antigravity.session.data.source

import kotlinx.serialization.json.*
import java.io.File

data class TranscriptSummary(
    val title: String,
    val stepCount: Int,
    val lastTimestampMillis: Long = 0L,
    val totalTokens: Long = 0L
)

/**
 * 流式读取 transcript.jsonl，提取首条开发者请求作为会话标题，并统计真实步数与 Token
 */
object TranscriptMetadataReader {

    fun readTranscript(transcriptFile: File): TranscriptSummary? {
        if (!transcriptFile.exists() || !transcriptFile.isFile || transcriptFile.length() <= 0L) return null

        var title = ""
        var stepCount = 0
        var lastTimestamp = 0L
        var totalTokens = 0L

        // 超大文件安全防护：超大日志限制读取行数，避免阻塞
        val maxLinesToScan = if (transcriptFile.length() > 10 * 1024 * 1024L) 1000 else 3000

        try {
            transcriptFile.useLines { lines ->
                var lineIdx = 0
                for (line in lines) {
                    if (lineIdx >= maxLinesToScan) break
                    val cleanedLine = line.removePrefix("\uFEFF").trim()
                    if (cleanedLine.isBlank()) continue

                    val isUserInput = cleanedLine.contains("\"USER_INPUT\"")
                    if (isUserInput) {
                        stepCount++
                        if (title.isBlank()) {
                            title = extractTitleFromLine(cleanedLine)
                        }
                    }

                    // 提取时间戳
                    if (lineIdx < 10 || isUserInput) {
                        val ts = extractTimestampFromLine(cleanedLine)
                        if (ts > 0L) lastTimestamp = maxOf(lastTimestamp, ts)
                    }

                    // 顺带累加 Token
                    if (cleanedLine.contains("tokens") || cleanedLine.contains("usage")) {
                        try {
                            val json = (Json.parseToJsonElement(cleanedLine) as? JsonObject)
                            val usage = json?.get("usage")?.jsonObject
                                ?: json?.get("modelUsage")?.jsonObject
                            if (usage != null) {
                                val input = usage["input_tokens"]?.jsonPrimitive?.longOrNull
                                    ?: usage["prompt_tokens"]?.jsonPrimitive?.longOrNull ?: 0L
                                val output = usage["output_tokens"]?.jsonPrimitive?.longOrNull
                                    ?: usage["completion_tokens"]?.jsonPrimitive?.longOrNull ?: 0L
                                totalTokens += (input + output)
                            }
                        } catch (_: Throwable) {}
                    }

                    lineIdx++
                }
            }
        } catch (_: Throwable) {
            return null
        }

        return TranscriptSummary(
            title = title,
            stepCount = stepCount,
            lastTimestampMillis = lastTimestamp,
            totalTokens = totalTokens
        )
    }

    private fun extractTitleFromLine(line: String): String {
        return try {
            val cleanedLine = line.removePrefix("\uFEFF").trim()
            val json = (Json.parseToJsonElement(cleanedLine) as? JsonObject) ?: return ""
            val content = json["content"]?.jsonPrimitive?.contentOrNull.orEmpty()
            val cleaned = SessionTitleGenerator.cleanRawPrompt(content).ifBlank {
                content.replace("<USER_REQUEST>", "").replace("</USER_REQUEST>", "").trim()
            }

            val firstLine = cleaned.lines().firstOrNull { it.isNotBlank() }?.trim().orEmpty()
            if (firstLine.length > 50) {
                "${firstLine.take(50)}..."
            } else {
                firstLine
            }
        } catch (_: Throwable) {
            ""
        }
    }

    private fun extractTimestampFromLine(line: String): Long {
        return try {
            val cleanedLine = line.removePrefix("\uFEFF").trim()
            val json = (Json.parseToJsonElement(cleanedLine) as? JsonObject) ?: return 0L
            val created = json["created_at"]?.jsonPrimitive?.contentOrNull
                ?: json["timestamp"]?.jsonPrimitive?.contentOrNull
            if (created != null) {
                try {
                    kotlinx.datetime.Instant.parse(created).toEpochMilliseconds()
                } catch (_: Throwable) {
                    created.toLongOrNull() ?: 0L
                }
            } else {
                0L
            }
        } catch (_: Throwable) {
            0L
        }
    }
}

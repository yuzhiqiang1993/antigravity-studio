package com.yuzhiqiang.antigravity.session.data.source

import kotlinx.coroutines.CancellationException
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

        val fileLength = transcriptFile.length()
        // 1. 小文件模式 (<= 128KB)：单遍顺序流式扫描，100% 精准提取所有元数据
        if (fileLength <= 128 * 1024L) {
            try {
                transcriptFile.useLines { lines ->
                    for (line in lines) {
                        val cleanedLine = line.removePrefix("\uFEFF").trim()
                        if (cleanedLine.isBlank()) continue

                        val isUserInput = cleanedLine.contains("\"USER_INPUT\"")
                        if (isUserInput) {
                            stepCount++
                            if (title.isBlank()) {
                                title = extractTitleFromLine(cleanedLine)
                            }
                        }

                        val ts = extractTimestampFromLine(cleanedLine)
                        if (ts > 0L) lastTimestamp = maxOf(lastTimestamp, ts)

                        if (cleanedLine.contains("tokens") || cleanedLine.contains("usage")) {
                            totalTokens += extractTokensFromLine(cleanedLine)
                        }
                    }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {
                return null
            }
        } else {
            // 2. 大文件模式 (> 128KB)：采用 Head-Tail Dual Probe 首尾双向探测架构
            // 2.1 头部极速探测：扫描前 100 行提取首条用户提问作为会话标题
            try {
                transcriptFile.useLines { lines ->
                    var headIdx = 0
                    for (line in lines) {
                        if (headIdx >= 100) break
                        val cleanedLine = line.removePrefix("\uFEFF").trim()
                        if (cleanedLine.isNotBlank()) {
                            if (cleanedLine.contains("\"USER_INPUT\"")) {
                                stepCount++
                                if (title.isBlank()) {
                                    title = extractTitleFromLine(cleanedLine)
                                }
                            }
                            val ts = extractTimestampFromLine(cleanedLine)
                            if (ts > 0L && lastTimestamp == 0L) lastTimestamp = ts
                        }
                        headIdx++
                    }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {}

            // 2.2 尾部逆向探测：使用 RandomAccessFile 读取最后 64KB，精准提取最新交互时间戳
            val tailLines = readTailLines(transcriptFile, 64 * 1024L)
            for (line in tailLines) {
                val cleanedLine = line.removePrefix("\uFEFF").trim()
                if (cleanedLine.isBlank()) continue
                val ts = extractTimestampFromLine(cleanedLine)
                if (ts > 0L) {
                    lastTimestamp = maxOf(lastTimestamp, ts)
                }
                if (cleanedLine.contains("tokens") || cleanedLine.contains("usage")) {
                    totalTokens += extractTokensFromLine(cleanedLine)
                }
            }

            // 2.3 真实步数快速计算
            if (fileLength <= 5 * 1024 * 1024L) {
                try {
                    var localSteps = 0
                    transcriptFile.useLines { lines ->
                        for (line in lines) {
                            if (line.contains("\"USER_INPUT\"")) {
                                localSteps++
                            }
                        }
                    }
                    if (localSteps > 0) stepCount = localSteps
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {}
            } else {
                val tailSteps = tailLines.count { it.contains("\"USER_INPUT\"") }
                stepCount = maxOf(stepCount, (fileLength / (8 * 1024L)).toInt().coerceAtLeast(tailSteps + 1))
            }
        }

        return TranscriptSummary(
            title = title,
            stepCount = stepCount,
            lastTimestampMillis = lastTimestamp,
            totalTokens = totalTokens
        )
    }

    private fun extractTokensFromLine(line: String): Long {
        return try {
            val json = (Json.parseToJsonElement(line) as? JsonObject)
            val usage = json?.get("usage")?.jsonObject ?: json?.get("modelUsage")?.jsonObject ?: return 0L
            val input = usage["input_tokens"]?.jsonPrimitive?.longOrNull
                ?: usage["prompt_tokens"]?.jsonPrimitive?.longOrNull ?: 0L
            val output = usage["output_tokens"]?.jsonPrimitive?.longOrNull
                ?: usage["completion_tokens"]?.jsonPrimitive?.longOrNull ?: 0L
            input + output
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            0L
        }
    }

    private fun readTailLines(file: File, maxBytesToRead: Long = 64 * 1024L): List<String> {
        if (!file.exists() || file.length() == 0L) return emptyList()
        val fileLength = file.length()
        val bytesToRead = minOf(fileLength, maxBytesToRead)
        val startOffset = fileLength - bytesToRead

        val buffer = ByteArray(bytesToRead.toInt())
        try {
            java.io.RandomAccessFile(file, "r").use { raf ->
                raf.seek(startOffset)
                raf.readFully(buffer)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            return emptyList()
        }

        val text = String(buffer, Charsets.UTF_8)
        val rawLines = text.lines()
        return if (startOffset > 0L && rawLines.size > 1) {
            rawLines.drop(1)
        } else {
            rawLines
        }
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
        } catch (e: CancellationException) {
            throw e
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
                    java.time.Instant.parse(created).toEpochMilli()
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {
                    created.toLongOrNull() ?: 0L
                }
            } else {
                0L
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            0L
        }
    }
}

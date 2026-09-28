package com.yuzhiqiang.antigravity.host.session.source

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
                        val hasTokens = cleanedLine.contains("tokens") || cleanedLine.contains("usage")
                        val hasTimestamp = cleanedLine.contains("created_at") || cleanedLine.contains("timestamp")
                        if (!isUserInput && !hasTokens && !hasTimestamp) continue

                        val jsonObj = parseLineJsonObject(cleanedLine) ?: continue

                        if (isUserInput) {
                            stepCount++
                            if (title.isBlank()) {
                                title = extractTitleFromJsonObject(jsonObj)
                            }
                        }

                        if (hasTimestamp) {
                            val ts = extractTimestampFromJsonObject(jsonObj)
                            if (ts > 0L) lastTimestamp = maxOf(lastTimestamp, ts)
                        }

                        if (hasTokens) {
                            totalTokens += extractTokensFromJsonObject(jsonObj)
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
            // 2.1 头部探测与全文件步数计算
            if (fileLength <= 5 * 1024 * 1024L) {
                // 中小文件 (<= 5MB)：单遍顺序流式扫描，前 100 行提取标题与时间戳，全量累计 stepCount
                try {
                    var localSteps = 0
                    transcriptFile.useLines { lines ->
                        var headIdx = 0
                        for (line in lines) {
                            val isUserInput = line.contains("\"USER_INPUT\"")
                            if (isUserInput) {
                                localSteps++
                            }
                            if (headIdx < 100) {
                                val cleanedLine = line.removePrefix("\uFEFF").trim()
                                if (cleanedLine.isNotBlank()) {
                                    val hasTimestamp = cleanedLine.contains("created_at") || cleanedLine.contains("timestamp")
                                    if (isUserInput || hasTimestamp) {
                                        val jsonObj = parseLineJsonObject(cleanedLine)
                                        if (jsonObj != null) {
                                            if (isUserInput && title.isBlank()) {
                                                title = extractTitleFromJsonObject(jsonObj)
                                            }
                                            if (hasTimestamp) {
                                                val ts = extractTimestampFromJsonObject(jsonObj)
                                                if (ts > 0L && lastTimestamp == 0L) lastTimestamp = ts
                                            }
                                        }
                                    }
                                }
                            }
                            headIdx++
                        }
                    }
                    if (localSteps > 0) stepCount = localSteps
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {}
            } else {
                // 超大文件 (> 5MB)：仅扫描前 100 行探测标题
                try {
                    transcriptFile.useLines { lines ->
                        var headIdx = 0
                        for (line in lines) {
                            if (headIdx >= 100) break
                            val cleanedLine = line.removePrefix("\uFEFF").trim()
                            if (cleanedLine.isNotBlank()) {
                                val isUserInput = cleanedLine.contains("\"USER_INPUT\"")
                                val hasTimestamp = cleanedLine.contains("created_at") || cleanedLine.contains("timestamp")
                                if (isUserInput || hasTimestamp) {
                                    val jsonObj = parseLineJsonObject(cleanedLine)
                                    if (jsonObj != null) {
                                        if (isUserInput) {
                                            stepCount++
                                            if (title.isBlank()) {
                                                title = extractTitleFromJsonObject(jsonObj)
                                            }
                                        }
                                        if (hasTimestamp) {
                                            val ts = extractTimestampFromJsonObject(jsonObj)
                                            if (ts > 0L && lastTimestamp == 0L) lastTimestamp = ts
                                        }
                                    }
                                }
                            }
                            headIdx++
                        }
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {}
            }

            // 2.2 尾部逆向探测：使用 RandomAccessFile 读取最后 64KB，精准提取最新交互时间戳与用量
            val tailLines = readTailLines(transcriptFile, 64 * 1024L)
            for (line in tailLines) {
                val cleanedLine = line.removePrefix("\uFEFF").trim()
                if (cleanedLine.isBlank()) continue
                val hasTokens = cleanedLine.contains("tokens") || cleanedLine.contains("usage")
                val hasTimestamp = cleanedLine.contains("created_at") || cleanedLine.contains("timestamp")
                if (hasTokens || hasTimestamp) {
                    val jsonObj = parseLineJsonObject(cleanedLine)
                    if (jsonObj != null) {
                        if (hasTimestamp) {
                            val ts = extractTimestampFromJsonObject(jsonObj)
                            if (ts > 0L) lastTimestamp = maxOf(lastTimestamp, ts)
                        }
                        if (hasTokens) {
                            totalTokens += extractTokensFromJsonObject(jsonObj)
                        }
                    }
                }
            }

            // 2.3 超大文件步数估算
            if (fileLength > 5 * 1024 * 1024L) {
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

    private fun parseLineJsonObject(cleanedLine: String): JsonObject? {
        if (!cleanedLine.startsWith("{") || !cleanedLine.endsWith("}")) return null
        return try {
            Json.parseToJsonElement(cleanedLine) as? JsonObject
        } catch (_: Throwable) {
            null
        }
    }

    private fun extractTokensFromJsonObject(json: JsonObject): Long {
        return try {
            val usage = json["usage"]?.jsonObject ?: json["modelUsage"]?.jsonObject ?: return 0L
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

    private fun extractTokensFromLine(line: String): Long {
        val jsonObj = parseLineJsonObject(line.removePrefix("\uFEFF").trim()) ?: return 0L
        return extractTokensFromJsonObject(jsonObj)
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

    private fun extractTitleFromJsonObject(json: JsonObject): String {
        return try {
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

    private fun extractTitleFromLine(line: String): String {
        val jsonObj = parseLineJsonObject(line.removePrefix("\uFEFF").trim()) ?: return ""
        return extractTitleFromJsonObject(jsonObj)
    }

    private fun extractTimestampFromJsonObject(json: JsonObject): Long {
        return try {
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

    private fun extractTimestampFromLine(line: String): Long {
        val jsonObj = parseLineJsonObject(line.removePrefix("\uFEFF").trim()) ?: return 0L
        return extractTimestampFromJsonObject(jsonObj)
    }
}

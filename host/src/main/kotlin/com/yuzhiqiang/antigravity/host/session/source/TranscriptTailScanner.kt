package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.domain.model.session.SessionActivityObservation
import java.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.*
import java.io.File

/**
 * 有界读取转录尾部。完整记录提供状态与轮次依据，截断启发式不能宣布完成。
 */
object TranscriptTailScanner {

    fun scanStatus(transcriptFile: File): SessionTurnStatus = scanObservation(transcriptFile).status

    fun scanObservation(transcriptFile: File): SessionActivityObservation {
        if (!transcriptFile.isFile || transcriptFile.length() <= 0L) return SessionActivityObservation(sourceAvailable = false)
        val text = if (transcriptFile.length() <= 256 * 1024L) {
            try {
                transcriptFile.readText(Charsets.UTF_8)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                return SessionActivityObservation(sourceAvailable = false)
            }
        } else readTailText(transcriptFile) ?: return SessionActivityObservation(sourceAvailable = false)
        scanObservationFromTextLines(text)?.let { return it }
        val tailStatus = scanStatusFromRawTailHeuristic(text)
        if (tailStatus == SessionTurnStatus.WORKING) return SessionActivityObservation(tailStatus)
        val head = readLastLineHead(transcriptFile, 4 * 1024 * 1024L, 64 * 1024)
            ?: return SessionActivityObservation(sourceAvailable = false)
        val headStatus = scanStatusFromRawTailHeuristic(head + text)
        return SessionActivityObservation(if (headStatus == SessionTurnStatus.WORKING) headStatus else SessionTurnStatus.UNKNOWN)
    }

    internal fun scanStatusFromTextLines(text: String): SessionTurnStatus =
        scanObservationFromTextLines(text)?.status ?: SessionTurnStatus.UNKNOWN

    private fun scanObservationFromTextLines(text: String): SessionActivityObservation? {
        val clean = text.lineSequence().lastOrNull { it.isNotBlank() }?.removePrefix("\uFEFF")?.trim() ?: return null
        if (!clean.startsWith("{") || !clean.endsWith("}")) return null
        val json = parseLineJsonObject(clean) ?: return null
        val timestamp = (json["created_at"] as? JsonPrimitive)?.contentOrNull?.let {
            runCatching { Instant.parse(it).toEpochMilli() }.getOrNull()
        }
        return SessionActivityObservation(parseTurnStatusFromJsonObject(json),
            (json["step_index"] as? JsonPrimitive)?.longOrNull, timestamp)
    }

    internal fun scanStatusFromRawTailHeuristic(rawText: String): SessionTurnStatus {
        if (rawText.isBlank()) return SessionTurnStatus.UNKNOWN

        // 寻找最后一个出现的 "type": "..."
        val typePattern = Regex("\"type\"\\s*:\\s*\"([^\"]+)\"")
        val matches = typePattern.findAll(rawText).toList()
        if (matches.isEmpty()) return SessionTurnStatus.UNKNOWN

        val lastMatch = matches.last()
        val typeStr = lastMatch.groupValues[1]
        val trailingContent = rawText.substring(lastMatch.range.first)

        // 错误状态
        if (typeStr.equals("ERROR_MESSAGE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_ERROR_MESSAGE", ignoreCase = true) ||
            trailingContent.contains("\"status\"\\s*:\\s*\"ERROR\"".toRegex(RegexOption.IGNORE_CASE))
        ) {
            return SessionTurnStatus.UNKNOWN
        }

        // 模型规划与响应
        if (typeStr.equals("PLANNER_RESPONSE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_PLANNER_RESPONSE", ignoreCase = true)
        ) {
            val hasToolCalls = trailingContent.contains("\"tool_calls\"\\s*:\\s*\\[\\s*\\{".toRegex()) ||
                    (trailingContent.contains("\"tool_calls\"") && !trailingContent.contains("\"tool_calls\"\\s*:\\s*\\[\\s*\\]".toRegex()))
            return if (hasToolCalls) SessionTurnStatus.WORKING else SessionTurnStatus.UNKNOWN
        }

        // 用户输入
        if (typeStr.equals("USER_INPUT", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_USER_INPUT", ignoreCase = true)
        ) {
            return SessionTurnStatus.WORKING
        }

        // 本地工具执行
        val isToolOutput = typeStr.equals("GENERIC", ignoreCase = true) ||
                typeStr.equals("RUN_COMMAND", ignoreCase = true) ||
                typeStr.equals("CODE_ACTION", ignoreCase = true) ||
                typeStr.equals("VIEW_FILE", ignoreCase = true) ||
                typeStr.equals("GREP_SEARCH", ignoreCase = true) ||
                typeStr.equals("LIST_DIRECTORY", ignoreCase = true) ||
                typeStr.startsWith("CORTEX_STEP_TYPE_")

        if (isToolOutput) {
            return SessionTurnStatus.WORKING
        }

        return SessionTurnStatus.UNKNOWN
    }

    internal fun parseTurnStatusFromJsonObject(json: JsonObject): SessionTurnStatus {
        val typeStr = (json["type"] as? JsonPrimitive)?.contentOrNull.orEmpty()
        val statusStr = (json["status"] as? JsonPrimitive)?.contentOrNull.orEmpty()

        // 1. 显式错误或终止状态
        if (statusStr.equals("ERROR", ignoreCase = true) ||
            typeStr.equals("ERROR_MESSAGE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_ERROR_MESSAGE", ignoreCase = true)
        ) {
            return SessionTurnStatus.ERROR_OR_ABORT
        }

        // 2. 模型规划与响应 (PLANNER_RESPONSE)
        if (typeStr.equals("PLANNER_RESPONSE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_PLANNER_RESPONSE", ignoreCase = true)
        ) {
            val toolCalls = json["tool_calls"] as? JsonArray
            val hasToolCalls = toolCalls != null && toolCalls.isNotEmpty()
            val truncatedTools = (json["truncated_fields"] as? JsonArray)?.any {
                (it as? JsonPrimitive)?.contentOrNull == "tool_calls"
            } == true
            if (truncatedTools || (json["tool_calls"] != null && toolCalls == null)) return SessionTurnStatus.UNKNOWN

            return if (hasToolCalls) {
                // 模型发起了工具调用，当前进入本地执行与 Working 阶段
                SessionTurnStatus.WORKING
            } else if (statusStr.equals("DONE", ignoreCase = true) &&
                (json["content"] as? JsonPrimitive)?.contentOrNull?.isNotBlank() == true
            ) {
                SessionTurnStatus.COMPLETED
            } else {
                SessionTurnStatus.WORKING
            }
        }

        // 3. 用户输入 (USER_INPUT)
        if (typeStr.equals("USER_INPUT", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_USER_INPUT", ignoreCase = true)
        ) {
            // 用户刚发送指令，处于等待模型/智能体开始思考工作状态
            return SessionTurnStatus.WORKING
        }

        // 4. 本地工具执行输出 (GENERIC, RUN_COMMAND, CODE_ACTION, VIEW_FILE 等)
        val isToolOutput = typeStr.equals("GENERIC", ignoreCase = true) ||
                typeStr.equals("RUN_COMMAND", ignoreCase = true) ||
                typeStr.equals("CODE_ACTION", ignoreCase = true) ||
                typeStr.equals("VIEW_FILE", ignoreCase = true) ||
                typeStr.equals("GREP_SEARCH", ignoreCase = true) ||
                typeStr.equals("LIST_DIRECTORY", ignoreCase = true) ||
                typeStr.startsWith("CORTEX_STEP_TYPE_")

        if (isToolOutput) {
            // 工具刚刚回填输出，准备回传给模型发起下一步，属于 Working 状态
            return SessionTurnStatus.WORKING
        }

        return SessionTurnStatus.UNKNOWN
    }

    private fun parseLineJsonObject(line: String): JsonObject? {
        return try {
            Json.parseToJsonElement(line) as? JsonObject
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            null
        }
    }

    private fun readTailText(file: File, maxBytesToRead: Long = 128 * 1024L): String? {
        val fileLength = file.length()
        if (fileLength == 0L) return ""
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
            return null
        }

        return String(buffer, Charsets.UTF_8)
    }

    private fun readLastLineHead(file: File, maxScanBackBytes: Long = 4 * 1024 * 1024L, readHeadBytes: Int = 64 * 1024): String? {
        val fileLength = file.length()
        if (fileLength == 0L) return ""
        val scanBytes = minOf(fileLength, maxScanBackBytes)
        val startOffset = fileLength - scanBytes

        try {
            java.io.RandomAccessFile(file, "r").use { raf ->
                val buffer = ByteArray(scanBytes.toInt())
                raf.seek(startOffset)
                raf.readFully(buffer)

                // 寻找倒数第一个非换行字符
                var end = buffer.size - 1
                while (end >= 0 && (buffer[end] == '\n'.code.toByte() || buffer[end] == '\r'.code.toByte())) {
                    end--
                }
                if (end < 0) return ""

                // 向前寻找上一行的换行符
                var lineStart = end
                while (lineStart >= 0 && buffer[lineStart] != '\n'.code.toByte()) {
                    lineStart--
                }
                val actualLineFileOffset = startOffset + (lineStart + 1)
                raf.seek(actualLineFileOffset)
                val headToRead = minOf(readHeadBytes.toLong(), fileLength - actualLineFileOffset).toInt()
                val headBuffer = ByteArray(headToRead)
                raf.readFully(headBuffer)
                return String(headBuffer, Charsets.UTF_8)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            return null
        }
    }
}

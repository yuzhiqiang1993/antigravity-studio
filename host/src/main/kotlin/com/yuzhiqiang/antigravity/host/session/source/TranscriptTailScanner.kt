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
    private const val MAX_RECORD_BYTES = 4 * 1024 * 1024L

    fun scanStatus(transcriptFile: File): SessionTurnStatus = scanObservation(transcriptFile).status

    fun scanObservation(transcriptFile: File): SessionActivityObservation {
        if (!transcriptFile.isFile || transcriptFile.length() <= 0L) return SessionActivityObservation(sourceAvailable = false)
        val lastLine = readLastNonBlankLine(transcriptFile)
            ?: return SessionActivityObservation(sourceAvailable = false)
        scanObservationFromTextLines(lastLine)?.let { return it }
        val status = scanStatusFromRawTailHeuristic(lastLine)
        return SessionActivityObservation(if (status == SessionTurnStatus.WORKING) status else SessionTurnStatus.UNKNOWN)
    }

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

        // 错误与中断状态
        if (typeStr.equals("ERROR_MESSAGE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_ERROR_MESSAGE", ignoreCase = true) ||
            trailingContent.contains("\"status\"\\s*:\\s*\"(?:ERROR|CANCELLED|CANCELED|ABORTED|INTERRUPTED|STOPPED)\"".toRegex(RegexOption.IGNORE_CASE))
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

        // 1. 显式错误或终止状态 (包含手动取消与中断)
        if (statusStr.equals("ERROR", ignoreCase = true) ||
            statusStr.equals("CANCELLED", ignoreCase = true) ||
            statusStr.equals("CANCELED", ignoreCase = true) ||
            statusStr.equals("ABORTED", ignoreCase = true) ||
            statusStr.equals("INTERRUPTED", ignoreCase = true) ||
            statusStr.equals("STOPPED", ignoreCase = true) ||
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

    private fun readLastNonBlankLine(file: File): String? {
        return try {
            java.io.RandomAccessFile(file, "r").use { raf ->
                var position = raf.length()
                var lineEnd = position
                val lowerBound = (position - MAX_RECORD_BYTES).coerceAtLeast(0L)
                val buffer = ByteArray(8192)
                fun readLine(start: Long): String {
                    val bytes = ByteArray((lineEnd - start).toInt())
                    raf.seek(start)
                    raf.readFully(bytes)
                    return String(bytes, Charsets.UTF_8)
                }
                while (position > lowerBound) {
                    val blockStart = (position - buffer.size).coerceAtLeast(lowerBound)
                    val count = (position - blockStart).toInt()
                    raf.seek(blockStart)
                    raf.readFully(buffer, 0, count)
                    for (index in count - 1 downTo 0) {
                        if (buffer[index] == '\n'.code.toByte() || buffer[index] == '\r'.code.toByte()) {
                            val line = readLine(blockStart + index + 1)
                            if (line.isNotBlank()) return@use line
                            lineEnd = blockStart + index
                        }
                    }
                    position = blockStart
                }
                readLine(lowerBound)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            null
        }
    }

}

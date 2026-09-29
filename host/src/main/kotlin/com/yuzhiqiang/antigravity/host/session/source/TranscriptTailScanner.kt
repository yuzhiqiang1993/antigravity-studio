package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.*
import java.io.File

/**
 * 高性能转录日志尾部扫描器 (O(1) 尾部倒序探测)
 * 仅读取文件末尾 16KB 字节，毫秒级解析出智能体当前生命周期状态。
 */
object TranscriptTailScanner {

    fun scanStatus(transcriptFile: File): SessionTurnStatus {
        if (!transcriptFile.exists() || !transcriptFile.isFile || transcriptFile.length() <= 0L) {
            return SessionTurnStatus.UNKNOWN
        }

        val tailLines = readTailLines(transcriptFile, 16 * 1024L)
        if (tailLines.isEmpty()) return SessionTurnStatus.UNKNOWN

        // 从后往前倒序扫描有效 JSON 记录
        for (i in tailLines.indices.reversed()) {
            val line = tailLines[i].removePrefix("\uFEFF").trim()
            if (line.isBlank() || !line.startsWith("{") || !line.endsWith("}")) continue

            val jsonObj = parseLineJsonObject(line) ?: continue
            val status = parseTurnStatusFromJsonObject(jsonObj)
            if (status != SessionTurnStatus.UNKNOWN) {
                return status
            }
        }

        return SessionTurnStatus.UNKNOWN
    }

    internal fun parseTurnStatusFromJsonObject(json: JsonObject): SessionTurnStatus {
        val typeStr = json["type"]?.jsonPrimitive?.contentOrNull.orEmpty()
        val statusStr = json["status"]?.jsonPrimitive?.contentOrNull.orEmpty()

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
            val toolCalls = json["tool_calls"]?.jsonArray
            val hasToolCalls = toolCalls != null && toolCalls.isNotEmpty()

            return if (hasToolCalls) {
                // 模型发起了工具调用，当前进入本地执行与 Working 阶段
                SessionTurnStatus.WORKING
            } else {
                // 模型输出了最终内容且没有工具调用，本轮交互完成
                SessionTurnStatus.COMPLETED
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

    private fun readTailLines(file: File, maxBytesToRead: Long = 16 * 1024L): List<String> {
        val fileLength = file.length()
        if (fileLength == 0L) return emptyList()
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
}

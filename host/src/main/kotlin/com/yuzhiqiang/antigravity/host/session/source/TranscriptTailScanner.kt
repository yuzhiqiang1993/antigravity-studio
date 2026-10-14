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

    /**
     * 下一步等待上限，按本机 530 份转录、十二万条相邻记录的真实间隔校准：
     * 工具结果之后 99% 的后续记录在 9 秒内出现；模型发起工具调用后 99% 在 48 秒内出现；
     * 等模型首次作答的间隔 99% 约在 300 秒内。取值（5 分钟）贴合对应分位，既认得出停摆，
     * 也不会把慢模型误判成中断。宿主报错退出时不会再写任何记录，只能靠静默来识别。
     */
    private const val GRACE_TOOL_RESULT_MS = 60_000L
    private const val GRACE_MODEL_FOLLOW_UP_MS = 120_000L
    private const val GRACE_MODEL_FIRST_ANSWER_MS = 300_000L
    private const val GRACE_LONG_RUNNING_TOOL_MS = 300_000L

    fun scanStatus(transcriptFile: File): SessionTurnStatus = scanObservation(transcriptFile).status

    fun scanObservation(transcriptFile: File): SessionActivityObservation {
        if (!transcriptFile.isFile || transcriptFile.length() <= 0L) return SessionActivityObservation(sourceAvailable = false)
        val lastLine = readLastNonBlankLine(transcriptFile)
            ?: return SessionActivityObservation(sourceAvailable = false)
        scanObservationFromTextLines(lastLine)?.let { return it }
        val status = scanStatusFromRawTailHeuristic(lastLine)
        // 超长行只能靠启发式判断形态，无法区分是工具结果还是模型回合，取较宽的上限。
        return SessionActivityObservation(
            if (status == SessionTurnStatus.WORKING) status else SessionTurnStatus.UNKNOWN,
            followUpGraceMillis = if (status == SessionTurnStatus.WORKING) GRACE_MODEL_FOLLOW_UP_MS else null
        )
    }

    private fun scanObservationFromTextLines(text: String): SessionActivityObservation? {
        val clean = text.lineSequence().lastOrNull { it.isNotBlank() }?.removePrefix("\uFEFF")?.trim() ?: return null
        if (!clean.startsWith("{") || !clean.endsWith("}")) return null
        val json = parseLineJsonObject(clean) ?: return null
        val timestamp = (json["created_at"] as? JsonPrimitive)?.contentOrNull?.let {
            runCatching { Instant.parse(it).toEpochMilli() }.getOrNull()
        }
        val assessment = assessTurn(json)
        return SessionActivityObservation(
            assessment.status,
            (json["step_index"] as? JsonPrimitive)?.longOrNull,
            timestamp,
            followUpGraceMillis = assessment.graceMillis
        )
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

    /** 尾记录结论：状态之外附带「下一步应在此时间内出现」的等待上限。 */
    internal data class TurnAssessment(
        val status: SessionTurnStatus,
        val graceMillis: Long? = null
    )

    internal fun assessTurn(json: JsonObject): TurnAssessment {
        val typeStr = (json["type"] as? JsonPrimitive)?.contentOrNull.orEmpty()
        val statusStr = (json["status"] as? JsonPrimitive)?.contentOrNull.orEmpty()

        // 1. 显式错误或终止状态 (包含手动取消与中断)
        if (isTerminalStatus(statusStr) || isErrorMessageType(typeStr)) {
            return TurnAssessment(SessionTurnStatus.ERROR_OR_ABORT)
        }

        // 2. 模型规划与响应 (PLANNER_RESPONSE)
        if (isPlannerResponse(typeStr)) {
            val toolCalls = json["tool_calls"] as? JsonArray
            val hasToolCalls = toolCalls != null && toolCalls.isNotEmpty()
            val truncatedTools = (json["truncated_fields"] as? JsonArray)?.any {
                (it as? JsonPrimitive)?.contentOrNull == "tool_calls"
            } == true
            if (truncatedTools || (json["tool_calls"] != null && toolCalls == null)) {
                return TurnAssessment(SessionTurnStatus.UNKNOWN)
            }

            return when {
                // 模型发起了工具调用，当前进入本地执行与 Working 阶段
                hasToolCalls -> TurnAssessment(SessionTurnStatus.WORKING, GRACE_MODEL_FOLLOW_UP_MS)
                statusStr.equals("DONE", ignoreCase = true) &&
                    (json["content"] as? JsonPrimitive)?.contentOrNull?.isNotBlank() == true ->
                    TurnAssessment(SessionTurnStatus.COMPLETED)
                // 回合已落地但正文为空：正文可能正在写入，也可能就此停摆
                else -> TurnAssessment(SessionTurnStatus.WORKING, GRACE_MODEL_FOLLOW_UP_MS)
            }
        }

        // 3. 用户输入 (USER_INPUT)：等模型首次作答，实测 99% 在 309 秒内
        if (isUserInput(typeStr)) {
            return TurnAssessment(SessionTurnStatus.WORKING, GRACE_MODEL_FIRST_ANSWER_MS)
        }

        // 4. 系统消息：宿主刚投递了一条消息，等模型接手；没有后续记录即说明这一轮没起来
        if (typeStr.equals("SYSTEM_MESSAGE", ignoreCase = true)) {
            return TurnAssessment(SessionTurnStatus.UNKNOWN, GRACE_TOOL_RESULT_MS)
        }

        // 5. 本地工具执行输出 (GENERIC, RUN_COMMAND, CODE_ACTION, VIEW_FILE 等)
        if (isToolRecord(typeStr)) {
            return if (statusStr.equals("RUNNING", ignoreCase = true)) {
                // 工具正在跑，长构建可以很久不出声
                TurnAssessment(SessionTurnStatus.WORKING, GRACE_LONG_RUNNING_TOOL_MS)
            } else {
                // 工具结果已回填，正准备回传模型发起下一步
                TurnAssessment(SessionTurnStatus.WORKING, GRACE_TOOL_RESULT_MS)
            }
        }

        return TurnAssessment(SessionTurnStatus.UNKNOWN)
    }

    private fun isTerminalStatus(statusStr: String): Boolean = when {
        statusStr.equals("ERROR", ignoreCase = true) -> true
        statusStr.equals("CANCELLED", ignoreCase = true) -> true
        statusStr.equals("CANCELED", ignoreCase = true) -> true
        statusStr.equals("ABORTED", ignoreCase = true) -> true
        statusStr.equals("INTERRUPTED", ignoreCase = true) -> true
        statusStr.equals("STOPPED", ignoreCase = true) -> true
        else -> false
    }

    private fun isErrorMessageType(typeStr: String): Boolean =
        typeStr.equals("ERROR_MESSAGE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_ERROR_MESSAGE", ignoreCase = true)

    private fun isPlannerResponse(typeStr: String): Boolean =
        typeStr.equals("PLANNER_RESPONSE", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_PLANNER_RESPONSE", ignoreCase = true)

    private fun isUserInput(typeStr: String): Boolean =
        typeStr.equals("USER_INPUT", ignoreCase = true) ||
            typeStr.equals("CORTEX_STEP_TYPE_USER_INPUT", ignoreCase = true)

    private fun isToolRecord(typeStr: String): Boolean {
        if (typeStr.equals("GENERIC", ignoreCase = true)) return true
        if (typeStr.equals("RUN_COMMAND", ignoreCase = true)) return true
        if (typeStr.equals("CODE_ACTION", ignoreCase = true)) return true
        if (typeStr.equals("VIEW_FILE", ignoreCase = true)) return true
        if (typeStr.equals("GREP_SEARCH", ignoreCase = true)) return true
        if (typeStr.equals("LIST_DIRECTORY", ignoreCase = true)) return true
        return typeStr.startsWith("CORTEX_STEP_TYPE_")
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

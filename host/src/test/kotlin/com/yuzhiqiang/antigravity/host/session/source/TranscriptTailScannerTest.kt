package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import java.io.File
import kotlin.test.*

class TranscriptTailScannerTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setup() {
        tempDir = File(System.getProperty("java.io.tmpdir"), "transcript_tail_test_${System.currentTimeMillis()}_${(0..9999).random()}")
        tempDir.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testCompletedSessionTurn() {
        val file = File(tempDir, "transcript.jsonl")
        file.writeText(
            """
            {"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"你好"}
            {"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"你好！很高兴为你服务。"}
            """.trimIndent() + "\n"
        )

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.COMPLETED, status)
    }

    @Test
    fun testWorkingSessionWithToolCalls() {
        val file = File(tempDir, "transcript.jsonl")
        file.writeText(
            """
            {"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"帮我重构代码"}
            {"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","thinking":"需要先查看文件","tool_calls":[{"name":"view_file","args":{"path":"Main.kt"}}]}
            """.trimIndent() + "\n"
        )

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.WORKING, status)
    }

    @Test
    fun testWorkingSessionWithToolOutput() {
        val file = File(tempDir, "transcript.jsonl")
        file.writeText(
            """
            {"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"帮我重构代码"}
            {"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"view_file","args":{"path":"Main.kt"}}]}
            {"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","content":"File content of Main.kt..."}
            """.trimIndent() + "\n"
        )

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.WORKING, status)
    }

    @Test
    fun testErrorSessionTurn() {
        val file = File(tempDir, "transcript.jsonl")
        file.writeText(
            """
            {"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"运行测试"}
            {"step_index":2,"source":"SYSTEM","type":"ERROR_MESSAGE","status":"ERROR","content":"Task cancelled by user"}
            """.trimIndent() + "\n"
        )

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.ERROR_OR_ABORT, status)
    }

    @Test
    fun testLargeFileTailSeeking() {
        val file = File(tempDir, "large_transcript.jsonl")
        // 构造一个超过 64KB 的转录文件
        val sb = StringBuilder()
        val dummyPayload = "x".repeat(1024)
        for (i in 1..320) {
            sb.append("""{"step_index":$i,"source":"MODEL","type":"GENERIC","status":"DONE","content":"$dummyPayload"}""").append("\n")
        }
        sb.append("""{"step_index":321,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"任务全部完成！"}""").append("\n")
        file.writeText(sb.toString())

        assertTrue(file.length() > 256 * 1024L)
        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.COMPLETED, status)
    }

    @Test
    fun testOversizedSingleLineWithHeuristicFallback() {
        val file = File(tempDir, "oversized_line_transcript.jsonl")
        // 构造一个单行超过 200KB 的超长工具输出
        val massiveOutput = "a".repeat(400 * 1024)
        file.writeText("""{"step_index":1,"source":"MODEL","type":"RUN_COMMAND","status":"DONE","content":"$massiveOutput"}""" + "\n")

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.WORKING, status)
    }

    @Test
    fun testPlannerResponseWithToolCallsHeuristicFallback() {
        val file = File(tempDir, "oversized_planner_transcript.jsonl")
        val massiveThinking = "b".repeat(400 * 1024)
        file.writeText("""{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","thinking":"$massiveThinking","tool_calls":[{"name":"replace_file_content","args":{}}]}""" + "\n")

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.WORKING, status)
    }

    @Test
    fun runningOrEmptyPlannerIsNotTerminal() {
        val file = File(tempDir, "planner.jsonl")
        for (line in listOf(
            """{"type":"PLANNER_RESPONSE","status":"RUNNING","content":"thinking"}""",
            """{"type":"PLANNER_RESPONSE","status":"DONE","content":""}"""
        )) {
            file.writeText(line)
            assertEquals(SessionTurnStatus.WORKING, TranscriptTailScanner.scanStatus(file))
        }
    }

    @Test
    fun malformedOrTruncatedToolFieldsCannotDeclareCompletion() {
        val file = File(tempDir, "truncated.jsonl")
        for (tools in listOf(""""tool_calls":{}""", """"tool_calls":[],"truncated_fields":["tool_calls"]""")) {
            file.writeText("""{"type":"PLANNER_RESPONSE","status":"DONE","content":"sample",$tools}""")
            assertEquals(SessionTurnStatus.UNKNOWN, TranscriptTailScanner.scanStatus(file))
        }
    }

    @Test
    fun partialLastLineDoesNotReturnPreviousFinal() {
        val file = File(tempDir, "partial.jsonl")
        file.writeText("""{"type":"PLANNER_RESPONSE","status":"DONE","content":"old"}""" + "\n" + """{"step_index":2,"content":"""")
        assertEquals(SessionTurnStatus.UNKNOWN, TranscriptTailScanner.scanStatus(file))
    }

    @Test
    fun finalBeyondReadLimitAndRawErrorRemainUnknown() {
        val file = File(tempDir, "large-final.jsonl")
        val content = "a".repeat(5 * 1024 * 1024)
        file.writeText("""{"type":"PLANNER_RESPONSE","status":"DONE","content":"$content"}""" + "\n")
        assertEquals(SessionTurnStatus.UNKNOWN, TranscriptTailScanner.scanStatus(file))
        assertEquals(SessionTurnStatus.UNKNOWN,
            TranscriptTailScanner.scanStatusFromRawTailHeuristic("""{"type":"ERROR_MESSAGE","status":"ERROR"""))
    }

    @Test
    fun unavailableSourceIsDistinguishedFromIncompleteContent() {
        val file = File(tempDir, "source.jsonl")
        assertFalse(TranscriptTailScanner.scanObservation(file).sourceAvailable)
        file.writeText("""{"step_index":1,"content":"""")
        assertTrue(TranscriptTailScanner.scanObservation(file).sourceAvailable)
        try {
            org.junit.Assume.assumeTrue(file.setReadable(false, false))
            org.junit.Assume.assumeFalse("文件系统未撤销读取权限", file.canRead())
            assertFalse(TranscriptTailScanner.scanObservation(file).sourceAvailable)
        } finally {
            file.setReadable(true, true)
        }
    }

    @Test
    fun oversizedRecordRetainsStepAndTimestamp() {
        val file = File(tempDir, "large-metadata.jsonl")
        val output = "x".repeat(400 * 1024)
        for ((type, expected) in listOf("RUN_COMMAND" to SessionTurnStatus.WORKING, "PLANNER_RESPONSE" to SessionTurnStatus.COMPLETED)) {
            file.writeText("""{"step_index":42,"created_at":"1970-01-01T00:00:02Z","type":"$type","status":"DONE","content":"$output"}""" + "\n")
            val observation = TranscriptTailScanner.scanObservation(file)
            assertEquals(expected, observation.status)
            assertEquals(42L, observation.stepIndex)
            assertEquals(2000L, observation.createdAtMillis)
        }
    }

    @Test
    fun lastRecordPreservesUtf8MetadataAcrossBlocksAndTrailingBlankLines() {
        val file = File(tempDir, "utf8-tail.jsonl")
        val content = "中文🙂".repeat(10000)
        val record = """{"step_index":42,"created_at":"1970-01-01T00:00:02Z","type":"PLANNER_RESPONSE","status":"DONE","content":"$content"}"""
        file.writeText("""{"type":"USER_INPUT"}""" + "\r\n" + record + "\r\n \t\r\n\r\n")
        val observation = TranscriptTailScanner.scanObservation(file)
        assertEquals(SessionTurnStatus.COMPLETED, observation.status)
        assertEquals(42L, observation.stepIndex)
        assertEquals(2000L, observation.createdAtMillis)
    }

    @Test
    fun latestRecordAroundBlockBoundariesKeepsPartialWritesUnknown() {
        val file = File(tempDir, "boundary-tail.jsonl")
        for (length in listOf(8191, 8192, 8193, 131071, 131072, 131073)) {
            val record = """{"step_index":42,"type":"PLANNER_RESPONSE","status":"DONE","content":"${"x".repeat(length)}"}"""
            val previous = """{"type":"PLANNER_RESPONSE","status":"DONE","content":"old"}""" + "\n"
            file.writeText(previous + record + "\n")
            assertEquals(42L, TranscriptTailScanner.scanObservation(file).stepIndex)
            file.writeText(previous + record.dropLast(1))
            assertEquals(SessionTurnStatus.UNKNOWN, TranscriptTailScanner.scanStatus(file))
        }
    }

    @Test
    fun observationIncludesActualStepAndTimestamp() {
        val file = File(tempDir, "metadata.jsonl")
        file.writeText("""{"step_index":42,"created_at":"1970-01-01T00:00:02Z","type":"USER_INPUT","status":"DONE"}""")
        val observation = TranscriptTailScanner.scanObservation(file)
        assertEquals(42L, observation.stepIndex)
        assertEquals(2000L, observation.createdAtMillis)
        assertEquals(SessionTurnStatus.WORKING, observation.status)
    }

    @Test
    fun testCancelledAndAbortedSessionTurns() {
        val file = File(tempDir, "cancelled.jsonl")
        for (statusValue in listOf("CANCELLED", "CANCELED", "ABORTED", "INTERRUPTED", "STOPPED")) {
            file.writeText(
                """
                {"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"任务"}
                {"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"$statusValue","content":"已取消"}
                """.trimIndent() + "\n"
            )
            val status = TranscriptTailScanner.scanStatus(file)
            assertEquals(SessionTurnStatus.ERROR_OR_ABORT, status, "状态 $statusValue 必须被识别为 ERROR_OR_ABORT")
        }
    }

    @Test
    fun testFollowUpGraceMillisAssessment() {
        val file = File(tempDir, "grace.jsonl")

        // 1. 工具结果回填：60s grace
        file.writeText("""{"step_index":1,"type":"GENERIC","status":"DONE","content":"output"}""" + "\n")
        assertEquals(60_000L, TranscriptTailScanner.scanObservation(file).followUpGraceMillis)

        // 2. 模型发起 tool_calls：120s grace
        file.writeText("""{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"view"}]}""" + "\n")
        assertEquals(120_000L, TranscriptTailScanner.scanObservation(file).followUpGraceMillis)

        // 3. 用户输入：300s grace
        file.writeText("""{"step_index":3,"type":"USER_INPUT","status":"DONE","content":"hello"}""" + "\n")
        assertEquals(300_000L, TranscriptTailScanner.scanObservation(file).followUpGraceMillis)

        // 4. 完成回合：null (已终态，不参与超时降级)
        file.writeText("""{"step_index":4,"type":"PLANNER_RESPONSE","status":"DONE","content":"done!"}""" + "\n")
        assertNull(TranscriptTailScanner.scanObservation(file).followUpGraceMillis)

        // 5. 错误/中止：null
        file.writeText("""{"step_index":5,"type":"ERROR_MESSAGE","status":"DONE","content":"error"}""" + "\n")
        assertNull(TranscriptTailScanner.scanObservation(file).followUpGraceMillis)
    }
}

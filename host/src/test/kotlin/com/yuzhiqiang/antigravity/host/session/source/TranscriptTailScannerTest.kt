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
        for (i in 1..80) {
            sb.append("""{"step_index":$i,"source":"MODEL","type":"GENERIC","status":"DONE","content":"$dummyPayload"}""").append("\n")
        }
        sb.append("""{"step_index":81,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"任务全部完成！"}""").append("\n")
        file.writeText(sb.toString())

        assertTrue(file.length() > 64 * 1024L)
        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.COMPLETED, status)
    }

    @Test
    fun testOversizedSingleLineWithHeuristicFallback() {
        val file = File(tempDir, "oversized_line_transcript.jsonl")
        // 构造一个单行超过 200KB 的超长工具输出
        val massiveOutput = "a".repeat(200 * 1024)
        file.writeText("""{"step_index":1,"source":"MODEL","type":"RUN_COMMAND","status":"DONE","content":"$massiveOutput"}""" + "\n")

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.WORKING, status)
    }

    @Test
    fun testPlannerResponseWithToolCallsHeuristicFallback() {
        val file = File(tempDir, "oversized_planner_transcript.jsonl")
        val massiveThinking = "b".repeat(150 * 1024)
        file.writeText("""{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","thinking":"$massiveThinking","tool_calls":[{"name":"replace_file_content","args":{}}]}""" + "\n")

        val status = TranscriptTailScanner.scanStatus(file)
        assertEquals(SessionTurnStatus.WORKING, status)
    }
}

package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import java.io.File
import kotlin.test.*

class DefaultSessionActivityProbeTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setup() {
        tempDir = File(System.getProperty("java.io.tmpdir"), "session_probe_test_${System.currentTimeMillis()}_${(0..9999).random()}")
        tempDir.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testProbeFromIdePath() {
        val probe = DefaultSessionActivityProbe(
            userHomeDirProvider = { tempDir }
        )

        val sessionId = "test-session-ide-123"
        val ideLogFile = File(tempDir, ".gemini/antigravity-ide/brain/$sessionId/.system_generated/logs/transcript.jsonl")
        ideLogFile.parentFile.mkdirs()
        ideLogFile.writeText("""{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"command","args":{}}]}""" + "\n")

        val status = probe.probeSessionStatus(sessionId)
        assertEquals(SessionTurnStatus.WORKING, status)
    }

    @Test
    fun testProbeFromCliPath() {
        val probe = DefaultSessionActivityProbe(
            userHomeDirProvider = { tempDir }
        )

        val sessionId = "test-session-cli-456"
        val cliLogFile = File(tempDir, ".gemini/antigravity-cli/brain/$sessionId/transcript.jsonl")
        cliLogFile.parentFile.mkdirs()
        cliLogFile.writeText("""{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"完成"}""" + "\n")

        val status = probe.probeSessionStatus(sessionId)
        assertEquals(SessionTurnStatus.COMPLETED, status)
    }

    @Test
    fun testProbeFromTranscriptFull() {
        val probe = DefaultSessionActivityProbe(
            userHomeDirProvider = { tempDir }
        )

        val sessionId = "test-session-full-789"
        val fullLogFile = File(tempDir, ".gemini/antigravity/brain/$sessionId/.system_generated/logs/transcript_full.jsonl")
        fullLogFile.parentFile.mkdirs()
        fullLogFile.writeText("""{"step_index":1,"source":"MODEL","type":"RUN_COMMAND","status":"DONE","content":"output"}""" + "\n")

        val status = probe.probeSessionStatus(sessionId)
        assertEquals(SessionTurnStatus.WORKING, status)
    }
}

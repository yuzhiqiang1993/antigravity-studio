package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import java.io.File
import java.time.Instant
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.*
import kotlin.test.*

@OptIn(ExperimentalCoroutinesApi::class)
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

    private var fileVersion = 0L
    private fun transcript(sid: String = "s") = File(tempDir, ".gemini/antigravity/brain/$sid/transcript.jsonl")
    private fun write(file: File, step: Int, status: String = "RUNNING", time: Long? = 1500, type: String = "PLANNER_RESPONSE") {
        file.parentFile.mkdirs()
        val timestamp = time?.let { ",\"created_at\":\"${Instant.ofEpochMilli(it)}\"" }.orEmpty()
        file.writeText("""{"step_index":$step,"type":"$type","status":"$status","content":"sample"$timestamp}""" + "\n")
        file.setLastModified(++fileVersion * 1000)
    }

    @Test
    fun oldFinalIsIgnoredAndCurrentRecordWrittenBeforeFirstPollIsAccepted() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        write(file, 1, "DONE", 500)
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        assertTrue(states.isEmpty())
        write(file, 2)
        advanceTimeBy(601.milliseconds)
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        write(file, 3, "DONE", 2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.COMPLETED, states.last())

        val late = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val finalStates = mutableListOf<SessionTurnStatus>()
        late.watchSession("s", 1000, finalStates::add)
        runCurrent()
        assertEquals(listOf(SessionTurnStatus.COMPLETED), finalStates)
        late.close()
        probe.close()
    }

    @Test
    fun stepAdvanceIsAcceptedEvenWhenCreatedBeforeProxyEntry() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        write(file, 10, "DONE", 500)
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        assertTrue(states.isEmpty())
        file.appendText("""{"step_index":11,"created_at":"${Instant.ofEpochMilli(900)}","type":"USER_INPUT","status":"DONE"}""" + "\n")
        file.setLastModified(++fileVersion * 1000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, states.lastOrNull())
        file.appendText("""{"step_index":12,"created_at":"${Instant.ofEpochMilli(950)}","type":"PLANNER_RESPONSE","status":"DONE","content":"sample"}""" + "\n")
        file.setLastModified(++fileVersion * 1000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.COMPLETED, states.last())
        probe.close()
    }

    @Test
    fun oversizedToolRecordRestoresWorkingAfterSourceLoss() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        write(file, 1, type = "RUN_COMMAND")
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        assertEquals(SessionTurnStatus.WORKING, states.last())
        file.delete()
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.UNKNOWN, states.last())
        val output = "x".repeat(400 * 1024)
        file.writeText("""{"step_index":2,"created_at":"1970-01-01T00:00:02Z","type":"RUN_COMMAND","status":"DONE","content":"$output"}""" + "\n")
        file.setLastModified(++fileVersion * 1000)
        assertEquals(SessionTurnStatus.WORKING, probe.probeSessionStatus("s"))
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, states.last())
        write(file, 3, "DONE", 2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.COMPLETED, states.last())
        probe.close()
    }

    @Test
    fun unchangedWorkingDoesNotExpireAtAnyFormerDeadline() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        write(transcript(), 1)
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        advanceTimeBy((15 * 60_000L).milliseconds)
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        probe.close()
    }

    @Test
    fun initiallyMissingFileDoesNotDiscardToolEvidenceButLossAndRecoveryAreReported() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        advanceTimeBy(5.seconds)
        assertTrue(states.isEmpty())
        val file = transcript()
        write(file, 1)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, states.last())
        file.delete()
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.UNKNOWN, states.last())
        write(file, 2, time = 2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, states.last())
        probe.close()
    }

    @Test
    fun replacementWithOldFinalAndPartialWritesCannotEndCurrentTurn() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        write(file, 10)
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        file.appendText("""{"step_index":11,"type":"PLANNER_RESPONSE","status":"DONE"""")
        file.setLastModified(++fileVersion * 1000)
        advanceTimeBy(601.milliseconds)
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        file.delete()
        write(file, 1, "DONE", 500)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.UNKNOWN, states.last())
        assertFalse(SessionTurnStatus.COMPLETED in states)
        write(file, 2, time = 2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, states.last())
        probe.close()
    }

    @Test
    fun recordsWithoutTimestampRequireStepAdvanceAndStepRollbackRebuildsBaseline() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        write(file, 10, "DONE", null)
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        assertTrue(states.isEmpty())
        write(file, 11, time = null)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, states.last())
        write(file, 1, "DONE", null)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.UNKNOWN, states.last())
        write(file, 2, "DONE", null)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.COMPLETED, states.last())
        probe.close()
    }

    @Test
    fun capacityEvictionReportsUnknownAndOldHandleCannotRemoveReplacementWatch() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope, maxTrackedSessions = 1)
        val oldStates = mutableListOf<SessionTurnStatus>()
        val newStates = mutableListOf<SessionTurnStatus>()
        val handle = probe.watchSession("s", 1000, oldStates::add)
        val replacement = probe.watchSession("s", 1000, newStates::add)
        handle.close()
        write(transcript(), 1)
        runCurrent()
        assertEquals(listOf(SessionTurnStatus.WORKING), newStates)
        probe.watchSession("s2", 1000) {}
        assertEquals(SessionTurnStatus.UNKNOWN, newStates.last())
        replacement.close()
        probe.watchSession("s", 1000, newStates::add)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.WORKING, newStates.last())
        probe.close()
        assertFailsWith<IllegalStateException> { probe.watchSession("s", 1000) {} }
    }

    @Test
    fun unreadableSourceRecoversEvenWhenItsContentAndModificationTimeNeverChange() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        write(file, 1)
        val modified = file.lastModified()
        probe.watchSession("s", 1000, states::add)
        runCurrent()
        assertEquals(SessionTurnStatus.WORKING, states.last())
        try {
            org.junit.Assume.assumeTrue(file.setReadable(false, false))
            org.junit.Assume.assumeFalse("文件系统未撤销读取权限", file.canRead())
            advanceTimeBy(601.milliseconds)
            assertEquals(SessionTurnStatus.UNKNOWN, states.last())
            assertTrue(file.setReadable(true, true))
            assertEquals(modified, file.lastModified())
            advanceTimeBy(601.milliseconds)
            assertEquals(SessionTurnStatus.WORKING, states.last())
        } finally {
            file.setReadable(true, true)
            probe.close()
        }
    }

    @Test
    fun invalidSessionIdsCannotReadFilesOrEvictValidWatches() = runTest {
        val states = mutableListOf<SessionTurnStatus>()
        var homeReads = 0
        val probe = DefaultSessionActivityProbe({ homeReads++; tempDir }, backgroundScope, maxTrackedSessions = 1)
        val escaped = File(tempDir, ".gemini/antigravity/outside/transcript.jsonl")
        write(escaped, 1, "DONE", 2000)
        val invalidIds = listOf("../outside", "..\\outside", "/outside", "", "s".repeat(65))
        for (sid in invalidIds) {
            assertEquals(SessionTurnStatus.UNKNOWN, probe.probeSessionStatus(sid))
        }
        assertEquals(0, homeReads)
        probe.watchSession("s", 1000, states::add)
        for (sid in invalidIds) {
            assertFailsWith<IllegalArgumentException> { probe.watchSession(sid, 1000) {} }
        }
        write(transcript(), 1)
        runCurrent()
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        probe.close()
    }

    @Test
    fun failingCallbackDoesNotStopOtherSessionObservations() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        write(transcript("broken"), 1)
        write(transcript("healthy"), 1)
        probe.watchSession("broken", 1000) { error("observer failed") }
        probe.watchSession("healthy", 1000, states::add)
        runCurrent()
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        write(transcript("healthy"), 2, "DONE", 2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(SessionTurnStatus.COMPLETED, states.last())
        probe.close()
    }

    @Test
    fun failingEvictionCallbackDoesNotLeakTheReplacementWatch() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope, maxTrackedSessions = 1)
        probe.watchSession("broken", 1000) { error("observer failed") }
        val states = mutableListOf<SessionTurnStatus>()
        write(transcript("healthy"), 1)
        val handle = probe.watchSession("healthy", 1000, states::add)
        runCurrent()
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        handle.close()
        write(transcript("healthy"), 2, "DONE", 2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(listOf(SessionTurnStatus.WORKING), states)
        probe.close()
    }

    @Test
    fun mostRecentlyUpdatedCandidateWins() {
        val old = transcript()
        write(old, 1, "DONE", 500)
        val recent = File(old.parentFile, "transcript_full.jsonl")
        write(recent, 2)
        DefaultSessionActivityProbe({ tempDir }).use { probe ->
            assertEquals(SessionTurnStatus.WORKING, probe.probeSessionStatus("s"))
        }
    }
}

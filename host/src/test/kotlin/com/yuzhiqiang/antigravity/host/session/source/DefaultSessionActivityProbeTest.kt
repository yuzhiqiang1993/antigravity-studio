package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import java.io.File
import org.junit.Rule
import org.junit.rules.TemporaryFolder
import java.time.Instant
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.*
import kotlin.test.*

@OptIn(ExperimentalCoroutinesApi::class)
class DefaultSessionActivityProbeTest {

    @get:Rule
    val folder = TemporaryFolder(File("build").apply { mkdirs() })
    private val tempDir get() = folder.root

    @Test
    fun supportedTranscriptPathsAreDiscovered() {
        for ((sid, path) in mapOf(
            "ide" to ".gemini/antigravity-ide/brain/ide/.system_generated/logs/transcript.jsonl",
            "cli" to ".gemini/antigravity-cli/brain/cli/transcript.jsonl",
            "full" to ".gemini/antigravity/brain/full/.system_generated/logs/transcript_full.jsonl"
        )) {
            write(File(tempDir, path), 1)
            DefaultSessionActivityProbe({ tempDir }).use { probe ->
                assertEquals(SessionTurnStatus.WORKING, probe.probeSessionStatus(sid), path)
            }
        }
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
    fun mostRecentlyUpdatedCandidateWins() {
        val old = transcript()
        write(old, 1, "DONE", 500)
        val recent = File(old.parentFile, "transcript_full.jsonl")
        write(recent, 2)
        DefaultSessionActivityProbe({ tempDir }).use { probe ->
            assertEquals(SessionTurnStatus.WORKING, probe.probeSessionStatus("s"))
        }
    }

    @Test
    fun stagnantSessionExceedingGraceDropsToUnknown() = runTest {
        val probe = DefaultSessionActivityProbe({ tempDir }, backgroundScope)
        val states = mutableListOf<SessionTurnStatus>()
        val file = transcript()
        file.parentFile.mkdirs()
        file.writeText("""{"step_index":1,"type":"GENERIC","status":"DONE","content":"result","created_at":"${Instant.ofEpochMilli(1500)}"}""" + "\n")
        file.setLastModified(1000)

        probe.watchSession("s", 1000, states::add)
        runCurrent()
        assertEquals(listOf(SessionTurnStatus.WORKING), states)

        // 推进 30 秒（未超 60 秒上限），依然是 WORKING
        advanceTimeBy(30.seconds)
        assertEquals(listOf(SessionTurnStatus.WORKING), states)

        // 再推进 35 秒（累计 65 秒，超 60 秒上限），降级为 UNKNOWN
        advanceTimeBy(35.seconds)
        assertEquals(listOf(SessionTurnStatus.WORKING, SessionTurnStatus.UNKNOWN), states)

        // 随后宿主补写新记录，能重新恢复
        file.appendText("""{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"run"}],"created_at":"${Instant.ofEpochMilli(12500)}"}""" + "\n")
        file.setLastModified(2000)
        advanceTimeBy(601.milliseconds)
        assertEquals(listOf(SessionTurnStatus.WORKING, SessionTurnStatus.UNKNOWN, SessionTurnStatus.WORKING), states)

        probe.close()
    }
}

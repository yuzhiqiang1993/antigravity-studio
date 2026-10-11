package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runTest
import kotlin.test.*

@OptIn(ExperimentalCoroutinesApi::class)
class SessionActivityTrackerTest {
    private class Probe : SessionActivityProbe {
        val callbacks = mutableMapOf<String, (SessionTurnStatus) -> Unit>()
        var openCount = 0
        var closeCount = 0
        override fun probeSessionStatus(sessionId: String) = SessionTurnStatus.UNKNOWN
        override fun watchSession(sessionId: String, startedAtMillis: Long, onStatus: (SessionTurnStatus) -> Unit): AutoCloseable {
            callbacks[sessionId] = onStatus
            openCount++
            return AutoCloseable { closeCount++ }
        }
        fun emit(sid: String, status: SessionTurnStatus) = callbacks.getValue(sid)(status)
    }
    private val probe = Probe()
    private val tracker = SessionActivityTracker(probe = { probe })
    private fun start(id: String, account: String? = "a", sid: String? = "s", parent: String? = null,
                      family: String? = "claude", auxiliary: Boolean = false, time: Long = 100) =
        tracker.start(id, account, sid, parent, family, auxiliary, time)
    private fun end(id: String, tool: Boolean = true, complete: Boolean = true, failed: Boolean = false) =
        tracker.finish(id, tool, complete, failed)

    @Test
    fun logExecutionAndAccountActivityShareRoutingToolAndRecoveryEvidence() {
        start("r", account = "old")
        assertTrue(tracker.executionStates.value.getValue("r").requestPending)
        tracker.route("r", "new")
        assertEquals("new", tracker.executionStates.value.getValue("r").accountId)
        assertEquals(setOf("new"), tracker.activeAccounts.value)
        end("r", tool = false, complete = false)
        assertFalse(tracker.executionStates.value.getValue("r").requestPending)
        assertEquals(SessionTurnStatus.WORKING, tracker.executionStates.value.getValue("r").status)
        tracker.tool("r")
        end("r")
        assertEquals(SessionTurnStatus.WORKING, tracker.executionStates.value.getValue("r").status)
        probe.emit("s", SessionTurnStatus.UNKNOWN)
        assertEquals(SessionTurnStatus.UNKNOWN, tracker.executionStates.value.getValue("r").status)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        assertEquals(setOf("new"), tracker.uncertainSessions.value["s"])
        probe.emit("s", SessionTurnStatus.WORKING)
        assertEquals(SessionTurnStatus.WORKING, tracker.executionStates.value.getValue("r").status)
        assertEquals(setOf("new"), tracker.activeAccounts.value)
        probe.emit("s", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.executionStates.value.isEmpty())
        assertTrue(tracker.activeAccounts.value.isEmpty())
        start("reset")
        tracker.reset()
        assertTrue(tracker.executionStates.value.isEmpty())
    }

    @Test
    fun lateToolsHandOffWithoutAnInactiveGapAndDoNotExpire() = runTest {
        start("r")
        val starts = tracker.activeStartTimes.value
        end("r", tool = false, complete = false)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        tracker.tool("r")
        end("r")
        advanceTimeBy((30 * 60_000L).milliseconds)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        assertEquals(starts, tracker.activeStartTimes.value)
        probe.emit("s", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        assertEquals(probe.openCount, probe.closeCount)
    }

    @Test
    fun observationLossBeforeOrAfterHttpEndCannotRecreateWorking() {
        start("early")
        tracker.tool("early")
        tracker.observationEnded("early", lost = true)
        end("early", complete = false)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        assertEquals(setOf("a"), tracker.uncertainSessions.value["s"])
        start("late", sid = "other")
        end("late", complete = false)
        tracker.observationEnded("late", lost = true)
        end("late")
        assertTrue(tracker.activeAccounts.value.isEmpty())
        probe.emit("other", SessionTurnStatus.WORKING)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        probe.emit("other", SessionTurnStatus.ERROR_OR_ABORT)
        assertTrue(tracker.activeAccounts.value.isEmpty())
    }

    @Test
    fun duplicateFinishesDoNotReopenOrCloseAnotherSession() {
        start("one")
        start("two", sid = "s2")
        end("one")
        end("one")
        tracker.observationEnded("one", lost = true)
        probe.emit("s", SessionTurnStatus.COMPLETED)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        assertEquals(setOf("s2"), tracker.activeSessions.value)
        end("two")
        probe.emit("s2", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        assertEquals(2, probe.openCount)
        assertEquals(2, probe.closeCount)
    }

    @Test
    fun parentActivityIsTheUnionOfItsChildren() {
        start("parent", account = "parent-account", sid = "parent")
        start("c1", sid = "c1", parent = "parent")
        start("c2", sid = "c2", parent = "parent")
        probe.emit("parent", SessionTurnStatus.COMPLETED)
        end("parent", tool = false)
        end("c1")
        end("c2")
        probe.emit("c1", SessionTurnStatus.COMPLETED)
        assertEquals(setOf("parent", "c2"), tracker.activeSessions.value)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        probe.emit("c2", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.activeSessions.value.isEmpty())
    }

    @Test
    fun routingAndModelFamiliesPreserveActualConcurrentAccounts() {
        start("claude", account = "old")
        tracker.route("claude", "new")
        end("claude")
        val oldCallback = probe.callbacks.getValue("s")
        start("gemini", account = "gemini", family = "gemini")
        end("gemini")
        assertEquals(setOf("new", "gemini"), tracker.activeAccounts.value)
        start("next-claude", account = "next", time = 200)
        assertEquals(setOf("next", "gemini"), tracker.activeAccounts.value)
        oldCallback(SessionTurnStatus.COMPLETED)
        assertEquals(setOf("next", "gemini"), tracker.activeAccounts.value)
        end("next-claude")
        probe.emit("s", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.activeAccounts.value.isEmpty())
    }

    @Test
    fun auxiliaryAndMissingIdsUseOnlyTheirOwnRequestContribution() {
        start("main")
        end("main")
        start("title", auxiliary = true)
        end("title", tool = false)
        assertEquals(1, probe.openCount)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        start("no-session", account = "b", sid = null)
        end("no-session")
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        start("byok", account = null, sid = "byok")
        end("byok")
        assertEquals(setOf("s", "byok"), tracker.activeSessions.value)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
    }

    @Test
    fun resetInvalidatesOldCallbacksAndObserverFinallyAfterRestart() {
        start("old")
        end("old", complete = false)
        val oldCallback = probe.callbacks.getValue("s")
        tracker.reset()
        start("new", account = "b")
        oldCallback(SessionTurnStatus.COMPLETED)
        tracker.tool("old")
        end("old")
        tracker.observationEnded("old", lost = false)
        assertEquals(setOf("b"), tracker.activeAccounts.value)
        end("new")
        probe.emit("s", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.activeAccounts.value.isEmpty())
    }

    @Test
    fun completeUntooledResponseDoesNotLeaveUncertainSessionOrWatch() {
        start("r")
        end("r", tool = false)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        assertTrue(tracker.uncertainSessions.value.isEmpty())
        assertEquals(probe.openCount, probe.closeCount)
    }

    @Test
    fun initialUnknownDoesNotTurnCompleteUntooledResponseIntoUncertainTask() {
        start("r")
        probe.emit("s", SessionTurnStatus.UNKNOWN)
        end("r", tool = false)
        assertTrue(tracker.uncertainSessions.value.isEmpty())
        assertEquals(probe.openCount, probe.closeCount)
        val unavailable = SessionActivityTracker(probe = { SessionActivityProbe.NO_OP })
        unavailable.start("r", "a", "s", null, null, false, 100)
        unavailable.finish("r", false, true, false)
        assertTrue(unavailable.uncertainSessions.value.isEmpty())
    }

    @Test
    fun lostWorkingObservationIsUnknownAndCanRecover() {
        start("r")
        probe.emit("s", SessionTurnStatus.WORKING)
        probe.emit("s", SessionTurnStatus.UNKNOWN)
        end("r", tool = false)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        assertEquals(setOf("a"), tracker.uncertainSessions.value["s"])
        probe.emit("s", SessionTurnStatus.WORKING)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        probe.emit("s", SessionTurnStatus.UNKNOWN)
        assertTrue(tracker.activeAccounts.value.isEmpty())
        probe.emit("s", SessionTurnStatus.WORKING)
        assertEquals(setOf("a"), tracker.activeAccounts.value)
        probe.emit("s", SessionTurnStatus.COMPLETED)
        assertTrue(tracker.uncertainSessions.value.isEmpty())
    }

    @Test
    fun unavailableProbeCannotKeepMarqueeWorkingForever() {
        val unavailable = SessionActivityTracker(probe = { SessionActivityProbe.NO_OP })
        unavailable.start("r", "a", "s", null, null, false, 100)
        unavailable.finish("r", true, true, false)
        assertTrue(unavailable.activeAccounts.value.isEmpty())
        assertEquals(setOf("a"), unavailable.uncertainSessions.value["s"])
    }

    @Test
    fun uncertainCapacityEvictsOnlyOldUncertainContributions() {
        val bounded = SessionActivityTracker(probe = { probe }, maxUncertainSessions = 2)
        bounded.start("working", "a", "working", null, null, false, 100)
        bounded.finish("working", true, true, false)
        for (i in 1..3) {
            bounded.start("r$i", "a", "s$i", null, null, false, 100)
            bounded.finish("r$i", true, true, true)
        }
        assertEquals(setOf("s2", "s3"), bounded.uncertainSessions.value.keys)
        assertEquals(setOf("working"), bounded.activeSessions.value)
        assertEquals(1, probe.closeCount)
    }

    @Test
    fun executionStatesPreserveModelFamilyForGeminiAndClaude() {
        start("req-gemini", account = "acc-gemini", sid = "s1", family = "gemini")
        start("req-claude", account = "acc-claude", sid = "s2", family = "claude")

        val executions = tracker.executionStates.value
        assertEquals("gemini", executions["req-gemini"]?.modelFamily)
        assertEquals("claude", executions["req-claude"]?.modelFamily)

        // 请求进入 hold 状态后仍然正确保留 modelFamily
        tracker.tool("req-gemini")
        end("req-gemini")
        val heldExecutions = tracker.executionStates.value
        assertEquals("gemini", heldExecutions["req-gemini"]?.modelFamily)
    }

    @Test
    fun heldSessionActivelyExpiresAfterMaxHoldDurationWithoutExternalRequests() = runTest {
        var currentTime = 1_000L
        val timedTracker = SessionActivityTracker(
            probe = { probe },
            scope = backgroundScope,
            timeProvider = { currentTime }
        )
        timedTracker.start("r1", "a1", "s1", null, "claude", false, currentTime)
        timedTracker.tool("r1")
        timedTracker.finish("r1", hasTool = true, observationComplete = true, failed = false)

        assertEquals(SessionTurnStatus.WORKING, timedTracker.executionStates.value["r1"]?.status)
        assertEquals(setOf("a1"), timedTracker.activeAccounts.value)

        // 推进 65 秒（超过 60 秒上限）
        currentTime += 65_000L
        advanceTimeBy(1_500.milliseconds)

        assertTrue(timedTracker.executionStates.value.isEmpty())
        assertTrue(timedTracker.activeAccounts.value.isEmpty())
    }
}

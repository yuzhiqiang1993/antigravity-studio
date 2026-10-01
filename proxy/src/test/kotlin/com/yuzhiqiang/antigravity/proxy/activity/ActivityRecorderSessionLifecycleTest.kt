package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlin.test.*

class ActivityRecorderSessionLifecycleTest {
    private val previousProbe = ActivityRecorder.sessionActivityProbe
    private val previousParent = ActivityRecorder.parentSessionQuery
    private val callbacks = mutableMapOf<String, (SessionTurnStatus) -> Unit>()
    private val persisted = mutableListOf<ActivityLog>()
    private val sink: (ActivityLog) -> Unit = { persisted.add(it) }

    @BeforeTest
    fun setup() {
        ActivityRecorder.resetActiveTracking()
        ActivityRecorder.clear()
        ActivityRecorder.setPersistenceSink(sink)
        ActivityRecorder.parentSessionQuery = ParentSessionQuery { if (it == "child") "parent" else null }
        ActivityRecorder.sessionActivityProbe = object : SessionActivityProbe {
            override fun probeSessionStatus(sessionId: String) = SessionTurnStatus.UNKNOWN
            override fun watchSession(sessionId: String, startedAtMillis: Long, onStatus: (SessionTurnStatus) -> Unit): AutoCloseable {
                callbacks[sessionId] = onStatus
                return AutoCloseable {}
            }
        }
    }

    @AfterTest
    fun cleanup() {
        ActivityRecorder.resetActiveTracking()
        ActivityRecorder.clear()
        ActivityRecorder.clearPersistenceSink(sink)
        ActivityRecorder.sessionActivityProbe = previousProbe
        ActivityRecorder.parentSessionQuery = previousParent
    }

    private fun start(sid: String? = "s", auxiliary: Boolean = false) = ActivityRecorder.startActivity(
        method = "POST", path = "/v1internal:streamGenerateContent", providerName = "official",
        isOfficialPassthrough = true, routedAccountId = "a", sessionId = sid,
        compressionState = if (auxiliary) ContextCompressionState.TITLE_GENERATION else ContextCompressionState.NONE
    )

    @Test
    fun duplicateFinalUpdatesDoNotPersistIdenticalLogsAgain() {
        val id = start()
        ActivityRecorder.finishActivity(id, 200, 100)
        ActivityRecorder.finishActivity(id, 200, 100)
        assertEquals(1, persisted.size)
    }

    @Test
    fun cancelledOldObservationCanFinishStatisticsAfterResetWithoutActivatingAccounts() {
        val old = start()
        ActivityRecorder.resetActiveTracking()
        ActivityRecorder.completeObservation(old, lost = true)
        ActivityRecorder.finishActivity(old, 200, 100, persistToDatabase = false, observationComplete = false)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
        assertTrue(ActivityRecorder.uncertainSessionAccounts.value.isEmpty())
        assertEquals("observation_lost", persisted.single().speedUnmeasurableReason)
    }

    @Test
    fun clearHistoryKeepsInFlightAndToolContributions() {
        val id = start("child")
        ActivityRecorder.clear()
        assertTrue(ActivityRecorder.logs.value.isEmpty())
        assertEquals(setOf("child", "parent"), ActivityRecorder.activeSessionIds.value)
        ActivityRecorder.updateToolCallName(id, "run_command")
        ActivityRecorder.finishActivity(id, 200, 100)
        assertEquals(setOf("a"), ActivityRecorder.activeServingAccountIds.value)
        assertEquals(setOf("child", "parent"), ActivityRecorder.activeSessionIds.value)
        callbacks.getValue("child")(SessionTurnStatus.COMPLETED)
        assertTrue(ActivityRecorder.activeSessionIds.value.isEmpty())
        assertEquals("run_command", persisted.single().toolCallName)
    }

    @Test
    fun delayedDrainKeepsAssociationEvenAfterBothPendingAndFinishedDisplayLogAreEvicted() {
        val id = start()
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false)
        repeat(55) {
            val other = start(sid = null)
            ActivityRecorder.finishActivity(other, 200, 1)
        }
        assertTrue(ActivityRecorder.logs.value.none { it.id == id })
        assertEquals(setOf("a"), ActivityRecorder.activeServingAccountIds.value)
        ActivityRecorder.updateToolCallName(id, "run_command")
        ActivityRecorder.finishActivity(id, 200, 100)
        ActivityRecorder.completeObservation(id, lost = false)
        assertEquals(setOf("a"), ActivityRecorder.activeServingAccountIds.value)
        assertEquals("run_command", persisted.single { it.id == id }.toolCallName)
        callbacks.getValue("s")(SessionTurnStatus.COMPLETED)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
    }

    @Test
    fun observationCancellationClosesPendingContributionAndPersistsFallbackOnce() {
        val id = start()
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false)
        ActivityRecorder.completeObservation(id, lost = true)
        ActivityRecorder.completeObservation(id, lost = true)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
        assertEquals(setOf("a"), ActivityRecorder.uncertainSessionAccounts.value["s"])
        assertEquals("observation_lost", persisted.single().speedUnmeasurableReason)
    }

    @Test
    fun observerCancelledBeforeNetworkFinallyDoesNotLeavePending() {
        val id = start()
        ActivityRecorder.completeObservation(id, lost = true)
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
        assertEquals(1, persisted.size)
    }

    @Test
    fun titleGenerationCannotEndMainWorkingOrResetItsObservation() {
        val id = start()
        ActivityRecorder.updateToolCallName(id, "run_command")
        ActivityRecorder.finishActivity(id, 200, 100)
        val callback = callbacks.getValue("s")
        val title = start(auxiliary = true)
        ActivityRecorder.finishActivity(title, 200, 100)
        assertSame(callback, callbacks.getValue("s"))
        assertEquals(setOf("a"), ActivityRecorder.activeServingAccountIds.value)
        callback(SessionTurnStatus.COMPLETED)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
    }
}

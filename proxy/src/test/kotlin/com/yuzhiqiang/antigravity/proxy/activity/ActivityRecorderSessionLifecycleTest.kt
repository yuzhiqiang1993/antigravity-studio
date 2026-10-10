package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.ActivityToolCall
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import kotlinx.coroutines.runBlocking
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

    private fun pendingPerformanceIds(): Set<*> {
        val field = ActivityRecorder.javaClass.getDeclaredField("pendingPerformanceLogs").apply { isAccessible = true }
        return (field.get(ActivityRecorder) as Map<*, *>).keys.toSet()
    }

    @Test
    fun retryClearsUndeliveredToolsAndDoesNotLeaveSessionWorkingAfterTextResponse() {
        val id = start()
        ActivityRecorder.beginStreamAttempt(id)
        ActivityRecorder.updateToolCallName(id, "run_command")
        ActivityRecorder.updateToolProgress(id, ActivityToolCall(0, 0, "discarded", "run_command"))
        ActivityRecorder.updateRequestPhase(id, ActivityRequestPhase.RETRYING)
        ActivityRecorder.beginStreamAttempt(id, afterTools = true)
        val retried = ActivityRecorder.logs.value.single()
        assertEquals(ActivityRequestPhase.WAITING_MODEL, retried.requestPhase)
        assertNull(retried.toolCallName)
        assertTrue(retried.toolCalls.isEmpty())
        ActivityRecorder.finishActivity(id, 200, 100)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
        assertTrue(persisted.single().toolCalls.isEmpty())
    }

    @Test
    fun parallelSameNameToolsKeepIdentityAndDeliveryThroughPersistence() {
        val id = start()
        ActivityRecorder.beginStreamAttempt(id)
        ActivityRecorder.updateToolProgress(id, ActivityToolCall(0, 0, "first", "run_command"))
        ActivityRecorder.updateToolProgress(id, ActivityToolCall(0, 1, "second", "run_command"))
        ActivityRecorder.updateToolProgress(id, ActivityToolCall(0, 1, deliveredAtMillis = 1234L))
        ActivityRecorder.updateToolProgress(id, ActivityToolCall(0, 1))
        ActivityRecorder.finishActivity(id, 200, 100)
        val calls = persisted.single().toolCalls
        assertEquals(listOf("first", "second"), calls.map { it.id })
        assertEquals(listOf("run_command", "run_command"), calls.map { it.name })
        assertNull(calls.first().deliveredAtMillis)
        assertEquals(1234L, calls.last().deliveredAtMillis)
    }

    @Test
    fun runtimeExecutionSurvivesDisplayEvictionAndClearUntilToolCompletes() {
        val id = start()
        assertEquals(ActivityRecorder.logs.value.single().isPending, ActivityRecorder.executionStates.value.getValue(id).requestPending)
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false)
        assertEquals(ActivityRecorder.logs.value.single().isPending, ActivityRecorder.executionStates.value.getValue(id).requestPending)
        ActivityRecorder.updateToolCallName(id, "run_command")
        ActivityRecorder.finishActivity(id, 200, 100)
        assertEquals(ActivityRecorder.logs.value.single().routedAccountId, ActivityRecorder.executionStates.value.getValue(id).accountId)
        assertEquals(SessionTurnStatus.WORKING, ActivityRecorder.executionStates.value.getValue(id).status)
        repeat(ActivityRecorder.MAX_LOGS + 1) {
            val other = start(sid = null)
            ActivityRecorder.finishActivity(other, 200, 1)
        }
        assertTrue(ActivityRecorder.logs.value.none { it.id == id })
        ActivityRecorder.clear()
        assertEquals(setOf(id), ActivityRecorder.executionStates.value.keys)
        assertEquals(setOf("a"), ActivityRecorder.activeServingAccountIds.value)
        callbacks.getValue("s")(SessionTurnStatus.COMPLETED)
        assertTrue(ActivityRecorder.executionStates.value.isEmpty())
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
    }

    @Test
    fun toolOnlyObservationDoesNotLeavePerformancePlaceholder() {
        val id = start()
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false,
            speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
        ActivityRecorder.finishActivity(id, 200, 100, toolCallName = "run_command",
            speedUnmeasurableReason = SpeedUnmeasurableReason.INSUFFICIENT_TOKENS)
        ActivityRecorder.completeObservation(id, lost = false)
        assertFalse(id in pendingPerformanceIds())
        assertEquals(SpeedUnmeasurableReason.INSUFFICIENT_TOKENS, persisted.single().speedUnmeasurableReason)
    }

    @Test
    fun cancelledObservationDoesNotLeavePerformancePlaceholderBeforeOrAfterHttpEnd() {
        for (cancelFirst in listOf(false, true)) {
            val id = start()
            if (cancelFirst) ActivityRecorder.completeObservation(id, lost = true)
            ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false,
                speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
            if (!cancelFirst) ActivityRecorder.completeObservation(id, lost = true)
            assertFalse(id in pendingPerformanceIds())
            assertEquals(SpeedUnmeasurableReason.OBSERVATION_LOST, persisted.last().speedUnmeasurableReason)
        }
    }

    @Test
    fun realPerformanceTaskKeepsRecordAfterObserverEndAndHistoryClear() = runBlocking<Unit> {
        val id = start()
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false, observationComplete = false,
            speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
        assertFalse(id in pendingPerformanceIds())
        ActivityRecorder.finishActivity(id, 200, 100, persistToDatabase = false,
            speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
        ActivityRecorder.completeObservation(id, lost = false)
        ActivityRecorder.clear()
        assertTrue(id in pendingPerformanceIds())
        val text = PerformanceTextBuffer().apply { append("A complete response for performance statistics.") }
        ActivityRecorder.completePerformanceAsync(id, text, null)
        ActivityStatisticsWorker.flush()
        assertFalse(id in pendingPerformanceIds())
        assertEquals(id, persisted.single().id)
        assertNotNull(persisted.single().performanceOutputTokens)
    }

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

    @Test
    fun cancelledSessionImmediatelyClearsActiveServing() {
        val id = start()
        assertEquals(setOf("a"), ActivityRecorder.activeServingAccountIds.value)
        // 用户手动取消，抛出 499 状态码
        ActivityRecorder.finishActivity(
            ActivityFinishParams(
                id = id,
                statusCode = 499,
                durationMs = 100,
                errorMessage = "请求已取消或连接已关闭",
                errorSource = "REQUEST_CANCELLED",
                sessionId = "s",
                routedAccountId = "a"
            )
        )
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty(), "手动取消后活跃账号必须立即清空，严禁残留为使用中")
    }
}

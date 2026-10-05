package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import java.util.concurrent.Executors
import kotlin.test.*

class ActivityRequestSnapshotTest {
    @BeforeTest fun reset() { ActivityRecorder.resetActiveTracking(); ActivityRecorder.clear() }
    @AfterTest fun cleanup() { ActivityRecorder.resetActiveTracking(); ActivityRecorder.clear() }

    private fun start(index: Int = 0) = ActivityRecorder.startActivity(method = "POST", path = "/v1/chat/completions",
        providerName = "test", isOfficialPassthrough = false, sessionId = "session-$index")

    @Test fun requestSnapshotPreservesEvictedPendingDeliveryAndRoutingUpdates() {
        val ids = (0 until 80).map(::start)
        assertEquals(50, ActivityRecorder.logs.value.size)
        assertEquals(80, ActivityRecorder.requestLogs.value.size)
        val evicted = ids.first()
        ActivityRecorder.updateClientSource(evicted, "VS Code")
        ActivityRecorder.updateRoutedAccount(evicted, "relay", "relay@example.com", true)
        ActivityRecorder.updateFirstToken(evicted, 0L)
        val updated = ActivityRecorder.requestLogs.value.single { it.id == evicted }
        assertEquals("VS Code", updated.clientSource)
        assertEquals("relay@example.com", updated.routedAccountEmail)
        assertEquals(0L, updated.firstTokenMs)
        ActivityRecorder.finishActivity(evicted, 200, 50L)
        val done = ActivityRecorder.requestLogs.value.single { it.id == evicted }
        assertFalse(done.isPending)
        assertEquals(200, done.statusCode)
        assertEquals(0L, done.firstTokenMs)
        assertEquals(79, ActivityRecorder.requestLogs.value.count { it.isPending })
    }

    @Test fun clearingDisplayPreservesPendingButResetRemovesNetworkFacts() {
        val id = start()
        ActivityRecorder.clear()
        assertTrue(ActivityRecorder.logs.value.isEmpty())
        assertEquals(id, ActivityRecorder.requestLogs.value.single().id)
        ActivityRecorder.resetActiveTracking()
        assertTrue(ActivityRecorder.requestLogs.value.isEmpty())
        ActivityRecorder.updateFirstText(id, 1L)
        ActivityRecorder.finishActivity(id, 200, 1L)
        assertTrue(ActivityRecorder.requestLogs.value.isEmpty())
    }

    @Test fun completionAndLateObservationRemainAssociatedWithOriginalRequest() {
        val old = start()
        val next = start()
        val executor = Executors.newFixedThreadPool(3)
        try {
            val tasks = listOf(
                executor.submit { ActivityRecorder.finishActivity(old, 499, 50L, errorMessage = "cancelled") },
                executor.submit { ActivityRecorder.updateClientSource(old, "Zed") },
                executor.submit { ActivityRecorder.updateFirstText(old, 1L) })
            tasks.forEach { it.get() }
            val done = ActivityRecorder.requestLogs.value.single { it.id == old }
            assertFalse(done.isPending)
            assertEquals(499, done.statusCode)
            assertEquals("Zed", done.clientSource)
            assertEquals(1L, done.firstTextMs)
            val pending = ActivityRecorder.requestLogs.value.single { it.id == next }
            assertTrue(pending.isPending)
            assertNull(pending.firstTextMs)
            assertNull(pending.clientSource)
        } finally { executor.shutdownNow() }
    }

    @Test fun observationWaitingDoesNotKeepFinishedHttpRequestPending() {
        val id = start()
        ActivityRecorder.updateRequestPhase(id, ActivityRequestPhase.RECEIVING_RESPONSE)
        ActivityRecorder.finishActivity(id, 200, 20L, observationComplete = false, persistToDatabase = false)
        assertFalse(ActivityRecorder.requestLogs.value.single().isPending)
        ActivityRecorder.finishActivity(id, 200, 20L, observationComplete = true)
        assertFalse(ActivityRecorder.requestLogs.value.single().isPending)
    }

    @Test fun explicitCachePruningRemovesSnapshotWithoutInventingSuccess() {
        val id = start()
        ActivityRecorder.pruneInFlightCaches(System.currentTimeMillis() + 900_000L)
        assertTrue(ActivityRecorder.requestLogs.value.none { it.id == id })
        assertTrue(ActivityRecorder.logs.value.single().isPending)
    }
}

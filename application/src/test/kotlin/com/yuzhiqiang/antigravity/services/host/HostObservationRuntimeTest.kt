package com.yuzhiqiang.antigravity.services.host

import com.yuzhiqiang.antigravity.domain.model.host.HostEvent
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlin.test.*

class HostObservationRuntimeTest {
    private class Fixture {
        val events = MutableSharedFlow<HostEvent>(extraBufferCapacity = 8)
        val next = Channel<Unit>(Channel.UNLIMITED)
        val calls = mutableListOf<String>()
        var start: () -> Unit = {}
        var stop: () -> Unit = {}
        var sync: suspend () -> Unit = {}
        var onProcessExited: () -> Unit = {}
        val runtime = HostObservationRuntime(
            events = events,
            startWatchers = { calls += "start"; start() },
            stopWatchers = { calls += "stop"; stop() },
            syncAccounts = { calls += "sync"; sync() },
            refreshActiveAccounts = { calls += "quota" },
            onHostProcessExited = { onProcessExited() },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { calls += "wait:$it"; next.receive() }
        )
    }

    private fun withFixture(test: suspend CoroutineScope.(Fixture) -> Unit) = runBlocking {
        val fixture = Fixture()
        try { withTimeout(5.seconds) { test(fixture) } }
        finally { fixture.runtime.closeAndJoin() }
    }

    @Test
    fun constructionIsIdleAndWatchingStartsOnlyOnce() = withFixture { f ->
        assertTrue(f.calls.isEmpty())
        f.runtime.startWatching()
        f.runtime.startWatching()
        assertEquals(listOf("start"), f.calls)
        assertEquals(1, f.events.subscriptionCount.value)
        f.runtime.closeAndJoin()
        f.runtime.closeAndJoin()
        assertEquals(listOf("start", "stop"), f.calls)
        assertEquals(0, f.events.subscriptionCount.value)
    }

    @Test
    fun subscriptionIsReadyBeforeWatchersCanEmit() = withFixture { f ->
        f.start = { assertTrue(f.events.tryEmit(HostEvent.ProcessExited("test", 42))) }
        f.runtime.startWatching()
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
        assertEquals(listOf("start"), f.calls)
    }

    @Test
    fun fileChangesOnlySyncAccountsAndProcessExitOnlyRefreshesStatus() = withFixture { f ->
        f.runtime.startWatching()
        f.events.emit(HostEvent.FileModified("/test", "state.vscdb"))
        assertEquals(listOf("start", "sync"), f.calls)
        assertEquals(0L, f.runtime.statusRefreshRevision.value)
        f.events.emit(HostEvent.ProcessExited("test", 42))
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
        assertEquals(listOf("start", "sync"), f.calls)
    }

    @Test
    fun processExitTriggersOnHostProcessExitedCallback() = withFixture { f ->
        var exitedCalled = false
        f.onProcessExited = { exitedCalled = true }
        f.runtime.startWatching()
        f.events.emit(HostEvent.ProcessExited("test", 42))
        assertTrue(exitedCalled)
    }

    @Test
    fun slowAccountScanDoesNotBlockProcessEvents() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.sync = { release.await() }
        f.runtime.startWatching()
        f.events.emit(HostEvent.FileModified("/test", "state.vscdb"))
        f.events.emit(HostEvent.ProcessExited("test", 42))
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
        release.complete(Unit)
    }

    @Test
    fun heartbeatStartsOnceAndKeepsThirtySecondInterval() = withFixture { f ->
        f.runtime.startPolling()
        f.runtime.startPolling()
        assertEquals(listOf("sync", "wait:30000"), f.calls)
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
        f.next.send(Unit)
        assertEquals(listOf("sync", "wait:30000", "sync", "wait:30000"), f.calls)
        assertEquals(2L, f.runtime.statusRefreshRevision.value)
    }

    @Test
    fun focusSyncsBeforeRequestingStatusAndQuotaRefresh() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.sync = { release.await() }
        val focus = f.runtime.onWindowFocusGained()
        assertEquals(listOf("sync"), f.calls)
        assertEquals(0L, f.runtime.statusRefreshRevision.value)
        release.complete(Unit)
        focus.join()
        assertEquals(listOf("sync", "quota"), f.calls)
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
    }

    @Test
    fun failedHeartbeatDoesNotStopNextScan() = withFixture { f ->
        f.sync = { error("test failure") }
        f.runtime.startPolling()
        assertEquals(0L, f.runtime.statusRefreshRevision.value)
        f.sync = {}
        f.next.send(Unit)
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
        assertEquals(2, f.calls.count { it == "sync" })
    }

    @Test
    fun failedWatcherStartCleansUpAndCanRetryWithoutDuplicateSubscriptions() = withFixture { f ->
        f.start = { error("start failed") }
        assertFailsWith<IllegalStateException> { f.runtime.startWatching() }
        assertEquals(listOf("start", "stop"), f.calls)
        assertEquals(0, f.events.subscriptionCount.value)
        f.start = {}
        f.runtime.startWatching()
        f.events.emit(HostEvent.ProcessExited("test", 42))
        assertEquals(1L, f.runtime.statusRefreshRevision.value)
        assertEquals(1, f.events.subscriptionCount.value)
    }

    @Test
    fun closeBeforeStartPreventsAllNewWork() = withFixture { f ->
        f.runtime.closeAndJoin()
        f.runtime.startWatching()
        f.runtime.startPolling()
        val focus = f.runtime.onWindowFocusGained()
        focus.join()
        assertTrue(focus.isCancelled)
        assertTrue(f.calls.isEmpty())
    }

    @Test
    fun closeWaitsForInFlightWorkAndSuppressesLateRefresh() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.sync = { withContext(NonCancellable) { release.await() } }
        f.runtime.startWatching()
        val focus = f.runtime.onWindowFocusGained()
        val close = launch(start = CoroutineStart.UNDISPATCHED) { f.runtime.closeAndJoin() }
        assertFalse(close.isCompleted)
        assertEquals(listOf("start", "sync", "stop"), f.calls)
        release.complete(Unit)
        close.join()
        assertTrue(focus.isCancelled)
        assertEquals(0L, f.runtime.statusRefreshRevision.value)
        assertFalse("quota" in f.calls)
    }

    @Test
    fun stopFailureStillCancelsSubscriptionsAndPolling() = withFixture { f ->
        f.runtime.startWatching()
        f.runtime.startPolling()
        f.stop = { error("stop failed") }
        assertFailsWith<IllegalStateException> { f.runtime.closeAndJoin() }
        assertEquals(0, f.events.subscriptionCount.value)
        val revision = f.runtime.statusRefreshRevision.value
        f.next.send(Unit)
        assertEquals(revision, f.runtime.statusRefreshRevision.value)
        f.runtime.closeAndJoin()
        assertEquals(1, f.calls.count { it == "stop" })
    }

    @Test
    fun refreshHostStatusWithInjectedServicePublishesToFlows() = runBlocking {
        val fakeHostService = com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService()
        val ideStatus = com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService.status("ide", active = true, running = true)
        val appStatus = com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService.status("app", active = false, running = true)
        fakeHostService.inspectAllHosts = { _ ->
            com.yuzhiqiang.antigravity.domain.model.host.HostInspectionResult(
                ideStatus = ideStatus,
                appStatus = appStatus,
                cliStatus = com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService.status("cli"),
                extensionStatus = com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService.status("extension")
            )
        }
        val runtime = HostObservationRuntime(
            events = kotlinx.coroutines.flow.emptyFlow(),
            startWatchers = {},
            stopWatchers = {},
            syncAccounts = {},
            refreshActiveAccounts = {},
            hostService = fakeHostService,
            dispatcher = Dispatchers.Unconfined
        )
        try {
            assertFalse(runtime.ideStatus.value.isRunning)
            runtime.refreshHostStatus(8045)
            assertTrue(runtime.ideStatus.value.isRunning)
            assertTrue(runtime.ideStatus.value.isProxyActive)
            assertTrue(runtime.appStatus.value.isRunning)
            assertFalse(runtime.appStatus.value.isProxyActive)
            assertEquals(1L, runtime.statusRefreshRevision.value)

            val customIde = ideStatus.copy(isRunning = false)
            runtime.updateHostStatus(customIde)
            assertFalse(runtime.ideStatus.value.isRunning)
        } finally {
            runtime.closeAndJoin()
        }
    }
}


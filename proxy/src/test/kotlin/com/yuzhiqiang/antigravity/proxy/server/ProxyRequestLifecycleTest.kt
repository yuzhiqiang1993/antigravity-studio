package com.yuzhiqiang.antigravity.proxy.server

import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class ProxyRequestLifecycleTest {
    @Test
    fun drainWaitsForRequestScopeChildrenAndRejectsNewRequests() = runTest {
        val lifecycle = ProxyRequestLifecycle()
        val release = CompletableDeferred<Unit>()
        val childStarted = CompletableDeferred<Unit>()
        val request = launch {
            lifecycle.track(reject = { error("Unexpected rejection") }) {
                CoroutineScope(currentCoroutineContext()).launch {
                    childStarted.complete(Unit)
                    release.await()
                }
            }
        }
        childStarted.await()
        val drain = async { lifecycle.drain() }
        runCurrent()
        assertFalse(lifecycle.isAccepting)
        assertFalse(drain.isCompleted)
        var rejected = false
        lifecycle.track(reject = { rejected = true }) { error("New request must not run") }
        assertTrue(rejected)
        release.complete(Unit)
        request.join()
        assertTrue(drain.await())
        assertEquals(0L, testScheduler.currentTime)
    }

    @Test
    fun timeoutCancelsRemainingScopesWithProxyStoppingReason() = runTest {
        val lifecycle = ProxyRequestLifecycle()
        var cancellation: CancellationException? = null
        val request = launch {
            try {
                lifecycle.track(reject = { error("Unexpected rejection") }) { awaitCancellation() }
            } catch (error: CancellationException) {
                cancellation = error
                throw error
            }
        }
        runCurrent()
        val drain = async { lifecycle.drain() }
        runCurrent()
        advanceTimeBy(1_999.milliseconds)
        runCurrent()
        assertFalse(request.isCancelled)
        assertFalse(drain.isCompleted)
        advanceTimeBy(1.milliseconds)
        runCurrent()
        assertFalse(drain.await())
        request.join()
        assertIs<ProxyStoppingCancellationException>(cancellation)
        assertEquals("代理服务停止或重启，请求已中断", cancellation?.message)
        var rejected = false
        lifecycle.track(reject = { rejected = true }) { error("Must stay closed after timeout") }
        assertTrue(rejected)
    }

    @Test
    fun completedAndFailedRequestsAreRemovedWithoutWaitingForTimeout() = runTest {
        val lifecycle = ProxyRequestLifecycle()
        lifecycle.track(reject = { error("Unexpected rejection") }) {}
        try {
            lifecycle.track(reject = { error("Unexpected rejection") }) { error("request failed") }
        } catch (_: IllegalStateException) {
            // A failed request scope must be removed as well.
        }
        assertTrue(lifecycle.drain())
        assertEquals(0L, testScheduler.currentTime)
    }

    @Test
    fun shutdownOfOldEngineDoesNotAffectNewEngineRequests() = runTest {
        val old = ProxyRequestLifecycle()
        val fresh = ProxyRequestLifecycle()
        old.stopAccepting()
        var handled = false
        fresh.track(reject = { error("New engine must accept requests") }) { handled = true }
        old.cancelRemaining()
        assertTrue(handled)
        assertTrue(fresh.isAccepting)
        assertTrue(old.drain())
        assertTrue(fresh.drain())
    }
}

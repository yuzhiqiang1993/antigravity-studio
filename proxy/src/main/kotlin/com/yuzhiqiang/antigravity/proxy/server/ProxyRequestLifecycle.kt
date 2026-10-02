package com.yuzhiqiang.antigravity.proxy.server

import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.job
import kotlinx.coroutines.withTimeoutOrNull

/** Tracks HTTP request scopes, independently of session/tool observations. One instance per engine. */
internal class ProxyRequestLifecycle {
    private val lock = Any()
    private var accepting = true
    private val requests = mutableSetOf<Job>()
    private var drained = CompletableDeferred<Unit>().apply { complete(Unit) }

    val isAccepting: Boolean get() = synchronized(lock) { accepting }

    suspend fun track(reject: suspend () -> Unit, handle: suspend () -> Unit) = coroutineScope {
        val job = currentCoroutineContext().job
        val admitted = synchronized(lock) {
            if (!accepting) {
                false
            } else {
                if (requests.isEmpty()) drained = CompletableDeferred()
                requests += job
                job.invokeOnCompletion {
                    synchronized(lock) {
                        requests -= job
                        if (requests.isEmpty()) drained.complete(Unit)
                    }
                }
                true
            }
        }
        if (admitted) handle() else reject()
    }

    fun stopAccepting() = synchronized(lock) { accepting = false }

    suspend fun drain(timeoutMs: Long = 2_000L): Boolean {
        val completion = synchronized(lock) {
            accepting = false
            drained
        }
        val completed = withTimeoutOrNull(timeoutMs.milliseconds) { completion.await(); true } ?: false
        if (!completed) cancelRemaining()
        return completed
    }

    fun cancelRemaining() {
        val remaining = synchronized(lock) { requests.toList() }
        remaining.forEach { it.cancel(ProxyStoppingCancellationException()) }
    }
}

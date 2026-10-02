package com.yuzhiqiang.antigravity.services.host

import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.domain.model.host.HostEvent
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** Owns observation triggers, not platform discovery or presentation state. */
class HostObservationRuntime(
    private val events: Flow<HostEvent>,
    private val startWatchers: () -> Unit,
    private val stopWatchers: () -> Unit,
    private val syncAccounts: suspend () -> Unit,
    private val refreshActiveAccounts: () -> Unit,
    dispatcher: CoroutineDispatcher = Dispatchers.IO,
    private val waitForNext: suspend (Long) -> Unit = { delay(it.milliseconds) }
) : HostObservationService {
    private val job = SupervisorJob()
    private val scope = CoroutineScope(job + dispatcher)
    private var watching = false
    private var polling = false
    private var closed = false
    private val revision = MutableStateFlow(0L)
    override val statusRefreshRevision = revision.asStateFlow()

    @Synchronized
    override fun startWatching() {
        if (watching || closed) return
        val subscription = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            events.collect { event ->
                when (event) {
                    is HostEvent.FileModified -> scope.launch { synchronizeAccounts(refreshStatus = false) }
                    is HostEvent.ProcessExited -> requestStatusRefresh()
                }
            }
        }
        try {
            startWatchers()
            watching = true
        } catch (error: Exception) {
            subscription.cancel()
            stopWatchers()
            throw error
        }
    }

    @Synchronized
    override fun startPolling() {
        if (polling || closed) return
        polling = true
        scope.launch {
            while (isActive) {
                synchronizeAccounts(refreshStatus = true)
                waitForNext(30_000L)
            }
        }
    }

    override fun onWindowFocusGained(): Job = scope.launch {
        synchronizeAccounts(refreshStatus = true, refreshQuota = true)
    }

    private suspend fun synchronizeAccounts(refreshStatus: Boolean, refreshQuota: Boolean = false) {
        try {
            syncAccounts()
            currentCoroutineContext().ensureActive()
            if (refreshStatus) requestStatusRefresh()
            if (refreshQuota) refreshActiveAccounts()
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            // A failed scan must not stop subsequent file events or heartbeat scans.
        }
    }

    private suspend fun requestStatusRefresh() {
        currentCoroutineContext().ensureActive()
        revision.update { it + 1 }
    }

    suspend fun closeAndJoin() {
        try {
            synchronized(this) {
                if (!closed) {
                    closed = true
                    job.cancel()
                    if (watching) stopWatchers()
                }
            }
        } finally {
            job.cancelAndJoin()
        }
    }
}

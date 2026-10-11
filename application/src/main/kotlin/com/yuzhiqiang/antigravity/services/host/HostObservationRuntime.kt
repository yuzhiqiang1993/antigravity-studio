package com.yuzhiqiang.antigravity.services.host

import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostEvent
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** Owns observation triggers, not platform discovery or presentation state. */
class HostObservationRuntime(
    private val events: Flow<HostEvent>,
    private val startWatchers: () -> Unit,
    private val stopWatchers: () -> Unit,
    private val syncAccounts: suspend () -> Unit,
    private val refreshActiveAccounts: () -> Unit,
    private val hostService: HostService? = null,
    private val onHostProcessExited: (() -> Unit)? = null,
    dispatcher: CoroutineDispatcher = Dispatchers.IO,
    private val waitForNext: suspend (Long) -> Unit = { delay(it.milliseconds) }
) : HostObservationService {
    private companion object {
        fun initialStatus(type: HostType) = HostDetailedStatus(
            type,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    }

    private val job = SupervisorJob()
    private val scope = CoroutineScope(job + dispatcher)
    private var watching = false
    private var polling = false
    private var closed = false
    private val revision = MutableStateFlow(0L)
    override val statusRefreshRevision = revision.asStateFlow()

    private val _ideStatus = MutableStateFlow(initialStatus(HostType.IDE))
    override val ideStatus: StateFlow<HostDetailedStatus> = _ideStatus.asStateFlow()

    private val _appStatus = MutableStateFlow(initialStatus(HostType.APP))
    override val appStatus: StateFlow<HostDetailedStatus> = _appStatus.asStateFlow()

    private val _cliStatus = MutableStateFlow(initialStatus(HostType.CLI))
    override val cliStatus: StateFlow<HostDetailedStatus> = _cliStatus.asStateFlow()

    private val _extensionStatus = MutableStateFlow(initialStatus(HostType.EXTENSION))
    override val extensionStatus: StateFlow<HostDetailedStatus> = _extensionStatus.asStateFlow()


    @Synchronized
    override fun startWatching() {
        if (watching || closed) return
        val subscription = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            events.collect { event ->
                when (event) {
                    is HostEvent.FileModified -> scope.launch { synchronizeAccounts(refreshStatus = false) }
                    is HostEvent.ProcessExited -> {
                        requestStatusRefresh()
                        onHostProcessExited?.invoke()
                    }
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

    override suspend fun refreshHostStatus(actualPort: Int, forceVersionCheck: Boolean) {
        val service = hostService ?: return
        try {
            val result = service.inspectAll(actualPort)
            currentCoroutineContext().ensureActive()
            _ideStatus.value = result.ideStatus
            _appStatus.value = result.appStatus
            _cliStatus.value = result.cliStatus
            _extensionStatus.value = result.extensionStatus
            val versions = mapOf(
                "ide" to result.ideStatus.version,
                "app" to result.appStatus.version,
                "cli" to result.cliStatus.version,
                "extension" to result.extensionStatus.version
            )
            scope.launch { service.checkVersions(versions, forceVersionCheck) }
            revision.update { it + 1 }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Keep previous status on probe failure
        }
    }

    override fun updateHostStatus(status: HostDetailedStatus) {
        when (status.type) {
            HostType.IDE -> _ideStatus.value = status
            HostType.APP -> _appStatus.value = status
            HostType.CLI -> _cliStatus.value = status
            HostType.EXTENSION -> _extensionStatus.value = status
        }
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

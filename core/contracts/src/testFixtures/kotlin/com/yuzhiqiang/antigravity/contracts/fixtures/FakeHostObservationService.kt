package com.yuzhiqiang.antigravity.contracts.fixtures

import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class FakeHostObservationService : HostObservationService {
    override val statusRefreshRevision = MutableStateFlow(0L)

    private val _ideStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.IDE,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    override val ideStatus: StateFlow<HostDetailedStatus> = _ideStatus.asStateFlow()

    private val _appStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.APP,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    override val appStatus: StateFlow<HostDetailedStatus> = _appStatus.asStateFlow()

    private val _cliStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.CLI,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    override val cliStatus: StateFlow<HostDetailedStatus> = _cliStatus.asStateFlow()

    private val _extensionStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.EXTENSION,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    override val extensionStatus: StateFlow<HostDetailedStatus> = _extensionStatus.asStateFlow()

    var focusCount = 0
    var refreshHostStatusCallCount = 0

    override fun startWatching() = error("UI wiring tests must not start watchers")
    override fun startPolling() = error("UI wiring tests must not start polling")
    override fun onWindowFocusGained(): Job {
        focusCount++
        return Job().apply { complete() }
    }

    override suspend fun refreshHostStatus(actualPort: Int, forceVersionCheck: Boolean) {
        refreshHostStatusCallCount++
    }

    override fun updateHostStatus(status: HostDetailedStatus) {
        when (status.type) {
            HostType.IDE -> _ideStatus.value = status
            HostType.APP -> _appStatus.value = status
            HostType.CLI -> _cliStatus.value = status
            HostType.EXTENSION -> _extensionStatus.value = status
        }
    }
}


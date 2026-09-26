package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeHostObservationService : HostObservationService {
    override val statusRefreshRevision = MutableStateFlow(0L)
    var focusCount = 0
    override fun startWatching() = error("UI wiring tests must not start watchers")
    override fun startPolling() = error("UI wiring tests must not start polling")
    override fun onWindowFocusGained(): Job {
        focusCount++
        return Job().apply { complete() }
    }
}

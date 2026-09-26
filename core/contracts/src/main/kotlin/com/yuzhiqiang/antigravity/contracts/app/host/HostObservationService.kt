package com.yuzhiqiang.antigravity.contracts.app.host

import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

interface HostObservationService {
    val statusRefreshRevision: StateFlow<Long>
    fun startWatching()
    fun startPolling()
    fun onWindowFocusGained(): Job
}

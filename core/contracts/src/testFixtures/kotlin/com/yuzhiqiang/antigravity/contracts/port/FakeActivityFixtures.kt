package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class FakeLiveActivityBuffer(
    initialLogs: List<ActivityLog> = emptyList(),
    override val capacity: Int = 50
) : LiveActivityBuffer {
    private val _logs = MutableStateFlow(initialLogs)
    override val logs: StateFlow<List<ActivityLog>> = _logs.asStateFlow()
    private var persistenceSink: ((ActivityLog) -> Unit)? = null

    override fun preload(historicalLogs: List<ActivityLog>) {
        _logs.value = historicalLogs.take(capacity)
    }

    override fun clear() {
        _logs.value = emptyList()
    }

    override fun setPersistenceSink(sink: (ActivityLog) -> Unit) {
        persistenceSink = sink
    }

    override fun clearPersistenceSink(sink: (ActivityLog) -> Unit) {
        if (persistenceSink === sink) persistenceSink = null
    }

    fun emitLog(log: ActivityLog) {
        _logs.value = (listOf(log) + _logs.value).take(capacity)
        persistenceSink?.invoke(log)
    }
}

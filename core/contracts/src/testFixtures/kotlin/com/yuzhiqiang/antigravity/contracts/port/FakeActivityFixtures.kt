package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class FakeLiveActivityBuffer(
    initialLogs: List<ActivityLog> = emptyList(),
    override val capacity: Int = 50
) : LiveActivityBuffer {
    private val _logs = MutableStateFlow(initialLogs)
    override val logs: StateFlow<List<ActivityLog>> = _logs.asStateFlow()
    override val requestLogs = MutableStateFlow(initialLogs)
    override val executionStates = MutableStateFlow<Map<String, ActivityExecutionState>>(emptyMap())
    override val activeServingAccountIds: StateFlow<Set<String>> = MutableStateFlow(emptySet())
    override val activeSessionIds: StateFlow<Set<String>> = MutableStateFlow(emptySet())
    override val uncertainSessionAccounts = MutableStateFlow<Map<String, Set<String>>>(emptyMap())
    override val accountLastActiveTime: StateFlow<Map<String, Long>> = MutableStateFlow(emptyMap())
    override val activeAccountStartTimes: StateFlow<Map<String, Long>> = MutableStateFlow(emptyMap())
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
        requestLogs.value = listOf(log) + requestLogs.value.filterNot { it.id == log.id }
        _logs.value = (listOf(log) + _logs.value).take(capacity)
        persistenceSink?.invoke(log)
    }
}

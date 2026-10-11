package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.AccountOperation
import com.yuzhiqiang.antigravity.ui.components.AccountOperationFeedback
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
/** UI feedback only; expiry never changes the account or execution state. */
class AccountOperationFeedbackStore(
    private val scope: CoroutineScope,
    private val autoDismissDelayMs: Long = 2400L
) {
    private val sequenceLock = Any()
    private var sequenceCounter = 0L
    private val entries = MutableStateFlow<Map<Pair<String, AccountOperation>, AccountOperationFeedback>>(emptyMap())
    val state = entries.asStateFlow()

    fun begin(accountId: String, operation: AccountOperation, message: String): Long {
        val id = synchronized(sequenceLock) { ++sequenceCounter }
        entries.update { it + ((accountId to operation) to AccountOperationFeedback(id, message)) }
        return id
    }

    fun finish(accountId: String, operation: AccountOperation, id: Long, message: String, kind: NoticeKind) {
        val key = accountId to operation
        entries.update { if (it[key]?.id == id) it + (key to AccountOperationFeedback(id, message, kind)) else it }
        scope.launch {
            delay(autoDismissDelayMs.milliseconds)
            entries.update { if (it[key]?.id == id) it - key else it }
        }
    }

    fun cancelPending(accountId: String, operation: AccountOperation, id: Long) {
        val key = accountId to operation
        entries.update { if (it[key]?.id == id && it[key]?.running == true) it - key else it }
    }
}

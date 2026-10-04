package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.AccountOperation
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlin.test.*

class AccountOperationFeedbackStoreTest {
    @Test
    fun lateCompletionAndExpiryCannotOverwriteNewOperation() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            val store = AccountOperationFeedbackStore(scope, autoDismissDelayMs = 20L)
            val key = "account" to AccountOperation.REFRESH
            val first = store.begin(key.first, key.second, "refreshing")
            store.finish(key.first, key.second, first, "done", NoticeKind.SUCCESS)
            val next = store.begin(key.first, key.second, "refreshing again")
            store.finish(key.first, key.second, first, "late failure", NoticeKind.ERROR)
            delay(30.milliseconds)
            assertEquals(next, store.state.value[key]?.id)
            assertTrue(store.state.value[key]?.running == true)
            store.finish(key.first, key.second, next, "restricted", NoticeKind.WARNING)
            assertEquals(NoticeKind.WARNING, store.state.value[key]?.kind)
            store.cancelPending(key.first, key.second, next)
            assertEquals("restricted", store.state.value[key]?.message)
        } finally { scope.cancel() }
    }

    @Test
    fun refreshAndSwitchAreIndependentAndCancellationIsNotSuccess() {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            val store = AccountOperationFeedbackStore(scope)
            val refresh = store.begin("a", AccountOperation.REFRESH, "refresh")
            val switch = store.begin("a", AccountOperation.SWITCH, "switch")
            store.cancelPending("a", AccountOperation.REFRESH, refresh)
            assertNull(store.state.value["a" to AccountOperation.REFRESH])
            assertEquals(switch, store.state.value["a" to AccountOperation.SWITCH]?.id)
            store.finish("a", AccountOperation.SWITCH, switch, "pending restart", NoticeKind.WARNING)
            assertEquals(NoticeKind.WARNING, store.state.value["a" to AccountOperation.SWITCH]?.kind)
        } finally { scope.cancel() }
    }
}

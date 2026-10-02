package com.yuzhiqiang.antigravity.ui.presentation

import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlin.test.*

class SettingCommandRunnerTest {
    @Test
    fun cancelledCommandReleasesQueueWithoutFailureNotification() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val errors = mutableListOf<Exception>()
        val runner = SettingCommandRunner(scope, errors::add)
        try {
            val entered = CompletableDeferred<Unit>()
            val cancelled = runner.submit { entered.complete(Unit); awaitCancellation() }
            entered.await()
            var nextExecuted = false
            val next = runner.submit { nextExecuted = true }
            cancelled.cancelAndJoin()
            withTimeout(1.seconds) { next.join() }
            assertTrue(nextExecuted)
            assertTrue(errors.isEmpty())
        } finally {
            scope.cancel()
        }
    }
}

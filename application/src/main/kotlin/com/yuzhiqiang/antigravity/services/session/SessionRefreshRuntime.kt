package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRefreshState
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest

/** Owns periodic scans only; user commands and presentation are independent. */
class SessionRefreshRuntime(
    private val syncSessions: suspend () -> Result<Int>,
    dispatcher: CoroutineDispatcher = Dispatchers.IO,
    private val waitForNext: suspend (Long) -> Unit = { delay(it.milliseconds) }
) {
    private val job = SupervisorJob()
    private val scope = CoroutineScope(job + dispatcher)
    private var started = false
    private var closed = false
    private val interval = MutableStateFlow(60)
    val autoRefreshInterval = interval.asStateFlow()
    private val completion = MutableStateFlow(SessionRefreshState())
    val backgroundRefresh = completion.asStateFlow()

    @Synchronized
    fun start() {
        if (started || closed) return
        started = true
        scope.launch {
            interval.collectLatest { seconds ->
                if (seconds > 0) {
                    while (true) {
                        waitForNext(seconds * 1000L)
                        val result = try {
                            syncSessions()
                        } catch (cancelled: CancellationException) {
                            throw cancelled
                        } catch (error: Exception) {
                            Result.failure(error)
                        }
                        currentCoroutineContext().ensureActive()
                        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
                        completion.value = SessionRefreshState(
                            revision = completion.value.revision + 1,
                            errorMessage = result.exceptionOrNull()?.message
                        )
                    }
                }
            }
        }
    }

    @Synchronized
    fun setAutoRefreshInterval(seconds: Int) {
        if (!closed) interval.value = seconds.coerceAtLeast(0)
    }

    suspend fun closeAndJoin() {
        synchronized(this) {
            closed = true
            job.cancel()
        }
        job.join()
    }
}

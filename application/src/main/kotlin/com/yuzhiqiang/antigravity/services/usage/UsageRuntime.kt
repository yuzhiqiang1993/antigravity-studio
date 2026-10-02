package com.yuzhiqiang.antigravity.services.usage

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Owns scanning jobs; constructing a page or this runtime never starts a scan. */
class UsageRuntime(
    private val prepareUsage: suspend () -> Unit,
    private val refreshUsage: suspend (Boolean) -> Result<DeepUsageStats>,
    dispatcher: CoroutineDispatcher = Dispatchers.IO,
    private val waitForNext: suspend (Long) -> Unit = { delay(it.milliseconds) }
) {
    private val job = SupervisorJob()
    private val scope = CoroutineScope(job + dispatcher)
    private val preparationMutex = Mutex()
    private var prepared = false
    private var started = false
    private var closed = false
    private val interval = MutableStateFlow(UsageService.DEFAULT_AUTO_REFRESH_INTERVAL_SECONDS)
    val autoRefreshInterval = interval.asStateFlow()

    suspend fun prepare() = preparationMutex.withLock {
        currentCoroutineContext().ensureActive()
        job.ensureActive()
        if (!prepared) {
            prepareUsage()
            prepared = true
        }
    }

    suspend fun refresh(force: Boolean): Result<DeepUsageStats> {
        val refreshJob = scope.async {
            try {
                prepare()
                refreshUsage(force).also { result ->
                    (result.exceptionOrNull() as? CancellationException)?.let { throw it }
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                Result.failure(error)
            }
        }
        return try {
            refreshJob.await()
        } finally {
            refreshJob.cancel()
        }
    }

    @Synchronized
    fun start() {
        if (started || closed) return
        started = true
        scope.launch {
            refreshSilently()
            interval.collectLatest { seconds ->
                if (seconds > 0) {
                    while (true) {
                        waitForNext(seconds * 1000L)
                        refreshSilently()
                    }
                }
            }
        }
    }

    private suspend fun refreshSilently() {
        runCatching {
            refresh(false).onFailure { error ->
                if (error is CancellationException) throw error
                AppLog.w("Usage/Runtime", error) { "用量后台刷新失败" }
            }
        }.onFailure { error ->
            if (error is CancellationException) throw error
            AppLog.w("Usage/Runtime", error) { "用量后台刷新发生未捕获异常" }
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

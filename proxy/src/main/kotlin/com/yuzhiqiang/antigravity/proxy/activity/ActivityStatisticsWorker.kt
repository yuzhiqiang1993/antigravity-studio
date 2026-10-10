package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.Job
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch

/** 最多一个任务计算、四个任务排队；请求线程只做非阻塞投递。 */
object ActivityStatisticsWorker {
    val observationScope = CoroutineScope(SupervisorJob() + Dispatchers.Default.limitedParallelism(1))
    private val queue = Channel<suspend () -> Unit>(4)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default.limitedParallelism(1))

    init {
        scope.launch {
            for (work in queue) {
                try {
                    work()
                } catch (error: Exception) {
                    if (error is CancellationException) throw error
                    AppLog.w("ActivityStatistics", throwable = error) { "后台统计失败" }
                }
            }
        }
    }

    fun submit(work: suspend () -> Unit): Boolean = queue.trySend(work).isSuccess

    /** 仅供退出落盘和测试调用，响应路径不等待统计。 */
    suspend fun flush() {
        observationScope.coroutineContext[Job]?.children?.toList()?.joinAll()
        val done = CompletableDeferred<Unit>()
        queue.send { done.complete(Unit) }
        done.await()
    }
}

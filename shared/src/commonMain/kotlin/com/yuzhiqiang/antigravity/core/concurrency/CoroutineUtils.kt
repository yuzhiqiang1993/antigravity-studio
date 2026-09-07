package com.yuzhiqiang.antigravity.core.concurrency

import kotlinx.coroutines.CancellationException

/**
 * 协程安全的 runCatching 执行封装。
 *
 * 核心机制：遇 CancellationException 时坚决不捕获、不包装为 Result.failure，
 * 而是无条件向上抛出，确保结构化并发的协同取消与生命周期机制正常运作。
 */
inline fun <R> runCatchingCancellable(block: () -> R): Result<R> {
    return try {
        Result.success(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Throwable) {
        Result.failure(e)
    }
}

/**
 * 带有接收者的协程安全 runCatching 执行封装。
 */
inline fun <T, R> T.runCatchingCancellable(block: T.() -> R): Result<R> {
    return try {
        Result.success(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Throwable) {
        Result.failure(e)
    }
}

/**
 * 计算带上限的指数退避延迟毫秒数。
 */
fun calculateExponentialBackoff(attempt: Int, baseDelayMs: Long, maxDelayMs: Long = 5_000L): Long {
    val factor = 1L shl (attempt - 1).coerceAtLeast(0).coerceAtMost(6)
    return (baseDelayMs * factor).coerceAtMost(maxDelayMs)
}

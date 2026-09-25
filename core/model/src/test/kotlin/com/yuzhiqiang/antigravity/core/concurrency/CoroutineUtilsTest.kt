package com.yuzhiqiang.antigravity.core.concurrency

import kotlinx.coroutines.CancellationException
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class CoroutineUtilsTest {

    @Test
    fun testRunCatchingCancellableSuccess() {
        val result = runCatchingCancellable {
            42
        }
        assertTrue(result.isSuccess)
        assertEquals(42, result.getOrNull())
    }

    @Test
    fun testRunCatchingCancellableCatchesStandardException() {
        val result = runCatchingCancellable {
            throw IllegalStateException("业务普通异常")
        }
        assertTrue(result.isFailure)
        assertEquals("业务普通异常", result.exceptionOrNull()?.message)
    }

    @Test
    fun testRunCatchingCancellableRethrowsCancellationException() {
        assertFailsWith<CancellationException> {
            runCatchingCancellable {
                throw CancellationException("协程取消事件")
            }
        }
    }
}

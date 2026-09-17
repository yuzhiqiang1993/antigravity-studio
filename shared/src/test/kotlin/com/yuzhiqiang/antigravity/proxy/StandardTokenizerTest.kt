package com.yuzhiqiang.antigravity.proxy

import com.knuddels.jtokkit.Encodings
import com.knuddels.jtokkit.api.EncodingType
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import com.yuzhiqiang.antigravity.proxy.tokenizer.StandardPerformanceTokenizer
import kotlin.test.assertNull
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class StandardTokenizerTest {
    @Test
    fun bufferDiscardsOversizedContentAndDoesNotResumeCounting() {
        val buffer = PerformanceTextBuffer(maxChars = 5)
        buffer.append("Hello")
        assertEquals(StandardPerformanceTokenizer.countTokens("Hello"), buffer.countTokens())
        buffer.append("!")
        assertTrue(buffer.exceededLimit)
        assertNull(buffer.countTokens())
        buffer.append("a")
        assertNull(buffer.countTokens())
    }

    @Test
    fun bufferCountsJoinedDeltasRatherThanEachDelta() {
        val buffer = PerformanceTextBuffer()
        buffer.append("Hel")
        buffer.append("lo, world!")
        assertEquals(StandardPerformanceTokenizer.countTokens("Hello, world!"), buffer.countTokens())
    }

    @Test
    fun testO200kBaseInitializationAndTokenCounting() {
        val registry = Encodings.newDefaultEncodingRegistry()
        val encoding = registry.getEncoding(EncodingType.O200K_BASE)

        val countAscii = encoding.countTokens("Hello, world!")
        assertTrue(countAscii > 0)

        val countZh = encoding.countTokens("你好，世界！")
        assertTrue(countZh > 0)

        assertEquals(0, encoding.countTokens(""))
    }

    @Test
    fun testSoftReferenceReloading() {
        val count1 = StandardPerformanceTokenizer.countTokens("Hello, SoftReference!")
        assertTrue(count1 > 0)
        assertTrue(StandardPerformanceTokenizer.o200kEncodingRef?.get() != null)

        // 模拟 GC 或内存压力导致软引用被回收
        StandardPerformanceTokenizer.o200kEncodingRef?.clear()
        assertEquals(null, StandardPerformanceTokenizer.o200kEncodingRef?.get())

        // 验证软引用清空后仍能弹性重新按需加载并正确分词
        val count2 = StandardPerformanceTokenizer.countTokens("Hello, SoftReference!")
        assertEquals(count1, count2)
        assertTrue(StandardPerformanceTokenizer.o200kEncodingRef?.get() != null)
    }

    @Test
    fun testConcurrentSoftReferenceReloading() {
        val executor = java.util.concurrent.Executors.newFixedThreadPool(8)
        val testText = "Deep concurrency test with Chinese 你好世界 and special tokens 123456!"
        val expectedCount = StandardPerformanceTokenizer.countTokens(testText)
        assertTrue(expectedCount > 0)

        val iterations = 50
        val errors = java.util.concurrent.CopyOnWriteArrayList<Throwable>()
        val latch = java.util.concurrent.CountDownLatch(8)

        for (i in 0 until 8) {
            executor.submit {
                try {
                    for (j in 0 until iterations) {
                        // 线程 0 在循环中偶发模拟 GC 清理软引用
                        if (i == 0 && j % 15 == 0) {
                            StandardPerformanceTokenizer.o200kEncodingRef?.clear()
                        }
                        val count = StandardPerformanceTokenizer.countTokens(testText)
                        if (count != expectedCount) {
                            throw AssertionError("Token count mismatch: expected $expectedCount, got $count on iteration $j")
                        }
                    }
                } catch (t: Throwable) {
                    errors.add(t)
                } finally {
                    latch.countDown()
                }
            }
        }

        val completed = latch.await(15, java.util.concurrent.TimeUnit.SECONDS)
        executor.shutdown()
        assertTrue(completed, "Concurrency test timed out")
        assertTrue(errors.isEmpty(), "Errors occurred during concurrent token counting: $errors")
        assertTrue(StandardPerformanceTokenizer.o200kEncodingRef?.get() != null)
    }
}


package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.core.buffer.ByteArrayPool
import com.yuzhiqiang.antigravity.core.buffer.PooledChunk
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import kotlinx.coroutines.runBlocking
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals

class OfficialPassthroughAdversarialTest {

    @BeforeTest
    @AfterTest
    fun cleanup() {
        ByteArrayPool.clear()
        runBlocking {
            ActivityStatisticsWorker.flush()
        }
    }

    /**
     * 挑战 1：验证 SseByteObserver 在脏缓冲环境下的边界与切片安全性（Dirty Buffer Isolation）
     * 从 ByteArrayPool 复用的数组往往残留上一次请求的陈旧数据。
     * 验证 accept(bytes, offset, length) 在切片前后充满噪音干扰数据时，
     * 绝不越界解析任何 offset 之前或 length 之后的陈旧内容。
     */
    @Test
    fun testSseByteObserverIgnoresDirtyBufferPadding() {
        val observer = OfficialSseByteObserver()
        val rawBuffer = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
        // 刻意在整个缓冲区填满干扰 SSE 帧和脏数据
        rawBuffer.fill('X'.code.toByte())
        val fakeGarbage = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"GARBAGE\"}]}}]}\n\n".toByteArray()
        System.arraycopy(fakeGarbage, 0, rawBuffer, 0, fakeGarbage.size)
        System.arraycopy(fakeGarbage, 0, rawBuffer, 2000, fakeGarbage.size)

        // 在偏移 100 处写入真实的有效 SSE 帧
        val validPayload = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"CLEAN_TOKEN\"}]}}]}\n\n".toByteArray()
        val offset = 100
        val length = validPayload.size
        System.arraycopy(validPayload, 0, rawBuffer, offset, length)

        val observations = mutableListOf<String>()
        // 传入包含 offset 和 length 的 PooledChunk
        val chunk = PooledChunk(rawBuffer, length, deliveredAt = 100L, deliveryId = 1L)
        // 模拟观察者消费切片（内部为 offset = 0，但此处针对底层切片 API 验证）
        observer.accept(rawBuffer, offset, length, deliveredAt = 100L, deliveryId = 1L) { observation, _, _ ->
            if (observation.hasMeaningfulContent) {
                observations.addAll(observation.textParts)
            }
        }
        chunk.close()

        assertEquals(listOf("CLEAN_TOKEN"), observations, "观察者解析了切片之外的脏数据！")
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }
}

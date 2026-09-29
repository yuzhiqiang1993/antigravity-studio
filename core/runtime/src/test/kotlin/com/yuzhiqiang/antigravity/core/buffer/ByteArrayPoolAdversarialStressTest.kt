package com.yuzhiqiang.antigravity.core.buffer

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotSame
import kotlin.test.assertSame
import kotlin.test.assertTrue

class ByteArrayPoolAdversarialStressTest {

    @BeforeTest
    @AfterTest
    fun cleanup() {
        ByteArrayPool.clear()
    }

    /**
     * 挑战 1：高并发无冲突与数据隔离验证（Zero Overlap Oracle）
     * 32 个线程并发高频借还缓冲区，每个线程在持有期间向缓冲区写入自身唯一签名并校验，
     * 确保没有任何两个线程在同一时刻持有同一片内存区域（防并发双借与重叠）。
     */
    @Test
    fun testHighConcurrencyBufferIsolationNoCollision() {
        val threadCount = 32
        val iterationsPerThread = 2000
        val latch = CountDownLatch(threadCount)
        val collisionDetected = AtomicBoolean(false)
        val activeBuffers = ConcurrentHashMap<ByteArray, Int>()

        for (t in 0 until threadCount) {
            val threadId = t + 1
            Thread {
                try {
                    for (i in 0 until iterationsPerThread) {
                        val size = when ((threadId + i) % 3) {
                            0 -> ByteArrayPool.BUCKET_8K
                            1 -> ByteArrayPool.BUCKET_16K
                            else -> ByteArrayPool.BUCKET_64K
                        }
                        val buf = ByteArrayPool.acquire(size)
                        val prev = activeBuffers.put(buf, threadId)
                        if (prev != null) {
                            collisionDetected.set(true)
                        }

                        // 填充特征字节
                        val signature = (threadId and 0xFF).toByte()
                        buf[0] = signature
                        buf[buf.size / 2] = signature
                        buf[buf.size - 1] = signature

                        // 模拟短暂计算
                        var sum = 0
                        for (k in 0 until 100) {
                            sum += buf[k % buf.size]
                        }

                        // 校验特征字节未被其他线程篡改
                        if (buf[0] != signature || buf[buf.size / 2] != signature || buf[buf.size - 1] != signature) {
                            collisionDetected.set(true)
                        }

                        activeBuffers.remove(buf)
                        ByteArrayPool.release(buf)
                    }
                } finally {
                    latch.countDown()
                }
            }.start()
        }

        assertTrue(latch.await(30, TimeUnit.SECONDS), "并发压力测试超时")
        assertFalse(collisionDetected.get(), "并发借还过程中检测到缓冲区重叠借出或数据篡改！")
    }

    /**
     * 挑战 2：PooledChunk 并发重复归还防穿透压力测试
     * 64 个并发线程对同一个 PooledChunk 实例疯狂调用 close()，
     * 验证原子 CAS 保证有且仅有一次归还生效，池中可用数不多不少恰好增加 1。
     */
    @Test
    fun testPooledChunkConcurrentMultiCloseIdempotency() {
        for (round in 0 until 50) {
            ByteArrayPool.clear()
            val raw = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
            val chunk = PooledChunk(raw, 1024)
            assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

            val closeThreads = 64
            val latch = CountDownLatch(closeThreads)
            for (t in 0 until closeThreads) {
                Thread {
                    try {
                        chunk.close()
                    } finally {
                        latch.countDown()
                    }
                }.start()
            }

            assertTrue(latch.await(5, TimeUnit.SECONDS), "Round $round close 超时")
            assertTrue(chunk.isClosed)
            // 必须严格等于 1，若 CAS 失败或出现竞态则会导致多重归还
            assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K), "Round $round 可用缓冲数不等于 1")
        }
    }

    /**
     * 挑战 3：缓冲池容量耗尽、扩容与超额归还防溢出（Pool Exhaustion & Retention Bound）
     * 模拟请求激增超过池容量 128 上限时的系统行为：
     * 1. 耗尽 128 个池化数组后，超额借出能平滑降级为堆分配；
     * 2. 超额归还时，严格丢弃多余数组交给 JVM GC，池中绝不保留超过 MAX_POOL_PER_BUCKET 个对象；
     * 3. 再次借出时优先复用池中存量。
     */
    @Test
    fun testPoolExhaustionAndRetentionBound() {
        ByteArrayPool.clear()
        val totalToAcquire = ByteArrayPool.MAX_POOL_PER_BUCKET * 3 // 384 个
        val acquiredList = ArrayList<ByteArray>(totalToAcquire)

        for (i in 0 until totalToAcquire) {
            acquiredList.add(ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K))
        }

        // 池中应该为 0
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 全部归还
        for (buf in acquiredList) {
            ByteArrayPool.release(buf)
        }

        // 池容量必须被严格限制在 MAX_POOL_PER_BUCKET (128)，不可无界驻留
        assertEquals(ByteArrayPool.MAX_POOL_PER_BUCKET, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 验证后续借出优先复用
        val reused = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
        assertEquals(ByteArrayPool.MAX_POOL_PER_BUCKET - 1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
        ByteArrayPool.release(reused)
        assertEquals(ByteArrayPool.MAX_POOL_PER_BUCKET, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }

    /**
     * 挑战 4：非池化规格与未知数组归还防御
     * 任意非法大小的 byte[] 归还时不得污染池内部结构或抛出异常。
     */
    @Test
    fun testNonPooledArrayReleaseSafety() {
        ByteArrayPool.clear()
        val oddSizes = listOf(0, 1, 100, 4096, 8191, 8193, 16383, 16385, 65535, 65537, 100000)
        for (size in oddSizes) {
            val odd = ByteArray(size)
            ByteArrayPool.release(odd)
        }
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_16K))
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_64K))
    }

    /**
     * 挑战 5：通道丢弃与取消场景下的缓冲区泄漏检验（Channel Cancellation Undelivered Elements）
     * 模拟网络流异常断开或协程提前取消时，通道中残留的 PooledChunk 能否被 onUndeliveredElement 兜底释放。
     */
    @Test
    fun testChannelCancellationReleasesPooledBuffers() = runBlocking {
        ByteArrayPool.clear()
        val channel = Channel<PooledChunk>(capacity = 64, onUndeliveredElement = { it.close() })

        val chunks = (0 until 30).map {
            val buf = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
            PooledChunk(buf, 100)
        }
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 发送 30 个 chunk 到 channel
        for (chunk in chunks) {
            channel.send(chunk)
        }

        // 取出前 5 个并正常关闭
        for (i in 0 until 5) {
            val c = channel.receive()
            c.close()
        }
        assertEquals(5, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 显式取消 channel（模拟下游断开），剩余 25 个未取出的 chunk 必须触发 onUndeliveredElement
        channel.cancel()

        // 验证全部 30 个缓冲区都已安全归还至池中
        assertEquals(30, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }

    /**
     * 挑战 6：Channel.close() 不会触发 onUndeliveredElement 的实证检验（揭示隐患）
     * 证明如果通道仅执行 close() 而未被消费且未执行 cancel()，残留元素将滞留且不会被归还！
     */
    @Test
    fun testChannelCloseWithoutDrainDoesNotInvokeUndeliveredElement() = runBlocking {
        ByteArrayPool.clear()
        val channel = Channel<PooledChunk>(capacity = 16, onUndeliveredElement = { it.close() })

        val buf = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
        val chunk = PooledChunk(buf, 100)
        channel.send(chunk)
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 仅调用 close()，不读取也不 cancel()
        channel.close()

        // 证明：close() 之后，池中可用数仍然是 0！因为 Kotlin Channel.close() 仅关闭发送端，不丢弃缓冲区元素！
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 随后一旦调用 cancel()，丢弃元素立刻触发 onUndeliveredElement 归还
        channel.cancel()
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }
}

package com.yuzhiqiang.antigravity.core.buffer

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertSame
import kotlin.test.assertTrue

class ByteArrayPoolTest {

    @BeforeTest
    @AfterTest
    fun resetPool() {
        ByteArrayPool.clear()
    }

    @Test
    fun testCapacityRouting() {
        // <= 8KB -> 8192
        val b0 = ByteArrayPool.acquire(0)
        assertEquals(ByteArrayPool.BUCKET_8K, b0.size)
        val b8k = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
        assertEquals(ByteArrayPool.BUCKET_8K, b8k.size)

        // 8KB < capacity <= 16KB -> 16384
        val b9k = ByteArrayPool.acquire(8193)
        assertEquals(ByteArrayPool.BUCKET_16K, b9k.size)
        val b16k = ByteArrayPool.acquire(ByteArrayPool.BUCKET_16K)
        assertEquals(ByteArrayPool.BUCKET_16K, b16k.size)

        // 16KB < capacity <= 64KB -> 65536
        val b17k = ByteArrayPool.acquire(16385)
        assertEquals(ByteArrayPool.BUCKET_64K, b17k.size)
        val b64k = ByteArrayPool.acquire(ByteArrayPool.BUCKET_64K)
        assertEquals(ByteArrayPool.BUCKET_64K, b64k.size)

        // > 64KB -> unpooled exact allocation
        val b100k = ByteArrayPool.acquire(100_000)
        assertEquals(100_000, b100k.size)

        // Negative capacity fails
        assertFailsWith<IllegalArgumentException> {
            ByteArrayPool.acquire(-1)
        }
    }

    @Test
    fun testAcquireAndReleaseReuse() {
        // 8KB reuse
        val first8k = ByteArrayPool.acquire(8192)
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
        ByteArrayPool.release(first8k)
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
        val reused8k = ByteArrayPool.acquire(8192)
        assertSame(first8k, reused8k)
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // 16KB reuse
        val first16k = ByteArrayPool.acquire(16384)
        ByteArrayPool.release(first16k)
        val reused16k = ByteArrayPool.acquire(16384)
        assertSame(first16k, reused16k)

        // 64KB reuse
        val first64k = ByteArrayPool.acquire(65536)
        ByteArrayPool.release(first64k)
        val reused64k = ByteArrayPool.acquire(65536)
        assertSame(first64k, reused64k)

        // Unpooled sizes ignored on release
        val custom = ByteArray(1024)
        ByteArrayPool.release(custom)
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_16K))
        assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_64K))
    }

    @Test
    fun testBucketCapacityLimit() {
        // Releases beyond MAX_POOL_PER_BUCKET are safely dropped without throwing or leaking
        val buffers = List(ByteArrayPool.MAX_POOL_PER_BUCKET + 20) { ByteArray(ByteArrayPool.BUCKET_8K) }
        buffers.forEach { ByteArrayPool.release(it) }

        assertEquals(ByteArrayPool.MAX_POOL_PER_BUCKET, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }

    @Test
    fun testUseBufferLifecycle() {
        var captured: ByteArray? = null
        val result = ByteArrayPool.useBuffer(8192) { buf ->
            captured = buf
            assertEquals(ByteArrayPool.BUCKET_8K, buf.size)
            assertEquals(0, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
            "computed-result"
        }
        assertEquals("computed-result", result)
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // Safe release on exception (reuses the 1 buffer in pool and returns it)
        runCatching {
            ByteArrayPool.useBuffer(8192) {
                error("Boom inside useBuffer")
            }
        }
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }

    @Test
    fun testPooledChunkLifecycleAndAtomicIdempotency() {
        val raw = ByteArrayPool.acquire(8192)
        val chunk = PooledChunk(raw, 512, deliveredAt = 1000L, deliveryId = 1L)

        assertSame(raw, chunk.array)
        assertSame(raw, chunk.buffer)
        assertEquals(512, chunk.length)
        assertEquals(1000L, chunk.deliveredAt)
        assertEquals(1L, chunk.deliveryId)
        assertFalse(chunk.isClosed)

        // Close releases array to pool
        chunk.close()
        assertTrue(chunk.isClosed)
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // Multiple close calls are idempotent (atomic compareAndSet prevents duplicate release)
        chunk.close()
        chunk.close()
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        val concurrentChunk = PooledChunk(ByteArrayPool.acquire(8192), 512)
        val threads = List(8) { Thread { concurrentChunk.close() } }
        threads.forEach { it.start() }
        threads.forEach { it.join(1000L) }
        assertTrue(threads.none { it.isAlive })
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))

        // AutoCloseable .use extension
        val secondRaw = ByteArrayPool.acquire(8192)
        PooledChunk(secondRaw, 256).use { c ->
            assertEquals(256, c.length)
            assertFalse(c.isClosed)
        }
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }

    @Test
    fun testPooledChunkInCoroutinesChannel() = runBlocking {
        val channel = Channel<PooledChunk>(capacity = 16, onUndeliveredElement = { it.close() })
        val count = 20

        launch(Dispatchers.Default) {
            for (i in 0 until count) {
                val buf = ByteArrayPool.acquire(8192)
                buf[0] = i.toByte()
                val chunk = PooledChunk(buf, 1, deliveredAt = i.toLong(), deliveryId = i.toLong())
                channel.send(chunk)
            }
            channel.close()
        }

        val received = mutableListOf<Int>()
        for (chunk in channel) {
            try {
                received.add(chunk.buffer[0].toInt())
            } finally {
                chunk.close()
            }
        }

        assertEquals(count, received.size)
        assertEquals((0 until count).toList(), received)
        // Buffers were returned to pool via close() and potentially reused concurrently
        val available = ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K)
        assertTrue(available > 0 && available <= count)
    }

    @Test
    fun testConcurrentAcquireReleaseStress() {
        val threads = 16
        val iterationsPerThread = 500
        val latch = CountDownLatch(threads)
        val errors = AtomicInteger(0)

        for (t in 0 until threads) {
            Thread {
                try {
                    for (i in 0 until iterationsPerThread) {
                        val size = when (i % 3) {
                            0 -> 4096   // -> 8K bucket
                            1 -> 12000  // -> 16K bucket
                            else -> 50000 // -> 64K bucket
                        }
                        val buf = ByteArrayPool.acquire(size)
                        buf[0] = 42
                        buf[buf.size - 1] = 42
                        ByteArrayPool.release(buf)
                    }
                } catch (e: Throwable) {
                    errors.incrementAndGet()
                } finally {
                    latch.countDown()
                }
            }.start()
        }

        assertTrue(latch.await(10, TimeUnit.SECONDS), "Concurrent test timed out")
        assertEquals(0, errors.get(), "Errors occurred during concurrent execution")
    }
}

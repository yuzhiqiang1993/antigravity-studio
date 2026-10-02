package com.yuzhiqiang.antigravity.core.buffer

import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ChannelLeakChallengeTest {

    @Test
    fun testChannelCloseDoesNotDrainBufferedElements() {
        ByteArrayPool.clear()
        val channel = Channel<PooledChunk>(128, onUndeliveredElement = { it.close() })
        val raw = ByteArrayPool.acquire(8192)
        val chunk = PooledChunk(raw, 100)

        val sendResult = channel.trySend(chunk)
        assertTrue(sendResult.isSuccess)
        assertFalse(chunk.isClosed)

        // Now close the channel normally
        channel.close()

        // EMPIRICAL QUESTION: Did channel.close() release the buffered chunk?
        println("After channel.close(): chunk.isClosed = ${chunk.isClosed}")
        println("Available in pool = ${ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K)}")
        // chunk was NOT closed by channel.close()!
        assertFalse(chunk.isClosed, "channel.close() does NOT call onUndeliveredElement on buffered elements!")
    }

    @Test
    fun testChannelCancelDrainsBufferedElements() {
        ByteArrayPool.clear()
        val channel = Channel<PooledChunk>(128, onUndeliveredElement = { it.close() })
        val raw = ByteArrayPool.acquire(8192)
        val chunk = PooledChunk(raw, 100)

        val sendResult = channel.trySend(chunk)
        assertTrue(sendResult.isSuccess)
        assertFalse(chunk.isClosed)

        // Now cancel the channel
        channel.cancel()

        println("After channel.cancel(): chunk.isClosed = ${chunk.isClosed}")
        println("Available in pool = ${ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K)}")
        assertTrue(chunk.isClosed, "channel.cancel() DOES drain and invoke onUndeliveredElement")
    }

    @Test
    fun testConsumerCancellationCausesBufferLeak() = runBlocking {
        ByteArrayPool.clear()
        val observationChannel = Channel<PooledChunk>(128, onUndeliveredElement = { it.close() })
        val observationLost = java.util.concurrent.atomic.AtomicBoolean(false)
        val chunksProduced = mutableListOf<PooledChunk>()

        val observationJob = launch(Dispatchers.Default) {
            try {
                for (chunk in observationChannel) {
                    try {
                        // process chunk
                    } finally {
                        chunk.close()
                    }
                }
            } catch (t: Throwable) {
                if (t is kotlinx.coroutines.CancellationException) throw t
                observationLost.set(true)
                observationChannel.cancel()
            }
        }

        // Send 1 chunk, consumer processes it
        val firstChunk = PooledChunk(ByteArrayPool.acquire(8192), 10)
        observationChannel.trySend(firstChunk)
        delay(30.milliseconds)

        // Now cancel the consumer coroutine while the stream is still going!
        observationJob.cancel()
        observationJob.join()

        // Producer continues sending because observationLost is still false!
        val sentCount = 50
        for (i in 0 until sentCount) {
            if (!observationLost.get()) {
                val chunk = PooledChunk(ByteArrayPool.acquire(8192), 10)
                chunksProduced.add(chunk)
                if (observationChannel.trySend(chunk).isFailure) {
                    chunk.close()
                    observationLost.set(true)
                }
            }
        }

        // Producer finishes and closes channel normally
        observationChannel.close()

        val unclosedCount = chunksProduced.count { !it.isClosed }
        println("Chunks produced: ${chunksProduced.size}, Unclosed leaked chunks: $unclosedCount")
        // Empirical verification: exactly 50 chunks are leaked and never returned to ByteArrayPool!
        assertEquals(sentCount, unclosedCount, "All 50 chunks in channel buffer are leaked without being closed!")
    }
}

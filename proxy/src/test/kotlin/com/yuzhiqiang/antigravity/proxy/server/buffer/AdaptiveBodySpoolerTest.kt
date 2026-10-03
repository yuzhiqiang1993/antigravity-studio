package com.yuzhiqiang.antigravity.proxy.server.buffer

import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readRemaining
import kotlinx.coroutines.runBlocking
import kotlinx.io.readByteArray
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AdaptiveBodySpoolerTest {

    @Test
    fun testTier1HeapSpoolingExactLength() = runBlocking {
        val payload = ByteArray(128 * 1024) { (it % 127).toByte() }
        val channel = ByteReadChannel(payload)
        val body = AdaptiveBodySpooler.spool(channel, payload.size.toLong())

        try {
            assertEquals(BufferStorageType.HEAP, body.storageType)
            assertEquals(payload.size.toLong(), body.size)
            assertFalse(body.isSpooledToDisk)
            assertTrue(payload.contentEquals(body.toByteArray()))
            assertTrue(payload.copyOf(1024).contentEquals(body.sniffPrefix(1024)))

            // 验证可以多次重复读取
            val read1 = body.openChannel().readRemaining().readByteArray()
            val read2 = body.openChannel().readRemaining().readByteArray()
            assertTrue(payload.contentEquals(read1))
            assertTrue(payload.contentEquals(read2))
        } finally {
            body.close()
        }
    }

    @Test
    fun testTier2DirectSpoolingExactLength() = runBlocking {
        // 2 MiB 处于 1 MiB ~ 32 MiB 之间，走堆外 Native 内存
        val payload = ByteArray(2 * 1024 * 1024) { (it % 251).toByte() }
        val channel = ByteReadChannel(payload)
        val body = AdaptiveBodySpooler.spool(channel, payload.size.toLong())

        try {
            assertEquals(BufferStorageType.DIRECT, body.storageType)
            assertEquals(payload.size.toLong(), body.size)
            assertFalse(body.isSpooledToDisk)
            assertTrue(payload.contentEquals(body.toByteArray()))
            assertTrue(payload.copyOf(64 * 1024).contentEquals(body.sniffPrefix(64 * 1024)))

            // 验证多次 openChannel 重放一致性（模拟 429 换号重试）
            val read1 = body.openChannel().readRemaining().readByteArray()
            val read2 = body.openChannel().readRemaining().readByteArray()
            assertTrue(payload.contentEquals(read1))
            assertTrue(payload.contentEquals(read2))
        } finally {
            body.close()
        }
    }

    @Test
    fun testTier3FileSpoolingExactLength() = runBlocking {
        // 33 MiB 超过 32 MiB，平滑落盘操作系统临时文件（JVM 堆内存零压力）
        val payloadSize = 33 * 1024 * 1024
        // 使用伪随机数据填充
        val payload = ByteArray(payloadSize) { (it % 241).toByte() }
        val channel = ByteReadChannel(payload)
        val body = AdaptiveBodySpooler.spool(channel, payload.size.toLong())

        var spooledFile: File? = null
        try {
            assertEquals(BufferStorageType.SPOOLED_FILE, body.storageType)
            assertEquals(payloadSize.toLong(), body.size)
            assertTrue(body.isSpooledToDisk)
            spooledFile = (body as SpooledFileReplayableRequestBody).file
            assertTrue(spooledFile.exists())

            // 验证嗅探
            val sniffed = body.sniffPrefix(64 * 1024)
            assertEquals(64 * 1024, sniffed.size)
            assertTrue(payload.copyOf(64 * 1024).contentEquals(sniffed))

            // 验证多次重放
            val read1 = body.openChannel().readRemaining().readByteArray()
            assertTrue(payload.contentEquals(read1))

            val read2 = body.openChannel().readRemaining().readByteArray()
            assertTrue(payload.contentEquals(read2))
        } finally {
            body.close()
            // 确保临时文件在 close 后已被物理删除
            if (spooledFile != null) {
                assertFalse(spooledFile.exists())
            }
        }
    }

    @Test
    fun testChunkedSpoolingTransitionToFile() = runBlocking {
        // 1.5 MiB chunked（contentLength = null），超过 1 MiB 自动溢出到临时文件
        val payload = ByteArray(1536 * 1024) { (it % 233).toByte() }
        val channel = ByteReadChannel(payload)
        val body = AdaptiveBodySpooler.spool(channel, null)

        var spooledFile: File? = null
        try {
            assertEquals(BufferStorageType.SPOOLED_FILE, body.storageType)
            assertEquals(payload.size.toLong(), body.size)
            assertTrue(body.isSpooledToDisk)
            spooledFile = (body as SpooledFileReplayableRequestBody).file
            assertTrue(spooledFile.exists())

            val read1 = body.openChannel().readRemaining().readByteArray()
            val read2 = body.openChannel().readRemaining().readByteArray()
            assertTrue(payload.contentEquals(read1))
            assertTrue(payload.contentEquals(read2))
        } finally {
            body.close()
            if (spooledFile != null) {
                assertFalse(spooledFile.exists())
            }
        }
    }

    @Test
    fun testChunkedSpoolingSmallHeap() = runBlocking {
        // 512 KiB chunked，<= 1 MiB 留在堆内
        val payload = ByteArray(512 * 1024) { (it % 199).toByte() }
        val channel = ByteReadChannel(payload)
        val body = AdaptiveBodySpooler.spool(channel, null)

        try {
            assertEquals(BufferStorageType.HEAP, body.storageType)
            assertEquals(payload.size.toLong(), body.size)
            assertFalse(body.isSpooledToDisk)
            assertTrue(payload.contentEquals(body.toByteArray()))
        } finally {
            body.close()
        }
    }

    @Test
    fun testEmptyContentLengthReturnsEmptyHeap() = runBlocking {
        val channel = ByteReadChannel(ByteArray(0))
        val body = AdaptiveBodySpooler.spool(channel, 0L)
        try {
            assertEquals(BufferStorageType.HEAP, body.storageType)
            assertEquals(0L, body.size)
            assertEquals(0, body.toByteArray().size)
        } finally {
            body.close()
        }
    }
}

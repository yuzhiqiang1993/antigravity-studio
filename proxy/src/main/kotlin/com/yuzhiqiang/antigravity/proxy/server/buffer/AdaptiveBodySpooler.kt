package com.yuzhiqiang.antigravity.proxy.server.buffer

import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readAvailable
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.nio.ByteBuffer

/**
 * 自适应请求体缓冲器。
 * 遵循分级策略（Tiered Adaptive Buffering）：
 * 1. Tier 1 (Heap): <= 1 MiB，直接走堆内字节数组，零额外开销；
 * 2. Tier 2 (Direct): 1 MiB ~ 32 MiB，走堆外 Native 物理内存，零 JVM 堆垃圾，杜绝 Full GC 掉帧；
 * 3. Tier 3 (Spooled File): > 32 MiB，平滑落盘操作系统临时文件，由系统 Page Cache 支撑，
 *    JVM 堆占用为 0，彻底解开 32 MiB 人为人造天花板，100% 保持多账号 429 换号重放能力。
 */
object AdaptiveBodySpooler {
    const val TIER1_MAX_HEAP_BYTES = 1 * 1024 * 1024L // 1 MiB 堆内
    const val TIER2_MAX_DIRECT_BYTES = 32 * 1024 * 1024L // 32 MiB 堆外直接内存
    const val READ_CHUNK_SIZE = 64 * 1024 // 64 KiB 读取窗口
    private const val SPOOL_TEMP_PREFIX = "studio_req_spool_"

    suspend fun spool(
        channel: ByteReadChannel,
        contentLength: Long?
    ): ReplayableRequestBody {
        if (contentLength != null) {
            require(contentLength >= 0L) { "Invalid negative Content-Length: $contentLength" }
            return when {
                contentLength == 0L -> HeapReplayableRequestBody(ByteArray(0))
                contentLength <= TIER1_MAX_HEAP_BYTES -> spoolExactHeap(channel, contentLength.toInt())
                contentLength <= TIER2_MAX_DIRECT_BYTES -> spoolExactDirect(channel, contentLength.toInt())
                else -> spoolExactFile(channel, contentLength)
            }
        }
        return spoolChunked(channel)
    }

    private suspend fun spoolExactHeap(channel: ByteReadChannel, length: Int): ReplayableRequestBody {
        val target = ByteArray(length)
        var offset = 0
        while (offset < length && !channel.isClosedForRead) {
            val read = channel.readAvailable(target, offset, length - offset)
            if (read <= 0) break
            offset += read
        }
        if (!channel.isClosedForRead) {
            val probe = ByteArray(1)
            val extra = channel.readAvailable(probe, 0, 1)
            if (extra > 0) {
                return spillFromHeapToFile(channel, target, offset, probe, extra)
            }
        }
        val finalBytes = if (offset == length) target else target.copyOf(offset)
        return HeapReplayableRequestBody(finalBytes)
    }

    private suspend fun spoolExactDirect(channel: ByteReadChannel, length: Int): ReplayableRequestBody {
        val direct = ByteBuffer.allocateDirect(length)
        var releasedDirect = false
        try {
            val chunk = ByteArray(minOf(length, READ_CHUNK_SIZE))
            var offset = 0
            while (offset < length && !channel.isClosedForRead) {
                val toRead = minOf(chunk.size, length - offset)
                val read = channel.readAvailable(chunk, 0, toRead)
                if (read <= 0) break
                direct.put(chunk, 0, read)
                offset += read
            }
            if (!channel.isClosedForRead) {
                val probe = ByteArray(1)
                val extra = channel.readAvailable(probe, 0, 1)
                if (extra > 0) {
                    releasedDirect = true
                    return spillFromDirectToFile(channel, direct, probe, extra)
                }
            }
            val finalBuffer = if (offset == length) {
                direct.flip()
                direct
            } else {
                direct.flip()
                val exact = ByteBuffer.allocateDirect(offset)
                exact.put(direct)
                exact.flip()
                DirectBufferCleaner.clean(direct)
                exact
            }
            releasedDirect = true
            return DirectReplayableRequestBody(finalBuffer)
        } catch (t: Throwable) {
            if (!releasedDirect) {
                DirectBufferCleaner.clean(direct)
            }
            throw t
        }
    }

    private suspend fun spoolExactFile(channel: ByteReadChannel, declaredLength: Long): ReplayableRequestBody {
        val tempFile = createTempSpoolFile()
        var total = 0L
        FileOutputStream(tempFile).use { fos ->
            val buf = ByteArray(READ_CHUNK_SIZE)
            while (!channel.isClosedForRead) {
                val read = channel.readAvailable(buf, 0, buf.size)
                if (read <= 0) break
                fos.write(buf, 0, read)
                total += read
            }
            fos.flush()
        }
        return SpooledFileReplayableRequestBody(tempFile, total)
    }

    private suspend fun spoolChunked(channel: ByteReadChannel): ReplayableRequestBody {
        val buf = ByteArray(READ_CHUNK_SIZE)
        val firstRead = channel.readAvailable(buf, 0, buf.size)
        if (firstRead <= 0) {
            return HeapReplayableRequestBody(ByteArray(0))
        }

        val baos = ByteArrayOutputStream(minOf(firstRead * 2, TIER1_MAX_HEAP_BYTES.toInt()))
        baos.write(buf, 0, firstRead)
        var totalBytes = firstRead.toLong()

        while (!channel.isClosedForRead) {
            val read = channel.readAvailable(buf, 0, buf.size)
            if (read <= 0) break
            totalBytes += read

            if (totalBytes > TIER1_MAX_HEAP_BYTES) {
                // 突破 1 MiB，平滑落盘到操作系统临时文件
                val tempFile = createTempSpoolFile()
                FileOutputStream(tempFile).use { fos ->
                    baos.writeTo(fos)
                    baos.reset()
                    fos.write(buf, 0, read)
                    while (!channel.isClosedForRead) {
                        val nextRead = channel.readAvailable(buf, 0, buf.size)
                        if (nextRead <= 0) break
                        fos.write(buf, 0, nextRead)
                        totalBytes += nextRead
                    }
                    fos.flush()
                }
                return SpooledFileReplayableRequestBody(tempFile, totalBytes)
            } else {
                baos.write(buf, 0, read)
            }
        }

        return HeapReplayableRequestBody(baos.toByteArray())
    }

    private fun createTempSpoolFile(): File {
        val tempFile = File.createTempFile(SPOOL_TEMP_PREFIX, ".tmp")
        tempFile.deleteOnExit()
        return tempFile
    }

    private suspend fun spillFromHeapToFile(
        channel: ByteReadChannel,
        initial: ByteArray,
        initialLen: Int,
        probe: ByteArray,
        probeLen: Int
    ): ReplayableRequestBody {
        val tempFile = createTempSpoolFile()
        var total = 0L
        FileOutputStream(tempFile).use { fos ->
            fos.write(initial, 0, initialLen)
            fos.write(probe, 0, probeLen)
            total = initialLen.toLong() + probeLen
            val buf = ByteArray(READ_CHUNK_SIZE)
            while (!channel.isClosedForRead) {
                val read = channel.readAvailable(buf, 0, buf.size)
                if (read <= 0) break
                fos.write(buf, 0, read)
                total += read
            }
            fos.flush()
        }
        return SpooledFileReplayableRequestBody(tempFile, total)
    }

    private suspend fun spillFromDirectToFile(
        channel: ByteReadChannel,
        direct: ByteBuffer,
        probe: ByteArray,
        probeLen: Int
    ): ReplayableRequestBody {
        val tempFile = createTempSpoolFile()
        var total = 0L
        var directCleaned = false
        try {
            FileOutputStream(tempFile).use { fos ->
                direct.flip()
                val chunk = ByteArray(READ_CHUNK_SIZE)
                while (direct.hasRemaining()) {
                    val toRead = minOf(chunk.size, direct.remaining())
                    direct.get(chunk, 0, toRead)
                    fos.write(chunk, 0, toRead)
                    total += toRead
                }
                DirectBufferCleaner.clean(direct)
                directCleaned = true

                fos.write(probe, 0, probeLen)
                total += probeLen
                val buf = ByteArray(READ_CHUNK_SIZE)
                while (!channel.isClosedForRead) {
                    val read = channel.readAvailable(buf, 0, buf.size)
                    if (read <= 0) break
                    fos.write(buf, 0, read)
                    total += read
                }
                fos.flush()
            }
            return SpooledFileReplayableRequestBody(tempFile, total)
        } catch (t: Throwable) {
            tempFile.delete()
            throw t
        } finally {
            if (!directCleaned) {
                DirectBufferCleaner.clean(direct)
            }
        }
    }
}

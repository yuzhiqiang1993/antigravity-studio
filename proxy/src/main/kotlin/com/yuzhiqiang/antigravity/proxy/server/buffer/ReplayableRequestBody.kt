package com.yuzhiqiang.antigravity.proxy.server.buffer

import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.jvm.javaio.toByteReadChannel
import kotlinx.coroutines.Dispatchers
import java.io.File
import java.io.InputStream
import java.nio.ByteBuffer
import java.util.concurrent.atomic.AtomicBoolean

enum class BufferStorageType {
    HEAP,
    DIRECT,
    SPOOLED_FILE
}

/**
 * 可重复消费的请求体容器接口。
 * 1. 彻底解决多账号 429 换号接力重放需求（多次 openChannel 从 0 偏移重新发送）；
 * 2. 避免大报文占据 JVM 堆内存（中大报文堆外直接内存，超大报文落盘临时文件）；
 * 3. 支持快速首部嗅探（sniffPrefix），无需全量加载或反序列化。
 */
sealed interface ReplayableRequestBody : AutoCloseable {
    val size: Long
    val storageType: BufferStorageType
    val isSpooledToDisk: Boolean get() = storageType == BufferStorageType.SPOOLED_FILE

    /**
     * 快速嗅探前 N 字节（默认 64 KiB），用于路由分流、SessionId 提取或模型探测。
     */
    fun sniffPrefix(maxBytes: Int = 64 * 1024): ByteArray

    /**
     * 打开一个全新的、指向起始位置的 ByteReadChannel。
     * 可被多次调用（用于 429 / 403 多账号无感换号重发）。
     */
    fun openChannel(): ByteReadChannel

    /**
     * 打开一个全新的、指向起始位置的 InputStream。
     */
    fun openInputStream(): InputStream

    /**
     * 转换为字节数组（受控使用，主要供小报文或 400 消毒自愈使用）。
     */
    fun toByteArray(): ByteArray

    override fun close()
}

/**
 * Tier 1: 轻量堆内小报文容器（<= 1 MiB）。
 * 覆盖 95% 以上常规请求，零额外系统调用，极速处理。
 */
class HeapReplayableRequestBody(
    private val bytes: ByteArray
) : ReplayableRequestBody {
    override val size: Long get() = bytes.size.toLong()
    override val storageType: BufferStorageType get() = BufferStorageType.HEAP

    override fun sniffPrefix(maxBytes: Int): ByteArray {
        val len = minOf(bytes.size, maxBytes)
        return bytes.copyOf(len)
    }

    override fun openChannel(): ByteReadChannel {
        return ByteReadChannel(bytes)
    }

    override fun openInputStream(): InputStream {
        return bytes.inputStream()
    }

    override fun toByteArray(): ByteArray = bytes

    override fun close() {
        // 堆内存由 JVM GC 自然托管
    }
}

/**
 * Tier 2: 堆外直接内存报文容器（1 MiB ~ 32 MiB）。
 * 使用操作系统的 Native 物理内存，完全不占用 JVM 堆，GC 完全不可见，避免 Humongous Object 停顿。
 * 请求结束通过 Cleaner 显式归还系统内存。
 */
class DirectReplayableRequestBody(
    private val buffer: ByteBuffer
) : ReplayableRequestBody {
    init {
        require(buffer.isDirect) { "DirectReplayableRequestBody 必须持有 isDirect = true 的堆外 Buffer" }
    }

    private val closed = AtomicBoolean(false)

    override val size: Long get() = buffer.capacity().toLong()
    override val storageType: BufferStorageType get() = BufferStorageType.DIRECT

    override fun sniffPrefix(maxBytes: Int): ByteArray {
        val dup = buffer.duplicate().rewind()
        val len = minOf(dup.remaining(), maxBytes)
        val target = ByteArray(len)
        dup.get(target)
        return target
    }

    override fun openChannel(): ByteReadChannel {
        return openInputStream().toByteReadChannel(Dispatchers.IO)
    }

    override fun openInputStream(): InputStream {
        return ByteBufferInputStream(buffer.duplicate().rewind())
    }

    override fun toByteArray(): ByteArray {
        val dup = buffer.duplicate().rewind()
        val target = ByteArray(dup.remaining())
        dup.get(target)
        return target
    }

    override fun close() {
        if (closed.compareAndSet(false, true)) {
            DirectBufferCleaner.clean(buffer)
        }
    }
}

/**
 * Tier 3: 临时文件磁盘溢出容器（> 32 MiB）。
 * 用于应对超长长会话（如上千步）的上下文总结，无论 40MB 还是 100MB+，JVM 内存零压力。
 * 依靠 OS 系统的临时文件与 Page Cache 进行极速读写，请求结束自动物理删除文件。
 */
class SpooledFileReplayableRequestBody(
    val file: File,
    override val size: Long
) : ReplayableRequestBody {
    private val closed = AtomicBoolean(false)

    override val storageType: BufferStorageType get() = BufferStorageType.SPOOLED_FILE

    override fun sniffPrefix(maxBytes: Int): ByteArray {
        val len = minOf(size, maxBytes.toLong()).toInt()
        if (len <= 0) return ByteArray(0)
        val target = ByteArray(len)
        file.inputStream().use { stream ->
            var offset = 0
            while (offset < len) {
                val read = stream.read(target, offset, len - offset)
                if (read <= 0) break
                offset += read
            }
            return if (offset == len) target else target.copyOf(offset)
        }
    }

    override fun openChannel(): ByteReadChannel {
        return openInputStream().toByteReadChannel(Dispatchers.IO)
    }

    override fun openInputStream(): InputStream {
        return file.inputStream()
    }

    override fun toByteArray(): ByteArray {
        return file.readBytes()
    }

    override fun close() {
        if (closed.compareAndSet(false, true)) {
            runCatching {
                if (file.exists()) {
                    file.delete()
                }
            }
        }
    }
}

internal class ByteBufferInputStream(private val buffer: ByteBuffer) : InputStream() {
    override fun read(): Int {
        if (!buffer.hasRemaining()) return -1
        return buffer.get().toInt() and 0xFF
    }

    override fun read(bytes: ByteArray, off: Int, len: Int): Int {
        if (!buffer.hasRemaining()) return -1
        val toRead = minOf(len, buffer.remaining())
        buffer.get(bytes, off, toRead)
        return toRead
    }

    override fun available(): Int = buffer.remaining()
}

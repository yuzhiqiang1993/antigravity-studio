package com.yuzhiqiang.antigravity.core.buffer

import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

/**
 * 工业级无锁/低竞争字节缓冲池。
 * 针对流式代理高频 8KB / 16KB / 64KB 规格进行分段桶式管理，
 * 彻底消除流式转发链路中的临时 byte[] 堆分配与 GC 压力。
 */
interface ByteArrayPool {
    fun acquire(minCapacity: Int = BUCKET_8K): ByteArray
    fun release(array: ByteArray)

    companion object : ByteArrayPool {
        const val BUCKET_8K = 8 * 1024
        const val BUCKET_16K = 16 * 1024
        const val BUCKET_64K = 64 * 1024

        const val MAX_POOL_PER_BUCKET = 128

        val Default: ByteArrayPool get() = this

        private class Bucket(val size: Int, val maxCapacity: Int = MAX_POOL_PER_BUCKET) {
            private val queue = ConcurrentLinkedQueue<ByteArray>()
            private val count = AtomicInteger(0)

            fun acquire(): ByteArray {
                val buf = queue.poll()
                if (buf != null) {
                    count.decrementAndGet()
                    return buf
                }
                return ByteArray(size)
            }

            fun release(buf: ByteArray): Boolean {
                if (buf.size != size) return false
                while (true) {
                    val current = count.get()
                    if (current >= maxCapacity) {
                        return false
                    }
                    if (count.compareAndSet(current, current + 1)) {
                        queue.offer(buf)
                        return true
                    }
                }
            }

            fun available(): Int = queue.size

            fun clear() {
                queue.clear()
                count.set(0)
            }
        }

        private val bucket8k = Bucket(BUCKET_8K)
        private val bucket16k = Bucket(BUCKET_16K)
        private val bucket64k = Bucket(BUCKET_64K)

        override fun acquire(minCapacity: Int): ByteArray {
            require(minCapacity >= 0) { "minCapacity cannot be negative: $minCapacity" }
            return when {
                minCapacity <= BUCKET_8K -> bucket8k.acquire()
                minCapacity <= BUCKET_16K -> bucket16k.acquire()
                minCapacity <= BUCKET_64K -> bucket64k.acquire()
                else -> ByteArray(minCapacity)
            }
        }

        override fun release(array: ByteArray) {
            when (array.size) {
                BUCKET_8K -> bucket8k.release(array)
                BUCKET_16K -> bucket16k.release(array)
                BUCKET_64K -> bucket64k.release(array)
                else -> {
                    // 非池化规格数组交由 JVM GC 回收
                }
            }
        }

        fun availableBuffers(size: Int): Int {
            return when (size) {
                BUCKET_8K -> bucket8k.available()
                BUCKET_16K -> bucket16k.available()
                BUCKET_64K -> bucket64k.available()
                else -> 0
            }
        }

        fun clear() {
            bucket8k.clear()
            bucket16k.clear()
            bucket64k.clear()
        }

        inline fun <R> useBuffer(minCapacity: Int = BUCKET_8K, block: (ByteArray) -> R): R {
            val buf = acquire(minCapacity)
            try {
                return block(buf)
            } finally {
                release(buf)
            }
        }
    }
}

/**
 * 包装从缓冲池借出的切片，支持 AutoCloseable 与原子归还保证，
 * 避免跨协程/跨线程传递过程中的重复归还或内存泄漏。
 */
class PooledChunk(
    val array: ByteArray,
    val length: Int,
    val deliveredAt: Long = 0L,
    val deliveryId: Long = 0L,
    private val pool: ByteArrayPool = ByteArrayPool.Default
) : AutoCloseable {

    constructor(array: ByteArray, length: Int, pool: ByteArrayPool) : this(array, length, 0L, 0L, pool)

    val buffer: ByteArray get() = array

    private val released = AtomicBoolean(false)
    val isClosed: Boolean get() = released.get()

    override fun close() {
        if (released.compareAndSet(false, true)) {
            pool.release(array)
        }
    }
}

inline fun <R> ByteArrayPool.useBuffer(minCapacity: Int = ByteArrayPool.BUCKET_8K, block: (ByteArray) -> R): R {
    val buf = acquire(minCapacity)
    try {
        return block(buf)
    } finally {
        release(buf)
    }
}
